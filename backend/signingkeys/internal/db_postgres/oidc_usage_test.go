package db_postgres

import (
	"testing"

	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	contract "github.com/ambi/idmagic/backend/signingkeys/internal/testing_contract"
)

//spec:covers REQ-SIGNINGKEYS-015: PostgreSQL から読み直した OIDC の鍵が RS256 を保ち、用途の分離と公開の猶予を共有契約で検査すること。
func TestOIDCSigningKeyContract(t *testing.T) {
	contract.RunRS256Usages(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		ctx := newContractTenant(t, db)
		store, err := NewKeyStore(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return contract.Fixture{Store: store, Context: ctx}
	})
}

//spec:covers REQ-SIGNINGKEYS-016: PostgreSQL の提供元は読み取りで鍵を作らず、作成の操作だけが鍵の集合を始めること。
func TestProvisionContract(t *testing.T) {
	contract.RunProvision(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		ctx := newContractTenant(t, db)
		store, err := NewKeyStore(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return contract.Fixture{Store: store, Context: ctx}
	})
}
