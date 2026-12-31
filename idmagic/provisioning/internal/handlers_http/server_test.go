package handlers_http_test

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/provisioning"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	provisioningIssuer = "http://idp.test"
	// provisioningAdminID は default テナントの管理者である。
	provisioningAdminID = "admin"
	// foreignAdminID は foreignRealm のテナントの管理者である。
	foreignAdminID = "foreign-admin"
	// foreignRealm はテナント境界を観測するための 2 つ目のテナントの realm である。
	foreignRealm = "acme"
)

var foreignTenantID = rows.ID("acme")

// provisioningServer は、Provisioning の経路だけを載せたサーバーと、観測する保存先を持つ。
//
// Provisioning が読む割り当て、利用者、Group は、Application と IdManagement の PostgreSQL の保存先を渡す。
// 主体、ログインセッション、API アクセストークンは Identities から引く。トークンのテナントへの束縛は
// ApiTokens の照合が持つので、組み立て地点のテストが確かめる。
type provisioningServer struct {
	Echo       *echo.Echo
	Module     provisioning.Module
	Identities *testing_http.Identities
}

// newProvisioningServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、Provisioning の
// 経路だけを載せたサーバーを返す。
func newProvisioningServer(t *testing.T, module provisioning.Module) provisioningServer {
	t.Helper()
	db := rows.Isolated(t)
	tenants := tenancy.NewPostgresModule(db)
	for id, realm := range map[string]string{
		tenancydomain.DefaultTenantID: tenancydomain.DefaultRealm, foreignTenantID: foreignRealm,
	} {
		if err := testing_tenant.Put(context.Background(), tenants.TenantRepo, &tenancydomain.Tenant{ID: id, Realm: realm, DisplayName: realm, Status: tenancydomain.TenantStatusActive, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	identities := testing_http.NewIdentities()
	identities.AddPrincipal(provisioningAdminID, tenancydomain.DefaultTenantID, "admin")
	identities.AddPrincipal(foreignAdminID, foreignTenantID, "admin")
	identities.UseAudience(provisioningIssuer + "/realms/" + tenancydomain.DefaultRealm)
	authenticator := identities.Authenticator()
	authenticator.Sessions = authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}.SessionAuthentications()
	deps := support.Deps{
		Issuer: provisioningIssuer, Contract: spec.CurrentRuntimeContract(),
		Emit:            func(spec.DomainEvent) {},
		PaginationCodec: support.NewCursorCodec([]byte("test-pagination-secret")),
	}
	idm := idmanagement.NewPostgresModule(db)
	applications := apps.Module(db)
	hostTenant, pathTenant := tenants.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return provisioningServer{
		Module: module, Identities: identities,
		Echo: testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
			module.Register(g, deps, authenticator, applications.Repo, applications.AssignmentRepo, idm.UserRepo, idm.GroupRepo, provisioning.NewTargetClient)
		}),
	}
}
