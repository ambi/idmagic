package handlers_http_test

// idmagic/authentication/handlers_http が直接所有するハンドラ
// (account context / security / signin_activity / admin signin_activity)
// の正常系・未認証系をカバーする。パッケージ内の他ハンドラは各自の feature
// handlers_http (mfa/webauthn/session/...) が個別にテストする。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/signinpolicy"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	"github.com/ambi/idmagic/idmagic/audit"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	recoverypg "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/db_postgres"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	totppg "github.com/ambi/idmagic/idmagic/authentication/internal/totp/db_postgres"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	webauthnpg "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/db_postgres"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

type accountHandlerFixture struct {
	e        *echo.Echo
	users    userports.UserRepository
	factors  *totppg.MfaFactorRepository
	audit    auditports.AuditEventRepository
	webauthn *webauthnpg.WebAuthnCredentialRepository
	recovery *recoverypg.RecoveryCodeRepository
	policies policyports.DefaultSignInPolicyRepository
}

func newAccountHandlerFixture(t *testing.T) *accountHandlerFixture {
	t.Helper()
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	factors := pgstore.NewMfaFactorRepository(t)
	auditStore := audit.NewPostgresModule(pgstore.DB(t)).AuditEventRepo
	webauthnRepo := pgstore.NewWebAuthnCredentialRepository(t)
	recoveryRepo := pgstore.NewRecoveryCodeRepository(t)
	policies := signinpolicy.NewPostgresModule(pgstore.DB(t)).DefaultRepo

	e := newModuleServer(&testing_server.Server{
		Module: authentication.Module{
			AuthnResolver:          authusecases.DemoHeaderResolver{},
			MfaFactorRepo:          factors,
			WebAuthnCredentialRepo: webauthnRepo,
			RecoveryCodeRepo:       recoveryRepo,
		},
		Routes: authentication.RouteDeps{
			UserRepo:                users,
			AuditEventRepo:          auditStore,
			DefaultSignInPolicyRepo: policies,
		},
	})
	return &accountHandlerFixture{
		e: e, users: users, factors: factors, audit: auditStore,
		webauthn: webauthnRepo, recovery: recoveryRepo, policies: policies,
	}
}

