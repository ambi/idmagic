package keys_vault_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingpostgres "github.com/ambi/idmagic/idmagic/signingkeys/internal/db_postgres"
	adaptercrypto "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_vault"
	contract "github.com/ambi/idmagic/idmagic/signingkeys/internal/testing_contract"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

//spec:covers REQ-SIGNINGKEYS-015: Vault の OIDC の鍵が用途と方式、署名とローテーションの共有契約を満たすこと。
func TestOIDCSigningKeyContract(t *testing.T) {
	contract.RunRS256Usages(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		return contract.Fixture{Store: adaptercrypto.NewVaultKeyStore(newFakeTransit(), "oidc-test-"), Context: tenantCtx()}
	})
}

//spec:covers REQ-SIGNINGKEYS-015: 別の API プロセス相当の Vault ストアが、発行済みの鍵と公開の猶予、別プロセスでの回転と無効化を永続状態から読み直せること。
func TestVaultOIDCSigningKeySurvivesAnotherProcess(t *testing.T) {
	db := pgtest.Require(t)
	now := pgtest.Now()
	tenantID := uuid.NewV4().String()
	tenant := &tenancydomain.Tenant{ID: tenantID, Realm: "oidc-" + tenantID, DisplayName: "OIDC", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := testing_tenant.Put(t.Context(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	engine := newFakeTransit()
	states := signingpostgres.VaultKeyStateStore{Pool: db}
	first := adaptercrypto.NewVaultKeyStoreWithState(engine, "oidc-restart-", states)
	ctx := signingports.WithKeyUsage(tenantports.WithTenant(t.Context(), tenant, "", ""), signingdomain.KeyUsageOIDCSigning)
	old, err := first.Provision(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	second := adaptercrypto.NewVaultKeyStoreWithState(engine, "oidc-restart-", states)
	if keys, err := second.ListPublicKeys(ctx, now); err != nil || len(keys) != 1 || keys[0].Kid != old.Kid {
		t.Fatalf("another process lost issued OIDC key: %+v err=%v", keys, err)
	}
	next, err := first.Rotate(ctx, now.Add(time.Hour), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	active, err := second.GetActiveKey(ctx, now.Add(time.Hour))
	if err != nil || active.Kid != next.Kid || active.Alg != "RS256" || len(active.CertificateDER) != 0 {
		t.Fatalf("another process missed rotation: %+v err=%v", active, err)
	}
	if keys, err := second.ListPublicKeys(ctx, now.Add(90*time.Minute)); err != nil || len(keys) != 2 {
		t.Fatalf("another process lost the overlap: %+v err=%v", keys, err)
	}
	stored, err := second.FindByKID(ctx, old.Kid)
	if err != nil || stored == nil || stored.Alg != "RS256" {
		t.Fatalf("another process lost old key metadata: %+v err=%v", stored, err)
	}
	signer, ok := stored.PrivateKey.(crypto.Signer)
	if !ok {
		t.Fatal("restored OIDC key has no signer")
	}
	digest := sha256.Sum256([]byte("restored OIDC key"))
	sig, err := signer.Sign(rand.Reader, digest[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if err := rsa.VerifyPKCS1v15(stored.PublicKey.(*rsa.PublicKey), crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("restored signer used the wrong Vault version: %v", err)
	}
	if scopes, err := second.KeyScopes(ctx); err != nil || len(scopes) != 1 || scopes[0] != signingports.DefaultKeyScope {
		t.Fatalf("another process cannot enumerate OIDC key sets: %v err=%v", scopes, err)
	}
	if _, changed, err := second.Disable(ctx, old.Kid); err != nil || !changed {
		t.Fatalf("disable stored OIDC key: changed=%v err=%v", changed, err)
	}
	if keys, err := first.ListPublicKeys(ctx, now.Add(90*time.Minute)); err != nil || len(keys) != 1 || keys[0].Kid != next.Kid {
		t.Fatalf("first process kept the disabled OIDC key: %+v err=%v", keys, err)
	}
}

//spec:covers REQ-SIGNINGKEYS-007: PostgreSQL の公開状態から再構築した Vault ストアが、最新バージョンを署名用にせず、有効と準備済みの選択を共有すること。
func TestVaultPreparedSelectionSurvivesRestart(t *testing.T) {
	db := pgtest.Require(t)
	now := pgtest.Now()
	tenant := &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	ctx := signingports.WithKeyUsage(tenantports.WithTenant(context.Background(), tenant, "", ""), signingdomain.KeyUsageXMLFederationSigning)
	engine := newFakeTransit()
	newStore := func() *adaptercrypto.VaultKeyStore {
		return adaptercrypto.NewVaultKeyStoreWithState(engine, "idmagic-signing-", signingpostgres.VaultKeyStateStore{Pool: db})
	}
	first := newStore()
	old, err := first.Provision(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := first.Prepare(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if !prepared.Changed || prepared.Next.Active {
		t.Fatalf("prepare: %+v", prepared)
	}
	restarted := newStore()
	current, err := restarted.GetActiveKey(ctx, time.Now().UTC())
	if err != nil || current.Kid != old.Kid {
		t.Fatalf("restart selected new key: %v %+v", err, current)
	}
	state, err := (signingpostgres.VaultKeyStateStore{Pool: db}).Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range state.Records {
		if record.Key.PrivateKey != nil {
			t.Fatal("Vault private key escaped into PostgreSQL")
		}
	}
	again, err := restarted.Prepare(ctx, now.Add(time.Hour))
	if err != nil || again.Changed || again.Next.Kid != prepared.Next.Kid {
		t.Fatalf("restart lost prepared key: %v %+v", err, again)
	}
	activated, err := restarted.Activate(ctx, prepared.Next.Kid, now.Add(24*time.Hour), 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	current, err = first.GetActiveKey(ctx, time.Now().UTC())
	if err != nil || current.Kid != activated.Next.Kid {
		t.Fatal("another process retained the old selection")
	}
	digest := sha256.Sum256([]byte("XML signature after restart"))
	signature, err := current.PrivateKey.(crypto.Signer).Sign(rand.Reader, digest[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if err := rsa.VerifyPKCS1v15(current.PublicKey.(*rsa.PublicKey), crypto.SHA256, digest[:], signature); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-SIGNINGKEYS-006: Vault の準備と切り替えはメモリと PostgreSQL の提供元と同じ共有契約を満たすこと。
func TestVaultPreparedKeyContract(t *testing.T) {
	contract.Run(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		return contract.Fixture{Store: adaptercrypto.NewVaultKeyStore(newFakeTransit(), "idmagic-signing-"), Context: tenantCtx()}
	})
}

//spec:covers REQ-SIGNINGKEYS-003: Vault のスコープの列挙は、メモリの状態ストアでも PostgreSQL の状態ストアでも共有契約を満たすこと。
func TestVaultKeyScopesContract(t *testing.T) {
	t.Run("memory state", func(t *testing.T) {
		contract.RunKeyScopes(t, func(t *testing.T) contract.Fixture {
			t.Helper()
			return contract.Fixture{Store: adaptercrypto.NewVaultKeyStore(newFakeTransit(), "idmagic-signing-"), Context: tenantCtx()}
		})
	})
	t.Run("postgres state", func(t *testing.T) {
		contract.RunKeyScopes(t, func(t *testing.T) contract.Fixture {
			t.Helper()
			db := pgtest.Require(t)
			// パッケージ内のテストが共有するデータベースで、ほかのテストの状態を見ない新しいテナントを使う。
			now := pgtest.Now()
			id := uuid.NewV4().String()
			tenant := &tenancydomain.Tenant{ID: id, Realm: "contract-" + id, DisplayName: "Contract", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
			if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
				t.Fatal(err)
			}
			store := adaptercrypto.NewVaultKeyStoreWithState(newFakeTransit(), "idmagic-signing-", signingpostgres.VaultKeyStateStore{Pool: db})
			return contract.Fixture{Store: store, Context: tenantports.WithTenant(context.Background(), tenant, "", "")}
		})
	})
}

type failingStateStore struct {
	adaptercrypto.KeyStateStore
	fail bool
}

//spec:covers REQ-SIGNINGKEYS-010: Vault の鍵とバージョンを残し、メモリと PostgreSQL の状態保存先で無効化の契約を満たす。
func TestVaultDisableKeyContract(t *testing.T) {
	t.Run("memory state", func(t *testing.T) {
		contract.RunDisable(t, func(t *testing.T) contract.Fixture {
			t.Helper()
			return contract.Fixture{Store: adaptercrypto.NewVaultKeyStore(newFakeTransit(), "idmagic-signing-"), Context: tenantCtx()}
		})
	})
	t.Run("postgres state", func(t *testing.T) {
		contract.RunDisable(t, func(t *testing.T) contract.Fixture {
			t.Helper()
			db := pgtest.Require(t)
			now := pgtest.Now()
			id := uuid.NewV4().String()
			tenant := &tenancydomain.Tenant{ID: id, Realm: "disable-" + id, DisplayName: "Contract", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
			if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
				t.Fatal(err)
			}
			other := *tenant
			other.ID = uuid.NewV4().String()
			other.Realm = "disable-" + other.ID
			if err := tenancy.NewPostgresModule(db).TenantRepo.Create(context.Background(), &other); err != nil {
				t.Fatal(err)
			}
			store := adaptercrypto.NewVaultKeyStoreWithState(newFakeTransit(), "idmagic-signing-", signingpostgres.VaultKeyStateStore{Pool: db})
			return contract.Fixture{Store: store, Context: tenantports.WithTenant(context.Background(), tenant, "", ""), OtherTenantID: other.ID}
		})
	})
}

func (s *failingStateStore) Update(ctx context.Context, update func(*adaptercrypto.KeySetState) error) error {
	return s.KeyStateStore.Update(ctx, func(state *adaptercrypto.KeySetState) error {
		if err := update(state); err != nil {
			return err
		}
		if s.fail {
			return errors.New("state persistence failed")
		}
		return nil
	})
}

//spec:covers REQ-SIGNINGKEYS-007: Vault のバージョンを作った後に状態の保存が失敗しても、有効な選択を保つこと。
func TestVaultPreparationPersistenceFailureKeepsTheSigningKey(t *testing.T) {
	state := &failingStateStore{KeyStateStore: adaptercrypto.NewMemoryKeyStateStore()}
	engine := newFakeTransit()
	ctx := signingports.WithKeyUsage(tenantCtx(), signingdomain.KeyUsageXMLFederationSigning)
	store := adaptercrypto.NewVaultKeyStoreWithState(engine, "idmagic-signing-", state)
	old, err := store.Provision(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	state.fail = true
	if _, err := store.Prepare(ctx, time.Now().UTC()); err == nil {
		t.Fatal("persist failure was ignored")
	}
	state.fail = false
	current, err := adaptercrypto.NewVaultKeyStoreWithState(engine, "idmagic-signing-", state).GetActiveKey(ctx, time.Now().UTC())
	if err != nil || current.Kid != old.Kid {
		t.Fatal("orphaned Vault version became active")
	}
}

//spec:covers REQ-SIGNINGKEYS-016: Vault の提供元は、メモリと PostgreSQL のどちらの状態保存先でも、読み取りで鍵を作らず、作成の操作だけが鍵の集合を始めること。
func TestVaultProvisionContract(t *testing.T) {
	t.Run("memory state", func(t *testing.T) {
		contract.RunProvision(t, func(t *testing.T) contract.Fixture {
			t.Helper()
			return contract.Fixture{Store: adaptercrypto.NewVaultKeyStore(newFakeTransit(), "idmagic-signing-"), Context: tenantCtx()}
		})
	})
	t.Run("postgres state", func(t *testing.T) {
		contract.RunProvision(t, func(t *testing.T) contract.Fixture {
			t.Helper()
			db := pgtest.Require(t)
			now := pgtest.Now()
			id := uuid.NewV4().String()
			tenant := &tenancydomain.Tenant{ID: id, Realm: "provision-" + id, DisplayName: "Provision", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
			if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
				t.Fatal(err)
			}
			store := adaptercrypto.NewVaultKeyStoreWithState(newFakeTransit(), "idmagic-signing-", signingpostgres.VaultKeyStateStore{Pool: db})
			return contract.Fixture{Store: store, Context: tenantports.WithTenant(context.Background(), tenant, "", "")}
		})
	})
}
