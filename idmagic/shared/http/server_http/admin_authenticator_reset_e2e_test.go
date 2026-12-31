package server_http_test

// 管理者による認証器のリセットのあと、OAuth2 の認可要求から始まるログインが、リセットの結果に
// 従って認可を続けることを確かめる。直接のログインに対するリセットの振る舞い (再登録の強制、
// 残った要素での継続、admin でない操作者の拒否) は、Authentication のテストが
// Authentication の経路だけで確かめる。

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signinpolicy"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/ambi/idmagic/idmagic/authentication"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

const (
	resetAdminUsername = "admin-reset"
	resetAdminPassword = "admin-reset-password-1234"
	resetAdminTOTP     = "MFRGGZDFMZTWQ2LKNNWG23TPOB2XI4TJ"
	// bob は TOTP と WebAuthn を両方持つ。一部リセットで残る要素があるのはこの形だけである。
	resetBobUsername = "bob-reset"
	resetBobPassword = "bob-reset-password-1234"
	resetBobTOTP     = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
)

// newServerForAuthenticatorReset seeds a tenant whose default sign-in policy
// already requires MFA (enforcement in the past, admin bypass allowed) and
// two users: "alice" (enrolled with TOTP + recovery codes, the reset target)
// and an admin actor enrolled with their own TOTP so they can authenticate
// through the same MFA-required policy before calling the admin API.

// newServerForAuthenticatorResetWithEvents は同じスタックを建て、発行されたイベントの
// 記録も返す。リセットの具体例の `Then` は 3 種のイベント発行で書かれていて、
// 応答だけを読むテストは、消しはするが記録を残さない実装を通してしまう。
//
// 追加で "bob" を置く。bob は TOTP と WebAuthn の両方を持つ利用者で、一部だけを
// リセットしたときに残る要素があるのはこの形の利用者だけである。
// resetServerOptions は、制御面の運用者の復旧を確かめるために fixture を変える。
// ゼロ値は従来どおりの構成である。
type resetServerOptions struct {
	// aliceRoles は alice のロールである。制御面の運用者を作るのに使う。
	aliceRoles []string
	// noDefaultMFA は、テナントのデフォルトのポリシーを MFA を求めない構成にする。
	noDefaultMFA bool
	// authModule は、認証器と登録の許可の保存結果をテストから読み戻すために指定する。
	authModule *authentication.Module
}

