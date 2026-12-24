package handlers_http_test

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idgovernance"
	"github.com/ambi/idmagic/backend/idmanagement"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/tenancy"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// governanceServer は、IdGovernance の経路だけを組み立てる入力である。
//
// IdGovernance 以外のモジュールの経路は組み立てない。User、Group、Application のように相手の
// モジュールが所有する保存先は、所有するモジュールのメモリ実装を Routes に渡し、テストは
// 前提をそこへ直接置いて効果もそこから読む。ほかのモジュールと結線した振る舞いは、組み立て地点の
// テストが確かめる。
type governanceServer struct {
	support.Deps

	Module     idgovernance.Module
	TenantRepo tenantports.TenantRepository
	// Routes は、経路が共通基盤とほかのモジュールから受け取る依存である。Deps と Authenticator は
	// newGovernanceServer が埋める。
	Routes idgovernance.RouteDeps
}

// newGovernanceServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、IdGovernance の
// 経路だけを載せたサーバーを返す。要求の主体は X-Demo-Sub ヘッダーが与え、Routes.UserRepo から
// 引き当てる。
func newGovernanceServer(s governanceServer) *echo.Echo {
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
	sessions := authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}
	routes := s.Routes
	routes.Deps = deps
	routes.Authenticator = &support.Authenticator{
		Sessions:   sessions.SessionAuthentications(),
		Privileged: sessions.PrivilegedAuthentications(),
		Principals: idmanagement.Module{UserRepo: routes.UserRepo}.Principals(),
	}
	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterRoutes(g, routes)
	})
}

// browserCSRF は、パス形式のテナントへのブラウザーの要求が提示する double-submit の CSRF
// トークンと Cookie の組を返す。照合は Cookie とヘッダーを比べるだけなので、トークンを発行する
// Authentication の経路を組み立てずに組を作る。
func browserCSRF() (string, *http.Cookie) {
	const token = "idgovernance-csrf-token"
	return token, &http.Cookie{Name: support.CSRFCookie, Value: token}
}
