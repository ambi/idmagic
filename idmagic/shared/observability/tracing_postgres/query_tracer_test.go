package tracing_postgres_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing_postgres"
	"github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestMain(m *testing.M) {
	os.Exit(pgtest.Main(m))
}

//spec:covers REQ-SYSTEM-039: トランザクションの内外の問い合わせを、呼び出し元の子のスパンにする。
//spec:covers REQ-SYSTEM-040: SQL の文、束縛値、エラーの本文をスパンに含めない。
func TestOpenedPoolRecordsQueriesWithoutTheirValues(t *testing.T) {
	recorder := testing_tracing.Start(t)
	pool, err := db_postgres.Open(t.Context(), pgtest.Require(t).Config().ConnString(), db_postgres.DBConfig{
		MaxConns: 2, MaxConnIdleTime: time.Minute, MaxConnLifetime: time.Minute, ConnectTimeout: 5 * time.Second,
		Tracer: tracing_postgres.QueryTracer{},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if dump := recorder.Dump(); dump != "" {
		t.Fatalf("opening the pool outside a trace recorded:\n%s", dump)
	}

	ctx, parent := tracing.StartRun(t.Context(), "test run")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if err := tx.QueryRow(ctx, "-- name: EchoValue :one\nSELECT $1::text || 'secret-literal'", "secret-bind").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "SELECT 'secret-text'::uuid"); err == nil {
		t.Fatal("the invalid cast succeeded")
	}
	parent.End(nil)

	root := recorder.One(t, "test run")
	for _, name := range []string{"postgresql BEGIN", "postgresql EchoValue", "postgresql COMMIT", "postgresql SELECT"} {
		if span := recorder.One(t, name); span.Parent().SpanID() != root.SpanContext().SpanID() {
			t.Errorf("%s is not a child of the run", name)
		}
	}
	if got := testing_tracing.Attribute(recorder.One(t, "postgresql SELECT"), "error.type"); got != "22P02" {
		t.Errorf("error.type = %q, want the SQLSTATE", got)
	}
	if dump := recorder.Dump(); strings.Contains(dump, "secret") {
		t.Errorf("spans contain a value:\n%s", dump)
	}
}
