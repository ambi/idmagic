package handlers_http_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/jackc/pgx/v5"

	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// 以下は、そのテストのデータベースを使う保存先を返す。
func wsfedStores(t *testing.T) wsfederation.Module {
	t.Helper()
	return wsfederation.NewPostgresModule(rows.Isolated(t))
}

func idmModule(t *testing.T) idmanagement.Module {
	t.Helper()
	return idmanagement.NewPostgresModule(rows.Isolated(t))
}

var keyStores sync.Map

// rotatingKeyStore は、テストが鍵の交代まで操作する鍵置き場である。
type rotatingKeyStore interface {
	signingkeys.KeyStore
	signingports.FederationKeyStore
}

// newTenantKeyStore は、default テナントの鍵の集合を作った鍵置き場を返す。
func newTenantKeyStore(t *testing.T) (rotatingKeyStore, error) {
	t.Helper()
	// 1 件のテストが複数のサーバーを組み立てても、鍵置き場は 1 つを共有する。
	if cached, ok := keyStores.Load(t); ok {
		return cached.(rotatingKeyStore), nil
	}
	store, ok := testing_keys.NewPostgresKeyStore(rows.Isolated(t)).(rotatingKeyStore)
	if !ok {
		t.Fatal("PostgreSQL の鍵置き場が鍵の交代を実装していない")
	}
	keyStores.Store(t, store)
	t.Cleanup(func() { keyStores.Delete(t) })
	err := (signingkeys.Module{KeyStore: store}).ProvisionTenantKeys(t.Context(), tenancydomain.DefaultTenantID, clock.Now())
	return store, err
}

func seedRP(t *testing.T, repo wsfedports.WsFedRelyingPartyRepository, rp *wsfeddomain.WsFedRelyingParty) {
	t.Helper()
	if rp.TenantID == "" {
		rp.TenantID = tenancydomain.DefaultTenantID
	}
	// PostgreSQL の保存先は作成の時刻のない行を読み戻せない。
	if rp.CreatedAt.IsZero() {
		rp.CreatedAt, rp.UpdatedAt = clock.Now(), clock.Now()
	}
	err := repo.Create(t.Context(), rp)
	// 一つのテストが複数のサーバーを組み立てると、同じ RP を置き直す。
	if errors.Is(err, wsfedports.ErrRelyingPartyAlreadyRegistered) {
		err = repo.Update(t.Context(), rp.TenantID, rp.Wtrealm, func(current *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
			*current = *rp
			return wsfedports.RelyingPartySaved, nil
		})
	}
	if err != nil {
		t.Fatal(err)
	}
}

func seedUser(t *testing.T, repo userports.UserRepository, user *userdomain.User) {
	t.Helper()
	if user.TenantID == "" {
		user.TenantID = tenancydomain.DefaultTenantID
	}
	user.CreatedAt, user.UpdatedAt = clock.Now(), clock.Now()
	if err := testing_put.User(t.Context(), repo, user); err != nil {
		t.Fatal(err)
	}
}

// seedWsFedApplication は、wtrealm を持つ WS-Federation の Application を置く。
func seedWsFedApplication(t *testing.T, applicationID, wtrealm string) {
	t.Helper()
	testapps.SeedUnlinked(t, rows.Isolated(t), &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: applicationID, Name: "app " + applicationID,
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: wtrealm},
		CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
	})
}

// inTx は、本番の結び付けの関数を 1 つのトランザクションで確定する。
func inTx(t *testing.T, write func(tx pgx.Tx) error) {
	t.Helper()
	tx, err := rows.Isolated(t).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := write(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
}
