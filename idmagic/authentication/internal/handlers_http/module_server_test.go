package handlers_http_test

import (
	"os"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func newPostgresAuthentication(t *testing.T) authentication.Module {
	t.Helper()
	module := authentication.NewPostgresModule(pgstore.DB(t), nil, idmanagement.UserWriterInTx)
	module.MfaFactorRepo = pgstore.NewMfaFactorRepository(t)
	module.FactorChanges = pgstore.NewFactorChangeStore(t, idmanagement.UserWriterInTx)
	return module
}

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
