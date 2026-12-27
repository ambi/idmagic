package db_postgres

import (
	"crypto/rsa"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

// 起動のたびにデフォルトのテナントの鍵を用意するので、作成済みなら RSA の鍵生成を払わない。
func TestProvisionDoesNotGenerateAKeyForAnExistingSet(t *testing.T) {
	db := testing_rows.DB(t)
	ctx := newContractTenant(t, db)
	store, err := newTestKeyStore(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	generate, generated := store.newKey, 0
	store.newKey = func() (*rsa.PrivateKey, error) { generated++; return generate() }

	first, err := store.Provision(ctx, pgtest.Now())
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Provision(ctx, pgtest.Now())
	if err != nil {
		t.Fatal(err)
	}
	if second.Kid != first.Kid || generated != 1 {
		t.Fatalf("kids = %s, %s; generated %d keys, want the existing key and one generation", first.Kid, second.Kid, generated)
	}
}
