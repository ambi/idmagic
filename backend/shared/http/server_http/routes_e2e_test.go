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

	"github.com/ambi/idmagic/backend/signinpolicy"
	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"

	"github.com/ambi/idmagic/backend/idmanagement"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	"github.com/ambi/idmagic/backend/tenancy"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/ambi/idmagic/backend/authentication"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	mfadomain "github.com/ambi/idmagic/backend/authentication/mfa/domain"
	sessionports "github.com/ambi/idmagic/backend/authentication/session/ports"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"

	"github.com/ambi/idmagic/backend/oauth2"

	"github.com/ambi/idmagic/backend/application"
	appdomain "github.com/ambi/idmagic/backend/application/domain"
	recoverydomain "github.com/ambi/idmagic/backend/authentication/recovery/domain"
	totpdomain "github.com/ambi/idmagic/backend/authentication/totp/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/security/testing_passwords"

	"github.com/ambi/idmagic/backend/shared/spec"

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

// newServerWithUserAccess は newServerWithTOTP と同等のスタックを組みつつ、
// テストから user 状態を直接 mutate するため UserRepository を返す。
// disable / lifecycle 関連のテスト専用。
func newServerWithUserAccess(t *testing.T) (*httptest.Server, userports.UserRepository) {
	t.Helper()
	clientRepo := oauth2.NewMemoryModule().ClientRepo
	userRepo := idmanagement.NewMemoryModule().UserRepo
	mfaFactorRepo := authentication.NewMemoryModule(nil).MfaFactorRepo
	passwordHistoryRepo := authentication.NewMemoryModule(nil).PasswordHistoryRepo
	requestStore := oauth2.NewMemoryModule().RequestStore
	codeStore := oauth2.NewMemoryModule().CodeStore
	hasher := testing_passwords.NewHasher()

	secretHash := oauthdomain.HashClientSecret(demoClientSecret)
	_ = clientRepo.Save(context.Background(), &oauthdomain.OAuth2Client{
		ClientID: demoClientID, ClientSecretHash: &secretHash, ClientType: spec.ClientConfidential,
		RedirectURIs: []string{demoRedirectURI},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken,
		},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile email offline_access",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                time.Now().UTC(),
	})
	hash, err := hasher.Hash(demoPassword)
	if err != nil {
		t.Fatalf("seed password: %v", err)
	}
	email := "alice@example.com"
	now := time.Now().UTC()
	_ = userRepo.Save(context.Background(), &userdomain.User{
		ID: "user_alice", PreferredUsername: demoUsername, PasswordHash: hash,
		Email: &email, EmailVerified: true,
		CreatedAt: now, UpdatedAt: now,
	})

	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)
	sessionManager := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()
	startupComplete := &atomic.Bool{}
	startupComplete.Store(true)
	shuttingDown := &atomic.Bool{}
	e := echo.New()

	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://test",

		StartupComplete: startupComplete, ShuttingDown: shuttingDown, OAuth2: oauth2.Module{
			ClientRepo: clientRepo, ConsentRepo: oauth2.NewMemoryModule().ConsentRepo,
			RequestStore: requestStore, CodeStore: codeStore, PARStore: oauth2.NewMemoryModule().PARStore,
			RefreshStore: oauth2.NewMemoryModule().RefreshStore, DeviceCodeStore: oauth2.NewMemoryModule().DeviceCodeStore,
		}, UserRepo: userRepo,
		MfaFactorRepo: mfaFactorRepo, PasswordHistoryRepo: passwordHistoryRepo,
		KeyStore: keyStore, TokenIssuer: tokenIssuer, TokenIntrospector: tokenIssuer,
		PasswordHasher: hasher, SessionManager: sessionManager, AuthnResolver: sessionManager,
	})
	return httptest.NewServer(e), userRepo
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
	// webAuthn は WebAuthn の RP を構成し、ログインの第二要素の WebAuthn の API を使えるようにする。
	webAuthn bool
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
}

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

	clientRepo := oauth2.NewMemoryModule().ClientRepo
	userRepo := idmanagement.NewMemoryModule().UserRepo
	mfaFactorRepo := authentication.NewMemoryModule(nil).MfaFactorRepo
	mfaEnrollmentBypassRepo := authentication.NewMemoryModule(nil).MfaEnrollmentBypassRepo
	passwordHistoryRepo := authentication.NewMemoryModule(nil).PasswordHistoryRepo
	requestStore := oauth2.NewMemoryModule().RequestStore
	codeStore := oauth2.NewMemoryModule().CodeStore
	applicationRepo := application.NewMemoryModule().Repo
	assignmentRepo := application.NewMemoryModule().AssignmentRepo
	signInPolicyRepo := signinpolicy.NewMemoryModule().ApplicationRepo
	defaultSignInPolicyRepo := signinpolicy.NewMemoryModule().DefaultRepo
	hasher := testing_passwords.NewHasher()

	secretHash := oauthdomain.HashClientSecret(demoClientSecret)
	_ = clientRepo.Save(context.Background(), &oauthdomain.OAuth2Client{
		ClientID: demoClientID, ClientSecretHash: &secretHash, ClientType: spec.ClientConfidential,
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
	})

	hash, err := hasher.Hash(demoPassword)
	if err != nil {
		t.Fatalf("seed password: %v", err)
	}
	email := "alice@example.com"
	now := time.Now().UTC()
	_ = userRepo.Save(context.Background(), &userdomain.User{
		ID: "user_alice", PreferredUsername: demoUsername, PasswordHash: hash,
		Email: &email, EmailVerified: true, MfaEnrolled: totpSecret != "",
		CreatedAt: now, UpdatedAt: now,
	})
	if err := passwordHistoryRepo.Add(context.Background(), "user_alice", hash, now); err != nil {
		t.Fatalf("seed password history: %v", err)
	}
	if totpSecret != "" {
		if err := mfaFactorRepo.Save(context.Background(), &totpdomain.MfaFactor{
			UserID: "user_alice", Type: spec.MfaFactorTOTP, Secret: &totpSecret, CreatedAt: now,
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
			if err := mfaEnrollmentBypassRepo.Save(context.Background(), &mfadomain.MfaEnrollmentBypass{
				ID: "bypass-alice", TenantID: tenancydomain.DefaultTenantID, UserID: "user_alice", IssuedBy: "admin",
				IssuedAt: now.Add(-time.Minute), ExpiresAt: bypassExpiresAt,
			}); err != nil {
				t.Fatalf("seed enrollment bypass: %v", err)
			}
		}
		if err := applicationRepo.Save(context.Background(), &appdomain.Application{
			TenantID: tenancydomain.DefaultTenantID, ID: "app-demo", Name: "Demo App",
			Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
			Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: demoClientID},
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed application: %v", err)
		}
		if err := assignmentRepo.Save(context.Background(), &appdomain.ApplicationAssignment{
			TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-demo",
			SubjectType: appdomain.AssignmentSubjectUser, SubjectID: "user_alice",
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
		if err := defaultSignInPolicyRepo.Save(context.Background(), &policydomain.TenantDefaultSignInPolicy{
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now, Rules: defaultRules,
		}); err != nil {
			t.Fatalf("seed sign-in policy: %v", err)
		}
		if opts.appRules != nil {
			if err := signInPolicyRepo.Save(context.Background(), &policydomain.AppSignInPolicy{
				TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-demo", Rules: opts.appRules,
				CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatalf("seed application sign-in policy: %v", err)
			}
		}
	}

	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)
	sessionManager := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()
	startupComplete := &atomic.Bool{}
	startupComplete.Store(true)
	shuttingDown := &atomic.Bool{}
	authenticationModule := authentication.Module{
		MfaEnrollmentBypassRepo: mfaEnrollmentBypassRepo,
		TrustedDeviceRepo:       authentication.NewMemoryModule(nil).TrustedDeviceRepo,
		Now:                     opts.now,
	}
	if opts.recoveryCode {
		recoveryCodes := authentication.NewMemoryModule(nil).RecoveryCodeRepo
		if err := recoveryCodes.ReplaceAll(context.Background(), "user_alice", []*recoverydomain.RecoveryCode{{
			UserID: "user_alice", CodeHash: "recovery-code-hash", GeneratedAt: time.Now().UTC(),
		}}); err != nil {
			t.Fatalf("seed recovery code: %v", err)
		}
		authenticationModule.RecoveryCodeRepo = recoveryCodes
	}
	if opts.webAuthn {
		rp, err := authentication.NewWebAuthn("localhost", "idmagic", []string{"http://localhost"})
		if err != nil {
			t.Fatalf("webauthn rp: %v", err)
		}
		authenticationModule.WebAuthnRP = rp
		authenticationModule.WebAuthnSessionStore = authentication.NewMemoryModule(nil).WebAuthnSessionStore
	}
	if opts.signInRisk {
		authenticationModule.FamiliarSignInPropertyRepo = authentication.NewMemoryModule(nil).FamiliarSignInPropertyRepo
	}
	if opts.loginThrottle {
		limit := sessionports.LoginThrottleConfig{MaxFailures: 100, WindowSeconds: 900, LockoutSeconds: 900}
		authenticationModule.LoginAttemptThrottle = authentication.NewMemoryModule(nil).NewLoginAttemptThrottle(
			sessionports.LoginThrottleConfigs{Account: limit, IP: limit})
	}
	e := echo.New()
	events := &[]spec.DomainEvent{}
	deps := httpadapter.Deps{
		Issuer:                 "http://test",
		Emit:                   func(event spec.DomainEvent) { *events = append(*events, event) },
		WebAuthnCredentialRepo: authentication.NewMemoryModule(nil).WebAuthnCredentialRepo,
		TenantRepo:             seedTrustedDeviceTenant(t, opts.trustedDeviceMaxAgeSeconds),
		StartupComplete:        startupComplete, ShuttingDown: shuttingDown, OAuth2: oauth2.Module{
			ClientRepo: clientRepo, ConsentRepo: oauth2.NewMemoryModule().ConsentRepo,
			RequestStore: requestStore, CodeStore: codeStore, PARStore: oauth2.NewMemoryModule().PARStore,
			RefreshStore: oauth2.NewMemoryModule().RefreshStore, DeviceCodeStore: oauth2.NewMemoryModule().DeviceCodeStore,
		}, UserRepo: userRepo,
		Authentication: authenticationModule,
		MfaFactorRepo:  mfaFactorRepo, PasswordHistoryRepo: passwordHistoryRepo,
		KeyStore: keyStore, TokenIssuer: tokenIssuer, TokenIntrospector: tokenIssuer,
		PasswordHasher: hasher, SessionManager: sessionManager, AuthnResolver: sessionManager,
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
	repo := tenancy.NewMemoryModule().TenantRepo
	tenant := &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: "default", DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if maxAgeSeconds > 0 {
		tenant.TrustedDeviceMaxAgeSeconds = &maxAgeSeconds
	}
	if err := repo.Save(context.Background(), tenant); err != nil {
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
	if len(issued) != 1 || issued[0].UserID != "user_alice" || issued[0].SessionID == "" ||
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

// loginUntilSecondFactor はパスワードでログインし、第二要素の照合を待つトランザクションの CSRF トークンを返す。
func loginUntilSecondFactor(t *testing.T, client *http.Client, baseURL, verifier string) string {
	t.Helper()
	resp := startAuthorization(t, client, baseURL, verifier, "state")
	resp.Body.Close()
	login := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, baseURL+"/api/auth/transaction")
	result := postJSON[map[string]string](t, client, baseURL+"/api/auth/login", login.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})
	if result["next"] != "/realms/default/totp" {
		t.Fatalf("login next=%q, want /realms/default/totp", result["next"])
	}
	pending := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, baseURL+"/api/auth/transaction")
	if pending.Kind != "totp" || pending.CSRFToken == "" {
		t.Fatalf("second-factor transaction = %+v, want kind totp", pending)
	}
	return pending.CSRFToken
}

//spec:covers REQ-AUTHENTICATION-017: 誤った TOTP のコードが AuthenticationFailed ではなく factorType=totp の MfaChallengeFailed を残し、続く正しいコードが MfaChallengeSucceeded と UserAuthenticated を残すことを固定する。
func TestTOTPSecondFactorRecordsChallengeOutcome(t *testing.T) {
	t.Parallel()
	secret := totpTestSecret
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{totpSecret: secret, requireMFA: true})
	defer srv.Close()
	client := browserClient(t)
	baseURL := srv.URL + "/realms/default"
	csrf := loginUntilSecondFactor(t, client, baseURL, "verifier-for-totp-outcome-test-123456789012345")

	wrong := postAuthJSON(t, client, baseURL+"/api/auth/totp", csrf, map[string]string{"code": "000000"})
	wrong.Body.Close()
	if wrong.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong TOTP status=%d, want 401", wrong.StatusCode)
	}
	if failed := emittedOf[*authdomain.AuthenticationFailed](events); len(failed) != 0 {
		t.Fatalf("AuthenticationFailed = %+v, want none for a second-factor failure", failed)
	}
	failed := emittedOf[*authdomain.MfaChallengeFailed](events)
	if len(failed) != 1 || failed[0].UserID != "user_alice" || failed[0].FactorType != spec.MfaFactorTOTP || failed[0].SessionID == "" {
		t.Fatalf("MfaChallengeFailed = %+v, want one totp failure for user_alice", failed)
	}

	code, err := authentication.GenerateTOTP(secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	postJSON[map[string]string](t, client, baseURL+"/api/auth/totp", csrf, map[string]string{"code": code})
	succeeded := emittedOf[*authdomain.MfaChallengeSucceeded](events)
	if len(succeeded) != 1 || succeeded[0].UserID != "user_alice" || succeeded[0].FactorType != spec.MfaFactorTOTP {
		t.Fatalf("MfaChallengeSucceeded = %+v, want one totp success for user_alice", succeeded)
	}
	assertEmitted(t, events, "UserAuthenticated")
}

//spec:covers REQ-AUTHENTICATION-040: 検証できない WebAuthn のアサーションが 401 で拒否され、AuthenticationFailed ではなく factorType=webauthn の MfaChallengeFailed を残すことを固定する。
func TestWebAuthnSecondFactorFailureRecordsChallengeFailed(t *testing.T) {
	t.Parallel()
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{totpSecret: totpTestSecret, requireMFA: true, webAuthn: true})
	defer srv.Close()
	client := browserClient(t)
	baseURL := srv.URL + "/realms/default"
	csrf := loginUntilSecondFactor(t, client, baseURL, "verifier-for-webauthn-failure-test-1234567890")

	forged := postAuthJSON(t, client, baseURL+"/api/auth/webauthn", csrf, map[string]any{"assertion": map[string]string{"id": "forged"}})
	forged.Body.Close()
	if forged.StatusCode != http.StatusUnauthorized {
		t.Fatalf("forged assertion status=%d, want 401", forged.StatusCode)
	}
	if failed := emittedOf[*authdomain.AuthenticationFailed](events); len(failed) != 0 {
		t.Fatalf("AuthenticationFailed = %+v, want none for a second-factor failure", failed)
	}
	failed := emittedOf[*authdomain.MfaChallengeFailed](events)
	if len(failed) != 1 || failed[0].UserID != "user_alice" || failed[0].FactorType != spec.MfaFactorWebAuthn {
		t.Fatalf("MfaChallengeFailed = %+v, want one webauthn failure for user_alice", failed)
	}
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

func TestBrowserAPIPostRejectsMissingCSRF(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)
	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-csrf-test-12345678901234567890", "state")
	resp.Body.Close()
	_ = getJSON[map[string]any](t, client, srv.URL+"/realms/default/api/auth/transaction")

	payload := mustJSONBytes(t, map[string]string{"username": demoUsername, "password": demoPassword})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/login", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d, want 403; body=%s", resp.StatusCode, body)
	}
	assertClientNotAuthenticated(t, client, srv.URL)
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

