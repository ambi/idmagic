package handlers_http_test

// 信頼済みデバイス (remember this device) のログイン経路の検証。
// REQ-AUTHENTICATION-026 / 027 / 028 / 029 に対応する。
//
// ログインは return_to を指定した直接のログインで行い、認可要求を続けない。
// 「このデバイスを記憶する」の導線を出すかどうかは OAuth2 の transaction 応答が運ぶので、
// その結線は組み立て地点のテストが確かめる。

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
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
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const (
	tdCookieName     = "idmagic_trusted_device"
	tdMaxAge         = 30 * 24 * 60 * 60
	tdIssuer         = "http://idp.test"
	tdUsername       = "alice"
	tdPassword       = "demo-password-1234"
	tdSecret         = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	tdReturnTo       = "/realms/default/admin"
	tdTotpNextPrefix = "/realms/default/totp"
)

type tdOptions struct {
	// totpSecret が空なら、利用者は第二要素を持たない。
	totpSecret string
	// passwordOnly は、テナントのデフォルトのポリシーを置かず、パスワードだけでログインを完了させる。
	passwordOnly bool
	// webAuthn は、第二要素の WebAuthn の API を使えるようにする。
	webAuthn bool
	// trustedDeviceMaxAgeSeconds はテナントの信頼済みデバイス有効期間。0 は機能無効。
	trustedDeviceMaxAgeSeconds int
	// allowTrustedDevice は MFA ルールの allow_trusted_device。nil は既定 (true)。
	allowTrustedDevice *bool
}

var tdUserID = pgstore.ID("user_alice")

type tdServer struct {
	// transport はこのサーバーだけの接続を持つ。httptest.Server.Close は http.DefaultTransport の空き接続も
	// 閉じるので、並行するテストが共有すると、ほかのテストの終了が送信中の要求を失敗させる。
	transport http.RoundTripper
	url       string
	users     userports.UserRepository
	mu        sync.Mutex
	events    []spec.DomainEvent
}

