package handlers_http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// dataKeyServer は、DataKeys の経路だけを組み立てる入力である。
//
// DataKeys 以外のモジュールは組み立てない。主体は IdManagement のPostgreSQL の保存先から、ログイン
// セッションは AuthnResolver から引く。API アクセストークンのスコープを観測するテストは Identities を
// 渡す。
type dataKeyServer struct {
	Module     datakeys.Module
	TenantRepo tenantports.TenantRepository
	// UserRepo は主体と有効ロールの引き当てに使う。
	UserRepo userports.UserRepository
	// AuthnResolver は、管理 API の要求を認証するログインセッションである。
	AuthnResolver authdomain.AuthenticationContextResolver
	// Identities を渡すと、主体と API アクセストークンをこの代役から引く。
	Identities *testing_http.Identities
	// Emit は発行されたイベントの送り先である。nil なら捨てる。
	Emit func(spec.DomainEvent)
	// Jobs は再暗号化のジョブの投入先である。
	Jobs jobsports.Enqueuer
}

// newDataKeyServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、DataKeys の経路だけを
// 載せたサーバーを返す。
func newDataKeyServer(s dataKeyServer) *echo.Echo {
	deps := support.Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),
		Emit: s.Emit,
	}
	if deps.Emit == nil {
		deps.Emit = func(spec.DomainEvent) {}
	}
	sessions := authentication.Module{AuthnResolver: s.AuthnResolver}
	authenticator := &support.Authenticator{
		Sessions:   sessions.SessionAuthentications(),
		Privileged: sessions.PrivilegedAuthentications(),
	}
	if s.UserRepo != nil {
		authenticator.Principals = idmanagement.Module{UserRepo: s.UserRepo}.Principals()
	}
	if s.Identities != nil {
		authenticator.AccessTokens = s.Identities
		authenticator.ApiTokens = s.Identities
		authenticator.Principals = s.Identities
	}
	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterRoutes(g, datakeys.RouteDeps{Deps: deps, Authenticator: authenticator, TenantRepo: s.TenantRepo, Jobs: s.Jobs})
	})
}

func keyAdminUser(sub, tenantID string, roles []string) *userdomain.User {
	now := time.Now().UTC()
	return &userdomain.User{
		ID: rows.ID(sub), PreferredUsername: sub, TenantID: tenantID, Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

func getAdminKeys(e *echo.Echo, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, defaultRealmPath(path), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func defaultRealmPath(path string) string {
	if strings.HasPrefix(path, "/realms/") {
		return path
	}
	return "/realms/default" + path
}

// newSingleTenantRepo は、"acme" テナントだけを一覧に返し、default テナントも解決できる保存先である。
// 健全性の一覧が DEK を持つテナントだけを報告することを確かめるために、一覧から default を外す。
// acmeID は realm が acme のテナントの ID である。
var acmeID = rows.ID("acme")

func newSingleTenantRepo() *singleTenantRepo {
	now := time.Now().UTC()
	return &singleTenantRepo{tenant: &tenancydomain.Tenant{
		ID: acmeID, Realm: "acme", Status: tenancydomain.TenantStatusActive, CreatedAt: now,
	}}
}

type singleTenantRepo struct {
	tenant *tenancydomain.Tenant
}

func (r *singleTenantRepo) FindByID(_ context.Context, id string) (*tenancydomain.Tenant, error) {
	if r.tenant.ID == id {
		return r.tenant, nil
	}
	if id == tenancydomain.DefaultTenantID {
		return &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive}, nil
	}
	return nil, nil //nolint:nilnil // 見つからないテナントを表す。
}

func (r *singleTenantRepo) FindByRealm(_ context.Context, realm string) (*tenancydomain.Tenant, error) {
	if r.tenant.Realm == realm {
		return r.tenant, nil
	}
	if realm == tenancydomain.DefaultRealm {
		return &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive}, nil
	}
	return nil, nil //nolint:nilnil // 見つからないテナントを表す。
}

func (r *singleTenantRepo) FindAll(_ context.Context) ([]*tenancydomain.Tenant, error) {
	return []*tenancydomain.Tenant{r.tenant}, nil
}

func (r *singleTenantRepo) ListPage(ctx context.Context, page tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	all, err := r.FindAll(ctx)
	return tenantports.PageTenants(all, page), err
}

func (r *singleTenantRepo) Create(_ context.Context, _ *tenancydomain.Tenant) error { return nil }

func (r *singleTenantRepo) Update(context.Context, string, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	panic("unexpected mutation in read-only tenant fixture")
}

func (r *singleTenantRepo) Delete(_ context.Context, _ string) error { return nil }

func (r *singleTenantRepo) Discard(context.Context, string) error { return nil }

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(_ context.Context, _ authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}
