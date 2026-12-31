package server_http_test

// 主要ユースケース追跡: REQ-PLATFORM-001、REQ-AUTHENTICATION-007、REQ-AUTHENTICATION-011、REQ-SYSTEM-002、
// REQ-OAUTH2-005、REQ-OAUTH2-006。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

	"github.com/ambi/idmagic/idmagic/tenancy"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	"github.com/ambi/idmagic/idmagic/oauth2"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"

	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

const (
	demoClientID     = "demo-client"
	demoClientSecret = "demo-client-secret"
	demoRedirectURI  = "http://localhost:3000/callback"
	demoUsername     = "alice"
	demoPassword     = "demo-password-1234"
	totpTestSecret   = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newServerWithTOTP(t, "")
}

func newServerWithTOTP(t *testing.T, totpSecret string) *httptest.Server {
	t.Helper()
	return newServerWithTOTPPolicy(t, totpSecret, false)
}

// totpServerOptions は TOTP / MFA ポリシー付きテストサーバーの組み立て条件。可変長引数を
// 増やす代わりに 1 つの構造体で表す (信頼済みデバイスの条件が加わったため)。
type totpServerOptions struct {
	totpSecret string
	requireMFA bool
	// enrollment は MFA 強制開始済み + 管理者 bypass 発行済みの登録専用フローを組む。
	enrollment bool
	// expiredBypass は enrollment=true のとき bypass を期限切れとして発行する。
	expiredBypass bool
	// trustedDeviceMaxAgeSeconds はテナントの信頼済みデバイス有効期間。0 は機能無効。
	trustedDeviceMaxAgeSeconds int
	// allowTrustedDevice は MFA ルールの allow_trusted_device。nil は既定 (true)。
	allowTrustedDevice *bool
	// now は対話のログインが MFA の登録期限に使う時計である。nil なら実時計を使う。
	// 登録期限を過ぎた確定を観測する具体例は、ログインの時点では期限内で、確定の時点では
	// 期限外という状態を、実時間を待たずに作るために時計を進める (EX-AUTHENTICATION-018-03)。
	now func() time.Time
	// firstParty は認可を求めるクライアントを IdMagic 自身の画面 (first-party) として登録する。
	// first-party のクライアントには、アプリケーションのポリシーではなくテナントのデフォルトが掛かる。
	firstParty bool
	// recoveryCode は、利用者に未使用の復旧コードを一つ持たせる。TOTP 以外の第二要素だけを
	// 持つ利用者を作るのに使う。
	recoveryCode bool
	// signInRisk は見慣れたサインインの性質の保存先を配線し、127.0.0.1 の代理を信頼して
	// X-Forwarded-For で送信元を変えられるようにする。
	signInRisk bool
	// defaultRules は requireMFA のときのテナントのデフォルトの規則を置き換える。
	defaultRules []policydomain.SignInRule
	// extraDefaultRules は requireMFA のときのテナントのデフォルトの規則の後ろに足す規則である。
	extraDefaultRules []policydomain.SignInRule
	// appRules は requireMFA のときに Demo App のサインインポリシーとして保存する規則である。
	appRules []policydomain.SignInRule
	// loginThrottle はログインの失敗の計数を配線する。閾値は締め出さないよう大きく取る。
	loginThrottle bool
	// leaked は、利用者のリスクの保存先を配線し、立てている間はどのパスワードも漏洩したものと答える。
	leaked *leakedPasswords
}

// leakedPasswords は、テストの途中で漏洩を起こせる照合器である。
type leakedPasswords struct{ atomic.Bool }

func (l *leakedPasswords) IsBreached(context.Context, string) bool { return l.Load() }

func newServerWithTOTPPolicy(t *testing.T, totpSecret string, requireMFA bool, enrollment ...bool) *httptest.Server {
	t.Helper()
	opts := totpServerOptions{totpSecret: totpSecret, requireMFA: requireMFA}
	if len(enrollment) > 0 {
		opts.enrollment = enrollment[0]
	}
	if len(enrollment) > 1 {
		opts.expiredBypass = enrollment[1]
	}
	return newTOTPServer(t, opts)
}

func newTOTPServer(t *testing.T, opts totpServerOptions) *httptest.Server {
	t.Helper()
	server, _ := newTOTPServerWithEvents(t, opts)
	return server
}

