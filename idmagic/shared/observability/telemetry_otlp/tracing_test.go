package telemetry_otlp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
)

const remoteParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := logging.Default()
	logging.SetDefault(logging.New(&logs, logging.ParseLevel("info"), "test", "test"))
	t.Cleanup(func() { logging.SetDefault(previous) })
	return &logs
}

//spec:covers REQ-SYSTEM-039: リモート親を継続し、不正な親では新しいトレースを始め、プローブと /metrics を記録しない。
//spec:covers REQ-SYSTEM-040: 解決済みのパス、クエリ、エラーの本文をスパンに含めない。
func TestMiddlewareContinuesTheRemoteTraceByRoutePattern(t *testing.T) {
	recorder := testing_tracing.Start(t)
	logs := captureLogs(t)
	e := echo.New()
	e.Use(support.RequestIDMiddleware(false))
	e.Use(newTestProvider().Middleware)
	e.Use(support.LoggingMiddleware())
	e.GET("/users/:id", func(*echo.Context) error { return errors.New("secret-error") })
	e.GET("/created", func(c *echo.Context) error { return c.NoContent(http.StatusCreated) })
	for _, path := range []string{"/livez", "/readyz", "/startupz", "/health", "/metrics"} {
		e.GET(path, func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
	}
	send := func(path, parent string) {
		request := httptest.NewRequest(http.MethodGet, path, http.NoBody)
		request.Header.Set("Traceparent", parent)
		e.ServeHTTP(httptest.NewRecorder(), request)
	}
	send("/users/secret-user?q=secret-query", remoteParent)
	send("/created", "invalid")
	for path := range unobservedPaths {
		send(path, remoteParent)
	}

	failed := recorder.One(t, "GET /users/:id")
	if failed.SpanContext().TraceID().String() != "0af7651916cd43dd8448eb211c80319c" || failed.Parent().SpanID().String() != "b7ad6b7169203331" {
		t.Errorf("the remote parent was not continued: %v", failed.Parent())
	}
	if got := testing_tracing.Attribute(failed, "http.response.status_code"); got != "500" {
		t.Errorf("status = %s, want 500", got)
	}
	created := recorder.One(t, "GET /created")
	if created.Parent().IsValid() {
		t.Error("an invalid traceparent was accepted as a parent")
	}
	if got := testing_tracing.Attribute(created, "http.response.status_code"); got != "201" {
		t.Errorf("status = %s, want 201", got)
	}
	if spans := recorder.Named(""); len(spans) != 2 || strings.Contains(recorder.Dump(), "secret") {
		t.Errorf("spans:\n%s", recorder.Dump())
	}
	if !strings.Contains(logs.String(), failed.SpanContext().TraceID().String()) {
		t.Errorf("the access log does not carry the trace id:\n%s", logs)
	}
}

type stubExporter struct {
	exported chan int
	release  chan struct{}
	err      error
}

func (e *stubExporter) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	if e.release != nil {
		<-e.release
	}
	if e.exported != nil {
		e.exported <- len(spans)
	}
	return e.err
}

func (*stubExporter) Shutdown(context.Context) error { return nil }

//spec:covers REQ-SYSTEM-040: 送信を待つスパンが上限を超えると、処理を待たせずに捨て、件数をログに残す。
func TestFullQueueDropsSpansWithoutBlocking(t *testing.T) {
	logs := captureLogs(t)
	loss := &lossReporter{}
	exporter := &stubExporter{release: make(chan struct{})}
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(newSpanProcessor(exporter, loss)))
	started := time.Now()
	for range maxPendingSpans + 10 {
		_, span := provider.Tracer("test").Start(t.Context(), "span")
		span.End()
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("ending spans took %s while the exporter was blocked", elapsed)
	}
	if got := loss.queueFull.Load(); got != 10 {
		t.Errorf("dropped = %d, want 10", got)
	}
	close(exporter.release)
	if err := provider.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	loss.report(t.Context(), true)
	if !strings.Contains(logs.String(), `"queue_full_total":10`) {
		t.Errorf("logs = %s", logs)
	}
}

//spec:covers REQ-SYSTEM-040: 送信の失敗を件数としてログに残し、間隔の中では繰り返さない。
func TestFailedExportsAreCountedAndReportedOnce(t *testing.T) {
	logs := captureLogs(t)
	loss := &lossReporter{}
	loss.failed(t.Context(), 3)
	loss.failed(t.Context(), 4)
	if got := strings.Count(logs.String(), "trace spans were lost"); got != 1 {
		t.Errorf("reports = %d, want 1 within the interval", got)
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(newSpanProcessor(&stubExporter{err: errors.New("collector is down")}, loss)))
	_, span := provider.Tracer("test").Start(t.Context(), "span")
	span.End()
	if err := provider.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	loss.report(t.Context(), true)
	if !strings.Contains(logs.String(), `"export_failed_total":8`) {
		t.Errorf("logs = %s", logs)
	}
}

func TestSDKErrorsAreReportedOnceWithinTheInterval(t *testing.T) {
	logs := captureLogs(t)
	handler := &sdkErrorHandler{}
	handler.Handle(errors.New("collector is down"))
	handler.Handle(errors.New("collector is down"))
	if got := strings.Count(logs.String(), "OpenTelemetry reported an error"); got != 1 {
		t.Errorf("reports = %d, want 1", got)
	}
}
