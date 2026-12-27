package main

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

//spec:covers REQ-SYSTEM-039: 正式な batch は otel のときだけ、一回の実行をルートとし PostgreSQL を子とするスパンを、終了時に送る。
func TestRunExportsOneTracePerBatch(t *testing.T) {
	for _, observability := range []string{"noop", "otel"} {
		for _, command := range []string{"signing-key-lifecycle", "data-key-lifecycle"} {
			t.Run(observability+"/"+command, func(t *testing.T) {
				collector := testing_tracing.StartCollector(t)
				env := cleartexttest.StaticEnv(t)
				env["PERSISTENCE"], env["DATABASE_URL"] = "postgres", pgtest.Require(t).Config().ConnString()
				env["KEY_PROVIDER"], env["OBSERVABILITY"] = "local", observability
				in := launch{loader: bootstrap.NewConfigLoader(func(key string) string { return env[key] }), assemble: bootstrap.Assemble}
				if err := run(t.Context(), []string{command}, in); err != nil {
					t.Fatal(err)
				}
				if observability == "noop" {
					if spans := collector.Named(""); len(spans) != 0 {
						t.Fatalf("noop exported:\n%s", collector.Dump())
					}
					return
				}
				roots := collector.Named("batch " + command)
				if len(roots) != 1 || roots[0].Service != "idmagic-batch" || len(roots[0].GetParentSpanId()) != 0 {
					t.Fatalf("roots:\n%s", collector.Dump())
				}
				if len(collector.ChildrenOf(roots[0])) == 0 {
					t.Error("the batch has no PostgreSQL children")
				}
				for _, span := range collector.Named("") {
					if span.TraceID() != roots[0].TraceID() {
						t.Errorf("%s left the batch trace", span.GetName())
					}
				}
			})
		}
	}
}
