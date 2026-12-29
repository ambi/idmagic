package testing_rows

import (
	"sync"
	"testing"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

var isolated sync.Map // testing.TB -> sharedpg.DB

// Isolated は、テナントだけが入り、ほかのテストと行を共有しないデータベースを返す。同じ tb では同じ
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
	// データベースの複製は 1 件に 0.1 秒以上かかるので、共有のデータベースが空いていればそれを使う。
	// 同じテストが DB で共有のデータベースを使っているときは、その行を消さないように別のものを作る。
	var db sharedpg.DB
	ok := false
	if !holds(tb) {
		db, ok = tryAcquire(tb, false)
	}
	if ok {
		// 後片付けをしないテストが共有のデータベースに残した行を、引き継がない。
		if err := deleteRows(tb.Context(), db); err != nil {
			tb.Fatalf("delete rows: %v", err)
		}
		seed(tb.Context(), tb, db)
	} else {
		pool := pgtest.NewDatabase(tb)
		seed(tb.Context(), tb, pool)
		db = pool
	}
	isolated.Store(tb, db)
	tb.Cleanup(func() { isolated.Delete(tb) })
	return db
}
