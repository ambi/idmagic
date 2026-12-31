package handlers_http_test

// サインインのリスクが、IdMagic 自身の画面への直接のログインに掛かる規則を変えることを、
// Authentication の経路だけで確かめる。ログインは return_to を指定した直接のログインで行い、
// 規則はテナントのデフォルトのポリシーに置く。外部のアプリケーションのポリシーがリスクで
// 拒否する経路は、OAuth2 の認可要求と結線した組み立て地点のテストが確かめる。
//
// 送信元は信頼した代理の後ろの X-Forwarded-For で変える。見慣れた端末は Cookie で識別されるので、
// 端末ごとに Cookie の入れ物を分ける。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const (
	riskTestIssuer   = "http://idp.test"
	riskTestUsername = "risk-user"
	// 管理者は別のパスワードを持ち、リスクのあるサインインと利用者のリスクを確認する。
	riskTestAdminUsername = "risk-admin"
	riskTestAdminPassword = "risk-admin-password-1234"
	riskTestPassword      = "risk-user-password-1234"
	riskTestSecret        = "JBSWY3DPEHPK3PXP"
	riskTestReturnTo      = "/realms/default/admin"
)

var (
	riskTestUserID  = pgstore.ID("user-risk")
	riskTestAdminID = pgstore.ID("admin-risk")
)

type riskServerOptions struct {
	// totpSecret が空なら、利用者は第二要素を持たない。
	totpSecret string
	// rules はテナントのデフォルトのサインインポリシーの規則である。
	rules []policydomain.SignInRule
	// enrollmentBypass は、管理者が発行した登録の許可を利用者に持たせる。
	enrollmentBypass bool
	// leaked は、漏洩したものとして照合器が答えるパスワードである。空なら照合器を配線しない。
	leaked string
	// intelligence は要求元の IP の情報を引く先である。nil なら配線しない。
	intelligence ipintelligenceports.Intelligence
}

// leakedPasswords は、自身と同じパスワードだけを漏洩したものと答える照合器である。
type leakedPasswords string

func (l leakedPasswords) IsBreached(_ context.Context, password string) bool {
	return password == string(l)
}

type riskServer struct {
	// transport はこのサーバーだけの接続を持つ。httptest.Server.Close は http.DefaultTransport の空き接続も
	// 閉じるので、並行するテストが共有すると、ほかのテストの終了が送信中の要求を失敗させる。
	transport http.RoundTripper
	url       string

	module     authentication.Module
	identities *testing_http.Identities
	tokens     *testing_server.SessionTokens

	mu     sync.Mutex
	events []spec.DomainEvent
}

