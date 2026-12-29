package handlers_http_test

import (
	"os"
	"sync"
	"testing"
	"time"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/saml"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// 以下は、そのテストのデータベースを使う保存先を返す。
func samlStores(t *testing.T) saml.Module {
	t.Helper()
	return saml.NewPostgresModule(rows.Isolated(t))
}

func idmModule(t *testing.T) idmanagement.Module {
	t.Helper()
	return idmanagement.NewPostgresModule(rows.Isolated(t))
}

var keyStores sync.Map

// newTenantKeyStore は、default テナントの鍵の集合を作った鍵置き場を返す。
func newTenantKeyStore(t *testing.T) (signingkeys.KeyStore, error) {
	t.Helper()
	// 1 件のテストが複数のサーバーを組み立てても、鍵置き場は 1 つを共有する。
	if cached, ok := keyStores.Load(t); ok {
		return cached.(signingkeys.KeyStore), nil
	}
	store := testing_keys.NewPostgresKeyStore(rows.Isolated(t))
	keyStores.Store(t, store)
	t.Cleanup(func() { keyStores.Delete(t) })
	err := (signingkeys.Module{KeyStore: store}).ProvisionTenantKeys(t.Context(), tenancydomain.DefaultTenantID, time.Now().UTC())
	return store, err
}

func seedSP(t *testing.T, repo samlports.SamlServiceProviderRepository, sp *samldomain.SamlServiceProvider) {
	t.Helper()
	if sp.TenantID == "" {
		sp.TenantID = tenancydomain.DefaultTenantID
	}
	// PostgreSQL の保存先は作成の時刻のない行を読み戻せない。
	if sp.CreatedAt.IsZero() {
		sp.CreatedAt, sp.UpdatedAt = time.Now().UTC(), time.Now().UTC()
	}
	if err := repo.Save(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
}

func seedUser(t *testing.T, repo userports.UserRepository, user *userdomain.User) {
	t.Helper()
	if user.TenantID == "" {
		user.TenantID = tenancydomain.DefaultTenantID
	}
	user.CreatedAt, user.UpdatedAt = time.Now().UTC(), time.Now().UTC()
	if err := repo.Save(t.Context(), user); err != nil {
		t.Fatal(err)
	}
}
