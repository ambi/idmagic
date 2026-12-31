package handlers_http_test

// 管理者による認証器のリセットが、消した要素に応じて次のログインを変えることを、Authentication の
// 経路だけで確かめる。管理者も対象の利用者も、return_to を指定した直接のログインでセッションを得る。
//
//   - 全部を消すと、ポリシーが MFA を求めるときだけ、次のログインが再登録の保留になる。
//   - 一部だけを消すと、残った要素で通常のログインを続けられる。
//   - admin ロールを持たない操作者は拒否され、対象は変わらない。
//
// 認可要求から始まるログインでの同じ判断は、OAuth2 と結線した組み立て地点のテストが確かめる。
// 再登録の保留は、ログインの応答の next が指す画面で読む。保留の種類を返すブラウザーの取引の
// API は OAuth2 の経路である。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const (
	resetReturnTo = "/realms/default/admin"

	resetAliceUsername = "alice"
	resetAlicePassword = "alice-reset-password-1234"
	resetAliceTOTP     = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	// bob は TOTP と WebAuthn を両方持つ。一部リセットで残る要素があるのはこの形だけである。
	resetBobUsername = "bob-reset"
	resetBobPassword = "bob-reset-password-1234"
	resetBobTOTP     = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	// 管理者は自分の TOTP を持ち、MFA を求めるポリシーを通ってから管理 API を呼ぶ。
	resetAdminUsername = "admin-reset"
	resetAdminPassword = "admin-reset-password-1234"
	resetAdminTOTP     = "MFRGGZDFMZTWQ2LKNNWG23TPOB2XI4TJ"
)

var (
	resetAliceID = pgstore.ID("user_alice")
	resetBobID   = pgstore.ID("user_bob")
)

type resetServerOptions struct {
	// aliceRoles は alice のロールである。制御面の運用者を作るのに使う。
	aliceRoles []string
	// noDefaultMFA は、テナントのデフォルトのポリシーを MFA を求めない構成にする。
	noDefaultMFA bool
}

type resetServer struct {
	// transport はこのサーバーだけの接続を持つ。httptest.Server.Close は http.DefaultTransport の空き接続も
	// 閉じるので、並行するテストが共有すると、ほかのテストの終了が送信中の要求を失敗させる。
	transport http.RoundTripper
	url       string
	module    authentication.Module

	mu     sync.Mutex
	events []spec.DomainEvent
	// totpSteps は、秘密鍵ごとに最後に送ったコードの時間ステップである。
	totpSteps map[string]int64
}

