// Package testing_tracing は、テストの間だけ大域の Provider を記録器に差し替える。
package testing_tracing

import (
	"fmt"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
)

// Recorder は、終わったスパンを保持する。
type Recorder struct{ spans *tracetest.SpanRecorder }

// Start は、大域の Provider と propagator を差し替え、テストの終わりに何も記録しないものへ戻す。
// 初期の大域の Provider は、一度差し替えると差し替え先へ委譲し続けるので、復元先に使えない。
// 大域の状態を変えるので、t.Parallel と一緒に使わない。
func Start(tb testing.TB) *Recorder {
	tb.Helper()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	tb.Cleanup(func() {
		otel.SetTracerProvider(noop.NewTracerProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
	})
	return &Recorder{spans: recorder}
}

// Named は、name で始まる名前を持つ、終わったスパンを終了の順に返す。
func (r *Recorder) Named(prefix string) []sdktrace.ReadOnlySpan {
	var matched []sdktrace.ReadOnlySpan
	for _, span := range r.spans.Ended() {
		if strings.HasPrefix(span.Name(), prefix) {
			matched = append(matched, span)
		}
	}
	return matched
}

// One は、prefix で始まる名前のスパンがちょうど一つあることを確かめて返す。
func (r *Recorder) One(tb testing.TB, prefix string) sdktrace.ReadOnlySpan {
	tb.Helper()
	spans := r.Named(prefix)
	if len(spans) != 1 {
		tb.Fatalf("spans named %q = %d, want 1; recorded:\n%s", prefix, len(spans), r.Dump())
	}
	return spans[0]
}

// Dump は、外部へ送られる値をすべて含む文字列を返す。禁止した値が含まれないことの確認に使う。
func (r *Recorder) Dump() string {
	var out strings.Builder
	for _, span := range r.spans.Ended() {
		fmt.Fprintf(&out, "%s kind=%s status=%v attributes=%v events=%v links=%v tracestate=%s\n",
			span.Name(), span.SpanKind(), span.Status(), span.Attributes(), span.Events(), span.Links(), span.SpanContext().TraceState())
	}
	return out.String()
}

// Attribute は、span の属性の値を文字列で返す。なければ空文字列を返す。
func Attribute(span sdktrace.ReadOnlySpan, key string) string {
	for _, attribute := range span.Attributes() {
		if string(attribute.Key) == key {
			return attribute.Value.String()
		}
	}
	return ""
}