// newTOTPServerWithEvents は同じスタックを建て、発行されたイベントの記録も返す。
// 宣言済みの具体例の `Then` は発行で書かれているものが多く、応答だけを読むテストは
// 画面は進めるが記録を残さない実装を通してしまう。
func newTOTPServerWithEvents(t *testing.T, opts totpServerOptions) (*httptest.Server, *[]spec.DomainEvent) {
	t.Helper()
	totpSecret, requireMFA := opts.totpSecret, opts.requireMFA

	clientRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mfaFactorRepo := pgAuthn(t).MfaFactorRepo
	mfaEnrollmentBypassRepo := pgAuthn(t).MfaEnrollmentBypassRepo
	passwordHistoryRepo := pgAuthn(t).PasswordHistoryRepo
	requestStore := oauth2.NewPostgresModule(rows.Isolated(t)).RequestStore
	codeStore := oauth2.NewPostgresModule(rows.Isolated(t)).CodeStore
	applicationRepo := appModule(t).Repo
	assignmentRepo := appModule(t).AssignmentRepo
	signInPolicyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).ApplicationRepo
	defaultSignInPolicyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	hasher := testing_passwords.NewHasher()

	secretHash := oauthdomain.HashClientSecret(demoClientSecret)
	mustSave(t, testing_oauth2.PutClient(context.Background(), clientRepo, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID, ClientID: demoClientID, ClientSecretHash: &secretHash, ClientType: spec.ClientConfidential,
		RedirectURIs: []string{demoRedirectURI},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken,
			spec.GrantClientCredentials, spec.GrantDeviceCode,
		},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile email offline_access",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		FirstParty:               opts.firstParty,
		CreatedAt:                time.Now().UTC(),
	}))

	hash, err := hasher.Hash(demoPassword)
	if err != nil {
		t.Fatalf("seed password: %v", err)
	}
	email := "alice@example.com"
	now := time.Now().UTC()
	mustSave(t, testing_put.User(context.Background(), userRepo, &userdomain.User{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("user_alice"), PreferredUsername: demoUsername, PasswordHash: hash,
		Email: &email, EmailVerified: true, MfaEnrolled: totpSecret != "",
		CreatedAt: now, UpdatedAt: now,
	}))
	if err := passwordHistoryRepo.Add(context.Background(), rows.ID("user_alice"), hash, now); err != nil {
		t.Fatalf("seed password history: %v", err)
	}
	if totpSecret != "" {
		if err := mfaFactorRepo.Create(testing_tenant.Default(context.Background()), &totpdomain.MfaFactor{
			UserID: rows.ID("user_alice"), Type: spec.MfaFactorTOTP, Secret: &totpSecret, CreatedAt: now,
		}); err != nil {
			t.Fatalf("seed mfa factor: %v", err)
		}
	}
	if requireMFA {
		enrollmentEnabled := opts.enrollment
		var enrollmentPolicy *policydomain.MfaEnrollmentPolicy
		if enrollmentEnabled {
			// 猶予期間は開始時刻からの長さなので、登録期限は開始から 1 時間後に来る。
			start := now
			grace := 3600
			enrollmentPolicy = &policydomain.MfaEnrollmentPolicy{EnforcementStartAt: &start, GracePeriodSeconds: &grace, AllowAdminBypass: true}
			bypassExpiresAt := now.Add(15 * time.Minute)
			if opts.expiredBypass {
				bypassExpiresAt = now.Add(-time.Second)
			}
			seedUserRow(t, rows.ID("admin"), "admin")
			if _, err := mfaEnrollmentBypassRepo.Issue(testing_tenant.Default(context.Background()), &mfadomain.MfaEnrollmentBypass{
				ID: rows.ID("bypass-alice"), TenantID: tenancydomain.DefaultTenantID, UserID: rows.ID("user_alice"), IssuedBy: rows.ID("admin"),
				IssuedAt: now.Add(-time.Minute), ExpiresAt: bypassExpiresAt,
			}); err != nil {
				t.Fatalf("seed enrollment bypass: %v", err)
			}
		}
		testapps.SeedUnlinked(t, rows.Isolated(t), &appdomain.Application{
			TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("app-demo"), Name: "Demo App",
			Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
			Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: demoClientID},
			CreatedAt: now, UpdatedAt: now,
		})
		linkOIDCApplication(t, rows.ID("app-demo"), demoClientID)
		if err := assignmentRepo.Replace(context.Background(), &appdomain.ApplicationAssignment{
			TenantID: tenancydomain.DefaultTenantID, ApplicationID: rows.ID("app-demo"),
			SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("user_alice"),
			Visibility: appdomain.AssignmentVisible, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed assignment: %v", err)
		}
		defaultRules := []policydomain.SignInRule{{
			RuleID: "default", Name: "Require MFA", Enabled: true,
			RequiredAuthn:      policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
			MfaEnrollment:      enrollmentPolicy,
			AllowTrustedDevice: opts.allowTrustedDevice,
		}}
		if opts.defaultRules != nil {
			defaultRules = opts.defaultRules
		}
		defaultRules = append(defaultRules, opts.extraDefaultRules...)
		if err := testing_signinpolicy.PutDefault(context.Background(), defaultSignInPolicyRepo, &policydomain.TenantDefaultSignInPolicy{
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now, Rules: defaultRules,
		}); err != nil {
			t.Fatalf("seed sign-in policy: %v", err)
		}
		if opts.appRules != nil {
			if err := testing_signinpolicy.PutApplication(context.Background(), signInPolicyRepo, &policydomain.AppSignInPolicy{
				TenantID: tenancydomain.DefaultTenantID, ApplicationID: rows.ID("app-demo"), Rules: opts.appRules,
				CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatalf("seed application sign-in policy: %v", err)
			}
		}
	}

	keyStore, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)
	sessionManager := authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()
	startupComplete := &atomic.Bool{}
	startupComplete.Store(true)
	shuttingDown := &atomic.Bool{}
	authenticationModule := authentication.Module{
		MfaEnrollmentBypassRepo: mfaEnrollmentBypassRepo,
		TrustedDeviceRepo:       pgAuthn(t).TrustedDeviceRepo,
		Now:                     opts.now,
	}
	if opts.recoveryCode {
		recoveryCodes := pgAuthn(t).RecoveryCodeRepo
		if err := recoveryCodes.ReplaceAll(context.Background(), rows.ID("user_alice"), []*recoverydomain.RecoveryCode{{
			UserID: rows.ID("user_alice"), CodeHash: "recovery-code-hash", GeneratedAt: time.Now().UTC(),
		}}); err != nil {
			t.Fatalf("seed recovery code: %v", err)
		}
		authenticationModule.RecoveryCodeRepo = recoveryCodes
	}
	if opts.signInRisk {
		authenticationModule.SignInRiskRepo = pgAuthn(t).SignInRiskRepo
	}
	if opts.leaked != nil {
		authenticationModule.UserRiskRepo = pgAuthn(t).UserRiskRepo
		authenticationModule.BreachedPasswordChecker = opts.leaked
	}
	if opts.loginThrottle {
		limit := sessionports.LoginThrottleConfig{MaxFailures: 100, WindowSeconds: 900, LockoutSeconds: 900}
		authenticationModule.LoginAttemptThrottle = pgAuthn(t).NewLoginAttemptThrottle(
			sessionports.LoginThrottleConfigs{Account: limit, IP: limit})
	}
	authenticationModule.WebAuthnCredentialRepo = pgAuthn(t).WebAuthnCredentialRepo
	authenticationModule.MfaFactorRepo = mfaFactorRepo
	authenticationModule.FactorChanges = pgAuthn(t).FactorChanges
	authenticationModule.PasswordHistoryRepo = passwordHistoryRepo
	authenticationModule.PasswordChanges = pgAuthn(t).PasswordChanges
	authenticationModule.PasswordHasher = hasher
	authenticationModule.SessionManager = sessionManager
	authenticationModule.AuthnResolver = sessionManager
	e := echo.New()
	events := &[]spec.DomainEvent{}
	deps := httpadapter.Deps{
		Issuer:          "http://test",
		Emit:            func(event spec.DomainEvent) { *events = append(*events, event) },
		TenantRepo:      seedTrustedDeviceTenant(t, opts.trustedDeviceMaxAgeSeconds),
		StartupComplete: startupComplete, ShuttingDown: shuttingDown, OAuth2: oauth2.Module{
			ClientRepo: clientRepo, ConsentRepo: oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo,
			RequestStore: requestStore, CodeStore: codeStore, PARStore: oauth2.NewPostgresModule(rows.Isolated(t)).PARStore,
			RefreshStore: oauth2.NewPostgresModule(rows.Isolated(t)).RefreshStore, DeviceCodeStore: oauth2.NewPostgresModule(rows.Isolated(t)).DeviceCodeStore,
		}, UserRepo: userRepo,
		Authentication: authenticationModule,
		KeyStore:       keyStore, TokenIssuer: tokenIssuer, TokenIntrospector: tokenIssuer,
		Application: application.Module{
			Repo: applicationRepo, AssignmentRepo: assignmentRepo,
		},
		SignInPolicy: signinpolicy.Module{ApplicationRepo: signInPolicyRepo, DefaultRepo: defaultSignInPolicyRepo},
	}
	if opts.signInRisk {
		deps.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	}
	httpadapter.Register(e, deps)
	return httptest.NewServer(e), events
}

