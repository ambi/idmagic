package server_http_test

// docs/modules/authentication/features/sign-in.md の REQ-AUTHENTICATION-007 と 018 が宣言する具体例のうち、
// OAuth2 の認可要求から始まるログインが、認可を続けるか拒否してクライアントへ戻すかまでを観測する。
// ログイン API の拒否の具体例 (EX-AUTHENTICATION-007-02 から 04) は、認可要求に依らないので
// Authentication のテストが Authentication の経路だけで確かめる。
//
// 通常経路の `Then` は Cookie の発行、認可コードの返送、イベントの発行の 3 つに分かれる。
// 応答だけを読むテストは、コードは返すが記録を残さない実装を通してしまうので、
// 発行されたイベントも併せて読む。

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const browserLoginVerifier = "authentication-browser-examples-pkce-verifier-01234"

//spec:covers EX-AUTHENTICATION-007-01: ブラウザーのログイン API に正しいパスワードを送るとセッション Cookie が発行され、認可コードが redirect_uri へ返り、UserAuthenticated が残ることを固定する。
func TestBrowserLoginIssuesASessionCookieACodeAndARecord(t *testing.T) {
	t.Parallel()
	s := stack.NewPostgres(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)

	query := stack.AuthorizationQuery(browserLoginVerifier, nil)
	_ = browser.Authorize(t, query).Body.Close()
	if cookie := browser.SessionCookie(t); cookie != "" {
		t.Fatalf("前提が壊れている: 認証の前にセッション Cookie がある: %q", cookie)
	}

	browser.SignIn(t, "user", stack.UserPassword)
	if browser.SessionCookie(t) == "" {
		t.Fatal("ログインが成立したのにセッション Cookie が発行されていない")
	}

	redirect, err := url.Parse(browser.Consent(t, "allow"))
	if err != nil {
		t.Fatalf("リダイレクト先を URL として読めない: %v", err)
	}
	if got := redirect.String(); !strings.HasPrefix(got, stack.BrowserRedirectURI) {
		t.Fatalf("redirect=%q、登録された redirect_uri へ返っていない", got)
	}
	if redirect.Query().Get("code") == "" {
		t.Fatalf("redirect=%s が認可コードを運んでいない", redirect)
	}
	s.Events.AssertEmitted(t, "UserAuthenticated")
}

// 登録期限を過ぎてからの確定は、認証要素を保存せず、セッションを昇格させない。
//
// 期限そのものはセッションに書かれていて、確定の入口がそれを読む。応答だけを読むと、
// 拒否を書いたうえで保存も昇格も続ける実装を通してしまう。認証要素の有無と、
// セッションが通常のリソースへ届くかどうかの両方を読み直す。
//
//spec:covers EX-AUTHENTICATION-018-03: 登録期限を過ぎた確定が拒否され、認証要素が保存されず、LoginSession が認証完了へ昇格しないことを固定する。
func TestBrowserEnrollmentAfterTheDeadlineSavesNoFactorAndDoesNotPromote(t *testing.T) {
	// 時計は実時刻から advance だけ進んだ時刻を返す。登録期限は開始から 1 時間後に来る。
	var advance atomic.Int64
	now := func() time.Time { return time.Now().UTC().Add(time.Duration(advance.Load())) }
	srv := newTOTPServer(t, totpServerOptions{requireMFA: true, enrollment: true, now: now})
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-enrollment-deadline-12345678901", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login",
		transaction.CSRFToken, map[string]string{"username": demoUsername, "password": demoPassword})
	if loginResult["next"] != "/realms/default/mfa-enrollment" {
		t.Fatalf("前提が壊れている: login next=%q", loginResult["next"])
	}
	start := postJSON[struct {
		Secret string `json:"secret"`
	}](t, client, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/start",
		transaction.CSRFToken, map[string]string{})

	// ここで期限を跨ぐ。登録を始められたことと、始めた登録を確定できないことの差が
	// この具体例の中身である。コードは進めた時計で正しく作り、拒否の理由を期限だけにする。
	advance.Store(int64(2 * time.Hour))

	code, err := authentication.GenerateTOTP(start.Secret, now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	refused := postAuthJSON(t, client, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/confirm",
		transaction.CSRFToken, map[string]string{"secret": start.Secret, "code": code})
	defer refused.Body.Close()
	var problem support.Problem
	if refused.StatusCode != http.StatusForbidden ||
		json.NewDecoder(refused.Body).Decode(&problem) != nil ||
		problem.Type != "urn:idmagic:error:mfa_enrollment_expired" {
		t.Fatalf("登録期限を過ぎた確定の応答: status=%d problem=%+v", refused.StatusCode, problem)
	}

	// 昇格していないので、通常のリソースへは届かない。
	account, err := client.Get(srv.URL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account: %v", err)
	}
	defer account.Body.Close()
	if account.StatusCode != http.StatusUnauthorized {
		t.Fatalf("拒否されたのにセッションが認証完了へ昇格した: status=%d", account.StatusCode)
	}
	// 認証要素が保存されていれば、同じ利用者は次のログインで第二要素へ進める。
	// 保存されていないことは、登録バイパスの無い新しいログインが拒否されることで読む。
	other := browserClient(t)
	resp = startAuthorization(t, other, srv.URL+"/realms/default", "verifier-for-enrollment-deadline-check-98765", "state")
	resp.Body.Close()
	second := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, other, srv.URL+"/realms/default/api/auth/transaction")
	result := postJSON[map[string]string](t, other, srv.URL+"/realms/default/api/auth/login",
		second.CSRFToken, map[string]string{"username": demoUsername, "password": demoPassword})
	if !strings.Contains(result["redirect_to"], "error=access_denied") {
		t.Fatalf("認証要素が保存されている: redirect=%q", result["redirect_to"])
	}
}

