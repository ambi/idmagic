package db_postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/authentication/internal/federation/db_postgres"
	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	"github.com/ambi/idmagic/idmagic/datakeys"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

//spec:covers REQ-DATAKEYS-010: 無効化した接続の暗号文を残し、退役した鍵のシークレットを値を保って移す。
func TestConnectionSecretReencryptionSkipsDisabledKeys(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	module, err := datakeys.NewPostgresModule(ctx, pool, envelope_crypto.NewTinkEnvelopeCrypto(master))
	if err != nil {
		t.Fatal(err)
	}
	repo := &db_postgres.ConnectionRepository{Pool: pool, Cipher: module.FieldCipher()}
	disabled := testConnection(t, tenant.ID, now)
	disabled.ID, disabled.SecretReference = "a-disabled", "disabled-secret"
	if err := repo.Create(ctx, disabled); err != nil {
		t.Fatal(err)
	}
	before, err := db_postgres.New(pool).FindIdentityProviderConnection(ctx, db_postgres.FindIdentityProviderConnectionParams{TenantID: tenant.ID, ID: disabled.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.RotateTenantDataKey(ctx, tenant.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := module.Repository.Disable(ctx, tenant.ID, 1, now); err != nil {
		t.Fatal(err)
	}
	retiring := testConnection(t, tenant.ID, now)
	retiring.ID, retiring.SecretReference = "z-retiring", "retiring-secret"
	if err := repo.Create(ctx, retiring); err != nil {
		t.Fatal(err)
	}
	if _, err := module.RotateTenantDataKey(ctx, tenant.ID, now); err != nil {
		t.Fatal(err)
	}
	migrator := &db_postgres.ConnectionSecretReencryptor{Repo: repo}
	module.Migrators.Register(db_postgres.IdentityProviderSecretMigratorName, migrator)
	params, err := json.Marshal(map[string]string{"tenant_id": tenant.ID, "migrator": db_postgres.IdentityProviderSecretMigratorName})
	if err != nil {
		t.Fatal(err)
	}
	result, err := module.ReencryptionHandler(nil)(ctx, &jobsdomain.Job{TenantID: tenant.ID, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	var counts struct{ Migrated, Remaining int }
	if err := json.Unmarshal(result, &counts); err != nil {
		t.Fatal(err)
	}
	if counts.Migrated != 1 || counts.Remaining != 1 {
		t.Fatalf("result=%s, want migrated=1 remaining=1", result)
	}
	after, err := db_postgres.New(pool).FindIdentityProviderConnection(ctx, db_postgres.FindIdentityProviderConnectionParams{TenantID: tenant.ID, ID: disabled.ID})
	if err != nil || after.SecretKeyVersion.Int32 != 1 || !bytes.Equal(before.SecretCiphertext, after.SecretCiphertext) {
		t.Fatalf("disabled row=%+v err=%v", after, err)
	}
	found, err := repo.Find(ctx, tenant.ID, retiring.ID)
	if err != nil || found == nil || found.SecretReference != "retiring-secret" {
		t.Fatalf("retiring row=%+v err=%v", found, err)
	}
	row, err := db_postgres.New(pool).FindIdentityProviderConnection(ctx, db_postgres.FindIdentityProviderConnectionParams{TenantID: tenant.ID, ID: retiring.ID})
	if err != nil || row.SecretKeyVersion.Int32 != 3 {
		t.Fatalf("migrated row=%+v err=%v, want key version 3", row, err)
	}
}

type stubEnvResolver struct {
	values map[string]string
}

func (s stubEnvResolver) Resolve(_ context.Context, reference string) (string, error) {
	value, ok := s.values[reference]
	if !ok {
		return "", errors.New("referenced environment secret is unavailable")
	}
	return value, nil
}

func activeVersion(t *testing.T, cipher *datakeys.FieldCipher, tenantID string) int {
	t.Helper()
	version, _, err := cipher.Cache.GetActive(context.Background(), tenantID)
	if err != nil {
		t.Fatalf("GetActive: %v", err)
	}
	return version
}

func TestConnectionSecretReencryptorMigratesResolvableLegacyReference(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	cipher := newTestCipher(t, tenant.ID)
	connections := &db_postgres.ConnectionRepository{Pool: pool}
	connection := testConnection(t, tenant.ID, now)
	connection.ID = "resolvable"
	connection.SecretReference = "env:OIDC_SECRET"
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("seed Save: %v", err)
	}

	cipheredConnections := &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher}
	migrator := &db_postgres.ConnectionSecretReencryptor{
		Repo:        cipheredConnections,
		EnvResolver: stubEnvResolver{values: map[string]string{"env:OIDC_SECRET": "resolved-secret-value"}},
	}

	version := activeVersion(t, cipher, tenant.ID)
	pendingBefore, err := migrator.PendingCount(ctx, tenant.ID, version)
	if err != nil {
		t.Fatalf("PendingCount: %v", err)
	}
	if pendingBefore != 1 {
		t.Fatalf("pendingBefore=%d, want 1", pendingBefore)
	}

	migrated, err := migrator.ReencryptBatch(ctx, tenant.ID, version, 10, nil)
	if err != nil {
		t.Fatalf("ReencryptBatch: %v", err)
	}
	if migrated != 1 {
		t.Fatalf("migrated=%d, want 1", migrated)
	}

	pendingAfter, err := migrator.PendingCount(ctx, tenant.ID, version)
	if err != nil {
		t.Fatalf("PendingCount after: %v", err)
	}
	if pendingAfter != 0 {
		t.Fatalf("pendingAfter=%d, want 0", pendingAfter)
	}

	found, err := cipheredConnections.Find(ctx, tenant.ID, connection.ID)
	if err != nil || found == nil || found.SecretReference != "resolved-secret-value" {
		t.Fatalf("Find after migration=(%+v,%v), want resolved plaintext", found, err)
	}

	row, err := db_postgres.New(pool).FindIdentityProviderConnection(ctx, db_postgres.FindIdentityProviderConnectionParams{
		TenantID: tenant.ID, ID: connection.ID,
	})
	if err != nil {
		t.Fatalf("raw find: %v", err)
	}
	if row.SecretReference != "" {
		t.Fatal("expected legacy plaintext secret_reference column to be cleared after migration")
	}
	if len(row.SecretCiphertext) == 0 {
		t.Fatal("expected secret_ciphertext to be populated after migration")
	}
}

// RED: a legacy reference whose environment variable is gone cannot be resolved
// automatically; ReencryptBatch must skip it (not fail the batch) and leave it pending.
func TestConnectionSecretReencryptorSkipsUnresolvableLegacyReference(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	cipher := newTestCipher(t, tenant.ID)
	connections := &db_postgres.ConnectionRepository{Pool: pool}
	connection := testConnection(t, tenant.ID, now)
	connection.ID = "unresolvable"
	connection.SecretReference = "env:MISSING_SECRET"
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("seed Save: %v", err)
	}

	migrator := &db_postgres.ConnectionSecretReencryptor{
		Repo:        &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher},
		EnvResolver: stubEnvResolver{values: map[string]string{}},
	}
	version := activeVersion(t, cipher, tenant.ID)

	migrated, err := migrator.ReencryptBatch(ctx, tenant.ID, version, 10, nil)
	if err != nil {
		t.Fatalf("ReencryptBatch: %v", err)
	}
	if migrated != 0 {
		t.Fatalf("migrated=%d, want 0", migrated)
	}
	pending, err := migrator.PendingCount(ctx, tenant.ID, version)
	if err != nil {
		t.Fatalf("PendingCount: %v", err)
	}
	if pending != 1 {
		t.Fatalf("pending=%d, want 1 (left for a manual re-entry)", pending)
	}
}

func TestConnectionSecretReencryptorSkipsRowsWithNoSecretConfigured(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	cipher := newTestCipher(t, tenant.ID)
	connections := &db_postgres.ConnectionRepository{Pool: pool}
	connection := testConnection(t, tenant.ID, now)
	connection.ID = "no-secret"
	connection.SecretReference = ""
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("seed Save: %v", err)
	}

	migrator := &db_postgres.ConnectionSecretReencryptor{Repo: &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher}}
	version := activeVersion(t, cipher, tenant.ID)
	pending, err := migrator.PendingCount(ctx, tenant.ID, version)
	if err != nil {
		t.Fatalf("PendingCount: %v", err)
	}
	if pending != 0 {
		t.Fatalf("pending=%d, want 0 (nothing to migrate)", pending)
	}
}

