// Package testing_keys は、テストの組み立てに、生成済みの RSA の署名鍵を使い回して渡す。
//
// テストのスタックは、組み立てのたびにテナントと用途ごとの署名鍵を作る。2048 ビットの RSA の
// 鍵生成は素数の探索に時間がかかり、毎回生成するとテストの CPU 時間の大半を占める。
// ここでは鍵をテストのプロセスで一度だけ作り、鍵置き場をまたいで使い回す。
//
// 本番の組み立てはこのパッケージを使わない。使うと、テナントの間で署名鍵の素材を共有する。
package testing_keys

import (
	"context"
	"crypto/rsa"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_memory"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// NewInMemoryKeyStore は、使い回しの鍵から署名鍵を作るメモリの鍵置き場を返す。
func NewInMemoryKeyStore() (*keys_memory.InMemoryKeyStore, error) {
	return keys_memory.NewInMemoryKeyStoreWithKeySource(Source()), nil
}

// NewPostgresKeyStore は、使い回しの鍵を PostgreSQL に保存するテスト用の鍵置き場を返す。
func NewPostgresKeyStore(db postgres.DB) signingkeys.KeyStore {
	return db_postgres.NewKeyStoreWithKeySource(db, Source())
}

// Store は、テストが鍵の交代まで操作する鍵置き場である。
type Store interface {
	signingkeys.KeyStore
	signingports.FederationKeyStore
}

// provisioned は、1 つのデータベースに対して作った鍵置き場と、鍵を作り終えたテナントである。
type provisioned struct {
	sync.Mutex
	store   Store
	tenants map[string]bool
}

var stores sync.Map

// NewDefaultTenantKeyStore は、default テナントと otherTenantIDs のテナントの鍵の集合を作った
// 鍵置き場を返す。テナントの作成を経ずに署名器を組み立てるテストが、テナントの作成と
// 同じ操作で鍵を用意する。テナントの行は db に置いておく。
//
// 1 件のテストの同じ db には同じ鍵置き場を返す。別の鍵置き場は同じ鍵を同じ順に作るので、鍵の行が衝突する。
func NewDefaultTenantKeyStore(tb testing.TB, db postgres.DB, otherTenantIDs ...string) (Store, error) {
	tb.Helper()
	store, ok := NewPostgresKeyStore(db).(Store)
	if !ok {
		return nil, errors.New("the PostgreSQL key store cannot rotate keys")
	}
	// データベースはテストをまたいで使い回すので、テストの終わりに忘れる。
	type key struct {
		tb testing.TB
		db postgres.DB
	}
	value, loaded := stores.LoadOrStore(key{tb, db}, &provisioned{store: store, tenants: map[string]bool{}})
	if !loaded {
		tb.Cleanup(func() { stores.Delete(key{tb, db}) })
	}
	entry, ok := value.(*provisioned)
	if !ok {
		return nil, errors.New("unexpected key store cache entry")
	}
	entry.Lock()
	defer entry.Unlock()
	for _, tenantID := range append([]string{tenancydomain.DefaultTenantID}, otherTenantIDs...) {
		if entry.tenants[tenantID] {
			continue
		}
		if err := (signingkeys.Module{KeyStore: entry.store}).ProvisionTenantKeys(context.Background(), tenantID, time.Now().UTC()); err != nil {
			return nil, err
		}
		entry.tenants[tenantID] = true
	}
	return entry.store, nil
}

// pool は、クライアントの役の鍵を渡す testing_rsa.Key と鍵を共有しない。
var pool testing_rsa.Pool

// Source は、新しい鍵置き場に渡す鍵の供給元を返す。
// 一つの供給元は呼び出しごとに別の鍵を返し、別の供給元は同じ鍵を同じ順に返す。
func Source() func() (*rsa.PrivateKey, error) { return pool.Source() }