func TestLoginWithUpdatePasswordActionRedirectsToChangePassword(t *testing.T) {
	t.Parallel()
	srv, userRepo := newServerWithUserAccess(t)
	defer srv.Close()
	client := browserClient(t)
	returnTo := "/realms/default/admin/users?status=active"

	// 対象 user に update_password の required action を立てる。
	user, err := userRepo.FindBySub(context.Background(), "user_alice")
	if err != nil || user == nil {
		t.Fatalf("seed user lookup: %v", err)
	}
	user.Lifecycle.RequiredActions = []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword}
	if err := userRepo.Save(context.Background(), user); err != nil {
		t.Fatal(err)
	}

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
	// OAuth フローは完了させず change-password 画面へ強制誘導する (gate)。
	if result["redirect_to"] != "" {
		t.Fatalf("redirect_to=%q, want empty (gated)", result["redirect_to"])
	}
	if !strings.HasSuffix(result["next"], "/change_password") {
		t.Fatalf("next=%q, want suffix /change_password", result["next"])
	}

	// last_login_at が記録される。
	updated, err := userRepo.FindBySub(context.Background(), "user_alice")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Lifecycle.LastLoginAt == nil {
		t.Fatal("last_login_at was not recorded on login")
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

func TestDirectAdminLoginWithEnrolledTOTPReturnsToRequestedPage(t *testing.T) {
	t.Parallel()
	srv := newServerWithTOTP(t, totpTestSecret)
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
	if loginResult["redirect_to"] != returnTo {
		t.Fatalf("redirect_to=%q, want %q", loginResult["redirect_to"], returnTo)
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

func TestBrowserAPIPostRejectsForeignOrigin(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)
	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-origin-test-123456789012345678", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")

	payload := mustJSONBytes(t, map[string]string{"username": demoUsername, "password": demoPassword})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/login", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	req.Header.Set("Origin", "https://attacker.example")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status=%d, want 403", resp.StatusCode)
	}
	assertClientNotAuthenticated(t, client, srv.URL)
}