func newServerForAuthenticatorResetWithEvents(t *testing.T, options ...resetServerOptions) (*httptest.Server, *[]spec.DomainEvent) {
	t.Helper()
	var opts resetServerOptions
	if len(options) > 0 {
		opts = options[0]
	}
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()

	clientRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	authModule := pgAuthn(t)
	if opts.authModule != nil {
		authModule = *opts.authModule
	}
	mfaFactorRepo := authModule.MfaFactorRepo
	webAuthnCredentialRepo := authModule.WebAuthnCredentialRepo
	recoveryCodeRepo := authModule.RecoveryCodeRepo
	mfaEnrollmentBypassRepo := authModule.MfaEnrollmentBypassRepo
	passwordHistoryRepo := authModule.PasswordHistoryRepo
	requestStore := oauth2.NewPostgresModule(rows.Isolated(t)).RequestStore
	codeStore := oauth2.NewPostgresModule(rows.Isolated(t)).CodeStore
	defaultSignInPolicyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	hasher := testing_passwords.NewHasher()

	secretHash := oauthdomain.HashClientSecret(demoClientSecret)
	mustSave(t, testing_oauth2.PutClient(context.Background(), clientRepo, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID, ClientID: demoClientID, ClientSecretHash: &secretHash, ClientType: spec.ClientConfidential,
		RedirectURIs:             []string{demoRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile email offline_access",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	}))

	aliceHash, err := hasher.Hash(demoPassword)
	if err != nil {
		t.Fatalf("hash alice password: %v", err)
	}
	aliceEmail := "alice@example.com"
	mustSave(t, testing_put.User(context.Background(), userRepo, &userdomain.User{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("user_alice"), PreferredUsername: demoUsername, PasswordHash: aliceHash,
		Email: &aliceEmail, EmailVerified: true, MfaEnrolled: true, Roles: opts.aliceRoles,
		CreatedAt: now, UpdatedAt: now,
	}))
	aliceTOTPSecret := totpTestSecret
	if err := mfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: rows.ID("user_alice"), Type: spec.MfaFactorTOTP, Secret: &aliceTOTPSecret, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed alice totp: %v", err)
	}
	if err := recoveryCodeRepo.ReplaceAll(ctx, rows.ID("user_alice"), []*recoverydomain.RecoveryCode{
		{UserID: rows.ID("user_alice"), CodeHash: "seeded-recovery-code-hash", GeneratedAt: now},
	}); err != nil {
		t.Fatalf("seed alice recovery codes: %v", err)
	}

	bobHash, err := hasher.Hash(resetBobPassword)
	if err != nil {
		t.Fatalf("hash bob password: %v", err)
	}
	mustSave(t, testing_put.User(context.Background(), userRepo, &userdomain.User{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("user_bob"), PreferredUsername: resetBobUsername, PasswordHash: bobHash,
		MfaEnrolled: true, CreatedAt: now, UpdatedAt: now,
	}))
	bobTOTPSecret := resetBobTOTP
	if err := mfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: rows.ID("user_bob"), Type: spec.MfaFactorTOTP, Secret: &bobTOTPSecret, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed bob totp: %v", err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	if err := webAuthnCredentialRepo.Create(ctx, &webauthndomain.WebAuthnCredential{
		CredentialID: encode([]byte("credential-user_bob")), UserID: rows.ID("user_bob"),
		PublicKey: encode([]byte("public-key")), CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed bob webauthn credential: %v", err)
	}

	adminHash, err := hasher.Hash(resetAdminPassword)
	if err != nil {
		t.Fatalf("hash admin password: %v", err)
	}
	mustSave(t, testing_put.User(context.Background(), userRepo, &userdomain.User{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("user_admin"), PreferredUsername: resetAdminUsername, PasswordHash: adminHash,
		MfaEnrolled: true, Roles: []string{"admin"},
		CreatedAt: now, UpdatedAt: now,
	}))
	adminTOTPSecret := resetAdminTOTP
	if err := mfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: rows.ID("user_admin"), Type: spec.MfaFactorTOTP, Secret: &adminTOTPSecret, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed admin totp: %v", err)
	}

	start := now.Add(-time.Minute)
	grace := 3600
	// noDefaultMFA のときはデフォルトのポリシーを保存しない。ルールのないデフォルトはすべてを許す。
	if !opts.noDefaultMFA {
		if err := testing_signinpolicy.PutDefault(ctx, defaultSignInPolicyRepo, &policydomain.TenantDefaultSignInPolicy{
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
			Rules: []policydomain.SignInRule{{
				RuleID: "default", Name: "Require MFA", Enabled: true,
				RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
				MfaEnrollment: &policydomain.MfaEnrollmentPolicy{
					EnforcementStartAt: &start, GracePeriodSeconds: &grace, AllowAdminBypass: true,
				},
			}},
		}); err != nil {
			t.Fatalf("seed sign-in policy: %v", err)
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
	e := echo.New()
	events := &[]spec.DomainEvent{}
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:          "http://test",
		Emit:            func(event spec.DomainEvent) { *events = append(*events, event) },
		StartupComplete: startupComplete, ShuttingDown: shuttingDown,
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, ConsentRepo: oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo,
			RequestStore: requestStore, CodeStore: codeStore, PARStore: oauth2.NewPostgresModule(rows.Isolated(t)).PARStore,
			RefreshStore: oauth2.NewPostgresModule(rows.Isolated(t)).RefreshStore, DeviceCodeStore: oauth2.NewPostgresModule(rows.Isolated(t)).DeviceCodeStore,
		},
		UserRepo: userRepo,
		Authentication: authentication.Module{
			MfaFactorRepo:           mfaFactorRepo,
			FactorChanges:           pgAuthn(t).FactorChanges,
			WebAuthnCredentialRepo:  webAuthnCredentialRepo,
			RecoveryCodeRepo:        recoveryCodeRepo,
			PasswordHistoryRepo:     passwordHistoryRepo,
			PasswordChanges:         authModule.PasswordChanges,
			PasswordHasher:          hasher,
			SessionManager:          sessionManager,
			AuthnResolver:           sessionManager,
			MfaEnrollmentBypassRepo: mfaEnrollmentBypassRepo,
			TrustedDeviceRepo:       pgAuthn(t).TrustedDeviceRepo,
		},
		KeyStore: keyStore, TokenIssuer: tokenIssuer, TokenIntrospector: tokenIssuer,
		SignInPolicy: signinpolicy.Module{DefaultRepo: defaultSignInPolicyRepo},
	})
	return httptest.NewServer(e), events
}

// loginDirectAdmin performs the "direct admin console" login (no OAuth2
// transaction, return_to only) with password + TOTP, returning the client
// with the resulting authenticated session cookie.
func loginDirectAdmin(t *testing.T, srv *httptest.Server, username, password, totpSecret string) *http.Client {
	t.Helper()
	client := browserClient(t)
	returnTo := "/realms/default/admin/users"
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction?return_to="+returnTo)
	loginResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken, map[string]string{
		"username": username, "password": password, "return_to": returnTo,
	})
	if loginResult["next"] == "" && loginResult["redirect_to"] == returnTo {
		return client
	}
	totpTransaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/transaction?return_to="+returnTo)
	if totpTransaction.Kind != "totp" {
		t.Fatalf("kind=%q, want totp", totpTransaction.Kind)
	}
	code, err := authentication.GenerateTOTP(totpSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	totpResult := postJSON[map[string]string](t, client, srv.URL+"/realms/default/api/auth/totp", totpTransaction.CSRFToken, map[string]string{
		"code": code, "return_to": returnTo,
	})
	if totpResult["redirect_to"] != returnTo {
		t.Fatalf("admin login redirect_to=%q, want %q", totpResult["redirect_to"], returnTo)
	}
	return client
}

