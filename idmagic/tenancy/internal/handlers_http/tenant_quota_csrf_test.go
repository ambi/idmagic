package handlers_http_test

// 主要ユースケース追跡: REQ-TENANCY-012。
//
// 組み立て地点と同じ Echo の設定とテナントの解決の上に Tenancy の経路を載せ、テナントの
// クォータ更新が Origin と CSRF トークンの検証を通ることを確かめる。経路の登録の側でクォータの
// 経路だけが検査を外れていないかを見るため、ハンドラーを直接構築せずサーバーへ要求を投げる。

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	quotaCsrfIssuer      = "http://idp.test"
	quotaCsrfTargetID    = quotaTestTenantID
	quotaCsrfSeededUsers = 100
	quotaCsrfRequested   = 20000
)

type quotaCsrfServer struct {
	e      *echo.Echo
	quotas *observedQuotaRepository
}

// systemConsoleOperator は、default テナントの system_admin が直近の MFA で認証した
// ログインセッションである。制御面の操作は直近の MFA の認証を求める (REQ-SYSTEM-033)。
func systemConsoleOperator(t *testing.T) (*fakeAuthnResolver, *idmanagement.Module) {
	t.Helper()
	module := idmanagement.NewPostgresModule(rows.DB(t))
	if err := testing_put.User(t.Context(), module.UserRepo, settingsActor(quotaOperatorID, tenancydomain.DefaultTenantID, []string{"system_admin"})); err != nil {
		t.Fatal(err)
	}
	return &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{
		UserID: quotaOperatorID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"},
	}}, &module
}

func quotaCsrfTenants(t *testing.T) tenantports.TenantRepository {
	t.Helper()
	tenants := tenancy.NewPostgresModule(rows.DB(t)).TenantRepo
	target := activeTenant(quotaCsrfTargetID, "Acme")
	target.Realm = quotaTestTenant
	for _, tenant := range []*tenancydomain.Tenant{
		activeTenant(tenancydomain.DefaultTenantID, "Default"),
		target,
	} {
		if err := testing_tenant.Put(t.Context(), tenants, tenant); err != nil {
			t.Fatal(err)
		}
	}
	return tenants
}

func newQuotaCsrfServer(t *testing.T) *quotaCsrfServer {
	t.Helper()
	tenants := quotaCsrfTenants(t)
	quotas := &observedQuotaRepository{QuotaRepository: tenancy.NewQuotaRepository(rows.DB(t))}
	seeded := quotaCsrfSeededUsers
	if err := quotas.QuotaRepository.SetQuota(t.Context(), quotaCsrfTargetID, &tenancydomain.TenantQuota{Users: &seeded}); err != nil {
		t.Fatal(err)
	}
	resolver, users := systemConsoleOperator(t)
	e := newTenancyServer(tenancyServer{
		Module:        tenancy.Module{TenantRepo: tenants, QuotaRepo: quotas},
		UserRepo:      users.UserRepo,
		AuthnResolver: resolver,
	})
	return &quotaCsrfServer{e: e, quotas: quotas}
}

func (s *quotaCsrfServer) updateQuota(mutate func(*http.Request)) *httptest.ResponseRecorder {
	body := strings.NewReader(`{"users":` + strconv.Itoa(quotaCsrfRequested) + `}`)
	req := httptest.NewRequest(
		http.MethodPut,
		"/realms/"+tenancydomain.DefaultRealm+"/api/admin/v1/tenants/"+quotaTestTenant+"/quota",
		body,
	)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

// storedUsers は保存済みのユーザー上限を返す。上限が未設定なら -1 を返す。
func (s *quotaCsrfServer) storedUsers(t *testing.T) int {
	t.Helper()
	quota, err := s.quotas.GetQuota(t.Context(), quotaCsrfTargetID)
	if err != nil {
		t.Fatal(err)
	}
	if quota == nil || quota.Users == nil {
		return -1
	}
	return *quota.Users
}

func withSystemConsoleCSRF(token string) func(*http.Request) {
	return func(req *http.Request) {
		req.Header.Set("Origin", quotaCsrfIssuer)
		req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: token})
		req.Header.Set(support.CSRFHeader, token)
	}
}

