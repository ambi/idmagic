package handlers_http_test

import (
	"os"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func postgresTenant(realm, displayName string) *tenancydomain.Tenant {
	tenant := activeTenant(rows.ID(realm), displayName)
	tenant.Realm = realm
	return tenant
}
