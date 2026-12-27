// Package tracing は、依存境界とユースケースのスパンを、許可した属性だけで作る。
// 属性の許可リストと伝播の規則は docs/design/observability/tracing.md が定める。
//
// Provider の組み立てと停止は composition root が行う。このパッケージは大域の Provider を読むだけで変えない。
// Provider がなければ、どの関数もスパンを作らず、処理の結果にも影響しない。
package tracing

import (
	"context"
	"errors"
	"net"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

const instrumentationName = "github.com/ambi/idmagic"

func tracer() trace.Tracer { return otel.Tracer(instrumentationName) }

// Span は、エラーの本文を記録する操作を持たないスパンである。
type Span struct{ span trace.Span }

// StartChild は、ctx のスパンの子を始める。親がなければ何も記録しない。
// 定期のポーリングのように、どの処理にも属さない呼び出しが無関係なトレースを作らないためである。
// name と attributes の値には、コードか登録で決まる語彙だけを渡す。
func StartChild(ctx context.Context, kind trace.SpanKind, name string, attributes ...attribute.KeyValue) (context.Context, Span) {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return ctx, Span{span: trace.SpanFromContext(ctx)}
	}
	ctx, span := tracer().Start(ctx, name, trace.WithSpanKind(kind), trace.WithAttributes(attributes...))
	return ctx, Span{span: span}
}

// StartOperation は、複数の依存を調整するユースケースの内訳を表す子を始める。
func StartOperation(ctx context.Context, name string) (context.Context, Span) {
	return StartChild(ctx, trace.SpanKindInternal, name)
}

// StartRun は、定期処理とバッチの一回の実行を、独立したトレースとして始める。
func StartRun(ctx context.Context, name string) (context.Context, Span) {
	ctx, span := tracer().Start(ctx, name, trace.WithNewRoot())
	return ctx, Span{span: span}
}

// SetAttributes は、コードか登録で決まる語彙の値を加える。
func (s Span) SetAttributes(attributes ...attribute.KeyValue) { s.span.SetAttributes(attributes...) }

// Fail は、スパンを失敗にする。class は分類名であり、エラーの本文を渡してはならない。
func (s Span) Fail(class string) {
	s.span.SetStatus(codes.Error, "")
	s.span.SetAttributes(semconv.ErrorTypeKey.String(class))
}

// End は、err があれば分類だけを記録して、スパンを終える。
func (s Span) End(err error) {
	if err != nil {
		s.Fail(ErrorClass(err))
	}
	s.span.End()
}

// ErrorClass は、エラーを、本文を含まない少数の分類名に写す。
func ErrorClass(err error) string {
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if network, ok := errors.AsType[net.Error](err); ok && network.Timeout() {
		return "timeout"
	}
	return semconv.ErrorTypeOther.Value.AsString()
}