// assertEmitted は名指したイベント型がすべて発行されたことを確かめる。
func assertEmitted(t *testing.T, events *[]spec.DomainEvent, wanted ...string) {
	t.Helper()
	emitted := make([]string, 0, len(*events))
	for _, event := range *events {
		emitted = append(emitted, event.EventType())
	}
	for _, want := range wanted {
		if !slices.Contains(emitted, want) {
			t.Fatalf("%s が発行されていない: %v", want, emitted)
		}
	}
}

// emittedOf は発行されたイベントのうち型 E のものを発行順に返す。
func emittedOf[E spec.DomainEvent](events *[]spec.DomainEvent) []E {
	var found []E
	for _, event := range *events {
		if typed, ok := event.(E); ok {
			found = append(found, typed)
		}
	}
	return found
}

// seedTrustedDeviceTenant は既定テナントを 1 件だけ持つリポジトリを返す。
// maxAgeSeconds が 0 なら信頼済みデバイスは無効のままになる。
func seedTrustedDeviceTenant(t *testing.T, maxAgeSeconds int) tenantports.TenantRepository {
	t.Helper()
	repo := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	tenant := &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: "default", DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if maxAgeSeconds > 0 {
		tenant.TrustedDeviceMaxAgeSeconds = &maxAgeSeconds
	}
	if err := testing_tenant.Put(context.Background(), repo, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return repo
}

//verify:operation Authorize: 認可、transaction、ログイン、同意の JSON 応答、cookie、scope と認可コード
//verify:operation GetBrowserTransaction: 認可、transaction、ログイン、同意の JSON 応答、cookie、scope と認可コード
//verify:operation SubmitBrowserLogin: 認可、transaction、ログイン、同意の JSON 応答、cookie、scope と認可コード
//verify:operation SubmitBrowserConsent: 認可、transaction、ログイン、同意の JSON 応答、cookie、scope と認可コード
func TestBrowserAuthorizationFlowUsesCookiesAndJSONAPI(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)

	verifier := "this-is-a-cryptographically-fine-verifier-for-pkce-tests"
	state := "opaque-state"
	resp := startAuthorization(t, client, srv.URL+"/realms/default", verifier, state)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("/authorize status=%d, want 303", resp.StatusCode)
	}
	if location := resp.Header.Get("Location"); location != "/realms/default/login" {
		t.Fatalf("/authorize Location=%q, want /realms/default/login", location)
	}
	transactionCookie := findCookie(resp.Cookies(), "idmagic_transaction")
	if transactionCookie == nil || !transactionCookie.HttpOnly {
		t.Fatal("authorization transaction cookie must be HttpOnly")
	}
	resp.Body.Close()

	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if transaction.Kind != "login" || transaction.CSRFToken == "" {
		t.Fatalf("unexpected login transaction: %+v", transaction)
	}
	if strings.Contains(mustJSON(t, transaction), transactionCookie.Value) {
		t.Fatal("browser API exposed the internal authorization request ID")
	}

	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})
	if loginResult["next"] != "/realms/default/consent" {
		t.Fatalf("login next=%q, want /realms/default/consent", loginResult["next"])
	}

	consent := getJSON[struct {
		Kind       string   `json:"kind"`
		CSRFToken  string   `json:"csrf_token"`
		ClientName string   `json:"client_name"`
		Scopes     []string `json:"scopes"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if consent.Kind != "consent" || consent.ClientName != demoClientID || consent.CSRFToken == "" || !slices.Equal(consent.Scopes, []string{"openid", "profile", "email", "offline_access"}) {
		t.Fatalf("unexpected consent transaction: %+v", consent)
	}

	consentResult := postJSON[map[string]string](
		t,
		client,
		srv.URL+"/realms/default/api/auth/consent",
		consent.CSRFToken,
		map[string]string{"action": "allow"},
	)
	redirectTo, err := url.Parse(consentResult["redirect_to"])
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	code := redirectTo.Query().Get("code")
	if code == "" || redirectTo.Query().Get("state") != state {
		t.Fatalf("invalid authorization redirect: %s", redirectTo)
	}
	// RFC 9207 §2: authorization response に iss を必ず含める。
	if got, want := redirectTo.Query().Get("iss"), "http://test/realms/default"; got != want {
		t.Fatalf("authorization redirect iss=%q, want %q", got, want)
	}

	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {demoRedirectURI},
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/token", strings.NewReader(tokenForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(demoClientID, demoClientSecret)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte(`"access_token"`)) {
		t.Fatalf("/token status=%d body=%s", resp.StatusCode, body)
	}

	// 認可コードの再提示は、正式な入口を通しても拒否される (EX-OAUTH2-005-07)。
	replay, err := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/token", strings.NewReader(tokenForm.Encode()))
	if err != nil {
		t.Fatalf("build replay request: %v", err)
	}
	replay.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	replay.SetBasicAuth(demoClientID, demoClientSecret)
	replayResp, err := client.Do(replay)
	if err != nil {
		t.Fatalf("POST /token (replay): %v", err)
	}
	defer replayResp.Body.Close()
	replayBody, _ := io.ReadAll(replayResp.Body)
	if replayResp.StatusCode == http.StatusOK {
		t.Fatalf("replaying an authorization code must be rejected: %s", replayBody)
	}
}

// TestTokenLifecycleRotatesRefreshTokenAndInvalidatesTheUsedOne は、正式な入口だけを
// 使って認可コードをトークンへ交換し、refresh のローテーション後に新しい token だけが
// 有効であることを確かめる (REQ-OAUTH2-005、REQ-OAUTH2-006)。
func TestTokenLifecycleRotatesRefreshTokenAndInvalidatesTheUsedOne(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)
	const verifier = "verifier-for-refresh-rotation-test-1234567890123"

	resp := startAuthorization(t, client, srv.URL+"/realms/default", verifier, "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername, "password": demoPassword,
	})
	consent := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	consentResult := postJSON[map[string]string](
		t, client, srv.URL+"/realms/default/api/auth/consent", consent.CSRFToken,
		map[string]string{"action": "allow"},
	)
	redirectTo, err := url.Parse(consentResult["redirect_to"])
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	code := redirectTo.Query().Get("code")
	if code == "" {
		t.Fatalf("no authorization code in %q", consentResult["redirect_to"])
	}

	first := postTokenForm(t, client, srv.URL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {demoRedirectURI},
	})
	if first.status != http.StatusOK || first.body["access_token"] == nil {
		t.Fatalf("code exchange status=%d body=%v", first.status, first.body)
	}
	issued, _ := first.body["refresh_token"].(string)
	if issued == "" {
		t.Fatalf("offline_access did not yield a refresh token: %v", first.body)
	}

	rotated := postTokenForm(t, client, srv.URL, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {issued},
	})
	next, _ := rotated.body["refresh_token"].(string)
	if rotated.status != http.StatusOK || next == "" || next == issued {
		t.Fatalf("refresh status=%d body=%v", rotated.status, rotated.body)
	}

	// ローテーション後に有効なのは新しい token だけである。
	again := postTokenForm(t, client, srv.URL, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {next},
	})
	if again.status != http.StatusOK || again.body["refresh_token"] == nil {
		t.Fatalf("refresh with the rotated token status=%d body=%v", again.status, again.body)
	}
	replayed := postTokenForm(t, client, srv.URL, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {next},
	})
	if replayed.status == http.StatusOK {
		t.Fatalf("replaying a used refresh token must be rejected: %v", replayed.body)
	}
}

type tokenResponse struct {
	status int
	body   map[string]any
}

// postTokenForm は demo client の資格情報で /token を叩き、状態行と本文を返す。
func postTokenForm(t *testing.T, client *http.Client, baseURL string, form url.Values) tokenResponse {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, baseURL+"/realms/default/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("build token request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(demoClientID, demoClientSecret)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return tokenResponse{status: resp.StatusCode, body: body}
}

//spec:covers REQ-AUTHENTICATION-015, EX-AUTHENTICATION-015-01: MFA 登録済みの利用者でも、実効ポリシーが Password なら LoginSession が authentication_pending=false で成立し、第二要素画面を挟まずに同意へ進むことを固定する。
func TestBrowserAuthorizationFlowSkipsTOTPWhenPolicyAllowsPassword(t *testing.T) {
	t.Parallel()
	secret := totpTestSecret
	srv := newServerWithTOTP(t, secret)
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-totp-test-12345678901234567890", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if transaction.Kind != "login" {
		t.Fatalf("transaction kind=%q, want login", transaction.Kind)
	}

	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})
	if loginResult["next"] != "/realms/default/consent" {
		t.Fatalf("login next=%q, want /realms/default/consent", loginResult["next"])
	}

	// 次画面の名前だけでは、保留のまま同意画面を見せる実装と区別できない。
	// 保留でないセッションだけがアカウント API へ到達するので、そこから読み直す。
	sessions := getJSON[struct {
		Sessions []struct {
			Current bool     `json:"current"`
			AMR     []string `json:"amr"`
		} `json:"sessions"`
	}](t, client, srv.URL+"/realms/default/api/account/v1/sessions")
	if len(sessions.Sessions) != 1 || !sessions.Sessions[0].Current ||
		!slices.Equal(sessions.Sessions[0].AMR, []string{"pwd"}) {
		t.Fatalf("sessions=%+v, want one current pwd-only session", sessions.Sessions)
	}
}

//spec:covers REQ-AUTHENTICATION-015, EX-AUTHENTICATION-015-02, EX-AUTHENTICATION-017-01: 実効ポリシーが Mfa のとき LoginSession が authentication_pending=true へ切り替わって第二要素画面へ進み、正しい TOTP コードで認証が成立して認可が継続し、UserAuthenticated が残ることを固定する。
//verify:operation SubmitBrowserTotp: TOTP の 200 応答と pending の解除、AMR と認可コード
func TestBrowserAuthorizationFlowRequiresTOTPWhenPolicyRequiresMFA(t *testing.T) {
	t.Parallel()
	secret := totpTestSecret
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{totpSecret: secret, requireMFA: true})
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-totp-policy-test-1234567890123456", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if transaction.Kind != "login" {
		t.Fatalf("transaction kind=%q, want login", transaction.Kind)
	}

	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})
	if loginResult["next"] != "/realms/default/totp" {
		t.Fatalf("login next=%q, want /realms/default/totp", loginResult["next"])
	}
	// 保留のセッションは通常のリソースへ届かない (REQ-AUTHENTICATION-020)。
	// これが authentication_pending=true の観測可能な形である。
	pending, err := client.Get(srv.URL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account: %v", err)
	}
	pendingStatus := pending.StatusCode
	pending.Body.Close()
	if pendingStatus != http.StatusUnauthorized {
		t.Fatalf("第二要素を待つセッションが account context を取れた: status=%d", pendingStatus)
	}
	// この時点では認証は成立していないので、記録も残っていない。
	for _, event := range *events {
		if event.EventType() == "UserAuthenticated" {
			t.Fatalf("第二要素の前に UserAuthenticated が発行された: %#v", event)
		}
	}
	// 一方で、パスワードが正しく第二要素を求めたという事実は記録される。
	issued := emittedOf[*authdomain.MfaChallengeIssued](events)
	if len(issued) != 1 || issued[0].UserID != rows.ID("user_alice") || issued[0].SessionID == "" ||
		!slices.Equal(issued[0].FactorTypes, []spec.MfaFactorType{spec.MfaFactorTOTP}) {
		t.Fatalf("MfaChallengeIssued = %+v, want one for user_alice offering [totp]", issued)
	}

	totpTransaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if totpTransaction.Kind != "totp" || totpTransaction.CSRFToken == "" {
		t.Fatalf("unexpected totp transaction: %+v", totpTransaction)
	}
	code, err := authentication.GenerateTOTP(secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	totpResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/totp", totpTransaction.CSRFToken, map[string]string{
		"code": code,
	})
	if totpResult["next"] != "/realms/default/consent" {
		t.Fatalf("totp next=%q, want /realms/default/consent", totpResult["next"])
	}

	// 第二要素の成立は login session と authorize の再開の両方へ届かなければならない。
	// 次画面の名前だけでは、どちらの配線が外れても同じ応答になってしまう。
	sessions := getJSON[struct {
		Sessions []struct {
			Current bool     `json:"current"`
			AMR     []string `json:"amr"`
		} `json:"sessions"`
	}](t, client, srv.URL+"/realms/default/api/account/v1/sessions")
	if len(sessions.Sessions) != 1 || !sessions.Sessions[0].Current ||
		!slices.Contains(sessions.Sessions[0].AMR, "pwd") ||
		!slices.Contains(sessions.Sessions[0].AMR, "otp") {
		t.Fatalf("sessions=%+v, want one current pwd+otp session", sessions.Sessions)
	}
	consent := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if consent.Kind != "consent" || consent.CSRFToken == "" {
		t.Fatalf("unexpected consent transaction: %+v", consent)
	}
	consentResult := postJSON[map[string]string](
		t, client, srv.URL+"/realms/default/api/auth/consent", consent.CSRFToken,
		map[string]string{"action": "allow"},
	)
	redirectTo, err := url.Parse(consentResult["redirect_to"])
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	if redirectTo.Query().Get("code") == "" {
		t.Fatalf("authorization did not resume into a code: %s", consentResult["redirect_to"])
	}
	assertEmitted(t, events, "UserAuthenticated")
}

//spec:covers REQ-AUTHENTICATION-018, EX-AUTHENTICATION-018-01: バイパスを消費して同じ LoginSession が Enrollment の保留になり、MfaEnrollmentRequired と MfaEnrollmentBypassConsumed が残ること、確定で amr に otp が加わって保留が解け、MfaEnrollmentCompleted と UserAuthenticated が残って元の認可が継続することを固定する。
//verify:operation StartBrowserMfaEnrollment: TOTP 登録の JSON 応答、secret、登録確認と session の MFA 状態
//verify:operation ConfirmBrowserMfaEnrollment: TOTP 登録の JSON 応答、secret、登録確認と session の MFA 状態
func TestBrowserAuthorizationFlowEnrollsUnregisteredUserWithAdminBypass(t *testing.T) {
	t.Parallel()
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{requireMFA: true, enrollment: true})
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-enrollment-test-123456789012345", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{"username": demoUsername, "password": demoPassword})
	if loginResult["next"] != "/realms/default/mfa-enrollment" {
		t.Fatalf("login next=%q", loginResult["next"])
	}

	enrollmentTransaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if enrollmentTransaction.Kind != "mfa_enrollment" {
		t.Fatalf("kind=%q", enrollmentTransaction.Kind)
	}
	assertEmitted(t, events, "MfaEnrollmentRequired", "MfaEnrollmentBypassConsumed")
	start := postJSON[struct {
		Secret      string `json:"secret"`
		URI         string `json:"otpauth_uri"`
		AccountName string `json:"account_name"`
		Issuer      string `json:"issuer"`
	}](t, client, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/start", enrollmentTransaction.CSRFToken, map[string]string{})
	if start.Secret == "" || !strings.HasPrefix(start.URI, "otpauth://totp/") || start.AccountName == "" || start.Issuer == "" {
		t.Fatalf("enrollment start=%+v", start)
	}
	code, err := authentication.GenerateTOTP(start.Secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	completed := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/confirm", enrollmentTransaction.CSRFToken, map[string]string{"secret": start.Secret, "code": code})
	if completed["next"] != "/realms/default/consent" {
		t.Fatalf("enrollment next=%q", completed["next"])
	}

	// bypass は単発であり、登録完了後の同一 session は通常 transaction を継続する。
	consent := getJSON[struct {
		Kind string `json:"kind"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	if consent.Kind != "consent" {
		t.Fatalf("post-enrollment kind=%q", consent.Kind)
	}
	// 昇格したのは新しいセッションではなく同じセッションである。保留が解けていれば
	// アカウント API へ届き、amr には登録で成立した otp が加わっている。
	sessions := getJSON[struct {
		Sessions []struct {
			Current bool     `json:"current"`
			AMR     []string `json:"amr"`
		} `json:"sessions"`
	}](t, client, srv.URL+"/realms/default/api/account/v1/sessions")
	if len(sessions.Sessions) != 1 || !sessions.Sessions[0].Current ||
		!slices.Contains(sessions.Sessions[0].AMR, "pwd") ||
		!slices.Contains(sessions.Sessions[0].AMR, "otp") {
		t.Fatalf("sessions=%+v, want one current pwd+otp session", sessions.Sessions)
	}
	assertEmitted(t, events, "MfaEnrollmentCompleted", "UserAuthenticated")
}

// 認証要素の登録 API も使えない。ログインの拒否だけを確かめると、拒否された後に
// 登録 API を直接叩いて認証要素を作る経路が残る。
//
//spec:covers REQ-AUTHENTICATION-018, EX-AUTHENTICATION-018-02: 登録バイパスの無いユーザーはパスワードが正しくてもログインを完了できず、認証要素の登録 API も MfaEnrollmentNotAllowedError で拒否され、シークレットも認証要素も作られないことを固定する。
func TestBrowserAuthorizationFlowRejectsUnregisteredUserWithoutEnrollmentApproval(t *testing.T) {
	t.Parallel()
	srv := newServerWithTOTPPolicy(t, "", true)
	defer srv.Close()
	client := browserClient(t)
	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-no-enrollment-test-123456789012", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	result := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{"username": demoUsername, "password": demoPassword})
	if !strings.Contains(result["redirect_to"], "error=access_denied") {
		t.Fatalf("redirect=%q", result["redirect_to"])
	}

	payload := mustJSONBytes(t, map[string]string{})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/mfa/enrollment/totp/start", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	req.Header.Set("Origin", "http://test")
	enrollment, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/mfa/enrollment/totp/start: %v", err)
	}
	defer enrollment.Body.Close()
	body, _ := io.ReadAll(enrollment.Body)
	if enrollment.StatusCode != http.StatusForbidden {
		t.Fatalf("enrollment status=%d, want 403; body=%s", enrollment.StatusCode, body)
	}
	// 登録が始まっていないので、シークレットは応答に現れない。
	assertBodyHasNoEnrollmentSecret(t, body)
}

