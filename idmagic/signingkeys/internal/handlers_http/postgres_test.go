package handlers_http_test

import (
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// 以下は、そのテストのデータベースを使う保存先を返す。
//
//nolint:unparam // newTenantKeyStore と同じ形にして、呼び出し側をそろえる。
func newKeyStore(t *testing.T) (signingkeys.KeyStore, error) {
	t.Helper()
	return testing_keys.NewPostgresKeyStore(rows.Isolated(t)), nil
}

// newTenantKeyStore は、default テナントと otherTenantIDs の鍵の集合を作った鍵置き場を返す。
func newTenantKeyStore(t *testing.T, otherTenantIDs ...string) (signingkeys.KeyStore, error) {
	t.Helper()
	store := testing_keys.NewPostgresKeyStore(rows.Isolated(t))
	for _, tenantID := range append([]string{tenancydomain.DefaultTenantID}, otherTenantIDs...) {
		if err := (signingkeys.Module{KeyStore: store}).ProvisionTenantKeys(t.Context(), tenantID, clock.Now()); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func identities(t *testing.T) idmanagement.Module {
	t.Helper()
	return idmanagement.NewPostgresModule(rows.Isolated(t))
}

func tenantRepo(t *testing.T) tenantports.TenantRepository {
	t.Helper()
	return tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
}
