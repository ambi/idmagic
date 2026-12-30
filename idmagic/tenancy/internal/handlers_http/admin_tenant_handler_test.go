package handlers_http_test

// 主要ユースケース追跡: REQ-TENANCY-012。
//
// 制御面のテナント CRUD アダプタそのものの境界で、クォータ更新が
// Origin と CSRF トークンの検証を副作用より前に通すことを確かめる。
// サーバー合成やテナント解決ミドルウェアは挟まず、
// RegisterControlPlaneRoutes が組み立てる経路だけを対象にする。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenancyhttp "github.com/ambi/idmagic/idmagic/tenancy/internal/handlers_http"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

const (
	quotaTestIssuer   = "http://idp.test"
	quotaTestTenant   = "acme"
	quotaTestTenantID = "00000000-0000-4000-8000-000000000467"
	quotaOperatorID   = "00000000-0000-4000-8000-000000000468"
	// quotaTestSeededUsers は要求より前に保存されているユーザー上限。拒否された要求が
	// これを書き換えていないことを、応答コードとは別に確かめるための基準値である。
	quotaTestSeededUsers = 100
	quotaTestRequested   = 20000
)

// observedQuotaRepository は SetQuota の呼び出し回数を数える。403 を書いた後に保存へ
// 進む誤実装は応答からは見えないため、ポートの呼び出しそのものを観測する。
type observedQuotaRepository struct {
	tenantports.QuotaRepository
	setQuotaCalls atomic.Int32
}

func (r *observedQuotaRepository) SetQuota(ctx context.Context, tenantID string, quota *tenancydomain.TenantQuota) error {
	r.setQuotaCalls.Add(1)
	return r.QuotaRepository.SetQuota(ctx, tenantID, quota)
}

// staticIntrospector は Bearer / DPoP の資格情報を周囲資格情報ではない経路として
// 通すための最小の内省結果を返す。DPoP の送信者束縛は付けないので、この経路は
// Authorization ヘッダーの扱いだけを検証する。
type staticIntrospector struct {
	sub   string
	scope string
}

func (i staticIntrospector) IntrospectAccessToken(context.Context, string) (*oauthports.IntrospectionResult, error) {
	return &oauthports.IntrospectionResult{
		Active: true, Sub: i.sub, Scope: i.scope, Iat: time.Now().UTC().Unix(),
		// 制御面の操作は直近の MFA の認証を求める (REQ-SYSTEM-033)。
		AuthTime: time.Now().UTC().Unix(), AMR: []string{"pwd", "otp"},
	}, nil
}

type quotaTestServer struct {
	e      *echo.Echo
	quotas *observedQuotaRepository
	authn  *support.Authenticator
}

func newQuotaControlPlaneServer(t *testing.T) *quotaTestServer {
	t.Helper()
	now := time.Now().UTC()

	db := rows.DB(t)
	module := tenancy.NewPostgresModule(db)
	tenantRepo := module.TenantRepo
	for _, tenant := range []*tenancydomain.Tenant{
		{
			ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
			Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: quotaTestTenantID, Realm: quotaTestTenant, DisplayName: "Acme",
			Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := testing_tenant.Put(testing_tenant.Default(context.Background()), tenantRepo, tenant); err != nil {
			t.Fatal(err)
		}
	}

	userRepo := idmanagement.NewPostgresModule(db).UserRepo
	actor := &userdomain.User{
		ID: quotaOperatorID, PreferredUsername: "ops", TenantID: tenancydomain.DefaultTenantID,
		Roles: []string{"system_admin"}, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_put.User(t.Context(), userRepo, actor); err != nil {
		t.Fatal(err)
	}

	quotas := &observedQuotaRepository{QuotaRepository: module.QuotaRepo}
	seeded := quotaTestSeededUsers
	if err := quotas.QuotaRepository.SetQuota(testing_tenant.Default(context.Background()), quotaTestTenantID, &tenancydomain.TenantQuota{Users: &seeded}); err != nil {
		t.Fatal(err)
	}

	authn := &support.Authenticator{
		Principals: idmanagement.Module{UserRepo: userRepo}.Principals(),
		Sessions: authentication.Module{AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{
			UserID: actor.ID, AuthTime: now.Unix(), AMR: []string{"pwd", "otp"},
		}}}.SessionAuthentications(),
		Privileged:   authentication.Module{}.PrivilegedAuthentications(),
		AccessTokens: oauth2.Module{TokenIntrospector: staticIntrospector{sub: actor.ID, scope: "idmagic.admin"}}.ResourceAccessTokens(nil, nil, nil, nil, nil),
	}
	e := echo.New()
	tenancyhttp.RegisterControlPlaneRoutes(e.Group("", testing_tenant.ResolveDefault), tenancyhttp.Deps{
		Issuer: quotaTestIssuer, Contract: spec.CurrentRuntimeContract(),
		Authenticator:         authn,
		TenantRepo:            tenantRepo,
		TestNotificationActor: testNotificationActors(userRepo),
		QuotaRepo:             quotas,
	})
	return &quotaTestServer{e: e, quotas: quotas, authn: authn}
}

//verify:operation UpdateTenantQuota: 認証なしの 401 と scope 不足の 403 Problem Details、およびクォータを保存しないこと
func TestUpdateTenantQuotaHTTPContractRefusesAuthenticationAndScope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scope  string
		status int
		code   string
	}{
		{name: "no session", status: http.StatusUnauthorized, code: "authentication_required"},
		{name: "account scope", scope: "idmagic.account", status: http.StatusForbidden, code: "insufficient_scope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newQuotaControlPlaneServer(t)
			srv.authn.Sessions = authentication.Module{AuthnResolver: &fakeAuthnResolver{}}.SessionAuthentications()
			srv.authn.AccessTokens = oauth2.Module{TokenIntrospector: staticIntrospector{sub: quotaOperatorID, scope: tc.scope}}.ResourceAccessTokens(nil, nil, nil, nil, nil)
			rec := srv.updateQuota(func(req *http.Request) {
				withBrowserCredentials(quotaTestIssuer, "token", "token")(req)
				if tc.scope != "" {
					req.Header.Set("Authorization", "Bearer access-token")
				}
			})
			assertTenancyProblem(t, rec, tc.status, tc.code)
			if tc.scope != "" && !strings.Contains(rec.Header().Get("WWW-Authenticate"), "insufficient_scope") {
				t.Fatalf("missing scope challenge: %v", rec.Header())
			}
			if srv.quotas.setQuotaCalls.Load() != 0 || srv.storedUsers(t) != quotaTestSeededUsers {
				t.Fatal("authentication refusal changed the stored quota")
			}
		})
	}
}