func TestBrowserAuthorizationFlowRejectsExpiredEnrollmentApproval(t *testing.T) {
	t.Parallel()
	srv := newServerWithTOTPPolicy(t, "", true, true, true)
	defer srv.Close()
	client := browserClient(t)
	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-expired-enrollment-123456789012", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	result := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{"username": demoUsername, "password": demoPassword})
	if !strings.Contains(result["redirect_to"], "error=access_denied") {
		t.Fatalf("redirect=%q", result["redirect_to"])
	}
}

func TestDirectAdminLoginReturnsToRequestedPage(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)
	returnTo := "/realms/default/admin/users?status=active"

	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(returnTo))
	if transaction.Kind != "login" || transaction.CSRFToken == "" {
		t.Fatalf("unexpected direct login transaction: %+v", transaction)
	}

	result := postJSON[map[string]string](
		t,
		client,
		srv.URL+"/realms/default/api/auth/login",
		transaction.CSRFToken,
		map[string]string{
			"username":  demoUsername,
			"password":  demoPassword,
			"return_to": returnTo,
		},
	)
	if result["redirect_to"] != returnTo {
		t.Fatalf("redirect_to=%q, want %q", result["redirect_to"], returnTo)
	}
}

func TestDirectAdminLoginRejectsUnsafeReturnTo(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)
	attacks := []string{
		"//attacker.example/x",
		"/\\attacker.example/x",
		"%2F%2Fattacker.example/x",
		"https://attacker.example/x",
		"/realms/other/admin/users",
		"/admin/../status",
		"/admin/%2e%2e/status",
	}

	for _, attack := range attacks {
		t.Run(attack, func(t *testing.T) {
			resp, err := client.Get(
				srv.URL + "/realms/default/api/auth/transaction?return_to=" + url.QueryEscape(attack),
			)
			if err != nil {
				t.Fatalf("GET direct login transaction: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				body, _ := io.ReadAll(resp.Body)
				t.Fatalf("status=%d, want 400; body=%s", resp.StatusCode, body)
			}
		})
	}
}

