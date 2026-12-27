// Package tracing_postgres は、pgx の接続に設定して、PostgreSQL の問い合わせをスパンにする。
package tracing_postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

// QueryTracer は、PostgreSQL への問い合わせごとに子のスパンを作る。接続に設定するので、
// プールとトランザクションのどちらから実行した文にも働く。
// SQL の文と束縛値は記録しない。文に埋め込まれた値を、外部の観測基盤へ送る経路を作らないためである。
type QueryTracer struct{}

var _ pgx.QueryTracer = QueryTracer{}

type querySpanKey struct{}

func (QueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	name := queryName(data.SQL)
	ctx, span := tracing.StartChild(ctx, trace.SpanKindClient, "postgresql "+name,
		semconv.DBSystemNamePostgreSQL, semconv.DBQuerySummary(name))
	return context.WithValue(ctx, querySpanKey{}, span)
}

func (QueryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span, ok := ctx.Value(querySpanKey{}).(tracing.Span)
	if !ok {
		return
	}
	if postgresErr, ok := errors.AsType[*pgconn.PgError](data.Err); ok {
		// SQLSTATE は PostgreSQL が定める分類であり、値を含む本文と違って記録できる。
		span.Fail(postgresErr.Code)
		span.End(nil)
		return
	}
	span.End(data.Err)
}

const sqlcNamePrefix = "-- name: "

// queryName は、sqlc が付けたクエリ名を返す。名前のない文は、既知の先頭の語だけを返す。
func queryName(sql string) string {
	sql = strings.TrimSpace(sql)
	if named, ok := strings.CutPrefix(sql, sqlcNamePrefix); ok {
		if fields := strings.Fields(named); len(fields) > 0 {
			return fields[0]
		}
	}
	word, _, _ := strings.Cut(strings.ToUpper(sql), " ")
	switch word = strings.TrimRight(word, ";"); word {
	case "BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE", "SET", "SELECT", "INSERT", "UPDATE", "DELETE", "WITH":
		return word
	}
	return "other"
}
