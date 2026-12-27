package tracing

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const traceParentHeader = "traceparent"

// StartJobEnqueue は、ジョブの投入のスパンを始め、ジョブとともに保存する traceparent を返す。
// スパンを作らない構成では、空文字列を返す。
func StartJobEnqueue(ctx context.Context, kind, lane string) (context.Context, Span, string) {
	ctx, span := tracer().Start(ctx, "enqueue "+kind, trace.WithSpanKind(trace.SpanKindProducer), jobAttributes(kind, lane))
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	// tracestate は要求元が任意の値を入れられるので、保存しない。
	return ctx, Span{span: span}, carrier[traceParentHeader]
}

// StartJobRun は、ジョブの一回の実行を新しいトレースとして始め、traceParent の投入へ link で結ぶ。
// traceParent が空か不正なら link を付けない。attempt は 1 から始まる実行の回数である。
func StartJobRun(ctx context.Context, kind, lane string, attempt int, traceParent string) (context.Context, Span) {
	options := []trace.SpanStartOption{
		trace.WithNewRoot(), trace.WithSpanKind(trace.SpanKindConsumer), jobAttributes(kind, lane),
		trace.WithAttributes(attribute.Int("job.retry_attempt", max(attempt-1, 0))),
	}
	stored := propagation.TraceContext{}.Extract(context.Background(), propagation.MapCarrier{traceParentHeader: traceParent})
	if producer := trace.SpanContextFromContext(stored); producer.IsValid() {
		options = append(options, trace.WithLinks(trace.Link{SpanContext: producer}))
	}
	ctx, span := tracer().Start(ctx, "process "+kind, options...)
	return ctx, Span{span: span}
}

// SetJobOutcome は、実行の結果を記録する。
func (s Span) SetJobOutcome(outcome string) {
	s.span.SetAttributes(attribute.String("job.outcome", outcome))
}

func jobAttributes(kind, lane string) trace.SpanStartEventOption {
	return trace.WithAttributes(attribute.String("job.kind", kind), attribute.String("job.lane", lane))
}