//spec:covers REQ-APPLICATION-016: 管理コンソールへ戻る直接のログインで、テナントのデフォルトが MFA を要求するとき、パスワードの後は第二要素の画面へ進み、TOTP が成立して初めて管理コンソールへ戻る。
func TestDirectAdminLoginRequiresTOTPWhenDefaultPolicyRequiresMFA(t *testing.T) {
	t.Parallel()
	srv := newServerWithTOTPPolicy(t, totpTestSecret, true)
	defer srv.Close()
	client := browserClient(t)
	returnTo := "/realms/default/admin/keys"

	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(returnTo))
	loginResult := postJSON[map[string]string](
		t,
		client,
		srv.URL+"/realms/default/api/auth/login",
		transaction.CSRFToken,
		map[string]string{
			"username":  demoUsername,
			"password":  demoPassword,
			"return_to": returnTo,
		},
	)
	if loginResult["next"] != "/realms/default/totp?return_to=%2Frealms%2Fdefault%2Fadmin%2Fkeys" {
		t.Fatalf("next=%q, want /realms/default/totp with return_to", loginResult["next"])
	}

	totpTransaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(returnTo))
	if totpTransaction.Kind != "totp" {
		t.Fatalf("kind=%q, want totp", totpTransaction.Kind)
	}
	code, err := authentication.GenerateTOTP(totpTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	totpResult := postJSON[map[string]string](
		t,
		client,
		srv.URL+"/realms/default/api/auth/totp",
		totpTransaction.CSRFToken,
		map[string]string{"code": code, "return_to": returnTo},
	)
	if totpResult["redirect_to"] != returnTo {
		t.Fatalf("redirect_to=%q, want %q", totpResult["redirect_to"], returnTo)
	}
	sessions := getJSON[struct {
		Sessions []struct {
			Current bool     `json:"current"`
			AMR     []string `json:"amr"`
		} `json:"sessions"`
	}](t, client, srv.URL+"/realms/default/api/account/v1/sessions")
	if len(sessions.Sessions) != 1 {
		t.Fatalf("sessions=%+v, want exactly one completed MFA session", sessions.Sessions)
	}
	if !sessions.Sessions[0].Current ||
		!slices.Contains(sessions.Sessions[0].AMR, "pwd") ||
		!slices.Contains(sessions.Sessions[0].AMR, "otp") {
		t.Fatalf("session=%+v, want current pwd+otp session", sessions.Sessions[0])
	}
}

