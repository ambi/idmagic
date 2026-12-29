package testing_rows

import (
	"testing"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// EmptyDB は、テナントも入っていないデータベースを返す。テナントの一覧を検査するテストや、
// 自分でテナントを用意するテストが使う。後始末と排他は DB と同じである。
func EmptyDB(tb testing.TB) sharedpg.DB {
	tb.Helper()
	return acquire(tb, false)
}
