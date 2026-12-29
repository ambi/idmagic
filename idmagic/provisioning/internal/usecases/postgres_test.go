package usecases_test

import (
	"os"
	"testing"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/provisioning"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// stores は、接続の親になるアプリケーションを用意して、Provisioning の保存先を返す。
func stores(t *testing.T) provisioning.Module {
	t.Helper()
	db := rows.Isolated(t)
	apps.Seed(t, db, testTenantID, rows.ID("app-1"), rows.ID("app-2"), rows.ID("app-d"), rows.ID("app-q"))
	return provisioning.NewPostgresModule(db)
}