//spec:covers REQ-APPLICATION-016: first-party のクライアントの認可で、テナントのデフォルトが MFA を要求するとき、パスワードの後は第二要素の画面へ進み、TOTP が成立するまで認可コードを発行しない。
func TestFirstPartyBrowserLoginRequiresTheSecondFactorUnderTheTenantDefault(t *testing.T) {
	t.Parallel()
	secret := totpTestSecret
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{totpSecret: secret, requireMFA: true, firstParty: true})
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-first-party-default-policy-12345678", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})
	if loginResult["next"] != "/realms/default/totp" || loginResult["redirect_to"] != "" {
		t.Fatalf("login result=%v, want next=/realms/default/totp without a redirect", loginResult)
	}
	if issued := emittedOf[*oauthdomain.AuthorizationCodeIssued](events); len(issued) != 0 {
		t.Fatalf("an authorization code was issued before the second factor: %+v", issued)
	}

	totpTransaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	code, err := authentication.GenerateTOTP(secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	totpResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/totp", totpTransaction.CSRFToken, map[string]string{
		"code": code,
	})
	redirectTo, err := url.Parse(totpResult["redirect_to"])
	if err != nil || redirectTo.Query().Get("code") == "" {
		t.Fatalf("totp result=%v, want a redirect carrying the authorization code", totpResult)
	}
}

