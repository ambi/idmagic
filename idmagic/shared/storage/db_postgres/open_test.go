package db_postgres_test

import (
	"testing"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

// 読んだ時刻はそのまま API の応答になる。応答の日時は、サーバーのタイムゾーンによらず UTC で表す。
func TestOpenReadsTimestampsInUTC(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("test", 9*60*60)
	t.Cleanup(func() { time.Local = local })

	opened, err := sharedpg.Open(t.Context(), pgtest.Require(t).Config().ConnString(), sharedpg.DBConfig{MaxConns: 1, ConnectTimeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	for name, db := range map[string]sharedpg.DB{"Open": opened, "pgtest": pgtest.Require(t)} {
		var at time.Time
		if err := db.QueryRow(t.Context(), "SELECT '2026-01-02T03:04:05Z'::timestamptz").Scan(&at); err != nil {
			t.Fatal(err)
		}
		if got := at.Format(time.RFC3339); got != "2026-01-02T03:04:05Z" {
			t.Errorf("%s で読んだ時刻 = %s, want 2026-01-02T03:04:05Z", name, got)
		}
	}
}
