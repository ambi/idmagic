package keys_vault_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingpostgres "github.com/ambi/idmagic/idmagic/signingkeys/internal/db_postgres"
	adaptercrypto "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_vault"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-SIGNINGKEYS-016: Vault の鍵を使うテナントの作成は、テナントの行と鍵の集合の状態を一緒に確定し、確定できなければどちらも残さないこと。
func TestVaultKeysAreRecordedTogetherWithTheTenant(t *testing.T) {
	db := pgtest.Require(t)
	keys := signingkeys.Module{KeyStore: adaptercrypto.NewVaultKeyStoreWithState(newFakeTransit(), "creation-", signingpostgres.VaultKeyStateStore{Pool: db})}
	now := pgtest.Now()
	id := uuid.NewV4().String()
	tenant := &tenancydomain.Tenant{ID: id, Realm: "vault-" + id, DisplayName: "Vault", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	tenants := tenancy.NewPostgresModule(db).TenantRepo
	activeKeys := func() (active int) {
		for _, usage := range signingdomain.TenantKeyUsages {
			// 用途によっては Vault の鍵を直接読むので、状態を保存する用途だけを数える。
			state, err := (signingpostgres.VaultKeyStateStore{Pool: db}).Load(signingports.WithKeyUsage(tenantports.WithTenantID(t.Context(), id), usage))
			if err != nil {
				t.Fatal(err)
			}
			active += len(state.Records)
		}
		return active
	}

	refused := errors.New("refused before the commit")
	record, err := keys.PrepareTenantKeys(t.Context(), id, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = postgres.InTransaction(t.Context(), db, func(tx pgx.Tx) (struct{}, error) {
		if err := tenancy.NewPostgresModule(postgres.BindTransaction(tx)).TenantRepo.Create(context.Background(), tenant); err != nil {
			return struct{}{}, err
		}
		if err := record(t.Context(), tx); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, refused
	})
	if !errors.Is(err, refused) {
		t.Fatalf("err = %v", err)
	}
	if saved, err := tenants.FindByID(t.Context(), id); err != nil || saved != nil || activeKeys() != 0 {
		t.Fatalf("確定しなかった作成: tenant=%+v keys=%d err=%v", saved, activeKeys(), err)
	}

	if err := tenancy.TenantCreatorOn(db)(keys).CreateTenant(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if saved, err := tenants.FindByID(t.Context(), id); err != nil || saved == nil || activeKeys() != 3 {
		t.Fatalf("やり直した作成: tenant=%+v keys=%d err=%v", saved, activeKeys(), err)
	}
	// 記録した状態から、すべての用途の鍵を読んで使える。
	for _, usage := range signingdomain.TenantKeyUsages {
		if _, err := keys.KeyStore.GetActiveKey(signingports.WithKeyUsage(tenantports.WithTenantID(t.Context(), id), usage), now); err != nil {
			t.Fatalf("%s: %v", usage, err)
		}
	}
}