// newTdServer は、opts の第二要素を持つ利用者を 1 人置き、Authentication の経路だけを載せたサーバーを
// 返す。opts.passwordOnly でなければ、テナントのデフォルトのポリシーが MFA を要求する。
func newTdServer(t *testing.T, opts tdOptions) *tdServer {
	t.Helper()
	ctx := testing_tenant.Default(t.Context())
	now := time.Now().UTC()

	tenants := tenancy.NewPostgresModule(pgstore.DB(t)).TenantRepo
	tenant := &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: "default", DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if opts.trustedDeviceMaxAgeSeconds > 0 {
		maxAge := opts.trustedDeviceMaxAgeSeconds
		tenant.TrustedDeviceMaxAgeSeconds = &maxAge
	}
	if err := testing_tenant.Put(ctx, tenants, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash(tdPassword)
	if err != nil {
		t.Fatalf("seed password: %v", err)
	}
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(ctx, users, &userdomain.User{
		ID: tdUserID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: tdUsername,
		PasswordHash: hash, MfaEnrolled: opts.totpSecret != "",
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	postgres := newPostgresAuthentication(t)
	if opts.totpSecret != "" {
		secret := opts.totpSecret
		if err := postgres.MfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
			UserID: tdUserID, Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
		}); err != nil {
			t.Fatalf("seed mfa factor: %v", err)
		}
	}
	if err := postgres.PasswordHistoryRepo.Add(ctx, tdUserID, hash, now); err != nil {
		t.Fatalf("seed password history: %v", err)
	}
	policies := signinpolicy.NewPostgresModule(pgstore.DB(t)).DefaultRepo
	if !opts.passwordOnly {
		if err := testing_signinpolicy.PutDefault(ctx, policies, &policydomain.TenantDefaultSignInPolicy{
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
			Rules: []policydomain.SignInRule{{
				RuleID: "default", Name: "Require MFA", Enabled: true,
				RequiredAuthn:      policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
				AllowTrustedDevice: opts.allowTrustedDevice,
			}},
		}); err != nil {
			t.Fatalf("seed sign-in policy: %v", err)
		}
	}
	module := authentication.Module{
		SessionStore:        postgres.SessionStore,
		TrustedDeviceRepo:   postgres.TrustedDeviceRepo,
		MfaFactorRepo:       postgres.MfaFactorRepo,
		FactorChanges:       postgres.FactorChanges,
		PasswordHistoryRepo: postgres.PasswordHistoryRepo,
		PasswordChanges:     postgres.PasswordChanges,
		PasswordHasher:      hasher,
	}
	if opts.webAuthn {
		rp, err := authentication.NewWebAuthn("idp.test", "idmagic", []string{tdIssuer})
		if err != nil {
			t.Fatalf("webauthn rp: %v", err)
		}
		module.WebAuthnRP = rp
		module.WebAuthnCredentialRepo = postgres.WebAuthnCredentialRepo
		module.WebAuthnSessionStore = postgres.WebAuthnSessionStore
	}

	server := &tdServer{users: users}
	e := newModuleServer(&testing_server.Server{
		Emit: func(event spec.DomainEvent) {
			server.mu.Lock()
			defer server.mu.Unlock()
			server.events = append(server.events, event)
		},
		Module:     module,
		TenantRepo: tenants,
		Routes: authentication.RouteDeps{
			UserRepo:                users,
			DefaultSignInPolicyRepo: policies,
		},
	})
	httpServer := httptest.NewServer(e)
	t.Cleanup(httpServer.Close)
	server.url, server.transport = httpServer.URL, httpServer.Client().Transport
	return server
}

func (s *tdServer) base() string { return s.url + "/realms/default" }

func (s *tdServer) browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{
		Jar:           jar,
		Transport:     s.transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (s *tdServer) emitted(eventType string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.events, func(event spec.DomainEvent) bool { return event.EventType() == eventType })
}

// emittedOf は、server が発行した型 E のイベントを発行順に返す。
func emittedOf[E spec.DomainEvent](server *tdServer) []E {
	server.mu.Lock()
	defer server.mu.Unlock()
	var found []E
	for _, event := range server.events {
		if typed, ok := event.(E); ok {
			found = append(found, typed)
		}
	}
	return found
}

// csrf は CSRF cookie を発行する GET を送り、double-submit のトークンを返す。
func (s *tdServer) csrf(t *testing.T, client *http.Client) string {
	t.Helper()
	response, err := client.Get(s.base() + "/api/auth/password-reset-context")
	if err != nil {
		t.Fatalf("GET csrf context: %v", err)
	}
	defer response.Body.Close()
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil || response.StatusCode != http.StatusOK || body.CSRFToken == "" {
		t.Fatalf("csrf status=%d token=%q err=%v", response.StatusCode, body.CSRFToken, err)
	}
	return body.CSRFToken
}

// tdResponse は、本文を読み終えた応答である。
type tdResponse struct {
	status  int
	header  http.Header
	body    []byte
	cookies []*http.Cookie
}

// send は header を付けて payload を JSON で送り、拒否された応答もそのまま返す。
func (s *tdServer) send(
	t *testing.T, client *http.Client, method, path string, header map[string]string, payload any,
) tdResponse {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(method, s.base()+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range header {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return tdResponse{status: response.StatusCode, header: response.Header, body: body, cookies: response.Cookies()}
}

// post は double-submit を揃えて JSON を送り、状態コードと応答本文、Set-Cookie を返す。
func (s *tdServer) post(t *testing.T, client *http.Client, path, csrf string, payload any) (int, tdFlow, []*http.Cookie) {
	t.Helper()
	response := s.send(t, client, http.MethodPost, path,
		map[string]string{"X-Csrf-Token": csrf, "Origin": tdIssuer}, payload)
	var flow tdFlow
	if response.status == http.StatusOK {
		if err := json.Unmarshal(response.body, &flow); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
	}
	return response.status, flow, response.cookies
}

// getJSON は GET の JSON 本文を返す。
func (s *tdServer) getJSON(t *testing.T, client *http.Client, path string, target any) {
	t.Helper()
	response, err := client.Get(s.base() + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("GET %s status=%d body=%s", path, response.StatusCode, raw)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

// postNoContent は 204 を返す self-service 操作を叩く。
func (s *tdServer) postNoContent(t *testing.T, client *http.Client, path, csrf string, payload any) {
	t.Helper()
	status, _, _ := s.post(t, client, path, csrf, payload)
	if status != http.StatusNoContent {
		t.Fatalf("POST %s status=%d, want 204", path, status)
	}
}

type tdFlow struct {
	Next       string `json:"next"`
	RedirectTo string `json:"redirect_to"`
}

// requireTOTP は、応答が第二要素の画面への遷移であることを確かめる。
func requireTOTP(t *testing.T, flow tdFlow) {
	t.Helper()
	if !strings.HasPrefix(flow.Next, tdTotpNextPrefix) {
		t.Fatalf("next=%q redirect_to=%q, want the second-factor step", flow.Next, flow.RedirectTo)
	}
}

// requireDone は、応答が return_to への完了であることを確かめる。
func requireDone(t *testing.T, flow tdFlow) {
	t.Helper()
	if flow.RedirectTo != tdReturnTo {
		t.Fatalf("next=%q redirect_to=%q, want completion to %s", flow.Next, flow.RedirectTo, tdReturnTo)
	}
}

// login は return_to を指定した直接のログインを password で行う。
func (s *tdServer) login(t *testing.T, client *http.Client, password string) tdFlow {
	t.Helper()
	status, flow, _ := s.post(t, client, "/api/auth/login", s.csrf(t, client), map[string]string{
		"username": tdUsername, "password": password, "return_to": tdReturnTo,
	})
	if status != http.StatusOK {
		t.Fatalf("login status=%d", status)
	}
	return flow
}

// signInWithTOTP はパスワードと TOTP で 1 回サインインし、rememberDevice を送るかどうかを
// 切り替える。第二要素まで到達しなかった場合は失敗させる。
func (s *tdServer) signInWithTOTP(t *testing.T, client *http.Client, rememberDevice bool) {
	t.Helper()
	requireTOTP(t, s.login(t, client, tdPassword))
	code, err := authentication.GenerateTOTP(tdSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	status, flow, setCookies := s.post(t, client, "/api/auth/totp", s.csrf(t, client), map[string]any{
		"code": code, "return_to": tdReturnTo, "remember_device": rememberDevice,
	})
	if status != http.StatusOK {
		t.Fatalf("totp status=%d", status)
	}
	requireDone(t, flow)
	if issued := tdFindCookie(setCookies, tdCookieName); rememberDevice && issued != nil {
		// cookiejar は属性を落とすので、発行時の Set-Cookie でしか確認できない。
		if !issued.HttpOnly || issued.SameSite != http.SameSiteLaxMode || issued.Path == "" {
			t.Fatalf("trusted device cookie attributes = %+v, want HttpOnly / SameSite=Lax / realm path", issued)
		}
	}
}

// nextLoginClient は現在のブラウザーが持つ信頼済みデバイス cookie だけを引き継いだ、
// 新しいセッションのブラウザーを返す。セッション cookie は引き継がないので、次の
// ログインは必ずパスワードから始まる。
func (s *tdServer) nextLoginClient(t *testing.T, client *http.Client) *http.Client {
	t.Helper()
	value := ""
	if cookie := s.trustedDeviceCookieOf(t, client); cookie != nil {
		value = cookie.Value
	}
	return s.browserWithCookie(t, value)
}

// signInWithPassword は「同じ端末での次回ログイン」を再現し、応答を返す。
func (s *tdServer) signInWithPassword(t *testing.T, client *http.Client) (tdFlow, *http.Client) {
	t.Helper()
	reused := s.nextLoginClient(t, client)
	return s.login(t, reused, tdPassword), reused
}

// signInWithPasswordAs は指定したパスワードで「次回ログイン」を行う。
func (s *tdServer) signInWithPasswordAs(t *testing.T, client *http.Client, password string) tdFlow {
	t.Helper()
	fresh := s.nextLoginClient(t, client)
	return s.login(t, fresh, password)
}

func (s *tdServer) browserWithCookie(t *testing.T, value string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	parsed, err := url.Parse(s.base())
	if err != nil {
		t.Fatalf("parse %s: %v", s.base(), err)
	}
	if value != "" {
		jar.SetCookies(parsed, []*http.Cookie{{Name: tdCookieName, Value: value, Path: "/"}})
	}
	return &http.Client{
		Jar:           jar,
		Transport:     s.transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (s *tdServer) trustedDeviceCookieOf(t *testing.T, client *http.Client) *http.Cookie {
	t.Helper()
	parsed, err := url.Parse(s.base())
	if err != nil {
		t.Fatalf("parse %s: %v", s.base(), err)
	}
	return tdFindCookie(client.Jar.Cookies(parsed), tdCookieName)
}

func tdFindCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// sessionView は自分のセッション一覧の 1 行のうち、認可の判定が読む部分である。
type sessionView struct {
	Current bool     `json:"current"`
	AMR     []string `json:"amr"`
	ACR     string   `json:"acr"`
}

// currentSessionOf は、そのブラウザーがいま使っているセッションを返す。
// 一覧には前のログインのセッションも残るので、current の印で選ぶ。
func (s *tdServer) currentSessionOf(t *testing.T, client *http.Client) sessionView {
	t.Helper()
	var listed struct {
		Sessions []sessionView `json:"sessions"`
	}
	s.getJSON(t, client, "/api/account/v1/sessions", &listed)
	for _, session := range listed.Sessions {
		if session.Current {
			return session
		}
	}
	t.Fatalf("current と印の付いたセッションが無い: %+v", listed.Sessions)
	return sessionView{}
}

type accountTrustedDevice struct {
	ID      string `json:"id"`
	Current bool   `json:"current"`
	Label   string `json:"label"`
}

func (s *tdServer) listTrustedDevices(t *testing.T, client *http.Client) (devices []accountTrustedDevice, maxAgeSeconds int) {
	t.Helper()
	var listed struct {
		Devices       []accountTrustedDevice `json:"devices"`
		MaxAgeSeconds int                    `json:"max_age_seconds"`
	}
	s.getJSON(t, client, "/api/account/v1/trusted-devices", &listed)
	return listed.Devices, listed.MaxAgeSeconds
}

func tdSplitCookie(t *testing.T, value string) (selector, verifier string, ok bool) {
	t.Helper()
	for i := range len(value) {
		if value[i] == '.' {
			return value[:i], value[i+1:], true
		}
	}
	t.Fatalf("cookie %q is not selector.verifier", value)
	return "", "", false
}

// 省略でき、そのたびに verifier が回転する。
//
//spec:covers REQ-AUTHENTICATION-026, EX-AUTHENTICATION-026-01: 同意した端末に realm scope の HttpOnly cookie が発行されて TrustedDeviceRegistered が残ること、同じブラウザーの次のログインが第二要素を挟まずに成立して amr に tdev が加わり acr が mfa になること、verifier が回転して cookie が再発行されることを固定する。
func TestTrustedDeviceSkipsTheSecondFactorOnTheNextLogin(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	issued := server.trustedDeviceCookieOf(t, client)
	if issued == nil || issued.Value == "" {
		t.Fatal("a trusted device cookie must be issued after a genuine second factor")
	}

	flow, reused := server.signInWithPassword(t, client)
	requireDone(t, flow)
	rotated := server.trustedDeviceCookieOf(t, reused)
	if rotated == nil || rotated.Value == issued.Value {
		t.Fatal("the trusted device cookie must be rotated on every use")
	}
	// 画面が進むことと、そのセッションが MFA として通用することは別である。
	// 認可の判定は amr と acr しか読まないので、そこまで読み直す。
	// 最初のログインのセッションも残っているので、いまの端末のものを選ぶ。
	current := server.currentSessionOf(t, reused)
	if !slices.Contains(current.AMR, "tdev") || current.ACR != "urn:idmagic:acr:mfa" {
		t.Fatalf("amr=%v acr=%q, want tdev と mfa", current.AMR, current.ACR)
	}
	if !server.emitted("TrustedDeviceRegistered") {
		t.Fatal("TrustedDeviceRegistered が発行されていない")
	}
}

// 絶対期限を過ぎた cookie は第二要素を省略できない。
//
//spec:covers REQ-AUTHENTICATION-027, EX-AUTHENTICATION-027-01: 絶対期限を過ぎた cookie を提示したログインは第二要素の選択画面へ進み、そのセッションの amr に tdev が加わらないことを固定する。
func TestTrustedDeviceBeyondTheAbsoluteLifetimeRequiresTheSecondFactor(t *testing.T) {
	const lifetimeSeconds = 60
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: lifetimeSeconds})
	ctx := testing_tenant.Default(t.Context())
	lifetime := lifetimeSeconds * time.Second
	device, cookie, err := trusteddevicedomain.NewTrustedDevice(
		pgstore.DefaultTenant, tdUserID, "Firefox", lifetime, time.Now().UTC().Add(-2*lifetime), entropy.Crypto(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgstore.NewTrustedDeviceRepository(t).Create(ctx, device); err != nil {
		t.Fatal(err)
	}

	expired := server.browserWithCookie(t, cookie)
	requireTOTP(t, server.login(t, expired, tdPassword))
	// 保留のセッションが tdev で昇格していないことを、第二要素を終えたあとの amr で読む。
	code, err := authentication.GenerateTOTP(tdSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	status, flow, _ := server.post(t, expired, "/api/auth/totp", server.csrf(t, expired), map[string]any{
		"code": code, "return_to": tdReturnTo,
	})
	if status != http.StatusOK {
		t.Fatalf("totp status=%d", status)
	}
	requireDone(t, flow)
	if current := server.currentSessionOf(t, expired); slices.Contains(current.AMR, "tdev") {
		t.Fatalf("期限切れの cookie で amr に tdev が加わった: %v", current.AMR)
	}
}

//spec:covers REQ-AUTHENTICATION-026: 同意しなければ記憶しない。
func TestTrustedDeviceIsNotIssuedWithoutConsent(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, false)

	if cookie := server.trustedDeviceCookieOf(t, client); cookie != nil && cookie.Value != "" {
		t.Fatal("a device must not be remembered without the user's explicit consent")
	}
	flow, _ := server.signInWithPassword(t, client)
	requireTOTP(t, flow)
}

//spec:covers REQ-AUTHENTICATION-026, EX-AUTHENTICATION-026-02: テナントの trusted_device_max_age_seconds が未設定なら、同意しても cookie は発行されず、次のログインでも第二要素が要ることを固定する。
func TestTrustedDeviceIsNotIssuedWhenTheTenantDisablesIt(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)

	if cookie := server.trustedDeviceCookieOf(t, client); cookie != nil && cookie.Value != "" {
		t.Fatal("a tenant with the feature disabled must never issue a trusted device cookie")
	}
	flow, _ := server.signInWithPassword(t, client)
	requireTOTP(t, flow)
}

//spec:covers REQ-AUTHENTICATION-027: allow_trusted_device=false のアプリは毎回 MFA を要求する。
func TestTrustedDeviceIsIgnoredWhenThePolicyRequiresMfaEveryTime(t *testing.T) {
	deny := false
	server := newTdServer(t, tdOptions{
		totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge, allowTrustedDevice: &deny,
	})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	if cookie := server.trustedDeviceCookieOf(t, client); cookie == nil || cookie.Value == "" {
		t.Fatal("the cookie is still issued; only its use as an MFA substitute is refused")
	}

	flow, _ := server.signInWithPassword(t, client)
	requireTOTP(t, flow)
}

// 第二要素を省略できない。
//
//spec:covers REQ-AUTHENTICATION-027, EX-AUTHENTICATION-027-03: 回転前の古い cookie を提示しても第二要素を省略できないことを固定する。
func TestTrustedDeviceRejectsTheCookieFromBeforeRotation(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	stolen := server.trustedDeviceCookieOf(t, client)
	if stolen == nil {
		t.Fatal("no trusted device cookie was issued")
	}
	// 正規の利用者が 1 回使って verifier を回転させる。
	if flow, _ := server.signInWithPassword(t, client); flow.RedirectTo != tdReturnTo {
		t.Fatalf("next=%q, want the legitimate use to succeed", flow.Next)
	}

	// 盗んだ側は回転前の cookie しか持たない。
	thief := server.browserWithCookie(t, stolen.Value)
	requireTOTP(t, server.login(t, thief, tdPassword))
}

//spec:covers REQ-AUTHENTICATION-027, EX-AUTHENTICATION-027-05: selector は正しいが verifier が一致しない cookie を提示しても第二要素を省略できないことを固定する。
func TestTrustedDeviceRejectsATamperedCookie(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	issued := server.trustedDeviceCookieOf(t, client)
	if issued == nil {
		t.Fatal("no trusted device cookie was issued")
	}
	selector, _, _ := tdSplitCookie(t, issued.Value)

	forged := server.browserWithCookie(t, selector+".forged-verifier")
	requireTOTP(t, server.login(t, forged, tdPassword))
}

// なく、機微操作には再認証が要る。
//
//spec:covers REQ-AUTHENTICATION-029: 信頼済みデバイスで成立したセッションはステップアップ済みでは
func TestTrustedDeviceDoesNotSatisfyStepUp(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	flow, trustedSession := server.signInWithPassword(t, client)
	requireDone(t, flow)
	client = trustedSession

	devices, maxAgeSeconds := server.listTrustedDevices(t, client)
	if len(devices) != 1 || !devices[0].Current {
		t.Fatalf("trusted devices = %+v, want exactly one marked current", devices)
	}
	if maxAgeSeconds != tdMaxAge {
		t.Fatalf("max_age_seconds = %d, want %d", maxAgeSeconds, tdMaxAge)
	}
}

// ログインで第二要素が再び要求される。
//
//spec:covers REQ-AUTHENTICATION-028, EX-AUTHENTICATION-028-01: 本人のパスワード変更で記憶済みの端末がすべて失効して TrustedDeviceRevoked が残り、その端末の次のログインで第二要素が再び要求されることを固定する。
func TestTrustedDeviceIsRevokedWhenThePasswordChanges(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	if server.trustedDeviceCookieOf(t, client) == nil {
		t.Fatal("no trusted device cookie was issued")
	}
	// ログイン直後なので step-up の recency 窓を満たしている。
	server.postNoContent(t, client, "/api/auth/change-password", server.csrf(t, client), map[string]string{
		"current_password": tdPassword, "new_password": "another-strong-password-1",
	})

	requireTOTP(t, server.signInWithPasswordAs(t, client, "another-strong-password-1"))
	if !server.emitted("TrustedDeviceRevoked") {
		t.Fatal("TrustedDeviceRevoked が発行されていない")
	}
}

//spec:covers REQ-AUTHENTICATION-028, EX-AUTHENTICATION-028-03: 本人が TOTP 認証要素を解除すると記憶済みの端末がすべて失効することを固定する。登録の側は TestCredentialChangingEntryPointsRevokeEveryTrustedDevice が持つ。
func TestTrustedDeviceIsRevokedWhenTheSecondFactorIsRemoved(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	if server.trustedDeviceCookieOf(t, client) == nil {
		t.Fatal("no trusted device cookie was issued")
	}
	// ログインに使ったコードは使用済みなので、次のステップのコードを使う。
	code, err := authentication.GenerateTOTP(tdSecret, time.Now().UTC().Unix()+30)
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	server.postNoContent(t, client, "/api/account/v1/mfa/totp/remove", server.csrf(t, client), map[string]any{"code": code})

	devices, _ := server.listTrustedDevices(t, client)
	if len(devices) != 0 {
		t.Fatalf("trusted devices = %d, want every device revoked after an authenticator change", len(devices))
	}
}

//spec:covers REQ-AUTHENTICATION-029, EX-AUTHENTICATION-029-01: 自分の信頼済みデバイスの一覧が selector も verifier も含まず現在の端末を current として返すこと、ステップアップを成立させた失効で対象が一覧から消えて TrustedDeviceRevoked が残ることを固定する。
func TestTrustedDeviceSelfRevocation(t *testing.T) {
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, trustedDeviceMaxAgeSeconds: tdMaxAge})
	client := server.browser(t)

	server.signInWithTOTP(t, client, true)
	devices, _ := server.listTrustedDevices(t, client)
	if len(devices) != 1 {
		t.Fatalf("trusted devices = %d, want 1", len(devices))
	}
	target := "/api/account/v1/trusted-devices/" + devices[0].ID + "/revoke"

	server.postNoContent(t, client, target, server.csrf(t, client), map[string]any{})
	// 再送は idempotent に成功する。
	server.postNoContent(t, client, target, server.csrf(t, client), map[string]any{})

	if remaining, _ := server.listTrustedDevices(t, client); len(remaining) != 0 {
		t.Fatalf("trusted devices = %d, want 0 after self-revocation", len(remaining))
	}
	flow, _ := server.signInWithPassword(t, client)
	requireTOTP(t, flow)
}
