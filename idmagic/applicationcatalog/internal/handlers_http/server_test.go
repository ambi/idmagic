package handlers_http_test

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/applicationcatalog"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/saml"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/wsfederation"
)

// catalogServer は、ApplicationCatalog の経路だけを組み立てる入力である。
//
// ApplicationCatalog は Application と各プロトコルの管理を編成するので、Application、
// SignInPolicy、OAuth2、SAML、WS-Federation、IdManagement の保存先と管理の操作を、それぞれの
// モジュールの PostgreSQL の実装から作って渡す。それらのモジュールの経路は組み立てない。カタログで発行した
// クライアントのシークレットでトークンエンドポイントの認証が通ることのように、ほかのモジュールの経路と
// 結線した振る舞いは組み立て地点のテストが確かめる。
type catalogServer struct {
	support.Deps

	// TenantRepo はテナントの解決に使う。nil なら default テナントだけを持つ保存先を使う。
	TenantRepo   tenantports.TenantRepository
	Application  application.Module
	SignInPolicy signinpolicy.Module
	OAuth2       oauth2.Module
	Saml         saml.Module
	WsFederation wsfederation.Module
	IdManagement idmanagement.Module
	// QuotaRepo はテナントのハードクォータである。nil なら強制しない。
	QuotaRepo tenantports.QuotaRepository
	// Identities を渡すと、主体とアクセストークンをこの代役から引く。API アクセストークンの
	// スコープを観測するテストが使う。nil なら X-Demo-Sub ヘッダーで認証する。
	Identities *testing_http.Identities
}

// newCatalogServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、ApplicationCatalog の
// 経路だけを載せたサーバーを返す。要求の主体は X-Demo-Sub ヘッダーが与え、IdManagement.UserRepo から
// 引き当てる。
func newCatalogServer(t *testing.T, s catalogServer) *echo.Echo {
	t.Helper()
	deps := s.Deps
	if deps.Issuer == "" {
		deps.Issuer = "http://idp.test"
	}
	if deps.Contract == nil {
		deps.Contract = spec.CurrentRuntimeContract()
	}
	if deps.Emit == nil {
		deps.Emit = func(spec.DomainEvent) {}
	}
	tenants := s.TenantRepo
	if tenants == nil {
		tenants = defaultTenantOnly(t)
	}
	sessions := authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}
	authenticator := &support.Authenticator{
		Sessions:   sessions.SessionAuthentications(),
		Privileged: sessions.PrivilegedAuthentications(),
		Principals: s.IdManagement.Principals(),
	}
	if s.Identities != nil {
		authenticator = s.Identities.Authenticator()
	}
	idm := s.IdManagement
	// 組み立て地点と同じ部品から、カタログが編成するほかのモジュールの操作を作る。
	routes := applicationcatalog.Dependencies{
		Deps: deps, Authenticator: authenticator,
		ApplicationRepo:             s.Application.Repo,
		RegisterMicrosoft365:        s.Application.RegisterMicrosoft365,
		ApplicationIconStore:        s.Application.IconStore,
		ApplicationAssignmentRepo:   s.Application.AssignmentRepo,
		ApplicationOrderingRepo:     s.Application.OrderingRepo,
		ApplicationCategoryRepo:     s.Application.CategoryRepo,
		PolicyApplications:          s.Application,
		ApplicationSignInPolicyRepo: s.SignInPolicy.ApplicationRepo,
		DefaultSignInPolicyRepo:     s.SignInPolicy.DefaultRepo,
		AssignmentSubjectDirectory:  application.SubjectDirectory(idm.UserRepo, idm.GroupRepo),
		GroupRepo:                   idm.GroupRepo, UserRepo: idm.UserRepo,
		Clients:              s.OAuth2.ClientAdministration(deps.Emit, s.QuotaRepo),
		DeleteClientBindings: idm.DeleteClientBindings,
		ClientRepo:           s.OAuth2.ClientRepo,
		WithOwners: applicationcatalog.OwnersTransaction(s.Application.InTransaction, applicationcatalog.Participants{
			Clients: oauth2.ClientAdministrationInTx, RelyingParties: wsfederation.RelyingPartyAdministrationInTx,
			ServiceProviders: saml.ServiceProviderAdministrationInTx, Quota: tenancy.QuotaRepositoryInTx,
		}),
		RelyingParties:       s.WsFederation.RelyingPartyAdministration(),
		ServiceProviders:     s.Saml.ServiceProviderAdministration(),
		ProvisioningNotifier: s.Application.ProvisioningNotifier,
		QuotaRepo:            s.QuotaRepo,
		AttrSchemaRepo:       idm.AttrSchemaRepo,
	}
	hostTenant, pathTenant := tenancy.Module{TenantRepo: tenants}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		applicationcatalog.Register(g, routes)
	})
}

// defaultTenantOnly は、default テナントだけを持つテナントの保存先である。
func defaultTenantOnly(t *testing.T) tenantports.TenantRepository {
	t.Helper()
	repo := tenants(t)
	if err := testing_tenant.Put(context.Background(), repo, &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
		Status:    tenancydomain.TenantStatusActive,
		CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	return repo
}
