package telemetry_otlp

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/ambi/idmagic/idmagic/shared/logging"
)

const (
	maxPendingSpans    = sdktrace.DefaultMaxQueueSize
	lossReportInterval = time.Minute
)

// lossReporter は、失われたスパンを数え、間隔を空けて累計をログへ書く。
// コレクターの停止中に、送信のたびに同じ警告を出し続けないためである。
type lossReporter struct {
	queueFull    atomic.Int64
	exportFailed atomic.Int64

	mu         sync.Mutex
	reportedAt time.Time
	reported   int64
}

func (l *lossReporter) dropped(ctx context.Context) {
	l.queueFull.Add(1)
	l.report(ctx, false)
}

func (l *lossReporter) failed(ctx context.Context, spans int) {
	l.exportFailed.Add(int64(spans))
	l.report(ctx, false)
}

// report は、前回から件数が増えていれば累計を書く。final なら間隔を待たない。
func (l *lossReporter) report(ctx context.Context, final bool) {
	l.mu.Lock()
	queueFull, exportFailed := l.queueFull.Load(), l.exportFailed.Load()
	total := queueFull + exportFailed
	if total == l.reported || (!final && time.Since(l.reportedAt) < lossReportInterval) {
		l.mu.Unlock()
		return
	}
	l.reported, l.reportedAt = total, time.Now()
	l.mu.Unlock()
	logging.Warn(ctx, "trace spans were lost",
		"queue_full_total", queueFull, "export_failed_total", exportFailed)
}

// lossCountingProcessor は、送信を待つスパンの数に上限を設け、超えた分を数えて捨てる。
// SDK の BatchSpanProcessor も満杯になると捨てるが、その件数を公開しないので、手前で数える。
type lossCountingProcessor struct {
	sdktrace.SpanProcessor
	pending *atomic.Int64
	loss    *lossReporter
}

func (p *lossCountingProcessor) OnEnd(span sdktrace.ReadOnlySpan) {
	if !span.SpanContext().IsSampled() {
		return
	}
	if p.pending.Add(1) > maxPendingSpans {
		p.pending.Add(-1)
		p.loss.dropped(context.Background())
		return
	}
	p.SpanProcessor.OnEnd(span)
}

// lossCountingExporter は、送信に失敗したスパンを数える。
type lossCountingExporter struct {
	sdktrace.SpanExporter
	pending *atomic.Int64
	loss    *lossReporter
}

func (e *lossCountingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	defer e.pending.Add(-int64(len(spans)))
	if err := e.SpanExporter.ExportSpans(ctx, spans); err != nil {
		e.loss.failed(ctx, len(spans))
	}
	return nil
}

// newSpanProcessor は、exporter へまとめて送り、失われた件数を loss に数える SpanProcessor を返す。
func newSpanProcessor(exporter sdktrace.SpanExporter, loss *lossReporter) sdktrace.SpanProcessor {
	pending := &atomic.Int64{}
	return &lossCountingProcessor{
		SpanProcessor: sdktrace.NewBatchSpanProcessor(
			&lossCountingExporter{SpanExporter: exporter, pending: pending, loss: loss},
			sdktrace.WithMaxQueueSize(maxPendingSpans),
		),
		pending: pending, loss: loss,
	}
}

// sdkErrorHandler は、指標の送信の失敗など SDK が報告するエラーを、間隔を空けて構造化ログへ書く。
// SDK のデフォルトは、報告のたびに構造を持たない行を標準エラーへ書く。
type sdkErrorHandler struct {
	mu         sync.Mutex
	reportedAt time.Time
}

func (h *sdkErrorHandler) Handle(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Since(h.reportedAt) < lossReportInterval {
		return
	}
	h.reportedAt = time.Now()
	logging.Warn(context.Background(), "OpenTelemetry reported an error", "error", err)
}
