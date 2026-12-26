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
	"sync"
	"time"

	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_jose"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_memory"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// NewInMemoryKeyStore は、使い回しの鍵から署名鍵を作るメモリの鍵置き場を返す。
func NewInMemoryKeyStore() (*keys_memory.InMemoryKeyStore, error) {
	return keys_memory.NewInMemoryKeyStoreWithKeySource(Source()), nil
}

// NewDefaultTenantKeyStore は、default テナントと otherTenantIDs のテナントの鍵の集合を作った
// メモリの鍵置き場を返す。テナントの作成を経ずに署名器を組み立てるテストが、テナントの作成と
// 同じ操作で鍵を用意する。
func NewDefaultTenantKeyStore(otherTenantIDs ...string) (*keys_memory.InMemoryKeyStore, error) {
	store, _ := NewInMemoryKeyStore()
	for _, tenantID := range append([]string{tenancydomain.DefaultTenantID}, otherTenantIDs...) {
		if err := (signingkeys.Module{KeyStore: store}).ProvisionTenantKeys(context.Background(), tenantID, time.Now().UTC()); err != nil {
			return nil, err
		}
	}
	return store, nil
}

var (
	mu        sync.Mutex
	generated []*rsa.PrivateKey
)

// Source は、新しい鍵置き場に渡す鍵の供給元を返す。
// 一つの供給元は呼び出しごとに別の鍵を返し、別の供給元は同じ鍵を同じ順に返す。
// 鍵は、どれかの供給元が初めて求めたときにだけ生成する。
func Source() func() (*rsa.PrivateKey, error) {
	next := 0
	var cursor sync.Mutex
	return func() (*rsa.PrivateKey, error) {
		cursor.Lock()
		index := next
		next++
		cursor.Unlock()
		return keyAt(index)
	}
}

func keyAt(index int) (*rsa.PrivateKey, error) {
	mu.Lock()
	defer mu.Unlock()
	for len(generated) <= index {
		key, err := keys_jose.GenerateRSAKey()
		if err != nil {
			return nil, err
		}
		generated = append(generated, key)
	}
	return generated[index], nil
}
