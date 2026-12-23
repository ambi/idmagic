package handlers_http_test

import (
	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/backend/authentication"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	idmhttpdeps "github.com/ambi/idmagic/backend/idmanagement/internal/deps_http"
	"github.com/ambi/idmagic/backend/idmanagement/internal/testing_server"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/tenancy"
)

// moduleServer は、testing_server.Server に、ログインセッションを解決する Authentication の部品を
// 足した入力である。
type moduleServer struct {
	testing_server.Server

	// AuthnResolver は、管理 API とアカウント API の要求を認証するログインセッションである。
	AuthnResolver authdomain.AuthenticationContextResolver
	// SessionManager は、ログインセッションを保存して終わらせる Authentication の部品である。
	// nil でなければ、Routes.SessionStore が nil のとき、完全削除がその保存先のセッションを消す。
	SessionManager *authentication.SessionManager
}

// newModuleServer は、IdManagement の経路だけを載せたサーバーを返す。testing_server は
// ほかのモジュールを import しないので、テナントの解決、セッションの解決、初期パスワードの検証、
// 本人の識別は、組み立て地点と同じ Tenancy と Authentication の部品をここで渡す。
func newModuleServer(s moduleServer) *echo.Echo {
	server := s.Server
	if server.Tenants == nil {
		server.Tenants = tenancy.Module{TenantRepo: server.TenantRepo}.HTTPMiddleware
	}
	sessions := authentication.Module{AuthnResolver: s.AuthnResolver, SessionManager: s.SessionManager}
	if server.Sessions == nil {
		server.Sessions = sessions.SessionAuthentications()
	}
	if server.Privileged == nil {
		server.Privileged = sessions.PrivilegedAuthentications()
	}
	if server.Routes.SessionStore == nil && s.SessionManager != nil {
		server.Routes.SessionStore = s.SessionManager.Store
	}
	if server.Routes.ValidateInitialPassword == nil {
		server.Routes.ValidateInitialPassword = authentication.ValidateInitialPassword
	}
	if server.AccountIdentity == nil {
		server.AccountIdentity = func(a *support.Authenticator) idmhttpdeps.AccountIdentity {
			return authentication.AccountIdentity(a)
		}
	}
	return testing_server.New(server)
}
