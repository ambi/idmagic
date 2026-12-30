package db_postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication/internal/federation/db_postgres"
	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// newTestCipher は PostgreSQL にテナントのデータ鍵を作り、開発用のマスター鍵で暗号化する。
func newTestCipher(t *testing.T, tenantID string) *datakeys.FieldCipher {
	t.Helper()
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatalf("NewMasterKeyProvider failed: %v", err)
	}
	crypto := envelope_crypto.NewTinkEnvelopeCrypto(master)
	module, err := datakeys.NewPostgresModule(t.Context(), pgtest.Require(t), crypto)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.BootstrapTenantDataKey(context.Background(), tenantID, pgfixtures.TestClock()); err != nil {
		t.Fatalf("bootstrap tenant data key: %v", err)
	}
	return module.FieldCipher()
}

// RED (interface: UpdateIdentityProviderConnection): a real (non "env:") secret
// value is encrypted at rest, never written to the legacy plaintext column.
func TestConnectionRepositoryEncryptsRealSecretAtRest(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	connections := &db_postgres.ConnectionRepository{Pool: pool, Cipher: newTestCipher(t, tenant.ID)}
	connection := testConnection(t, tenant.ID, now)
	connection.SecretReference = "s3cr3t-client-secret"
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("Save: %v", err)
	}

	found, err := connections.Find(ctx, tenant.ID, connection.ID)
	if err != nil || found == nil || found.SecretReference != "s3cr3t-client-secret" {
		t.Fatalf("Find=(%+v,%v), want round-tripped plaintext", found, err)
	}

	row, err := db_postgres.New(pool).FindIdentityProviderConnection(ctx, db_postgres.FindIdentityProviderConnectionParams{
		TenantID: tenant.ID, ID: connection.ID,
	})
	if err != nil {
		t.Fatalf("raw find: %v", err)
	}
	if row.SecretReference != "" {
		t.Fatal("expected legacy plaintext secret_reference column to be empty after an encrypted write")
	}
	if len(row.SecretCiphertext) == 0 {
		t.Fatal("expected secret_ciphertext to be populated")
	}
	if string(row.SecretCiphertext) == "s3cr3t-client-secret" {
		t.Fatal("ciphertext at rest must not equal plaintext")
	}
}

// RED: a legacy "env:" reference is left untouched (dual-read/dual-write, unchanged
// behavior) even when a Cipher is configured — only real secret values are encrypted.
func TestConnectionRepositoryDualReadsLegacyEnvReference(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	connections := &db_postgres.ConnectionRepository{Pool: pool, Cipher: newTestCipher(t, tenant.ID)}
	connection := testConnection(t, tenant.ID, now)
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("Save: %v", err)
	}

	found, err := connections.Find(ctx, tenant.ID, connection.ID)
	if err != nil || found == nil || found.SecretReference != "env:OIDC_SECRET" {
		t.Fatalf("Find=(%+v,%v), want unchanged env: reference", found, err)
	}
	row, err := db_postgres.New(pool).FindIdentityProviderConnection(ctx, db_postgres.FindIdentityProviderConnectionParams{
		TenantID: tenant.ID, ID: connection.ID,
	})
	if err != nil {
		t.Fatalf("raw find: %v", err)
	}
	if len(row.SecretCiphertext) != 0 {
		t.Fatal("expected no ciphertext for a legacy env: reference")
	}
}

// シークレットを渡さない更新は、平文の列に残る env: の参照も、暗号化したシークレットも変えない。
// 渡した更新は、もう一方の列を空にして入れ替える。
func TestConnectionRepositoryUpdateReplacesOnlyAProvidedSecret(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	connections := &db_postgres.ConnectionRepository{Pool: pool, Cipher: newTestCipher(t, tenant.ID)}
	connection := testConnection(t, tenant.ID, now)
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("Save: %v", err)
	}

	for _, step := range []struct{ secret, want string }{
		{"", "env:OIDC_SECRET"}, {"real-secret", "real-secret"}, {"", "real-secret"}, {"env:OTHER", "env:OTHER"},
	} {
		saved, err := connections.Update(ctx, tenant.ID, connection.ID, step.secret, func(c *federationdomain.IdentityProviderConnection) error {
			c.DisplayName += "."
			return nil
		})
		if err != nil || saved == nil || saved.SecretReference != "" || !saved.ClientSecretConfigured {
			t.Fatalf("Update(%q)=(%+v,%v), want a configured secret without its value", step.secret, saved, err)
		}
		found, err := connections.Find(ctx, tenant.ID, connection.ID)
		if err != nil || found == nil || found.SecretReference != step.want || found.DisplayName != saved.DisplayName {
			t.Fatalf("Find after Update(%q)=(%+v,%v), want secret %q", step.secret, found, err, step.want)
		}
	}
}

func TestConnectionRepositoryRoundTrip(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), pgtest.Now()
	connections := &db_postgres.ConnectionRepository{Pool: pool}
	connection := testConnection(t, tenant.ID, now)
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatalf("Save connection: %v", err)
	}
	if found, err := connections.Find(ctx, tenant.ID, connection.ID); err != nil || found == nil || found.SecretReference != connection.SecretReference {
		t.Fatalf("Find connection=(%+v,%v)", found, err)
	}
}

func TestAttemptStoreConsumesOnceAndScopesTenant(t *testing.T) {
	pool := pgtest.Require(t)
	tenantA, tenantB := pgfixtures.SeedTenant(t, pool), pgfixtures.SeedTenant(t, pool)
	ctx, now := context.Background(), time.Now().UTC()
	connections := &db_postgres.ConnectionRepository{Pool: pool}
	connection := testConnection(t, tenantA.ID, now)
	if err := connections.Create(ctx, connection); err != nil {
		t.Fatal(err)
	}
	attempts := &db_postgres.AttemptStore{Pool: pool}
	attempt := &federationdomain.FederatedLoginAttempt{
		State: "state", TenantID: tenantA.ID, ProviderID: connection.ID, Protocol: federationdomain.ProtocolOIDC,
		CreatedAt: now, ExpiresAt: now.Add(time.Minute),
	}
	if err := attempts.Create(ctx, attempt); err != nil {
		t.Fatal(err)
	}
	if _, err := attempts.Consume(ctx, tenantB.ID, attempt.State, now); !errors.Is(err, federationports.ErrAttemptNotFound) {
		t.Fatalf("cross tenant err=%v", err)
	}
	if _, err := attempts.Consume(ctx, tenantA.ID, attempt.State, now); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if _, err := attempts.Consume(ctx, tenantA.ID, attempt.State, now); !errors.Is(err, federationports.ErrAttemptConsumed) {
		t.Fatalf("second consume err=%v", err)
	}
}

func testConnection(t *testing.T, tenantID string, now time.Time) *federationdomain.IdentityProviderConnection {
	t.Helper()
	return &federationdomain.IdentityProviderConnection{
		ID: pgfixtures.NewUUID(t), TenantID: tenantID, DisplayName: "OIDC",
		Protocol: federationdomain.ProtocolOIDC, Status: federationdomain.ConnectionActive,
		Issuer: "https://idp.example", ClientID: "client", SecretReference: "env:OIDC_SECRET",
		AuthorizationEndpoint: "https://idp.example/auth", TokenEndpoint: "https://idp.example/token",
		JWKSURI:       "https://idp.example/jwks",
		ClaimMapping:  federationdomain.ClaimMapping{Subject: "sub", Username: "email"},
		LinkingPolicy: federationdomain.LinkingNone, CreatedAt: now, UpdatedAt: now,
	}
}
