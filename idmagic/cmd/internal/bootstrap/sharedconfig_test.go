package bootstrap

import (
	"context"
	"strings"
	"testing"
)

func TestLoadSharedConfigPostgresRequiresDatabaseURL(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"PERSISTENCE": "postgres"}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("err=%v, want a DATABASE_URL required error", err)
	}
}

// TestLoadSharedConfigPostgresRequiresExplicitKeyProvider covers
// 未指定を既定として通すと、秘密鍵がバックアップに入る構成が誰も選ばないまま
// 成立する。
//
//spec:covers REQ-SIGNINGKEYS-012: 鍵素材が永続化される配備では鍵の保管先を運用者が選ぶ。
func TestLoadSharedConfigPostgresRequiresExplicitKeyProvider(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{
		"PERSISTENCE": "postgres", "DATABASE_URL": "postgres://idmagic@db.internal:5432/idmagic",
	}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "KEY_PROVIDER") {
		t.Fatalf("err=%v, want a KEY_PROVIDER required error", err)
	}
}

func TestLoadSharedConfigMemoryDoesNotRequireDatabaseURL(t *testing.T) {
	t.Parallel()
	cfg := loadSharedConfigOrFatal(t, map[string]string{})
	if cfg.Persistence != "memory" {
		t.Fatalf("Persistence = %q, want default memory", cfg.Persistence)
	}
}

// worker も SET に署名するので、ISSUER は API だけでなく共有の設定として読む。
func TestLoadSharedConfigReadsIssuer(t *testing.T) {
	t.Parallel()
	if cfg := loadSharedConfigOrFatal(t, map[string]string{}); cfg.Issuer != "http://localhost:8080" {
		t.Errorf("default Issuer = %q, want http://localhost:8080", cfg.Issuer)
	}
	if cfg := loadSharedConfigOrFatal(t, map[string]string{"ISSUER": "https://idp.example"}); cfg.Issuer != "https://idp.example" {
		t.Errorf("Issuer = %q, want https://idp.example", cfg.Issuer)
	}
	l := NewConfigLoader(stubEnv(map[string]string{"ISSUER": "not-a-url"}))
	LoadSharedConfig(l)
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "ISSUER") {
		t.Fatalf("err=%v, want an ISSUER absolute-URL error", err)
	}
}

// 失効の反応器は Dependencies.Issuer で SET に署名する。Assemble が写し忘れると、worker は空の iss で署名に失敗する。
func TestAssembleHandsTheIssuerToTheDependencies(t *testing.T) {
	cfg := loadSharedConfigOrFatal(t, map[string]string{"ISSUER": "https://idp.example"})
	deps, err := Assemble(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer deps.Close()
	if deps.Issuer != "https://idp.example" {
		t.Fatalf("Dependencies.Issuer = %q, want https://idp.example", deps.Issuer)
	}
}

func TestLoadSharedConfigRejectsUnknownPersistence(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"PERSISTENCE": "sqlite"}))
	LoadSharedConfig(l)
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "PERSISTENCE") {
		t.Fatalf("err=%v, want unsupported PERSISTENCE error", err)
	}
}

// TestLoadSharedConfigRejectsUnknownAdapterSelectors covers REQ-SYSTEM-016:
// an operator typo must not silently select the no-op or local adapter.
func TestLoadSharedConfigRejectsUnknownAdapterSelectors(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{
		"OBSERVABILITY":     "open-telemetry",
		"KEY_PROVIDER":      "vaul",
		"DATA_KEY_PROVIDER": "open-bao",
	}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil {
		t.Fatal("expected unknown adapter selectors to fail startup validation")
	}
	for _, key := range []string{"OBSERVABILITY", "KEY_PROVIDER", "DATA_KEY_PROVIDER"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("aggregated error %q does not mention %s", err.Error(), key)
		}
	}
}

func TestLoadSharedConfigAuthZENRemoteRequiresURL(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"AUTHZEN": "remote"}))
	LoadSharedConfig(l)
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "AUTHZEN_URL") {
		t.Fatalf("err=%v, want an AUTHZEN_URL required error", err)
	}
}

func TestLoadSharedConfigAuthZENRemoteRejectsNonAbsoluteURL(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"AUTHZEN": "remote", "AUTHZEN_URL": "not-a-url"}))
	LoadSharedConfig(l)
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "AUTHZEN_URL") {
		t.Fatalf("err=%v, want an AUTHZEN_URL absolute-URL error", err)
	}
}

func TestLoadSharedConfigWebAuthnRequiresOriginsWhenRPIDSet(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"WEBAUTHN_RP_ID": "idp.example.com"}))
	LoadSharedConfig(l)
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "WEBAUTHN_RP_ORIGINS") {
		t.Fatalf("err=%v, want a WEBAUTHN_RP_ORIGINS required error", err)
	}
}

