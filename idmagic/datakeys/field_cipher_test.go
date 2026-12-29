package datakeys

import (
	"context"
	"errors"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/datakeys/internal/db_postgres"
	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	datakeysports "github.com/ambi/idmagic/idmagic/datakeys/internal/ports"
	datakeysusecases "github.com/ambi/idmagic/idmagic/datakeys/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
)

func newTestFieldCipher(t *testing.T) (*FieldCipher, datakeysusecases.Deps) {
	t.Helper()
	repo := &db_postgres.DataKeyRepository{Pool: rows.DB(t)}
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatalf("NewMasterKeyProvider failed: %v", err)
	}
	crypto := envelope_crypto.NewTinkEnvelopeCrypto(master)
	deps := datakeysusecases.Deps{Repository: repo, Crypto: crypto}
	cache := datakeysusecases.NewDataKeyCache(repo, crypto)
	deps.Cache = cache
	return &FieldCipher{Repository: repo, Cache: cache, Crypto: crypto}, deps
}

// TestFieldCipherEncryptDecryptRoundTrip covers the T005 repository
// migration path: a field (e.g. MFA TOTP seed) encrypted with the tenant's
// active DEK must decrypt back to the original plaintext.
func TestFieldCipherEncryptDecryptRoundTrip(t *testing.T) {
	fc, deps := newTestFieldCipher(t)
	ctx := context.Background()
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatalf("BootstrapTenantDataKey failed: %v", err)
	}

	version, ciphertext, err := fc.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if version != 1 {
		t.Fatalf("expected key version 1, got %d", version)
	}

	plaintext, err := fc.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if plaintext != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("unexpected plaintext: %s", plaintext)
	}
}

//spec:covers REQ-DATAKEYS-002: 実際の FieldCipher 配線でも、回転前の暗号文は retiring 鍵で復号できる。
func TestFieldCipherDecryptsExistingCiphertextAfterRotation(t *testing.T) {
	fieldCipher, deps := newTestFieldCipher(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), now); err != nil {
		t.Fatal(err)
	}
	version, ciphertext, err := fieldCipher.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := datakeysusecases.RotateTenantDataKey(ctx, deps, rows.ID("tenant-a"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	plaintext, err := fieldCipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	if plaintext != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("plaintext=%q", plaintext)
	}
}

//spec:covers EX-DATAKEYS-003-01: retiring のバージョン 1 を disable すると保存先で disabled になり、キャッシュ済みだったバージョン 1 の暗号文の復号が ErrDataKeyUnavailable で拒否される。
func TestFieldCipherDecryptFailsClosedAfterDisablingTheRetiringVersion(t *testing.T) {
	fieldCipher, deps := newTestFieldCipher(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), now); err != nil {
		t.Fatal(err)
	}
	version, ciphertext, err := fieldCipher.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := datakeysusecases.RotateTenantDataKey(ctx, deps, rows.ID("tenant-a"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// disable の前に retiring のバージョン 1 で復号が通ることを確かめ、バージョン 1 の DEK をキャッシュに載せる。
	if _, err := fieldCipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext); err != nil {
		t.Fatalf("Decrypt under retiring v1 failed: %v", err)
	}

	if err := datakeysusecases.DisableTenantDataKey(ctx, deps, rows.ID("tenant-a"), version, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	disabled, err := deps.Repository.FindByVersion(ctx, rows.ID("tenant-a"), version)
	if err != nil {
		t.Fatal(err)
	}
	if disabled.Status != datakeysdomain.DataKeyStatusDisabled {
		t.Fatalf("v1 status = %s, want disabled", disabled.Status)
	}
	plaintext, err := fieldCipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext)
	if !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("Decrypt under disabled v1 = (%q, %v), want ErrDataKeyUnavailable", plaintext, err)
	}
}

// otherProcessFieldCipher は、同じ保存先を見る別のプロセスの FieldCipher を作る。ライフサイクルの操作はこのキャッシュへ届かない。
func otherProcessFieldCipher(deps datakeysusecases.Deps) *FieldCipher {
	return &FieldCipher{Repository: deps.Repository, Cache: datakeysusecases.NewDataKeyCache(deps.Repository, deps.Crypto), Crypto: deps.Crypto}
}