type racingSecretCipher struct {
	*datakeys.FieldCipher
	onEncrypt func()
}

func (c *racingSecretCipher) Encrypt(ctx context.Context, tenantID, recordContext, table, recordID, field, plaintext string) (int, []byte, error) {
	if hook := c.onEncrypt; hook != nil {
		c.onEncrypt = nil
		hook()
	}
	return c.FieldCipher.Encrypt(ctx, tenantID, recordContext, table, recordID, field, plaintext)
}

//spec:covers REQ-DATAKEYS-002: 再暗号化が読んだ後に管理者が入れ替えたシークレットを、古い値で書き戻さない。
func TestConnectionSecretReencryptorKeepsSecretChangedDuringBatch(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	cipher := newTestCipher(t, tenant.ID)
	legacy := &db_postgres.ConnectionRepository{Pool: pool}
	connection := testConnection(t, tenant.ID, now)
	connection.ID = "changing"
	connection.SecretReference = "env:OIDC_SECRET"
	if err := legacy.Create(ctx, connection); err != nil {
		t.Fatalf("seed Save: %v", err)
	}

	admin := &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher}
	racing := &racingSecretCipher{FieldCipher: cipher}
	racing.onEncrypt = func() {
		if saved, err := admin.Update(ctx, tenant.ID, connection.ID, "new-admin-secret", func(*federationdomain.IdentityProviderConnection) error { return nil }); err != nil || saved == nil {
			t.Errorf("admin Update = (%+v, %v)", saved, err)
		}
	}
	migrator := &db_postgres.ConnectionSecretReencryptor{
		Repo:        &db_postgres.ConnectionRepository{Pool: pool, Cipher: racing},
		EnvResolver: stubEnvResolver{values: map[string]string{"env:OIDC_SECRET": "old-env-secret"}},
	}
	migrated, err := migrator.ReencryptBatch(ctx, tenant.ID, activeVersion(t, cipher, tenant.ID), 10, nil)
	if err != nil {
		t.Fatalf("ReencryptBatch: %v", err)
	}
	if migrated != 0 {
		t.Errorf("migrated = %d, want 0 for the row that changed", migrated)
	}
	stored, err := admin.Find(ctx, tenant.ID, connection.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.SecretReference != "new-admin-secret" {
		t.Fatalf("stored secret = %q, want the secret saved during the batch", stored.SecretReference)
	}
}