// だけでは、そのクォータ変更が管理 UI から出たことを証明できない。Origin または
// CSRF トークンの検証に失敗した要求は 403 で拒否され、保存ポートは呼ばれず、
// 保存済みのクォータも利用量も変わらない。
//
//spec:covers REQ-TENANCY-012 / REQ-PLATFORM-004 / EX-PLATFORM-004-01 / EX-PLATFORM-004-02: セッション Cookie
func TestUpdateTenantQuotaRejectsCookieSessionWithoutCSRF(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		mutate     func(*http.Request)
	}{
		{name: "invalid origin", code: "invalid_origin"},
		{name: "missing csrf token", code: "csrf_failed", mutate: func(req *http.Request) {
			req.Header.Set("Origin", quotaCsrfIssuer)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newQuotaCsrfServer(t)
			rec := srv.updateQuota(tc.mutate)

			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"type":"urn:idmagic:error:`+tc.code+`"`) {
				t.Errorf("status = %d, want %d with %s; body = %s", rec.Code, http.StatusForbidden, tc.code, rec.Body.String())
			}
			if calls := srv.quotas.setQuotaCalls.Load(); calls != 0 {
				t.Errorf("QuotaRepo.SetQuota calls = %d, want 0", calls)
			}
			if users := srv.storedUsers(t); users != quotaCsrfSeededUsers {
				t.Errorf("stored quota.users = %d, want %d (the refusal changed stored state)", users, quotaCsrfSeededUsers)
			}
			usage, err := srv.quotas.GetUsage(t.Context(), quotaCsrfTargetID)
			if err != nil {
				t.Fatal(err)
			}
			if usage.Users != 0 {
				t.Errorf("usage.users = %d, want 0 (the refusal changed recorded usage)", usage.Users)
			}
		})
	}
}

// システムコンソールのセッションは、これまでどおりクォータ上限を変更できる。
//
//spec:covers REQ-TENANCY-012, EX-TENANCY-012-01: 正しい Origin と double-submit された CSRF トークンを持つ
func TestUpdateTenantQuotaAcceptsSystemConsoleSessionWithCSRF(t *testing.T) {
	srv := newQuotaCsrfServer(t)

	rec := srv.updateQuota(withSystemConsoleCSRF("console-token"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if users := srv.storedUsers(t); users != quotaCsrfRequested {
		t.Errorf("stored quota.users = %d, want %d", users, quotaCsrfRequested)
	}
}

// Tenancy が登録する状態変更ルートの棚卸しを、散文ではなくテストとして固定する。
// どのルートも周囲資格情報の要求を副作用より前に拒否するので、保存先をテナントのほかに
// 与えないサーバーでも 403 が返る。新しい状態変更ルートを検査なしで足すと、この表に追加した
// 時点で落ちる。属性スキーマの経路は IdManagement が登録するので、IdManagement のテストが
// 同じ棚卸しを持つ。
func TestTenancyStateChangingAdminRoutesVerifyBrowserRequests(t *testing.T) {
	tenants := quotaCsrfTenants(t)
	resolver, users := systemConsoleOperator(t)
	e := newTenancyServer(tenancyServer{
		Module:        tenancy.Module{TenantRepo: tenants},
		UserRepo:      users.UserRepo,
		AuthnResolver: resolver,
	})
	beforeTenants, err := tenants.FindAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	const prefix = "/realms/" + tenancydomain.DefaultRealm
	for _, route := range []struct{ method, path string }{
		{http.MethodPatch, prefix + "/api/admin/v1/settings"},
		{http.MethodPatch, prefix + "/api/admin/v1/tenant/branding"},
		{http.MethodPost, prefix + "/api/admin/v1/tenant/branding/assets/logo"},
		{http.MethodDelete, prefix + "/api/admin/v1/tenant/branding/assets/logo"},
		{http.MethodPut, prefix + "/api/admin/v1/tenant/notification-templates/password_reset/ja"},
		{http.MethodDelete, prefix + "/api/admin/v1/tenant/notification-templates/password_reset/ja"},
		{http.MethodPost, prefix + "/api/admin/v1/tenant/notification-templates/password_reset/ja/preview"},
		{http.MethodPost, prefix + "/api/admin/v1/tenant/notification-templates/password_reset/ja/test"},
		{http.MethodPost, prefix + "/api/admin/v1/tenants"},
		{http.MethodPatch, prefix + "/api/admin/v1/tenants/" + quotaTestTenant},
		{http.MethodPut, prefix + "/api/admin/v1/tenants/" + quotaTestTenant + "/endpoint-style"},
		{http.MethodPost, prefix + "/api/admin/v1/tenants/" + quotaTestTenant + "/disable"},
		{http.MethodPost, prefix + "/api/admin/v1/tenants/" + quotaTestTenant + "/enable"},
		{http.MethodPut, prefix + "/api/admin/v1/tenants/" + quotaTestTenant + "/quota"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, strings.NewReader("{}"))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
			}
			assertTenantsUnchanged(t, tenants, beforeTenants)
		})
	}
}

func assertTenantsUnchanged(t *testing.T, tenants tenantports.TenantRepository, before []*tenancydomain.Tenant) {
	t.Helper()
	after, err := tenants.FindAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("refused route changed tenants: before=%#v after=%#v", before, after)
	}
}
