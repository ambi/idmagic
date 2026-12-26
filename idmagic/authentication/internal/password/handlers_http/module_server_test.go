package handlers_http_test

import (
	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// newModuleServer は、Authentication の経路だけを載せたサーバーを返す。testing_server は
// ほかのモジュールを import しないので、テナントの解決と主体の引き当ては、組み立て地点と同じ
// Tenancy と IdManagement の部品をここで渡す。
func newModuleServer(s *testing_server.Server) *echo.Echo {
	if s.Tenants == nil {
		s.Tenants = tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware
	}
	if s.Principals == nil && s.Routes.UserRepo != nil {
		s.Principals = idmanagement.Module{UserRepo: s.Routes.UserRepo}.Principals()
	}
	return testing_server.New(s)
}