func assertBodyHasNoEnrollmentSecret(t *testing.T, body []byte) {
	t.Helper()
	if !strings.Contains(string(body), "mfa_enrollment_not_allowed") || strings.Contains(string(body), "secret") {
		t.Fatalf("enrollment body=%s, want an mfa_enrollment_not_allowed refusal carrying no secret", body)
	}
}

func TestGoDoesNotServeFrontendAssets(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	for _, path := range []string{"/login", "/totp", "/ui/assets/app.css", "/ui/assets/app.js"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s status=%d, want 404", path, resp.StatusCode)
		}
	}
}

func startAuthorization(
	t *testing.T,
	client *http.Client,
	baseURL, verifier, state string,
) *http.Response {
	t.Helper()
	sum := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"client_id":             {demoClientID},
		"redirect_uri":          {demoRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile email offline_access"},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	resp, err := client.Get(baseURL + "/authorize?" + query.Encode())
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	return resp
}

func browserClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func getJSON[T any](t *testing.T, client *http.Client, target string) T {
	t.Helper()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s status=%d body=%s", target, resp.StatusCode, body)
	}
	if resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("GET %s content-type=%q, want application/json", target, resp.Header.Get("Content-Type"))
	}
	var result T
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
	return result
}

func postJSON[T any](
	t *testing.T,
	client *http.Client,
	target, csrf string,
	payload any,
) T {
	t.Helper()
	body := mustJSONBytes(t, payload)
	req, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("Origin", "http://test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST %s status=%d body=%s", target, resp.StatusCode, responseBody)
	}
	if resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("POST %s content-type=%q, want application/json", target, resp.Header.Get("Content-Type"))
	}
	var result T
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
	return result
}