func (s *quotaTestServer) updateQuota(mutate func(*http.Request)) *httptest.ResponseRecorder {
	return s.putQuotaBody(`{"users":`+strconv.Itoa(quotaTestRequested)+`}`, mutate)
}

func (s *quotaTestServer) putQuotaBody(body string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/api/admin/v1/tenants/"+quotaTestTenant+"/quota", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

// storedUsers は保存済みのユーザー上限を返す。上限が未設定なら -1 を返す。
func (s *quotaTestServer) storedUsers(t *testing.T) int {
	t.Helper()
	quota, err := s.quotas.GetQuota(t.Context(), quotaTestTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if quota == nil || quota.Users == nil {
		return -1
	}
	return *quota.Users
}

func withBrowserCredentials(origin, cookie, header string) func(*http.Request) {
	return func(req *http.Request) {
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: cookie})
		}
		if header != "" {
			req.Header.Set(support.CSRFHeader, header)
		}
	}
}

// 呼ぶ場合は Origin と CSRF トークンの一致を要求する。拒否は応答コードだけでなく、
// 保存ポートが呼ばれないことと保存済みの値が変わらないことまでを含む。
//
//spec:covers REQ-TENANCY-012: クォータ上限の変更は制御面の状態変更であり、Cookie セッションから
func TestUpdateTenantQuotaRefusesCookieSessionWithoutCSRF(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request func(*http.Request)
	}{
		{name: "no origin and no token", request: nil},
		{name: "mismatched origin", request: withBrowserCredentials("http://evil.test", "token", "token")},
		{name: "missing csrf cookie", request: withBrowserCredentials(quotaTestIssuer, "", "token")},
		{name: "missing csrf header", request: withBrowserCredentials(quotaTestIssuer, "token", "")},
		{name: "cookie and header disagree", request: withBrowserCredentials(quotaTestIssuer, "token-a", "token-b")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newQuotaControlPlaneServer(t)

			rec := srv.updateQuota(tc.request)

			if rec.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
			}
			if calls := srv.quotas.setQuotaCalls.Load(); calls != 0 {
				t.Errorf("QuotaRepo.SetQuota calls = %d, want 0", calls)
			}
			if users := srv.storedUsers(t); users != quotaTestSeededUsers {
				t.Errorf("stored quota.users = %d, want %d (the refusal changed stored state)", users, quotaTestSeededUsers)
			}
		})
	}
}

// 400 ではなく CSRF の 403 が返ることで、周囲資格情報を持たない呼び出し元が本文の
// 妥当性を観測できないことを固定する。検査を本文デコードの後ろへ移す実装は、
// 副作用を防いだままこの区別だけを失うため、状態の観測だけでは検出できない。
//
//spec:covers REQ-TENANCY-012: 拒否検査はリクエストボディのデコードより前に立つ。壊れた本文を送っても
func TestUpdateTenantQuotaRefusesBeforeDecodingTheBody(t *testing.T) {
	srv := newQuotaControlPlaneServer(t)

	rec := srv.putQuotaBody(`{"users":`, nil)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid_origin") {
		t.Errorf("body = %s, want the origin refusal rather than a body-validation refusal", rec.Body.String())
	}
}

// システムコンソールの要求は、これまでどおりクォータ上限を変更できる。
//
//spec:covers REQ-TENANCY-012: 正しい Origin と double-submit された CSRF トークンを伴う
func TestUpdateTenantQuotaAcceptsMatchingOriginAndCSRFToken(t *testing.T) {
	srv := newQuotaControlPlaneServer(t)

	rec := srv.updateQuota(withBrowserCredentials(quotaTestIssuer, "token-match", "token-match"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if users := srv.storedUsers(t); users != quotaTestRequested {
		t.Errorf("stored quota.users = %d, want %d", users, quotaTestRequested)
	}
}

// 周囲資格情報ではないため、Cookie の CSRF 検査の対象外である。自動化から
// クォータを更新する経路をこの変更で塞がないことを固定する。
//
//spec:covers REQ-TENANCY-012: Authorization ヘッダーで渡す Bearer と DPoP の資格情報は
func TestUpdateTenantQuotaAcceptsNonAmbientCredentials(t *testing.T) {
	for _, scheme := range []string{"Bearer", "DPoP"} {
		t.Run(scheme, func(t *testing.T) {
			srv := newQuotaControlPlaneServer(t)

			rec := srv.updateQuota(func(req *http.Request) {
				req.Header.Set("Authorization", scheme+" access-token")
			})

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
			}
			if users := srv.storedUsers(t); users != quotaTestRequested {
				t.Errorf("stored quota.users = %d, want %d", users, quotaTestRequested)
			}
		})
	}
}
