package handlers_http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/accesscontrol"
	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	authorizationLocal "github.com/ambi/idmagic/idmagic/shared/policy/authorization_local"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// accessControlServer は、AccessControl の経路だけを組み立てる入力である。
//
// 主体と代行チェーンの記録は IdManagement のPostgreSQL の保存先から引く。ほかのモジュールの経路は
// 組み立てない。
type accessControlServer struct {
	Module       accesscontrol.Module
	IdManagement idmanagement.Module
	// Actor は、すべての要求を認証するログインセッションの利用者である。
	Actor *userdomain.User
}

// newAccessControlServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、AccessControl の
// 経路だけを載せたサーバーを返す。テナントは default、acme、globex を持つ。
func newAccessControlServer(t *testing.T, s accessControlServer) *echo.Echo {
	t.Helper()
	tenants := tenancy.NewPostgresModule(rows.Isolated(t))
	for id, realm := range map[string]string{
		tenancydomain.DefaultTenantID: tenancydomain.DefaultRealm, rows.ID("acme"): "acme", rows.ID("globex"): "globex",
	} {
		if err := testing_tenant.Put(context.Background(), tenants.TenantRepo, &tenancydomain.Tenant{
			ID: id, Realm: realm, DisplayName: realm, Status: tenancydomain.TenantStatusActive,
			CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	deps := support.Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),
		PaginationCodec: support.NewCursorCodec([]byte("authorization-cursor-secret")),
		Emit:            func(spec.DomainEvent) {},
	}
	sessions := authentication.Module{AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{
		UserID: s.Actor.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"},
	}}}
	routes := accesscontrol.RouteDeps{
		Deps: deps,
		Authenticator: &support.Authenticator{
			Sessions:   sessions.SessionAuthentications(),
			Privileged: sessions.PrivilegedAuthentications(),
			Principals: s.IdManagement.Principals(),
		},
		Agents: s.IdManagement.AgentRepo, Users: s.IdManagement.UserRepo, Groups: s.IdManagement.GroupRepo,
		Authorizer: authorizationLocal.Local{},
	}
	hostTenant, pathTenant := tenants.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterRoutes(g, routes)
	})
}

func keyAdminUser(sub, tenantID string, roles []string) *userdomain.User {
	user := actor(sub, roles)
	user.TenantID = tenantID
	return user
}

// newRolePolicyServer は、user だけを置いた、管理ロールの一覧を読むためのサーバーを返す。
func newRolePolicyServer(t *testing.T, user *userdomain.User) *echo.Echo {
	t.Helper()
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	if err := testing_put.User(context.Background(), users, user); err != nil {
		t.Fatal(err)
	}
	return newAccessControlServer(t, accessControlServer{
		IdManagement: idmanagement.Module{UserRepo: users}, Actor: user,
	})
}

// browserCSRF は、Cookie とヘッダーの両方で送る double submit のトークンを返す。
func browserCSRF() (string, *http.Cookie) {
	const token = "accesscontrol-csrf-token"
	return token, &http.Cookie{Name: support.CSRFCookie, Value: token}
}