// adminCSRFToken fetches a CSRF token usable for the admin API from the
// authenticated session's account context endpoint (unlike
// /api/auth/transaction, this works for a fully authenticated, non-pending
// session with no in-flight OAuth2 transaction).
func adminCSRFToken(t *testing.T, client *http.Client, srv *httptest.Server) string {
	t.Helper()
	account := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, srv.URL+"/realms/default/api/auth/account")
	return account.CSRFToken
}

// 直接のログインの側は、Authentication の
// TestAdminResetUserAuthenticatorsWithoutMfaPolicyAllowsDirectPasswordLogin が確かめる。
//
//spec:covers REQ-AUTHENTICATION-022, EX-AUTHENTICATION-022-03: MFA 不要のポリシーでは、全リセット後の新しい直接ログインと認可処理の両方が pwd だけで成立し、登録の許可が有効なまま残り、登録待ちと許可の消費イベントを発生させないことを固定する。
func TestAdminResetUserAuthenticatorsWithoutMfaPolicyAllowsPasswordLogin(t *testing.T) {
	t.Parallel()
	memory := pgAuthn(t)
	srv, events := newServerForAuthenticatorResetWithEvents(t, resetServerOptions{noDefaultMFA: true, authModule: &memory})
	defer srv.Close()
	base := srv.URL + "/realms/default"
	admin := loginDirectAdmin(t, srv, resetAdminUsername, resetAdminPassword, "")
	reset := postJSON[map[string]any](t, admin, base+"/api/admin/v1/users/"+rows.ID("user_alice")+"/authenticator-reset",
		adminCSRFToken(t, admin, srv), map[string]any{"targets": []string{"totp", "webauthn", "recovery_code"}})
	if reset["mfa_enrolled"] != false || reset["reenrollment_required"] != true || reset["bypass"] == nil {
		t.Fatalf("reset=%+v, want no factors and an issued enrollment bypass", reset)
	}
	assertEmitted(t, events, "AuthenticatorResetCompleted", "MfaEnrollmentBypassIssued")

	// リセット前のセッションでは次回ログインの判断を検査できないので、別のブラウザーを使う。
	alice := browserClient(t)
	resp := startAuthorization(t, alice, base, "verifier-for-reset-without-mfa-1234567890", "reset-state")
	resp.Body.Close()
	transactionURL := base + "/api/auth/transaction"
	transaction := getJSON[authTransaction](t, alice, transactionURL)
	login := postJSON[browserFlow](t, alice, base+"/api/auth/login", transaction.CSRFToken,
		map[string]string{"username": demoUsername, "password": demoPassword})
	if login.Next != "/realms/default/consent" || login.RedirectTo != "" {
		t.Fatalf("login=%+v, want consent without enrollment", login)
	}
	consent := getJSON[authTransaction](t, alice, transactionURL)
	completed := postJSON[browserFlow](t, alice, base+"/api/auth/consent", consent.CSRFToken,
		map[string]string{"action": "allow"})
	redirect, err := url.Parse(completed.RedirectTo)
	if err != nil {
		t.Fatal(err)
	}
	if redirect.Query().Get("code") == "" || redirect.Query().Get("state") != "reset-state" {
		t.Fatalf("redirect=%q, want an authorization code and original state", completed.RedirectTo)
	}
	// アカウント API の成功が、登録待ちではないセッションの成立も観測する。
	session := currentSessionOf(t, alice, base)
	if !slices.Equal(session.AMR, []string{"pwd"}) || session.ACR != "urn:idmagic:acr:pwd" {
		t.Fatalf("session=%+v, want pwd-only authentication", session)
	}
	bypass, err := memory.MfaEnrollmentBypassRepo.FindActive(context.Background(), tenancydomain.DefaultTenantID, rows.ID("user_alice"), time.Now().UTC())
	if err != nil || bypass == nil {
		t.Fatalf("active bypass=%+v err=%v, want the unconsumed enrollment permission", bypass, err)
	}
	for _, event := range *events {
		if event.EventType() == "MfaEnrollmentRequired" || event.EventType() == "MfaEnrollmentBypassConsumed" {
			t.Fatalf("MFA-free login emitted %s", event.EventType())
		}
	}
}
