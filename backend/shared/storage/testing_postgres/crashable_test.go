package testing_postgres

import (
	"context"
	"testing"
)

// TestCrashableRecoversFromCrash は、CrashAndRecover が通常の停止ではなくクラッシュ復旧を
// 起こすことを確かめる。通常の停止では UNLOGGED の行も残るため、アダプターの試験が
// 復旧を越えた保持を観測しても、この試験がなければ根拠にならない。
func TestCrashableRecoversFromCrash(t *testing.T) {
	db := StartCrashable(t)
	ctx := context.Background()
	for _, stmt := range []string{
		"CREATE TABLE crash_logged (id INT PRIMARY KEY)",
		"CREATE UNLOGGED TABLE crash_unlogged (id INT PRIMARY KEY)",
		"INSERT INTO crash_logged VALUES (1)",
		"INSERT INTO crash_unlogged VALUES (1)",
	} {
		if _, err := db.Pool().Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	db.CrashAndRecover(t)

	count := func(table string) int {
		t.Helper()
		var n int
		if err := db.Pool().QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}
	if got := count("crash_logged"); got != 1 {
		t.Errorf("LOGGED rows after recovery = %d, want 1", got)
	}
	if got := count("crash_unlogged"); got != 0 {
		t.Errorf("UNLOGGED rows after recovery = %d, want 0 (crash recovery did not run)", got)
	}
}
