package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/shared/security/envelope_cleartext/cleartexttest"
)

//spec:covers EX-DATAKEYS-011-01: PERSISTENCE=postgres で KEY_PROVIDER を書いても DATA_KEY_PROVIDER が無ければ、DATA_KEY_PROVIDER を名指す設定エラーで起動を拒否する。拒否は組み立ての前に起きるので、マスター鍵も DEK も作られない。
func TestLoadSharedConfigPostgresRequiresExplicitDataKeyProvider(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{
		"PERSISTENCE": "postgres", "DATABASE_URL": "postgres://idmagic@db.internal:5432/idmagic", "KEY_PROVIDER": "local",
	}))
	LoadSharedConfig(l)
	err := l.Err()
	if err == nil || !strings.Contains(err.Error(), "DATA_KEY_PROVIDER") {
		t.Fatalf("err=%v, want a DATA_KEY_PROVIDER required error", err)
	}
}

//spec:covers REQ-DATAKEYS-011: DEK を永続化しない構成では提供元を求めず、プロセスの中で生成した鍵を使う。
func TestMemoryPersistenceUsesAnInProcessMasterKeyWithoutDataKeyProvider(t *testing.T) {
	t.Parallel()
	cfg := loadSharedConfigOrFatal(t, map[string]string{})
	provider, err := selectMasterKeyProvider(cfg)
	if err != nil {
		t.Fatalf("selectMasterKeyProvider: %v", err)
	}
	if provider.Provider() != "tink_cleartext" {
		t.Fatalf("provider = %q, want the in-process tink_cleartext", provider.Provider())
	}
}

//spec:covers REQ-DATAKEYS-012: static は DATA_MASTER_KEYSET_FILE の明示を求める。
func TestStaticDataKeyProviderRequiresKeysetFile(t *testing.T) {
	t.Parallel()
	l := NewConfigLoader(stubEnv(map[string]string{"DATA_KEY_PROVIDER": "static"}))
	LoadSharedConfig(l)
	if err := l.Err(); err == nil || !strings.Contains(err.Error(), "DATA_MASTER_KEYSET_FILE") {
		t.Fatalf("err=%v, want a DATA_MASTER_KEYSET_FILE required error", err)
	}
}

//spec:covers REQ-DATAKEYS-012: 鍵ファイルが読めないか鍵セットでない場合は起動を拒否し、生成した鍵で続行しない。
func TestStaticDataKeyProviderRefusesUnusableKeysetFile(t *testing.T) {
	t.Parallel()
	garbage := filepath.Join(t.TempDir(), "keyset.json")
	if err := os.WriteFile(garbage, []byte("not a keyset"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"missing": filepath.Join(t.TempDir(), "absent.json"),
		"garbage": garbage,
	} {
		t.Run(name, func(t *testing.T) {
			cfg := loadSharedConfigOrFatal(t, map[string]string{"DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": path})
			if provider, err := selectMasterKeyProvider(cfg); err == nil {
				t.Fatalf("an unusable keyset file must refuse startup, got provider %q", provider.Provider())
			}
		})
	}
}

func TestStaticDataKeyProviderReadsKeysetFile(t *testing.T) {
	t.Parallel()
	cfg := loadSharedConfigOrFatal(t, cleartexttest.StaticEnv(t))
	provider, err := selectMasterKeyProvider(cfg)
	if err != nil {
		t.Fatalf("selectMasterKeyProvider: %v", err)
	}
	if provider.Provider() != "static_keyset" {
		t.Fatalf("provider = %q, want static_keyset", provider.Provider())
	}
}