func mustJSONBytes(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(body)
}

// 3 つのプローブを 3 つの段階すべてで読み、状態コードと本文の status を対で見る。
// 状態コードだけを見る検査は、本文を空にした実装や status を書き換えた実装を通す。具体例が
// 言っているのは `200 healthy` であって 200 ではない。
//
//spec:covers EX-SYSTEM-002-01: 初期化完了後は生存・受付可否・起動完了の 3 つすべてが 200 healthy を返すこと。
//spec:covers EX-SYSTEM-002-02: 初期化中とグレースフルドレイン中は生存確認が 200 healthy を維持し、受付可否または起動完了が 503 を返すこと。
func TestHealthProbes(t *testing.T) {
	t.Parallel()
	clientRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	keyStore, _ := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)
	sessionManager := authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()
	hasher := testing_passwords.NewHasher()

	startupComplete := &atomic.Bool{}
	shuttingDown := &atomic.Bool{}

	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://test",

		StartupComplete: startupComplete,
		ShuttingDown:    shuttingDown,
		HealthInfo:      support.HealthInfo{Persistence: "memory"}, OAuth2: oauth2.Module{ClientRepo: clientRepo},
		UserRepo:          userRepo,
		KeyStore:          keyStore,
		TokenIssuer:       tokenIssuer,
		TokenIntrospector: tokenIssuer,
		Authentication:    authentication.Module{PasswordHasher: hasher, SessionManager: sessionManager, AuthnResolver: sessionManager},
	})
	srv := httptest.NewServer(e)
	defer srv.Close()

	client := &http.Client{}

	expect := func(stage, path string, wantCode int, wantStatus string) {
		t.Helper()
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("%s: decode GET %s body: %v", stage, path, err)
		}
		if resp.StatusCode != wantCode || body.Status != wantStatus {
			t.Errorf("%s: GET %s = %d %q, want %d %q", stage, path, resp.StatusCode, body.Status, wantCode, wantStatus)
		}
	}

	// 1. 初期化中: 受付可否と起動完了は 503、生存確認は healthy を維持する。
	expect("before startup", "/startupz", http.StatusServiceUnavailable, "starting")
	expect("before startup", "/readyz", http.StatusServiceUnavailable, "starting")
	expect("before startup", "/livez", http.StatusOK, "healthy")

	// 2. 初期化完了後: 3 つすべてが 200 healthy を返す。
	startupComplete.Store(true)
	expect("after startup", "/startupz", http.StatusOK, "healthy")
	expect("after startup", "/readyz", http.StatusOK, "healthy")
	expect("after startup", "/livez", http.StatusOK, "healthy")

	// 3. グレースフルドレイン中: 受付可否は 503、生存確認は healthy を維持する。
	shuttingDown.Store(true)
	expect("draining", "/readyz", http.StatusServiceUnavailable, "unavailable")
	expect("draining", "/livez", http.StatusOK, "healthy")
}

// TestHealthReportsFeatureMetadata_REQ_SYSTEM_017 は REQ-SYSTEM-017 に対し、composition root から渡された
// 解決済み機能を /health が捨てる誤配線を検出する。
//
// 併せて応答の key 集合そのものを固定する。有効な機能を報告する応答へ設定を足すのは
// 運用中にいちばん起きやすい変更であり、そこには DSN も SMTP の資格情報も入りうる。
// 「シークレットを含まない」を後から確かめる方法は無いので、報告する項目を数え上げる。
//
//spec:covers EX-SYSTEM-017-01: /health がメタデータ形式のバージョンと有効な各機能の識別子・バージョン・成熟度・更新方針を返し、それ以外の項目を返さないこと。
func TestHealthReportsFeatureMetadata_REQ_SYSTEM_017(t *testing.T) {
	t.Parallel()
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{HealthInfo: support.HealthInfo{
		Persistence: "memory",
		Features: support.FeatureRuntimeMetadata{
			SchemaVersion: "1",
			Enabled: []support.RuntimeFeatureMetadata{{
				ID: "preview-v2", Version: "2", Maturity: "preview", UpdatePolicy: "recreate_on_version_change",
			}},
		},
	}})
	req := httptest.NewRequest(http.MethodGet, "/health", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", rec.Code)
	}
	var body struct {
		Features support.FeatureRuntimeMetadata `json:"features"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /health: %v", err)
	}
	want := support.FeatureRuntimeMetadata{
		SchemaVersion: "1",
		Enabled: []support.RuntimeFeatureMetadata{{
			ID: "preview-v2", Version: "2", Maturity: "preview", UpdatePolicy: "recreate_on_version_change",
		}},
	}
	if !reflect.DeepEqual(body.Features, want) {
		t.Fatalf("features = %#v, want %#v", body.Features, want)
	}

	reported := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &reported); err != nil {
		t.Fatalf("decode /health as an object: %v", err)
	}
	declared := map[string]bool{"status": true, "persistence": true, "observability": true, "authzen": true, "features": true}
	for key := range reported {
		if !declared[key] {
			t.Errorf("/health reports %q, which the operational metadata does not declare", key)
		}
	}
	for key := range declared {
		if _, ok := reported[key]; !ok {
			t.Errorf("/health no longer reports %q", key)
		}
	}
}