//spec:covers REQ-AUTHENTICATION-010, EX-AUTHENTICATION-010-03: 直近の履歴に一致する新しいパスワードが password_reuse で拒否されることを HTTP の境界で固定する。変更そのものが成立することは対照として先に置く。
func TestChangePasswordUpdatesCredentialsAndRejectsReuse(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-change-password-123456789012345", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})

	reqBody := mustJSONBytes(t, map[string]string{
		"current_password": demoPassword,
		"new_password":     "fresh-pass-9182",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/change-password", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/change-password: %v", err)
	}
	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("status=%d, want 204; body=%s", resp.StatusCode, body)
	}
	resp.Body.Close()

	payload := mustJSONBytes(t, map[string]string{"username": demoUsername, "password": "fresh-pass-9182"})
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/login", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/login with new password: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("status=%d, want 200; body=%s", resp.StatusCode, body)
	}
	resp.Body.Close()

	reqBody = mustJSONBytes(t, map[string]string{
		"current_password": "fresh-pass-9182",
		"new_password":     demoPassword,
	})
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/change-password", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/change-password reuse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d, want 422; body=%s", resp.StatusCode, body)
	}
	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte(`"type":"urn:idmagic:error:password_reuse"`)) {
		t.Fatalf("unexpected body=%s", body)
	}
	assertPasswordUnchangedAfterRefusal(t, client, srv.URL, transaction.CSRFToken, "fresh-pass-9182")
}

