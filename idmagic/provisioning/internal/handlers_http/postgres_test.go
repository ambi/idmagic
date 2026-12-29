package handlers_http_test

import (
	"os"
	"testing"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/provisioning"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// appOne は、default テナントに用意するアプリケーションである。
var appOne = rows.ID("app-1")

// provisioningStores は、接続の親になる appOne を用意して、Provisioning の保存先を返す。
func provisioningStores(t *testing.T) provisioning.Module {
	t.Helper()
	db := rows.Isolated(t)
	apps.Seed(t, db, tenancydomain.DefaultTenantID, appOne)
	return provisioning.NewPostgresModule(db)
}
