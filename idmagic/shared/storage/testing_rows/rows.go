// Package testing_rows は、モジュールのテストに、テナントだけが入った PostgreSQL のデータベースを渡す。
// 一つのデータベースをパッケージのテストが順に使い、テストが終わるたびに全テーブルの行を消す。
// 並行して動くテストでは使えない。
package testing_rows

import (
	"context"
	"sync"
	"testing"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

// DefaultTenant は、テナントを指定しない利用者が属するデフォルトテナントである。
const DefaultTenant = "00000000-0000-4000-8000-000000000000"

// tenants は、グループなどの外部キーの親として、どのテストにも用意するテナントである。
var tenants = []string{
	DefaultTenant, ID("acme"), ID("another-tenant"), ID("foreign-tenant"), ID("other-tenant"), ID("tenant-a"), ID("tenant-b"),
}

const seedTenants = `INSERT INTO tenants (id, realm, display_name, status, created_at, updated_at)
SELECT id::uuid, CASE id WHEN '00000000-0000-4000-8000-000000000000' THEN 'default' ELSE 'realm-' || n END, 'Test', 'active', now(), now()
FROM unnest($1::text[]) WITH ORDINALITY AS t(id, n)`

// deleteRowsStatement は、全テーブルの行を消す文を作る。一度も書き込まれず、ファイルが空のままのテーブルは省く。
// 空のテーブルにも時間がかかる TRUNCATE は使わない。外部キーの検査を止めるので、消す順序は問わない。
const deleteRowsStatement = `SELECT 'BEGIN; SET LOCAL session_replication_role = replica; ' ||
	string_agg('DELETE FROM ' || quote_ident(relname), ';') || '; COMMIT'
FROM pg_class
WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' AND pg_relation_size(oid) > 0`

var (
	mu    sync.Mutex
	owner testing.TB
)

// DB は、テナントだけが入ったデータベースを返す。同じテストの中では、何度呼んでも同じ内容を指す。
func DB(tb testing.TB) sharedpg.DB {
	tb.Helper()
	return acquire(tb, true)
}

func acquire(tb testing.TB, withTenants bool) sharedpg.DB {
	tb.Helper()
	db, ok := tryAcquire(tb, withTenants)
	if !ok {
		mu.Lock()
		defer mu.Unlock()
		tb.Fatalf("%s がデータベースを使っている間は、%s で使えない", owner.Name(), tb.Name())
	}
	return db
}

// tryAcquire は共有のデータベースを tb に割り当てる。ほかのテストが使っていれば false を返す。
func tryAcquire(tb testing.TB, withTenants bool) (sharedpg.DB, bool) {
	tb.Helper()
	pool := pgtest.Require(tb)
	mu.Lock()
	defer mu.Unlock()
	if owner == tb {
		return pool, true
	}
	if owner != nil {
		return nil, false
	}
	owner = tb
	// 後始末は、テストの文脈が取り消された後に動く。
	ctx := context.WithoutCancel(tb.Context())
	tb.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		owner = nil
		if err := deleteRows(ctx, pool); err != nil {
			tb.Errorf("delete rows: %v", err)
		}
	})
	if withTenants {
		seed(ctx, tb, pool)
	}
	return pool, true
}

func seed(ctx context.Context, tb testing.TB, db sharedpg.DB) {
	tb.Helper()
	//sql:raw テナントのモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := db.Exec(ctx, seedTenants, tenants); err != nil {
		tb.Fatalf("seed tenants: %v", err)
	}
}

func deleteRows(ctx context.Context, db sharedpg.DB) error {
	var statement *string
	//sql:raw テーブルの一覧をカタログから読む。
	if err := db.QueryRow(ctx, deleteRowsStatement).Scan(&statement); err != nil {
		return err
	}
	// どのテーブルも空なら、消す文はない。
	if statement == nil {
		return nil
	}
	//sql:raw カタログから組み立てた DELETE をまとめて送る。
	_, err := db.Exec(ctx, *statement)
	return err
}

// holds は、tb が共有のデータベースをすでに使っているかを返す。
func holds(tb testing.TB) bool {
	tb.Helper()
	mu.Lock()
	defer mu.Unlock()
	return owner == tb
}