func TestAccountContextRequiresAuthenticatedSession(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)

	resp, err := client.Get(srv.URL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d, want 401; body=%s", resp.StatusCode, body)
	}
	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte(`"type":"urn:idmagic:error:authentication_required"`)) {
		t.Fatalf("unexpected body=%s", body)
	}
}

// TestAccountContextRejectsStaleBearerToken は、dev サーバ再起動などでサーバ側の
// 署名鍵/セッションが失われた後にブラウザが古い access token を提示し続ける状況を模す。
// resource server はこれを有効な資格情報として扱わず、SPA が保持トークンを破棄して
// 再認可へ切り替えられるよう RFC 6750 の 401 invalid_token を返す (行き止まりにしない回復シグナル契約)。
func TestAccountContextRejectsStaleBearerToken(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/realms/default/api/auth/account", http.NoBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	// 失われた鍵で署名された (= もう検証できない) 過去のトークンを表す不透明な値。
	req.Header.Set("Authorization", "Bearer stale.access.token")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/auth/account: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d, want 401; body=%s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	body, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(body, []byte(`"type":"urn:idmagic:error:invalid_token"`)) {
		t.Fatalf("unexpected body=%s", body)
	}
	wantChallenge := `Bearer error="invalid_token", resource_metadata="http://test/realms/default/.well-known/oauth-protected-resource"`
	if got := resp.Header.Get("WWW-Authenticate"); got != wantChallenge {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, wantChallenge)
	}
}