func TestLoadSharedConfigKeyProviderVaultRequiresAddrAndToken(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"KEY_PROVIDER": "vault"}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "VAULT_ADDR") || !strings.Contains(err.Error(), "VAULT_TOKEN") {
		t.Fatalf("err=%v, want both VAULT_ADDR and VAULT_TOKEN reported together", err)
	}
}

func TestLoadSharedConfigKeyProviderVaultCaseInsensitive(t *testing.T) {
	t.Parallel()
	cfg := loadSharedConfigOrFatal(t, map[string]string{
		"KEY_PROVIDER": "VAULT", "VAULT_ADDR": "https://vault.example.com", "VAULT_TOKEN": "t",
	})
	if cfg.KeyProvider != "vault" {
		t.Fatalf("KeyProvider = %q, want normalized \"vault\"", cfg.KeyProvider)
	}
}

func TestLoadSharedConfigDataKeyProviderOpenBaoRequiresAddrAndToken(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"DATA_KEY_PROVIDER": "openbao"}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "OPENBAO_ADDR") || !strings.Contains(err.Error(), "OPENBAO_TOKEN") {
		t.Fatalf("err=%v, want both OPENBAO_ADDR and OPENBAO_TOKEN reported together", err)
	}
}

// OpenBao の Transit 鍵の名前は接頭辞とテナント ID から作る。Transit が受け付けない接頭辞は、
// 鍵を作る最初の暗号化まで待たずに起動時に拒否する。
func TestLoadSharedConfigOpenBaoDataKeyPrefix(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		prefix string // 空なら設定しない
		want   string
		ok     bool
	}{
		{"既定の接頭辞", "", "idmagic-datakeys", true},
		{"規則に合う接頭辞", "tenant_keys.v2", "tenant_keys.v2", true},
		{"スラッシュを含む接頭辞", "idmagic/datakeys", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := map[string]string{"DATA_KEY_PROVIDER": "openbao", "OPENBAO_ADDR": "https://openbao.internal:8200", "OPENBAO_TOKEN": "token"}
			if tc.prefix != "" {
				env["OPENBAO_DATA_KEY_PREFIX"] = tc.prefix
			}
			l := NewConfigLoader(stubEnv(env))
			cfg := LoadSharedConfig(l)
			err := l.Err()
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), "OPENBAO_DATA_KEY_PREFIX") {
					t.Fatalf("err = %v, want OPENBAO_DATA_KEY_PREFIX rejected", err)
				}
				return
			}
			if err != nil || cfg.OpenBaoDataKeyPrefix != tc.want {
				t.Fatalf("prefix = %q, err = %v; want %q", cfg.OpenBaoDataKeyPrefix, err, tc.want)
			}
		})
	}
}

// TestLoadSharedConfigReportsEveryUnrelatedProblemTogether guards
// surface from one LoadSharedConfig call instead of stopping at the first.
//
//spec:covers REQ-SYSTEM-016: independent problems across unrelated fields must all
func TestLoadSharedConfigReportsEveryUnrelatedProblemTogether(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{
		"PERSISTENCE":  "postgres",
		"KEY_PROVIDER": "vault",
		"EMAIL_SENDER": "smtp",
	}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil {
		t.Fatal("expected an aggregated error")
	}
	for _, key := range []string{"DATABASE_URL", "VAULT_ADDR", "VAULT_TOKEN", "SMTP_HOST", "SMTP_FROM"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("aggregated error %q does not mention %s", err.Error(), key)
		}
	}
}

func TestLoadSharedConfigSecretsAreRedactedInLoaderErrors(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{
		"PERSISTENCE":             "postgres",
		"KEY_PROVIDER":            "local",
		"DATA_KEY_PROVIDER":       "static",
		"DATA_MASTER_KEYSET_FILE": "/run/secrets/data-master-keyset.json",
		"DATABASE_URL":            "postgres://user:hunter2@db.internal:5432/idmagic",
	}))
	cfg := LoadSharedConfig(l)
	if err := l.Err(); err != nil {
		t.Fatalf("LoadSharedConfig: %v", err)
	}
	if cfg.DatabaseURL.String() == "postgres://user:hunter2@db.internal:5432/idmagic" ||
		strings.Contains(cfg.DatabaseURL.String(), "hunter2") {
		t.Fatalf("DatabaseURL.String() leaked the DSN: %q", cfg.DatabaseURL.String())
	}
	if cfg.DatabaseURL.Value() != "postgres://user:hunter2@db.internal:5432/idmagic" {
		t.Fatal("DatabaseURL.Value() must still return the real DSN for the adapter that opens the pool")
	}
}