//spec:covers EX-DATAKEYS-002-02: プロセス A がローテーションすると、バージョン 1 を保持するプロセス B の次の暗号化はバージョン 2 を使い、バージョン 1 の暗号文も復号できる。
func TestFieldCipherOtherProcessEncryptsWithTheRotatedVersion(t *testing.T) {
	fieldCipher, deps := newTestFieldCipher(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), now); err != nil {
		t.Fatal(err)
	}
	other := otherProcessFieldCipher(deps)
	oldVersion, oldCiphertext, err := other.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := datakeysusecases.RotateTenantDataKey(ctx, deps, rows.ID("tenant-a"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	newVersion, newCiphertext, err := other.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-2:totp", "secret", "KRSXG5CTMVRXEZLU")
	if err != nil {
		t.Fatal(err)
	}
	if newVersion != oldVersion+1 {
		t.Fatalf("Encrypt in the other process used version %d, want %d", newVersion, oldVersion+1)
	}
	for _, sealed := range []struct {
		name       string
		recordID   string
		version    int
		ciphertext []byte
		want       string
	}{
		{"retiring", "user-1:totp", oldVersion, oldCiphertext, "JBSWY3DPEHPK3PXP"},
		{"active", "user-2:totp", newVersion, newCiphertext, "KRSXG5CTMVRXEZLU"},
	} {
		for processName, cipher := range map[string]*FieldCipher{"operating": fieldCipher, "other": other} {
			plaintext, err := cipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", sealed.recordID, "secret", sealed.version, sealed.ciphertext)
			if err != nil || plaintext != sealed.want {
				t.Fatalf("%s process, %s version: Decrypt = (%q, %v), want %q", processName, sealed.name, plaintext, err, sealed.want)
			}
		}
	}
}

//spec:covers EX-DATAKEYS-003-02: プロセス A がバージョン 1 を無効化または破棄すると、バージョン 1 を保持するプロセス B のバージョン 1 の復号は拒否され、バージョン 2 の復号は成功する。
func TestFieldCipherOtherProcessStopsDecryptingAfterLockout(t *testing.T) {
	for name, lockOut := range map[string]func(context.Context, datakeysusecases.Deps, int, time.Time) error{
		"disable": func(ctx context.Context, deps datakeysusecases.Deps, version int, now time.Time) error {
			return datakeysusecases.DisableTenantDataKey(ctx, deps, rows.ID("tenant-a"), version, now)
		},
		"destroy": func(ctx context.Context, deps datakeysusecases.Deps, version int, now time.Time) error {
			return datakeysusecases.DestroyTenantDataKey(ctx, deps, rows.ID("tenant-a"), version, now)
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, deps := newTestFieldCipher(t)
			ctx := context.Background()
			now := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
			if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), now); err != nil {
				t.Fatal(err)
			}
			other := otherProcessFieldCipher(deps)
			lockedVersion, lockedCiphertext, err := other.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := datakeysusecases.RotateTenantDataKey(ctx, deps, rows.ID("tenant-a"), now.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			activeVersion, activeCiphertext, err := other.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-2:totp", "secret", "KRSXG5CTMVRXEZLU")
			if err != nil {
				t.Fatal(err)
			}
			// 操作の前に復号が通ることを確かめ、バージョン 1 の DEK を別のプロセスの保持に載せる。
			if _, err := other.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", lockedVersion, lockedCiphertext); err != nil {
				t.Fatalf("Decrypt before the lockout failed: %v", err)
			}

			if err := lockOut(ctx, deps, lockedVersion, now.Add(2*time.Hour)); err != nil {
				t.Fatal(err)
			}

			plaintext, err := other.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", lockedVersion, lockedCiphertext)
			if !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
				t.Fatalf("Decrypt under the locked version = (%q, %v), want ErrDataKeyUnavailable", plaintext, err)
			}
			plaintext, err = other.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-2:totp", "secret", activeVersion, activeCiphertext)
			if err != nil || plaintext != "KRSXG5CTMVRXEZLU" {
				t.Fatalf("Decrypt under the active version = (%q, %v)", plaintext, err)
			}
		})
	}
}

// unreadableDataKeyRepository は、保存先へ到達できない間の読み取りを失敗させる。
type unreadableDataKeyRepository struct {
	datakeysports.DataKeyRepository
	unreadable bool
}

var errDataKeyStoreUnreachable = errors.New("fake: data key store unreachable")

func (r *unreadableDataKeyRepository) FindActive(ctx context.Context, tenantID string) (*datakeysdomain.TenantDataEncryptionKey, error) {
	if r.unreadable {
		return nil, errDataKeyStoreUnreachable
	}
	return r.DataKeyRepository.FindActive(ctx, tenantID)
}

func (r *unreadableDataKeyRepository) FindByVersion(ctx context.Context, tenantID string, version int) (*datakeysdomain.TenantDataEncryptionKey, error) {
	if r.unreadable {
		return nil, errDataKeyStoreUnreachable
	}
	return r.DataKeyRepository.FindByVersion(ctx, tenantID, version)
}

