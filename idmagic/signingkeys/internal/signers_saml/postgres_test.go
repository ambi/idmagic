package signers_saml

import (
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/db_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var rsaPool testing_rsa.Pool

// newKeyStore は、そのテストのデータベースに使い回しの鍵を保存する鍵置き場を返す。
//
//nolint:unparam // 呼び出し側の err の確認をそのまま使う。
func newKeyStore(t *testing.T) (*db_postgres.KeyStore, error) {
	t.Helper()
	return db_postgres.NewKeyStoreWithKeySource(rows.Isolated(t), rsaPool.Source()), nil
}
