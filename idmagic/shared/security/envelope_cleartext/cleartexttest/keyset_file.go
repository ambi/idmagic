// Package cleartexttest はテストで使うマスター鍵の鍵セットと、そのファイルを作る。
package cleartexttest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
)

// KeysetFile は新しい鍵セットをテストの一時ディレクトリへ書き、そのパスを返す。
// DATA_KEY_PROVIDER=static の DATA_MASTER_KEYSET_FILE に渡す。
func KeysetFile(tb testing.TB) string {
	tb.Helper()
	keysetJSON, err := envelope_cleartext.GenerateKeysetJSON()
	if err != nil {
		tb.Fatalf("generate master keyset: %v", err)
	}
	path := filepath.Join(tb.TempDir(), "data-master-keyset.json")
	if err := os.WriteFile(path, keysetJSON, 0o600); err != nil {
		tb.Fatalf("write master keyset: %v", err)
	}
	return path
}

// StaticEnv は KeysetFile の鍵セットを読む DATA_KEY_PROVIDER=static の設定を返す。
func StaticEnv(tb testing.TB) map[string]string {
	tb.Helper()
	return map[string]string{"DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": KeysetFile(tb)}
}

// NewMasterKeyProvider は新しい鍵セットを読む提供元を返す。DEK を永続化しないテストでも、
// 本番と同じ DATA_KEY_PROVIDER=static の提供元を使う。
func NewMasterKeyProvider() (*envelope_cleartext.CleartextMasterKeyProvider, error) {
	keysetJSON, err := envelope_cleartext.GenerateKeysetJSON()
	if err != nil {
		return nil, err
	}
	return envelope_cleartext.NewKeysetMasterKeyProvider(keysetJSON)
}