// 登録中の誤った TOTP コードは、認証要素を作らず保留状態も解かない。
//
//spec:covers EX-AUTHENTICATION-018-04: 登録の確定に不正な TOTP コードを出すと InvalidRequestError で拒否され、認証要素が保存されず、LoginSession が Enrollment の保留のままであることを固定する。
func TestBrowserEnrollmentWithAWrongCodeKeepsThePendingSession(t *testing.T) {
	t.Parallel()
	srv := newTOTPServer(t, totpServerOptions{requireMFA: true, enrollment: true})
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-enrollment-wrong-code-1234567", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login",
		transaction.CSRFToken, map[string]string{"username": demoUsername, "password": demoPassword})
	start := postJSON[struct {
		Secret string `json:"secret"`
	}](t, client, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/start",
		transaction.CSRFToken, map[string]string{})

	refused := postAuthJSON(t, client, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/confirm",
		transaction.CSRFToken, map[string]string{"secret": start.Secret, "code": "000000"})
	body, _ := io.ReadAll(refused.Body)
	refused.Body.Close()
	if refused.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s、期待は 400", refused.StatusCode, body)
	}

	// 保留のままなので、通常のリソースへは届かない。
	account, err := client.Get(srv.URL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account: %v", err)
	}
	account.Body.Close()
	if account.StatusCode != http.StatusUnauthorized {
		t.Fatalf("誤ったコードの拒否後にセッションが昇格した: status=%d", account.StatusCode)
	}

	// 対照: 同じ保留のまま、正しいコードなら確定でき、認可が継続する。認証要素が
	// 作られていなかったことも、ここで作れることで示す。
	code, err := authentication.GenerateTOTP(start.Secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	completed := postJSON[map[string]string](t, client,
		srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/confirm",
		transaction.CSRFToken, map[string]string{"secret": start.Secret, "code": code})
	if completed["next"] != "/realms/default/consent" {
		t.Fatalf("前提が壊れている: 正しいコードの確定が next=%q", completed["next"])
	}
}

// postAuthJSON は postJSON と同じ要求を送り、拒否された応答もそのまま返す。
func postAuthJSON(t *testing.T, client *http.Client, endpoint, csrf string, payload any) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(mustJSONBytes(t, payload)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("Origin", "http://test")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", endpoint, err)
	}
	return response
}