func newRiskServer(t *testing.T, opts riskServerOptions) *riskServer {
	t.Helper()
	ctx := testing_tenant.Default(t.Context())
	now := time.Now().UTC()
	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash(riskTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	adminHash, err := hasher.Hash(riskTestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(ctx, users, &userdomain.User{
		ID: riskTestUserID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: riskTestUsername,
		PasswordHash: hash, MfaEnrolled: opts.totpSecret != "",
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := testing_put.User(ctx, users, &userdomain.User{
		ID: riskTestAdminID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: riskTestAdminUsername,
		PasswordHash: adminHash, Roles: []string{"admin"},
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	tokens := &testing_server.SessionTokens{}
	postgres := newPostgresAuthentication(t).WithAccessRevocation(authentication.AccessRevocation{
		SessionTokens:   tokens.RevokeInTx,
		PasswordChanged: func(context.Context, pgx.Tx, string, string, time.Time) error { return nil },
	})
	limit := sessionports.LoginThrottleConfig{MaxFailures: 100, WindowSeconds: 900, LockoutSeconds: 900}
	module := authentication.Module{
		SessionStore:            postgres.SessionStore,
		PasswordHasher:          hasher,
		MfaFactorRepo:           postgres.MfaFactorRepo,
		MfaEnrollmentBypassRepo: postgres.MfaEnrollmentBypassRepo,
		SignInRiskRepo:          postgres.SignInRiskRepo,
		IPIntelligence:          opts.intelligence,
		UserRiskRepo:            postgres.UserRiskRepo,
		PasswordHistoryRepo:     postgres.PasswordHistoryRepo,
		PasswordChanges:         postgres.PasswordChanges,
		PasswordResetTokenStore: postgres.PasswordResetTokenStore,
		TrustedDeviceRepo:       postgres.TrustedDeviceRepo,
		LoginAttemptThrottle:    postgres.NewLoginAttemptThrottle(sessionports.LoginThrottleConfigs{Account: limit, IP: limit}),
	}
	if opts.leaked != "" {
		module.BreachedPasswordChecker = leakedPasswords(opts.leaked)
	}
	if opts.totpSecret != "" {
		secret := opts.totpSecret
		if err := module.MfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
			UserID: riskTestUserID, Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if opts.enrollmentBypass {
		if _, err := module.MfaEnrollmentBypassRepo.Issue(ctx, &mfadomain.MfaEnrollmentBypass{
			ID: pgstore.ID("bypass-risk"), TenantID: tenancydomain.DefaultTenantID, UserID: riskTestUserID, IssuedBy: riskTestAdminID,
			IssuedAt: now.Add(-time.Minute), ExpiresAt: now.Add(15 * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}
	policies := signinpolicy.NewPostgresModule(pgstore.DB(t)).DefaultRepo
	if err := testing_signinpolicy.PutDefault(ctx, policies, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, Rules: opts.rules, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	server := &riskServer{
		module: module, identities: testing_http.NewIdentities(), tokens: tokens,
	}
	e := newModuleServer(&testing_server.Server{
		PaginationCodec: support.NewCursorCodec([]byte("risk-pagination-secret")),
		Emit: func(event spec.DomainEvent) {
			server.mu.Lock()
			defer server.mu.Unlock()
			server.events = append(server.events, event)
		},
		Module:     module,
		Routes:     authentication.RouteDeps{UserRepo: users, DefaultSignInPolicyRepo: policies},
		Identities: server.identities,
	})
	e.IPExtractor = support.ClientIPExtractor([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	httpServer := httptest.NewServer(e)
	t.Cleanup(httpServer.Close)
	server.url, server.transport = httpServer.URL, httpServer.Client().Transport
	return server
}

func riskEvents[E spec.DomainEvent](s *riskServer) []E {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []E
	for _, event := range s.events {
		if typed, ok := event.(E); ok {
			found = append(found, typed)
		}
	}
	return found
}

// forwardedFor は要求に X-Forwarded-For を付け、信頼した代理の後ろの送信元を名指す。
type forwardedFor struct {
	ip   string
	next http.RoundTripper
}

func (f forwardedFor) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("X-Forwarded-For", f.ip)
	return f.next.RoundTrip(req)
}

// riskBrowser は Cookie の入れ物を一つ持つ端末であり、決まった送信元から要求を送る。
type riskBrowser struct {
	server *riskServer
	client *http.Client
}

func (s *riskServer) browserAt(t *testing.T, ip string) *riskBrowser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &riskBrowser{server: s, client: &http.Client{
		Jar:           jar,
		Transport:     forwardedFor{ip: ip, next: s.transport},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (b *riskBrowser) csrf(t *testing.T) string {
	t.Helper()
	response, err := b.client.Get(b.server.url + "/realms/default/api/auth/password-reset-context")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil || body.CSRFToken == "" {
		t.Fatalf("csrf status=%d err=%v", response.StatusCode, err)
	}
	return body.CSRFToken
}

// post は path へ payload を送り、状態コードと problem の code と、文字列の欄を返す。
func (b *riskBrowser) post(t *testing.T, path string, payload any) (int, string, map[string]string) {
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
	request.Header.Set("X-Csrf-Token", b.csrf(t))
	request.Header.Set("Origin", riskTestIssuer)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	var raw map[string]any
	_ = json.NewDecoder(response.Body).Decode(&raw)
	body := map[string]string{}
	for key, value := range raw {
		if s, ok := value.(string); ok {
			body[key] = s
		}
	}
	_, code, _ := strings.Cut(body["type"], "error:")
	return response.StatusCode, code, body
}

func (b *riskBrowser) login(t *testing.T, password string) (int, string, map[string]string) {
	t.Helper()
	return b.loginAs(t, riskTestUsername, password)
}

func (b *riskBrowser) loginAs(t *testing.T, username, password string) (int, string, map[string]string) {
	t.Helper()
	return b.post(t, "/realms/default/api/auth/login", map[string]string{
		"username": username, "password": password, "return_to": riskTestReturnTo,
	})
}

// mediumRiskRule は、リスクが medium 以上のサインインに第二要素を求める規則である。
func mediumRiskRule() policydomain.SignInRule {
	minimum := policydomain.SignInRiskMedium
	return policydomain.SignInRule{
		RuleID: "risk", Name: "Risky sign-in", Enabled: true,
		Condition:     policydomain.AccessCondition{MinSignInRisk: &minimum},
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
	}
}

//spec:covers REQ-AUTHENTICATION-046: 見慣れない端末と見慣れないネットワークのサインインは medium になり、SignInRiskDetected を発行し、UserAuthenticated に水準と信号を載せる。
//spec:covers REQ-APPLICATION-016: IdMagic 自身の画面へのサインインで、min_sign_in_risk が medium の MFA の規則は、見慣れた端末では評価せず、見慣れない端末と見慣れないネットワークでは第二要素を求める。
func TestRiskyDirectLoginRequiresTheSecondFactor(t *testing.T) {
	server := newRiskServer(t, riskServerOptions{
		totpSecret: riskTestSecret,
		rules:      []policydomain.SignInRule{mediumRiskRule()},
	})

	// 最初のサインインは履歴がないので完了し、この端末と /24 を見慣れたものにする。
	home := server.browserAt(t, "203.0.113.10")
	if _, _, got := home.login(t, riskTestPassword); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("learning sign-in = %v, want completion while the user has no history", got)
	}
	// 同じ端末の再訪は none のままで、第二要素を求めない。
	if _, _, got := home.login(t, riskTestPassword); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("familiar sign-in = %v, want completion without MFA", got)
	}

	elsewhere := server.browserAt(t, "198.51.100.7")
	if _, _, got := elsewhere.login(t, riskTestPassword); !strings.HasPrefix(got["next"], "/realms/default/totp") {
		t.Fatalf("risky sign-in = %v, want the TOTP step", got)
	}
	detected := riskEvents[*authdomain.SignInRiskDetected](server)
	if len(detected) != 1 || detected[0].RiskLevel != "medium" || detected[0].IP != "198.51.100.7" ||
		!slices.Equal(detected[0].RiskSignals, []string{authdomain.SignalUnfamiliarDevice, authdomain.SignalUnfamiliarNetwork}) {
		t.Fatalf("SignInRiskDetected = %+v, want one medium event for 198.51.100.7", detected)
	}

	code, err := authentication.GenerateTOTP(riskTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, completed := elsewhere.post(t, "/realms/default/api/auth/totp", map[string]string{
		"code": code, "return_to": riskTestReturnTo,
	}); completed["redirect_to"] != riskTestReturnTo {
		t.Fatalf("after TOTP = %v, want completion", completed)
	}
	authenticated := riskEvents[*authdomain.UserAuthenticated](server)
	if last := authenticated[len(authenticated)-1]; last.RiskLevel != "medium" || len(last.RiskSignals) != 2 {
		t.Fatalf("UserAuthenticated = %+v, want the medium risk of the session", last)
	}
}

// newEnrollmentAndRiskServer は、基本の MFA の規則が登録の方針を持ち、リスクの規則も第二要素を
// 求めるテナントを建てる。利用者は第二要素を持たず、管理者が発行した登録の許可を持つ。
func newEnrollmentAndRiskServer(t *testing.T) *riskServer {
	t.Helper()
	start := time.Now().UTC()
	grace := 3600
	return newRiskServer(t, riskServerOptions{
		enrollmentBypass: true,
		rules: []policydomain.SignInRule{{
			RuleID: "default", Name: "Require MFA", Enabled: true,
			RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
			MfaEnrollment: &policydomain.MfaEnrollmentPolicy{EnforcementStartAt: &start, GracePeriodSeconds: &grace, AllowAdminBypass: true},
		}, mediumRiskRule()},
	})
}

// loginAfterFailures は wrong 回だけ誤ったパスワードを送ってから正しいパスワードでログインし、
// 状態コードと problem の code、成功したときの応答を返す。
func loginAfterFailures(t *testing.T, server *riskServer, wrong int) (int, string, map[string]string) {
	t.Helper()
	browser := server.browserAt(t, "203.0.113.10")
	for range wrong {
		if status, _, _ := browser.login(t, "wrong-password"); status != http.StatusUnauthorized {
			t.Fatalf("wrong password = %d, want 401", status)
		}
	}
	return browser.login(t, riskTestPassword)
}

//spec:covers REQ-APPLICATION-016: リスクの規則が第二要素を求め、利用者が第二要素を持たないとき、登録を始めずに 403 access_denied で拒否する。
//spec:covers REQ-AUTHENTICATION-047: サインインポリシーが拒否したサインインも記録する。
func TestRiskyDirectLoginIsRefusedWithoutARemediation(t *testing.T) {
	// 対照: リスクが none なら、同じテナントの同じ利用者は MFA の登録へ進む。
	t.Run("リスクなし", func(t *testing.T) {
		if status, code, got := loginAfterFailures(t, newEnrollmentAndRiskServer(t), 0); status != http.StatusOK ||
			!strings.Contains(got["next"], "/mfa-enrollment") {
			t.Fatalf("sign-in without risk = %d %q %v, want the MFA enrollment step", status, code, got)
		}
	})

	// 直前の失敗が続いて account_failure_burst (medium) になると、登録を始めずに拒否する。
	server := newEnrollmentAndRiskServer(t)
	status, code, _ := loginAfterFailures(t, server, authdomain.AccountFailureBurstThreshold)
	if status != http.StatusForbidden || code != "access_denied" {
		t.Fatalf("risky sign-in without a second factor = %d %q, want 403 access_denied", status, code)
	}
	detected := riskEvents[*authdomain.SignInRiskDetected](server)
	if len(detected) != 1 || !slices.Equal(detected[0].RiskSignals, []string{authdomain.SignalAccountFailureBurst}) {
		t.Fatalf("SignInRiskDetected = %+v, want account_failure_burst", detected)
	}
	if n, err := server.module.SignInRiskRepo.Count(context.Background(), signinriskports.RiskySignInFilter{
		TenantID: tenancydomain.DefaultTenantID,
	}); err != nil || n != 1 {
		t.Fatalf("risky sign-in records = %d, %v, want the refused sign-in", n, err)
	}
	if n := len(riskEvents[*authdomain.UserAuthenticated](server)); n != 0 {
		t.Fatalf("UserAuthenticated = %d, want none for a refused sign-in", n)
	}
}