func TestAccountContextReturnsCSRFTokenForAuthenticatedSession(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)

	// 認可フローを 1 度走らせて認証済みセッションを得る
	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-account-context-1234567890123", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})

	ctx := getJSON[struct {
		CSRFToken         string `json:"csrf_token"`
		ID                string `json:"id"`
		PreferredUsername string `json:"preferred_username"`
	}](t, client, srv.URL+"/realms/default/api/auth/account")
	if ctx.CSRFToken == "" {
		t.Fatal("csrf_token is empty")
	}
	if ctx.ID != "user_alice" {
		t.Fatalf("id=%q, want user_alice", ctx.ID)
	}
	if ctx.PreferredUsername != demoUsername {
		t.Fatalf("preferred_username=%q, want %q", ctx.PreferredUsername, demoUsername)
	}
}

//spec:covers REQ-AUTHENTICATION-010, EX-AUTHENTICATION-010-02: 12 文字未満の新しいパスワードが違反つきで拒否され、保存されたパスワードが変わらないことを HTTP の境界で固定する。
func TestChangePasswordReturnsViolationsForPolicyError(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	client := browserClient(t)

	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-change-password-policy-12345678", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername,
		"password": demoPassword,
	})

	reqBody := mustJSONBytes(t, map[string]string{
		"current_password": demoPassword,
		"new_password":     "short",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/change-password", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/change-password: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity || resp.Header.Get("Content-Type") != "application/problem+json" {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d content-type=%q, want 422 problem+json; body=%s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	var body struct {
		Type       string   `json:"type"`
		Violations []string `json:"violations"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Type != "urn:idmagic:error:password_policy" {
		t.Fatalf("type=%q, want urn:idmagic:error:password_policy", body.Type)
	}
	found := false
	for _, v := range body.Violations {
		if v == "too_short" {
			found = true
		}
	}
	if !found {
		t.Fatalf("violations=%v, want to include too_short", body.Violations)
	}

	// 拒否が変えなかったもの: もとのパスワードで依然としてログインできる。
	// 拒否を書いたうえで保存も続ける実装は、応答だけを読むテストを素通りする。
	assertPasswordUnchangedAfterRefusal(t, client, srv.URL, transaction.CSRFToken, demoPassword)
}

func assertBodyHasNoEnrollmentSecret(t *testing.T, body []byte) {
	t.Helper()
	if !strings.Contains(string(body), "mfa_enrollment_not_allowed") || strings.Contains(string(body), "secret") {
		t.Fatalf("enrollment body=%s, want an mfa_enrollment_not_allowed refusal carrying no secret", body)
	}
}

func assertClientNotAuthenticated(t *testing.T, client *http.Client, serverURL string) {
	t.Helper()
	resp, err := client.Get(serverURL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account after refused login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("refused login authenticated the client: status=%d body=%s", resp.StatusCode, body)
	}
}

func assertPasswordUnchangedAfterRefusal(t *testing.T, client *http.Client, serverURL, csrfToken, password string) {
	t.Helper()
	payload := mustJSONBytes(t, map[string]string{"username": demoUsername, "password": password})
	req, _ := http.NewRequest(http.MethodPost, serverURL+"/realms/default/api/auth/login", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	req.Header.Set("X-Csrf-Token", csrfToken)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/login after refused password change: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("refused password change altered credentials: status=%d body=%s", resp.StatusCode, body)
	}
}

// memory user repo に直接 disable を書き戻して、その後のフローを観測する。
//
// この拒否の効果は「セッションが使えないまま」なので、応答の種別だけでは足りない。
// 拒否のあとに保護リソースへもう一度入り、それでも通らないことまで読む。新規ログインの
// 側も同じで、401 を書いたうえでセッションを張る実装は応答だけでは見分けられない。
//
//spec:covers REQ-AUTHENTICATION-009, EX-AUTHENTICATION-009-01: 無効なユーザーは新規ログインも既存セッションも拒否される。
func TestDisabledUserLoginAndExistingSessionAreRejected(t *testing.T) {
	t.Parallel()
	srv, repo := newServerWithUserAccess(t)
	defer srv.Close()
	client := browserClient(t)

	// 通常ログインを成立させてセッション cookie を取得。
	resp := startAuthorization(t, client, srv.URL+"/realms/default", "verifier-for-disable-user-test-12345678901234567", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction")
	postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": demoUsername, "password": demoPassword,
	})

	// user を disable。
	user, err := repo.FindBySub(context.Background(), "user_alice")
	if err != nil || user == nil {
		t.Fatalf("seed lookup: user=%v err=%v", user, err)
	}
	now := time.Now().UTC()
	user.Lifecycle.Status = idmdomain.UserStatusDisabled
	user.Lifecycle.StatusChangedAt = &now
	if err := repo.Save(context.Background(), user); err != nil {
		t.Fatalf("disable: %v", err)
	}

	// 既存セッションでの認証必須 API は 401 authentication_required。
	resp, err = client.Get(srv.URL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account after disable: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized ||
		!bytes.Contains(body, []byte(`"type":"urn:idmagic:error:authentication_required"`)) {
		t.Fatalf("post-disable /account: status=%d body=%s", resp.StatusCode, body)
	}

	// 新規ログインも拒否される。
	payload := mustJSONBytes(t, map[string]string{"username": demoUsername, "password": demoPassword})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/realms/default/api/auth/login", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://test")
	req.Header.Set("X-Csrf-Token", transaction.CSRFToken)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/auth/login after disable: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized ||
		!bytes.Contains(body, []byte(`"type":"urn:idmagic:error:invalid_credentials"`)) {
		t.Fatalf("post-disable login: status=%d body=%s", resp.StatusCode, body)
	}

	// 拒否が変えなかったもの: 拒否されたログインはセッションを張っていない。
	// 応答に Set-Cookie が無いことに加え、同じクライアントで保護リソースをもう一度
	// 引いても通らないことまで読む。cookie jar は無効化前のセッションを持ったままなので、
	// これは「既存セッションも使えないまま」の再確認でもある。
	if session := findCookie(resp.Cookies(), authentication.SessionCookie); session != nil {
		t.Fatalf("拒否されたログインがセッション Cookie を発行した: %+v", session)
	}
	resp, err = client.Get(srv.URL + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatalf("GET /api/auth/account after the refused login: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("拒否されたログインのあとに保護リソースが返った: body=%s", body)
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
	clientRepo := oauth2.NewMemoryModule().ClientRepo
	userRepo := idmanagement.NewMemoryModule().UserRepo
	keyStore, _ := testing_keys.NewDefaultTenantKeyStore()
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)
	sessionManager := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()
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
		PasswordHasher:    hasher,
		SessionManager:    sessionManager,
		AuthnResolver:     sessionManager,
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
