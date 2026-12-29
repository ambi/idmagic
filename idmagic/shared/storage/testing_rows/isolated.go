package testing_rows

import (
	"sync"
	"testing"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

var isolated sync.Map // testing.TB -> sharedpg.DB

// Isolated は、テナントだけが入った、そのテスト専用のデータベースを返す。同じ tb では同じ
// データベースを指し、サブテストには別のデータベースを作る。並行するテストでも使える。
// 一つのテストが組み立てのたびに空の保存先を期待する場合は、サブテストに分ける。
//
//nolint:contextcheck,nolintlint // contextcheck は呼び出し側への伝播をこの指示で止めるので、nolintlint には未使用に見える。データベースの後始末は、テストの文脈が取り消された後に動くので、文脈を引き継がない。
func Isolated(tb testing.TB) sharedpg.DB {
	tb.Helper()
	if stored, ok := isolated.Load(tb); ok {
		if db, ok := stored.(sharedpg.DB); ok {
			return db
		}
	}
	pool := pgtest.NewDatabase(tb)
	//sql:raw テナントのモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := pool.Exec(tb.Context(), seedTenants, tenants); err != nil {
		tb.Fatalf("seed tenants: %v", err)
	}
	isolated.Store(tb, sharedpg.DB(pool))
	tb.Cleanup(func() { isolated.Delete(tb) })
	return pool
}
