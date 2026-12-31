package testing_rows

import (
	"context"
	"testing"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// RefuseWrites は、db の table への operation を失敗させ、元に戻す関数を返す。
// operation には「INSERT OR UPDATE」のように複数の操作も渡せる。
func RefuseWrites(tb testing.TB, db sharedpg.DB, operation, table string) (restore func()) {
	tb.Helper()
	ctx := context.WithoutCancel(tb.Context())
	name := "refuse_" + table
	drop := "DROP TRIGGER IF EXISTS " + name + " ON " + table
	exec := func(statement string) {
		tb.Helper()
		//sql:raw トリガーの作成と削除は DDL であり、sqlc の問い合わせにできない。
		if _, err := db.Exec(ctx, statement); err != nil {
			tb.Fatal(err)
		}
	}
	exec("CREATE OR REPLACE FUNCTION " + name + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$")
	exec("CREATE TRIGGER " + name + " BEFORE " + operation + " ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + name + "()")
	tb.Cleanup(func() { exec(drop) })
	return func() { exec(drop) }
}