//spec:covers REQ-DATAKEYS-003: バージョンの状態を読めない間は、保持した DEK があっても暗号化と復号に失敗し、読めるようになれば戻る。
func TestFieldCipherFailsClosedWhileKeyStateIsUnreadable(t *testing.T) {
	_, deps := newTestFieldCipher(t)
	ctx := context.Background()
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	repository := &unreadableDataKeyRepository{DataKeyRepository: deps.Repository}
	cipher := &FieldCipher{Repository: repository, Cache: datakeysusecases.NewDataKeyCache(repository, deps.Crypto), Crypto: deps.Crypto}
	version, ciphertext, err := cipher.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}

	repository.unreadable = true
	if _, _, err := cipher.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP"); !errors.Is(err, errDataKeyStoreUnreachable) {
		t.Fatalf("Encrypt while unreadable: err = %v", err)
	}
	if plaintext, err := cipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext); !errors.Is(err, errDataKeyStoreUnreachable) {
		t.Fatalf("Decrypt while unreadable = (%q, %v)", plaintext, err)
	}

	repository.unreadable = false
	if plaintext, err := cipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext); err != nil || plaintext != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("Decrypt after recovery = (%q, %v)", plaintext, err)
	}
}

// migratedFieldMigrator は、再暗号化ジョブがすべての参照を active のバージョンへ移し終えた状態を表す。
type migratedFieldMigrator struct{}

func (migratedFieldMigrator) ReencryptBatch(context.Context, string, int, int, []int32) (int, error) {
	return 0, nil
}

func (migratedFieldMigrator) PendingCount(context.Context, string, int) (int, error) {
	return 0, nil
}

//spec:covers EX-DATAKEYS-005-01: 参照がすべて移行済みならバージョン 1 は destroyed になって wrapped_dek が消え、キャッシュを作り直してもバージョン 1 の暗号文を復号できない。
func TestFieldCipherCannotDecryptUnderADestroyedVersion(t *testing.T) {
	fieldCipher, deps := newTestFieldCipher(t)
	migrators := datakeysusecases.NewMigratorRegistry()
	migrators.Register("mfa_totp_secret", migratedFieldMigrator{})
	deps.Migrators = migrators
	ctx := context.Background()
	now := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), now); err != nil {
		t.Fatal(err)
	}
	version, ciphertext, err := fieldCipher.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := datakeysusecases.RotateTenantDataKey(ctx, deps, rows.ID("tenant-a"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if err := datakeysusecases.DestroyTenantDataKey(ctx, deps, rows.ID("tenant-a"), version, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("DestroyTenantDataKey failed: %v", err)
	}
	destroyed, err := deps.Repository.FindByVersion(ctx, rows.ID("tenant-a"), version)
	if err != nil {
		t.Fatal(err)
	}
	if destroyed.Status != datakeysdomain.DataKeyStatusDestroyed || destroyed.WrappedDEK != nil {
		t.Fatalf("v1 status=%s wrapped_dek=%d byte(s), want destroyed with no wrapped_dek", destroyed.Status, len(destroyed.WrappedDEK))
	}
	// 別のレプリカや再起動後のワーカーのように、バージョン 1 を一度もキャッシュしていない FieldCipher でも同じである。
	freshCipher := &FieldCipher{Repository: deps.Repository, Cache: datakeysusecases.NewDataKeyCache(deps.Repository, deps.Crypto), Crypto: deps.Crypto}
	for name, cipher := range map[string]*FieldCipher{"same cache": fieldCipher, "fresh cache": freshCipher} {
		plaintext, err := cipher.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext)
		if !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
			t.Fatalf("%s: Decrypt under destroyed v1 = (%q, %v), want ErrDataKeyUnavailable", name, plaintext, err)
		}
	}
}

// TestFieldCipherEncryptBootstrapsFirstDataKey mirrors SigningKeys' lazy
// per-tenant key creation (docs/modules/data-keys/features/lifecycle.md): a tenant's first
// encrypt call must not require a separate provisioning step to have
// already run BootstrapTenantDataKey.
func TestFieldCipherEncryptBootstrapsFirstDataKey(t *testing.T) {
	fc, _ := newTestFieldCipher(t)
	ctx := context.Background()

	version, ciphertext, err := fc.Encrypt(ctx, rows.ID("other-tenant"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt failed to lazily bootstrap a data key: %v", err)
	}
	if version != 1 {
		t.Fatalf("expected first bootstrapped key version 1, got %d", version)
	}

	plaintext, err := fc.Decrypt(ctx, rows.ID("other-tenant"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if plaintext != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("unexpected plaintext: %s", plaintext)
	}
}

// TestFieldCipherDecryptFailsClosedAcrossRecords ensures ciphertext cannot be
// decrypted under a different record id (AAD binding) — e.g. one
// user's encrypted secret cannot be replayed onto another user's row.
func TestFieldCipherDecryptFailsClosedAcrossRecords(t *testing.T) {
	fc, deps := newTestFieldCipher(t)
	ctx := context.Background()
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatalf("BootstrapTenantDataKey failed: %v", err)
	}

	version, ciphertext, err := fc.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	if _, err := fc.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-2:totp", "secret", version, ciphertext); err == nil {
		t.Fatal("expected Decrypt to fail-closed for a mismatched record id")
	} else if !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("expected ErrDataKeyUnavailable, got %v", err)
	}
}