func (f *accountHandlerFixture) seedUser(t *testing.T, sub string, roles ...string) {
	t.Helper()
	now := time.Now().UTC()
	user := &userdomain.User{
		ID: pgstore.ID(sub), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: sub,
		PasswordHash: "unused", Roles: roles,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_put.User(t.Context(), f.users, user); err != nil {
		t.Fatal(err)
	}
}

func (f *accountHandlerFixture) request(path, sub string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, defaultRealmPath(path), http.NoBody)
	if sub != "" {
		request.Header.Set("X-Demo-Sub", pgstore.ID(sub))
	}
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func TestHandleAccountContextRequiresAuthentication(t *testing.T) {
	f := newAccountHandlerFixture(t)
	resp := f.request("/api/auth/account", "")
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestHandleAccountContextReturnsProfileAndCSRFCookie(t *testing.T) {
	f := newAccountHandlerFixture(t)
	f.seedUser(t, "alice", "admin")
	resp := f.request("/api/auth/account", "alice")
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	if len(resp.Result().Cookies()) == 0 {
		t.Fatal("expected a CSRF cookie to be issued")
	}
	body := resp.Body.String()
	if !strings.Contains(body, `"preferred_username":"alice"`) || !strings.Contains(body, `"admin"`) {
		t.Fatalf("unexpected body=%s", body)
	}
}

// 同じ表示名の二つのテナントを、パス方式とサブドメイン方式で開く。
//
//verify:operation GetAccountContext: 要求を解決したテナントの表示名と realm を、パス方式とサブドメイン方式の両方で返す。
func TestHandleAccountContextReturnsTheResolvedTenant(t *testing.T) {
	db := pgstore.DB(t)
	tenants := tenancy.NewPostgresModule(db).TenantRepo
	users := idmanagement.NewPostgresModule(db).UserRepo
	now := time.Now().UTC()
	e := newModuleServer(&testing_server.Server{
		TenantBaseDomain: "idp.test",
		TenantRepo:       tenants,
		Module:           authentication.Module{AuthnResolver: authusecases.DemoHeaderResolver{}},
		Routes:           authentication.RouteDeps{UserRepo: users},
	})
	for _, tc := range []struct {
		realm, url string
		style      tenancydomain.TenantEndpointStyle
	}{
		{"header-path", "http://idp.test/realms/header-path/api/auth/account", tenancydomain.TenantEndpointStylePath},
		{"header-host", "http://header-host.idp.test/api/auth/account", tenancydomain.TenantEndpointStyleSubdomain},
	} {
		tenant := &tenancydomain.Tenant{
			ID: pgstore.ID(tc.realm), Realm: tc.realm, DisplayName: "Shared name",
			Status: tenancydomain.TenantStatusActive, EndpointStyle: tc.style, CreatedAt: now, UpdatedAt: now,
		}
		if err := testing_tenant.Put(t.Context(), tenants, tenant); err != nil {
			t.Fatal(err)
		}
		sub := pgstore.ID("admin-of-" + tc.realm)
		if err := testing_put.User(t.Context(), users, &userdomain.User{
			ID: sub, TenantID: tenant.ID, PreferredUsername: "admin", PasswordHash: "unused", Roles: []string{"admin"},
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodGet, tc.url, http.NoBody)
		request.Header.Set("X-Demo-Sub", sub)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, request)
		var body struct {
			Realm             string `json:"realm"`
			TenantDisplayName string `json:"tenant_display_name"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s err=%v", tc.realm, response.Code, response.Body.String(), err)
		}
		if body.Realm != tc.realm || body.TenantDisplayName != "Shared name" {
			t.Errorf("%s: realm=%q tenant_display_name=%q", tc.realm, body.Realm, body.TenantDisplayName)
		}
	}
}

func TestHandleGetAccountSecurityRequiresAuthentication(t *testing.T) {
	f := newAccountHandlerFixture(t)
	resp := f.request("/api/account/v1/security", "")
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestHandleGetAccountSecurityReturnsEnrolledFactors(t *testing.T) {
	f := newAccountHandlerFixture(t)
	f.seedUser(t, "alice")
	now := time.Now().UTC()
	secret := "JBSWY3DPEHPK3PXP"
	if err := f.factors.Create(testing_tenant.Default(t.Context()), &totpdomain.MfaFactor{
		UserID: pgstore.ID("alice"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.webauthn.Create(testing_tenant.Default(t.Context()), &webauthndomain.WebAuthnCredential{
		CredentialID: "cred-1", UserID: pgstore.ID("alice"), PublicKey: "pub", Transports: []string{"usb"}, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	consumedAt := now.Add(-time.Hour)
	if err := f.recovery.ReplaceAll(context.Background(), pgstore.ID("alice"), []*recoverydomain.RecoveryCode{
		{UserID: pgstore.ID("alice"), CodeHash: "hash-1", GeneratedAt: now},
		{UserID: pgstore.ID("alice"), CodeHash: "hash-2", GeneratedAt: now, ConsumedAt: &consumedAt},
	}); err != nil {
		t.Fatal(err)
	}
	resp := f.request("/api/account/v1/security", "alice")
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	body := resp.Body.String()
	if !strings.Contains(body, `"totp_enrolled":true`) {
		t.Fatalf("expected totp_enrolled=true, got body=%s", body)
	}
	if !strings.Contains(body, `"cred-1"`) {
		t.Fatalf("expected webauthn credential in body=%s", body)
	}
	if !strings.Contains(body, `"total":2`) || !strings.Contains(body, `"remaining":1`) {
		t.Fatalf("expected recovery code counts total=2 remaining=1, got body=%s", body)
	}
}

//spec:covers REQ-AUTHENTICATION-019, EX-AUTHENTICATION-019-01: 強制開始前のテナントデフォルトポリシーの開始日時を、認証要素が未登録の利用者にだけ返すこと
func TestHandleGetAccountSecurityAnnouncesUpcomingMfaEnforcement(t *testing.T) {
	f := newAccountHandlerFixture(t)
	f.seedUser(t, "alice")
	f.seedUser(t, "bob")
	f.seedUser(t, "carol")
	now := time.Now().UTC()
	start := now.Add(72 * time.Hour).Truncate(time.Second)
	grace := 3600
	if err := testing_signinpolicy.PutDefault(context.Background(), f.policies, &policydomain.TenantDefaultSignInPolicy{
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
	secret := "JBSWY3DPEHPK3PXP"
	if err := f.factors.Create(testing_tenant.Default(t.Context()), &totpdomain.MfaFactor{
		UserID: pgstore.ID("bob"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.webauthn.Create(testing_tenant.Default(t.Context()), &webauthndomain.WebAuthnCredential{
		CredentialID: "carol-key", UserID: pgstore.ID("carol"), PublicKey: "pub", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	enforcementStart := func(sub string) *time.Time {
		t.Helper()
		resp := f.request("/api/account/v1/security", sub)
		if resp.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", sub, resp.Code, resp.Body.String())
		}
		var body struct {
			MfaEnforcementStartAt *time.Time `json:"mfa_enforcement_start_at"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.MfaEnforcementStartAt
	}
	if got := enforcementStart("alice"); got == nil || !got.Equal(start) {
		t.Fatalf("未登録の利用者への強制開始日時 = %v, want %v", got, start)
	}
	if got := enforcementStart("bob"); got != nil {
		t.Fatalf("TOTP を登録済みの利用者へ強制開始日時 %v を返した", got)
	}
	if got := enforcementStart("carol"); got != nil {
		t.Fatalf("パスキーを登録済みの利用者へ強制開始日時 %v を返した", got)
	}
}

func (f *accountHandlerFixture) seedSignIn(t *testing.T, sub string, amr []string, at time.Time) {
	t.Helper()
	event := &authdomain.UserAuthenticated{At: at, TenantID: tenancydomain.DefaultTenantID, UserID: sub, AMR: amr}
	amrAny := make([]any, len(amr))
	for i, v := range amr {
		amrAny[i] = v
	}
	if err := f.audit.Append(context.Background(), &auditports.AuditEventRecord{
		ID: pgstore.ID(sub + "-" + at.Format(time.RFC3339Nano)), TenantID: tenancydomain.DefaultTenantID,
		Type: event.EventType(), OccurredAt: at,
		Payload: map[string]any{"userId": pgstore.ID(sub), "amr": amrAny},
	}); err != nil {
		t.Fatal(err)
	}
}

//verify:operation ListMySignInActivity: 200 の JSON 応答に本人の sign-in event が含まれること
func TestHandleListSignInActivityReturnsSeededEvent(t *testing.T) {
	f := newAccountHandlerFixture(t)
	f.seedUser(t, "alice")
	f.seedSignIn(t, "alice", []string{"pwd"}, time.Now().UTC())
	resp := f.request("/api/account/v1/signin-activity", "alice")
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	body := authContractJSON(t, resp, http.StatusOK)
	activities, ok := body["activities"].([]any)
	if !ok || len(activities) != 1 {
		t.Fatalf("activities=%v", body)
	}
	activity := activities[0].(map[string]any)
	authContractTime(t, activity, "occurred_at")
	amr, ok := activity["amr"].([]any)
	if !ok || len(amr) != 1 || amr[0] != "pwd" {
		t.Fatalf("activity=%v", activity)
	}
}

func TestHandleGetUserSignInActivityRequiresAdmin(t *testing.T) {
	f := newAccountHandlerFixture(t)
	f.seedUser(t, "alice")
	resp := f.request("/api/admin/v1/users/"+pgstore.ID("alice")+"/signin-activity", "alice")
	if resp.Code == http.StatusOK {
		t.Fatalf("expected non-admin caller to be rejected, status=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestHandleGetUserSignInActivitySucceedsForAdmin(t *testing.T) {
	f := newAccountHandlerFixture(t)
	f.seedUser(t, "alice")
	f.seedUser(t, "admin", "admin")
	f.seedSignIn(t, "alice", []string{"pwd", "otp"}, time.Now().UTC())
	resp := f.request("/api/admin/v1/users/"+pgstore.ID("alice")+"/signin-activity", "admin")
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), `"otp"`) {
		t.Fatalf("expected amr=otp in body=%s", resp.Body.String())
	}
}