// newResetServer は、デフォルトのサインインポリシーが MFA を求め (強制の開始は過去、管理者の
// 登録の許可を認める)、alice、bob、管理者の 3 人を置いたテナントを建てる。
func newResetServer(t *testing.T, opts resetServerOptions) *resetServer {
	t.Helper()
	ctx := testing_tenant.Default(t.Context())
	now := time.Now().UTC()
	hasher := testing_passwords.NewHasher()
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	postgres := newPostgresAuthentication(t)
	module := authentication.Module{
		SessionStore:            postgres.SessionStore,
		PasswordHasher:          hasher,
		MfaFactorRepo:           postgres.MfaFactorRepo,
		FactorChanges:           postgres.FactorChanges,
		WebAuthnCredentialRepo:  postgres.WebAuthnCredentialRepo,
		RecoveryCodeRepo:        postgres.RecoveryCodeRepo,
		MfaEnrollmentBypassRepo: postgres.MfaEnrollmentBypassRepo,
		TrustedDeviceRepo:       postgres.TrustedDeviceRepo,
	}

	seedUser := func(id, username, password, totpSecret string, roles []string) {
		t.Helper()
		hash, err := hasher.Hash(password)
		if err != nil {
			t.Fatal(err)
		}
		if err := testing_put.User(ctx, users, &userdomain.User{
			ID: id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: username, PasswordHash: hash,
			MfaEnrolled: true, Roles: roles,
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		if err := module.MfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
			UserID: id, Type: spec.MfaFactorTOTP, Secret: &totpSecret, CreatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	seedUser(resetAliceID, resetAliceUsername, resetAlicePassword, resetAliceTOTP, opts.aliceRoles)
	seedUser(resetBobID, resetBobUsername, resetBobPassword, resetBobTOTP, nil)
	seedUser(pgstore.ID("user_admin"), resetAdminUsername, resetAdminPassword, resetAdminTOTP, []string{"admin"})
	if err := module.RecoveryCodeRepo.ReplaceAll(ctx, resetAliceID, []*recoverydomain.RecoveryCode{
		{UserID: resetAliceID, CodeHash: "seeded-recovery-code-hash", GeneratedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	if err := module.WebAuthnCredentialRepo.Create(ctx, &webauthndomain.WebAuthnCredential{
		CredentialID: encode([]byte("credential-user_bob")), UserID: resetBobID,
		PublicKey: encode([]byte("public-key")), CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	policies := signinpolicy.NewPostgresModule(pgstore.DB(t)).DefaultRepo
	// noDefaultMFA のときはデフォルトのポリシーを保存しない。規則のないデフォルトはすべてを許す。
	if !opts.noDefaultMFA {
		start := now.Add(-time.Minute)
		grace := 3600
		if err := testing_signinpolicy.PutDefault(ctx, policies, &policydomain.TenantDefaultSignInPolicy{
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
			Rules: []policydomain.SignInRule{{
				RuleID: "default", Name: "Require MFA", Enabled: true,
				RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
				MfaEnrollment: &policydomain.MfaEnrollmentPolicy{
					EnforcementStartAt: &start, GracePeriodSeconds: &grace, AllowAdminBypass: true,
				},
			}},
		}); err != nil {
			t.Fatal(err)
		}
	}

	server := &resetServer{module: module, totpSteps: map[string]int64{}}
	e := newModuleServer(&testing_server.Server{
		Emit: func(event spec.DomainEvent) {
			server.mu.Lock()
			defer server.mu.Unlock()
			server.events = append(server.events, event)
		},
		Module: module,
		Routes: authentication.RouteDeps{UserRepo: users, DefaultSignInPolicyRepo: policies},
	})
	httpServer := httptest.NewServer(e)
	t.Cleanup(httpServer.Close)
	server.url, server.transport = httpServer.URL, httpServer.Client().Transport
	return server
}

func (s *resetServer) emittedTypes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	types := make([]string, 0, len(s.events))
	for _, event := range s.events {
		types = append(types, event.EventType())
	}
	return types
}

func (s *resetServer) assertEmitted(t *testing.T, wanted ...string) {
	t.Helper()
	emitted := s.emittedTypes()
	for _, want := range wanted {
		if !slices.Contains(emitted, want) {
			t.Fatalf("%s が発行されていない: %v", want, emitted)
		}
	}
}

// resetBrowser は Cookie の入れ物を一つ持つブラウザーである。
type resetBrowser struct {
	server *resetServer
	client *http.Client
}

func (s *resetServer) browser(t *testing.T) *resetBrowser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &resetBrowser{server: s, client: &http.Client{
		Jar:           jar,
		Transport:     s.transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// getJSON は path を読み、状態コードが 200 であることを確かめて応答を返す。
func (b *resetBrowser) getJSON(t *testing.T, path string, into any) {
	t.Helper()
	response, err := b.client.Get(b.server.url + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", path, response.StatusCode, body)
	}
	if err := json.Unmarshal(body, into); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
}

// csrf は CSRF のトークンを受け取る。ログインの前は資格情報の再設定の文脈から、ログインの後は
// アカウントの文脈から受け取る。どちらも同じ二重送信の Cookie を置き直す。
func (b *resetBrowser) csrf(t *testing.T, path string) string {
	t.Helper()
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	b.getJSON(t, path, &body)
	return body.CSRFToken
}

// post は path へ payload を送り、状態コードと本文と Content-Type を返す。
func (b *resetBrowser) post(t *testing.T, path, csrf string, payload any) (int, []byte, string) {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, b.server.url+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("Origin", testing_server.DefaultIssuer)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, body, response.Header.Get("Content-Type")
}

// postOK は path へ payload を送り、200 の応答を into に読む。
func (b *resetBrowser) postOK(t *testing.T, path, csrf string, payload, into any) {
	t.Helper()
	status, body, _ := b.post(t, path, csrf, payload)
	if status != http.StatusOK {
		t.Fatalf("POST %s status=%d body=%s", path, status, body)
	}
	if err := json.Unmarshal(body, into); err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
}

func (b *resetBrowser) anonymousCSRF(t *testing.T) string {
	t.Helper()
	return b.csrf(t, "/realms/default/api/auth/password-reset-context")
}

func (b *resetBrowser) accountCSRF(t *testing.T) string {
	t.Helper()
	return b.csrf(t, "/realms/default/api/auth/account")
}

// login はパスワードで直接のログインを送り、応答の next と redirect_to を返す。
func (b *resetBrowser) login(t *testing.T, username, password string) map[string]string {
	t.Helper()
	var result map[string]string
	b.postOK(t, "/realms/default/api/auth/login", b.anonymousCSRF(t), map[string]string{
		"username": username, "password": password, "return_to": resetReturnTo,
	}, &result)
	return result
}

// submitTOTP は保留中のログインに TOTP を送り、応答の redirect_to を返す。同じ秘密鍵で続けて
// 呼ぶときは、使用済みのコードを避けて次のステップのコードを送る。
func (b *resetBrowser) submitTOTP(t *testing.T, secret string) string {
	t.Helper()
	b.server.mu.Lock()
	step := max(time.Now().Unix()/30, b.server.totpSteps[secret]+1)
	b.server.totpSteps[secret] = step
	b.server.mu.Unlock()
	code, err := authentication.GenerateTOTP(secret, step*30)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	b.postOK(t, "/realms/default/api/auth/totp", b.anonymousCSRF(t),
		map[string]string{"code": code, "return_to": resetReturnTo}, &result)
	return result["redirect_to"]
}

// signInWithTOTP は、パスワードのあとに第二要素の画面へ進み、TOTP でログインを完了する。
// 第二要素を求められなければ失敗させる。
func (s *resetServer) signInWithTOTP(t *testing.T, username, password, secret string) *resetBrowser {
	t.Helper()
	browser := s.browser(t)
	if login := browser.login(t, username, password); !strings.HasPrefix(login["next"], "/realms/default/totp") {
		t.Fatalf("%s login=%v, want the TOTP step", username, login)
	}
	if redirect := browser.submitTOTP(t, secret); redirect != resetReturnTo {
		t.Fatalf("%s TOTP redirect_to=%q, want %q", username, redirect, resetReturnTo)
	}
	return browser
}

func (s *resetServer) signInAdmin(t *testing.T) *resetBrowser {
	t.Helper()
	return s.signInWithTOTP(t, resetAdminUsername, resetAdminPassword, resetAdminTOTP)
}

// resetAuthenticators は actor のセッションで sub の認証器のうち targets をリセットし、応答を返す。
func (b *resetBrowser) resetAuthenticators(t *testing.T, sub string, targets ...string) map[string]any {
	t.Helper()
	var result map[string]any
	b.postOK(t, "/realms/default/api/admin/v1/users/"+sub+"/authenticator-reset", b.accountCSRF(t),
		map[string]any{"targets": targets}, &result)
	return result
}

type resetSessionView struct {
	Current bool     `json:"current"`
	AMR     []string `json:"amr"`
	ACR     string   `json:"acr"`
}

// currentSession は、そのブラウザーがいま使っているセッションを返す。
func (b *resetBrowser) currentSession(t *testing.T) resetSessionView {
	t.Helper()
	var listed struct {
		Sessions []resetSessionView `json:"sessions"`
	}
	b.getJSON(t, "/realms/default/api/account/v1/sessions", &listed)
	for _, session := range listed.Sessions {
		if session.Current {
			return session
		}
	}
	t.Fatalf("current と印の付いたセッションが無い: %+v", listed.Sessions)
	return resetSessionView{}
}

// reenroll は、全リセットされた alice がパスワードでログインし、再登録の保留から新しい TOTP を
// 登録して元の遷移先へ戻るまでを行い、そのブラウザーを返す。
func (s *resetServer) reenroll(t *testing.T) *resetBrowser {
	t.Helper()
	alice := s.browser(t)
	if login := alice.login(t, resetAliceUsername, resetAlicePassword); !strings.HasPrefix(login["next"], "/realms/default/mfa-enrollment") ||
		login["redirect_to"] != "" {
		t.Fatalf("login=%v, want the pending re-enrollment", login)
	}
	csrf := alice.anonymousCSRF(t)
	var start struct {
		Secret string `json:"secret"`
	}
	alice.postOK(t, "/realms/default/api/auth/mfa/enrollment/totp/start", csrf, map[string]string{}, &start)
	code, err := authentication.GenerateTOTP(start.Secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	var confirmed map[string]string
	alice.postOK(t, "/realms/default/api/auth/mfa/enrollment/totp/confirm", csrf, map[string]string{
		"secret": start.Secret, "code": code, "return_to": resetReturnTo,
	}, &confirmed)
	if confirmed["redirect_to"] != resetReturnTo {
		t.Fatalf("post-enrollment redirect_to=%q, want %q", confirmed["redirect_to"], resetReturnTo)
	}
	return alice
}

// TestAdminResetUserAuthenticatorsFullResetForcesReenrollment は、シナリオ「管理者は認証器を
// 全リセットしたユーザーに次回ログインで再登録を強制できる」を固定する。
//
//spec:covers REQ-AUTHENTICATION-022, EX-AUTHENTICATION-022-01: 全リセットが TOTP と復旧コードを消して mfa_enrolled を false にし、reenrollment_required=true と単回限りのバイパスを返し、AuthenticatorResetRequested・AuthenticatorResetCompleted・MfaEnrollmentBypassIssued を残すこと、次のログインで同じ LoginSession が Enrollment の保留になり、新しい TOTP の確定で元の遷移先へ進むことを固定する。
func TestAdminResetUserAuthenticatorsFullResetForcesReenrollment(t *testing.T) {
	server := newResetServer(t, resetServerOptions{})

	reset := server.signInAdmin(t).resetAuthenticators(t, resetAliceID, "totp", "recovery_code")
	if enrolled, _ := reset["mfa_enrolled"].(bool); enrolled {
		t.Fatalf("mfa_enrolled=%v, want false", reset["mfa_enrolled"])
	}
	if required, _ := reset["reenrollment_required"].(bool); !required {
		t.Fatalf("reenrollment_required=%v, want true", reset["reenrollment_required"])
	}
	if reset["bypass"] == nil {
		t.Fatal("expected an issued bypass in the reset response")
	}
	server.assertEmitted(t, "AuthenticatorResetRequested", "AuthenticatorResetCompleted", "MfaEnrollmentBypassIssued")

	// alice はもう TOTP を持たないので、パスワードだけの次のログインは再登録の保留へ入る。
	server.reenroll(t)
}

//spec:covers REQ-AUTHENTICATION-022, EX-AUTHENTICATION-022-03: MFA 不要のポリシーでは、全リセット後の新しい直接ログインと認可処理の両方が pwd だけで成立し、登録の許可が有効なまま残り、登録待ちと許可の消費イベントを発生させないことを固定する。
func TestAdminResetUserAuthenticatorsWithoutMfaPolicyAllowsDirectPasswordLogin(t *testing.T) {
	// 認可処理の側は、OAuth2 と結線した組み立て地点の
	// TestAdminResetUserAuthenticatorsWithoutMfaPolicyAllowsPasswordLogin が確かめる。
	server := newResetServer(t, resetServerOptions{noDefaultMFA: true})

	admin := server.browser(t)
	if login := admin.login(t, resetAdminUsername, resetAdminPassword); login["redirect_to"] != resetReturnTo {
		t.Fatalf("admin login=%v, want completion with the password", login)
	}
	reset := admin.resetAuthenticators(t, resetAliceID, "totp", "webauthn", "recovery_code")
	if reset["mfa_enrolled"] != false || reset["reenrollment_required"] != true || reset["bypass"] == nil {
		t.Fatalf("reset=%+v, want no factors and an issued enrollment bypass", reset)
	}
	server.assertEmitted(t, "AuthenticatorResetCompleted", "MfaEnrollmentBypassIssued")

	// リセット前のセッションでは次回ログインの判断を検査できないので、別のブラウザーを使う。
	alice := server.browser(t)
	if login := alice.login(t, resetAliceUsername, resetAlicePassword); login["redirect_to"] != resetReturnTo || login["next"] != "" {
		t.Fatalf("login=%v, want direct return without enrollment", login)
	}
	// アカウント API の成功が、登録待ちではないセッションの成立も観測する。
	if session := alice.currentSession(t); !slices.Equal(session.AMR, []string{"pwd"}) || session.ACR != "urn:idmagic:acr:pwd" {
		t.Fatalf("session=%+v, want pwd-only authentication", session)
	}
	bypass, err := server.module.MfaEnrollmentBypassRepo.FindActive(context.Background(), tenancydomain.DefaultTenantID, resetAliceID, time.Now().UTC())
	if err != nil || bypass == nil {
		t.Fatalf("active bypass=%+v err=%v, want the unconsumed enrollment permission", bypass, err)
	}
	for _, eventType := range server.emittedTypes() {
		if eventType == "MfaEnrollmentRequired" || eventType == "MfaEnrollmentBypassConsumed" {
			t.Fatalf("MFA-free login emitted %s", eventType)
		}
	}
}

// TestAdminResetUserAuthenticatorsPartialResetKeepsLoginWorking は、シナリオ「管理者が一部の
// 認証器のみリセットした場合は残存要素でログインを継続できる」を固定する。復旧コードだけを
// リセットしても TOTP には触れないので、alice は既存の TOTP で MFA を満たし続ける。
func TestAdminResetUserAuthenticatorsPartialResetKeepsLoginWorking(t *testing.T) {
	server := newResetServer(t, resetServerOptions{})

	reset := server.signInAdmin(t).resetAuthenticators(t, resetAliceID, "recovery_code")
	if enrolled, _ := reset["mfa_enrolled"].(bool); !enrolled {
		t.Fatalf("mfa_enrolled=%v, want true (TOTP factor untouched)", reset["mfa_enrolled"])
	}
	if required, _ := reset["reenrollment_required"].(bool); required {
		t.Fatalf("reenrollment_required=%v, want false", reset["reenrollment_required"])
	}
	if reset["bypass"] != nil {
		t.Fatalf("no bypass should be issued for a partial reset, got %v", reset["bypass"])
	}

	server.signInWithTOTP(t, resetAliceUsername, resetAlicePassword, resetAliceTOTP)
}

// TestAdminResetUserAuthenticatorsRejectsNonAdmin は、admin ロールを持たない認証済みの操作者が
// ほかの利用者の認証器をリセットできず、対象が変わらないことを固定する。
func TestAdminResetUserAuthenticatorsRejectsNonAdmin(t *testing.T) {
	server := newResetServer(t, resetServerOptions{})

	// alice はログイン済みだが admin ロールを持たない。
	alice := server.signInWithTOTP(t, resetAliceUsername, resetAlicePassword, resetAliceTOTP)
	status, body, _ := alice.post(t, "/realms/default/api/admin/v1/users/"+resetAliceID+"/authenticator-reset",
		alice.accountCSRF(t), map[string]any{"targets": []string{"totp"}})
	if status != http.StatusForbidden {
		t.Fatalf("status=%d, want 403; body=%s", status, body)
	}

	// 拒否されたリセットは TOTP を消していないので、新しいログインは同じ TOTP を求めて完了する。
	server.signInWithTOTP(t, resetAliceUsername, resetAlicePassword, resetAliceTOTP)
}

// 管理者の MFA 操作のうち、要求は解析できるが実行が許されないもの
// (対象の指定されないリセット、範囲外の TTL を指定した登録の許可) は
// 業務規則違反として 422 を返し、本文は Problem Details である。
func TestAdminMfaOperationsRejectDisallowedRequests(t *testing.T) {
	server := newResetServer(t, resetServerOptions{})
	admin := server.signInAdmin(t)

	for _, testCase := range []struct {
		name    string
		path    string
		payload map[string]any
		code    string
	}{
		{
			name:    "authenticator reset without targets",
			path:    "/realms/default/api/admin/v1/users/" + resetAliceID + "/authenticator-reset",
			payload: map[string]any{"targets": []string{}},
			code:    "authenticator_reset_not_allowed",
		},
		{
			name:    "enrollment bypass with a TTL outside the allowed range",
			path:    "/realms/default/api/admin/v1/users/" + resetAliceID + "/mfa-enrollment-bypass",
			payload: map[string]any{"expires_in_seconds": 10},
			code:    "mfa_enrollment_not_allowed",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			status, body, contentType := admin.post(t, testCase.path, admin.accountCSRF(t), testCase.payload)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d, want 422; body=%s", status, body)
			}
			if contentType != support.ProblemContentType {
				t.Fatalf("Content-Type=%q, want %q", contentType, support.ProblemContentType)
			}
			if !bytes.Contains(body, []byte(`"type":"urn:idmagic:error:`+testCase.code+`"`)) {
				t.Fatalf("body=%s, want type urn:idmagic:error:%s", body, testCase.code)
			}
		})
	}
}

// WebAuthn だけをリセットしても、TOTP が残っている利用者は同じ要素でログインを続けられる。
//
//spec:covers REQ-AUTHENTICATION-023, EX-AUTHENTICATION-023-01: targets=[webauthn] のリセットが WebAuthn クレデンシャルだけを消し、TOTP が残るため mfa_enrolled が true のままで reenrollment_required=false かつバイパスを発行せず、次のログインが残った TOTP で完了することを固定する。
func TestAdminResetUserAuthenticatorsWebauthnOnlyKeepsTheRemainingFactor(t *testing.T) {
	server := newResetServer(t, resetServerOptions{})

	reset := server.signInAdmin(t).resetAuthenticators(t, resetBobID, "webauthn")
	if enrolled, _ := reset["mfa_enrolled"].(bool); !enrolled {
		t.Fatalf("mfa_enrolled=%v, want true (TOTP は残る)", reset["mfa_enrolled"])
	}
	if required, _ := reset["reenrollment_required"].(bool); required {
		t.Fatalf("reenrollment_required=%v, want false", reset["reenrollment_required"])
	}
	if reset["bypass"] != nil {
		t.Fatalf("一部リセットでバイパスが発行された: %v", reset["bypass"])
	}

	// bob は残った TOTP で第二要素を満たしてログインを完了できる。第二要素を求められなく
	// なっていれば signInWithTOTP がそこで落ちる。
	bob := server.signInWithTOTP(t, resetBobUsername, resetBobPassword, resetBobTOTP)
	if session := bob.currentSession(t); !slices.Contains(session.AMR, "pwd") || !slices.Contains(session.AMR, "otp") {
		t.Fatalf("session=%+v, want a current pwd+otp session", session)
	}
}

// MFA の端末と復旧コードを失った制御面の運用者が、デフォルトのテナントの管理者による認証器の
// リセットから再登録して、MFA で成立したセッションへ戻れることを確かめる。システムコンソールが
// MFA を求める前に、締め出された運用者の復旧の経路が成立することを固定する。
//
//spec:covers REQ-AUTHENTICATION-022: system_admin だけを持つ運用者の認証器を別の管理者が全リセットすると、運用者は次のログインで再登録し、system_admin のまま MFA で成立したセッションを得ることを固定する。
func TestControlPlaneOperatorRecoversMfaThroughAnotherAdmin(t *testing.T) {
	server := newResetServer(t, resetServerOptions{aliceRoles: []string{"system_admin"}})

	reset := server.signInAdmin(t).resetAuthenticators(t, resetAliceID, "totp", "webauthn", "recovery_code")
	if required, _ := reset["reenrollment_required"].(bool); !required {
		t.Fatalf("reset result=%+v, want reenrollment_required=true", reset)
	}

	// システムコンソールの判定は、セッションの amr と、所属とロールを読む。
	operator := server.reenroll(t)
	if session := operator.currentSession(t); !slices.Contains(session.AMR, "otp") || session.ACR != "urn:idmagic:acr:mfa" {
		t.Fatalf("amr=%v acr=%q, want otp と mfa", session.AMR, session.ACR)
	}
	var account struct {
		Roles []string `json:"roles"`
	}
	operator.getJSON(t, "/realms/default/api/auth/account", &account)
	if !slices.Contains(account.Roles, "system_admin") {
		t.Fatalf("roles=%v, want system_admin を保つ", account.Roles)
	}
}