// TestFieldCipherDecryptFailsClosedForWrongKeyVersion: a
// ciphertext encrypted under one DEK version must not decrypt under a
// different (but validly wrapped) version's key material — the AEAD
// authentication tag only verifies against the exact key that produced it,
// so an attacker who rewrites a row's stored key_version (or a bug that
// mismatches ciphertext/version) cannot silently decrypt to a garbled or
// substituted plaintext; it must fail-closed instead.
func TestFieldCipherDecryptFailsClosedForWrongKeyVersion(t *testing.T) {
	fc, deps := newTestFieldCipher(t)
	ctx := context.Background()
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatalf("BootstrapTenantDataKey failed: %v", err)
	}
	version, ciphertext, err := fc.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if _, err := datakeysusecases.RotateTenantDataKey(ctx, deps, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatalf("RotateTenantDataKey failed: %v", err)
	}

	if _, err := fc.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version+1, ciphertext); err == nil {
		t.Fatal("expected Decrypt to fail-closed when the claimed key version does not match the one that encrypted the ciphertext")
	} else if !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("expected ErrDataKeyUnavailable, got %v", err)
	}
}

// unwrapUnavailableMasterKeyProvider wraps a real MasterKeyProvider but lets
// tests flip Unwrap into failure — simulating a master-key provider (e.g.
// OpenBao) going unreachable strictly between a successful Wrap (earlier,
// while healthy) and a later Decrypt (the provider-outage scenario).
type unwrapUnavailableMasterKeyProvider struct {
	envelope_crypto.MasterKeyProvider
	unwrapUnavailable bool
}

func (p *unwrapUnavailableMasterKeyProvider) UnwrapDataKey(ctx context.Context, tenantID string, wrapped []byte, masterKeyID string) ([]byte, error) {
	if p.unwrapUnavailable {
		return nil, errors.New("fake: master key provider unreachable")
	}
	return p.MasterKeyProvider.UnwrapDataKey(ctx, tenantID, wrapped, masterKeyID)
}

func (p *unwrapUnavailableMasterKeyProvider) Healthy(ctx context.Context) bool {
	return !p.unwrapUnavailable && p.MasterKeyProvider.Healthy(ctx)
}

// TestFieldCipherDecryptFailsClosedWhenProviderUnavailable:
// once a secret is already encrypted, a master-key provider outage (OpenBao
// down/restarting) must deny decryption rather than serve stale cached
// plaintext or fall back to any other path.
func TestFieldCipherDecryptFailsClosedWhenProviderUnavailable(t *testing.T) {
	repo := &db_postgres.DataKeyRepository{Pool: rows.DB(t)}
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatalf("NewMasterKeyProvider failed: %v", err)
	}
	provider := &unwrapUnavailableMasterKeyProvider{MasterKeyProvider: master}
	crypto := envelope_crypto.NewTinkEnvelopeCrypto(provider)
	cache := datakeysusecases.NewDataKeyCache(repo, crypto)
	fc := &FieldCipher{Repository: repo, Cache: cache, Crypto: crypto}
	deps := datakeysusecases.Deps{Repository: repo, Crypto: crypto, Cache: cache}
	ctx := context.Background()
	if _, err := datakeysusecases.BootstrapTenantDataKey(ctx, deps, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatalf("BootstrapTenantDataKey failed: %v", err)
	}
	version, ciphertext, err := fc.Encrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// A fresh cache forces GetByVersion to re-unwrap rather than serve a
	// value cached from before the outage, matching a worker restart or a
	// second replica that never had it cached.
	cache = datakeysusecases.NewDataKeyCache(repo, crypto)
	fc = &FieldCipher{Repository: repo, Cache: cache, Crypto: crypto}
	provider.unwrapUnavailable = true

	if _, err := fc.Decrypt(ctx, rows.ID("tenant-a"), "Authentication", "mfa_factors", "user-1:totp", "secret", version, ciphertext); err == nil {
		t.Fatal("expected Decrypt to fail-closed while the master key provider is unavailable")
	}
}
