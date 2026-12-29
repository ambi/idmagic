// Package testing_postgres は、UpstreamOAuth のテストが使う PostgreSQL の保存先を組み立てる。
package testing_postgres

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

// Pool は、配布するスキーマの SQL だけを適用した専用の名前空間への接続を返す。
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := pgtest.Require(t)
	schema := "upstream_oauth_" + strings.ReplaceAll(uuid.NewV4().String(), "-", "")
	config := base.Config()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the distributed schema")
	}
	var statements strings.Builder
	statements.WriteString("CREATE SCHEMA " + schema + ";\n")
	for _, name := range []string{"schema.sql", "connectors.sql"} {
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "selfhost", name))
		if err != nil {
			t.Fatal(err)
		}
		statements.Write(raw)
	}
	if _, err := pool.Exec(t.Context(), statements.String()); err != nil {
		t.Fatal(err)
	}
	return pool
}

// PlainCipher は暗号化しないテストダブルである。暗号化は selfhost の保存のテストが確かめる。
type PlainCipher struct{}

func (PlainCipher) Encrypt(_ context.Context, _, _, _, _, _, plaintext string) (int, []byte, error) {
	return 1, []byte(plaintext), nil
}

func (PlainCipher) Decrypt(_ context.Context, _, _, _, _, _ string, _ int, ciphertext []byte) (string, error) {
	return string(ciphertext), nil
}
