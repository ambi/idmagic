package handlers_http_test

import (
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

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

func postgresSigningKeys(t *testing.T) signingkeys.Module {
	t.Helper()
	return signingkeys.Module{KeyStore: testing_keys.NewPostgresKeyStore(rows.EmptyDB(t))}
}
