package telemetry_otlp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
)

type Provider struct {
	traces  *sdktrace.TracerProvider
	metrics *sdkmetric.MeterProvider
	tracer  trace.Tracer
	// endpoints は、endpointName が返す分類ごとの指標である。
	endpoints map[string]*endpointInstruments
	loss      *lossReporter
}

// New は、Provider を組み立てて大域に設定する。プロセスの composition root だけが呼び、終了時に Shutdown を呼ぶ。
func New(ctx context.Context, serviceName, serviceVersion string) (*Provider, error) {
	traceExporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create OTLP trace exporter: %w", err)
	}
	metricExporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create OTLP metric exporter: %w", err)
	}
	res, err := resource.Merge(resource.Default(), resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName(serviceName),
		semconv.ServiceVersion(serviceVersion),
		semconv.ServiceNamespace("identity"),
	))
	if err != nil {
		return nil, err
	}
	loss := &lossReporter{}
	traces := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSpanProcessor(newSpanProcessor(traceExporter, loss)),
	)
	metrics := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter, sdkmetric.WithInterval(10*time.Second))),
	)
	endpoints, err := newEndpointInstruments(metrics.Meter(serviceName))
	if err != nil {
		return nil, fmt.Errorf("create endpoint metrics: %w", err)
	}
	otel.SetErrorHandler(&sdkErrorHandler{})
	otel.SetTracerProvider(traces)
	otel.SetMeterProvider(metrics)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	return &Provider{
		traces: traces, metrics: metrics,
		tracer: traces.Tracer(serviceName), endpoints: endpoints, loss: loss,
	}, nil
}

// Shutdown は、残りのスパンと指標を ctx の期限まで送信して停止し、失われたスパンの件数をログへ書く。
func (p *Provider) Shutdown(ctx context.Context) error {
	traceErr := p.traces.Shutdown(ctx)
	p.loss.report(ctx, true)
	return errors.Join(traceErr, p.metrics.Shutdown(ctx))
}

// Middleware は、プローブと /metrics を除く要求に受信のスパンを作り、OAuth2 と OIDC の経路では指標も送る。
// アクセスログと panic の回復より外側に置く。アクセスログに trace_id を載せ、回復後の状態コードを記録するためである。
func (p *Provider) Middleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		request := c.Request()
		if unobservedPaths[request.URL.Path] {
			return next(c)
		}
		endpoint := endpointName(request.URL.Path)
		instruments := p.endpoints[endpoint]
		// 経路を登録したパターンで表す。解決済みのパスは、識別子や利用者が入力した値を含み得る。
		route := c.Path()
		if route == "" {
			route = "unmatched"
		}
		method := tracing.KnownMethod(request.Method)
		parent := otel.GetTextMapPropagator().Extract(request.Context(), propagation.HeaderCarrier(request.Header))
		ctx, span := p.tracer.Start(parent, method+" "+route,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				semconv.HTTPRequestMethodKey.String(method),
				semconv.HTTPRoute(route),
				attribute.String("request_id", logging.RequestIDFromContext(request.Context())),
			))
		defer span.End()
		c.SetRequest(request.WithContext(ctx))
		// 内側のミドルウェアが応答を包むので、状態コードを持つ元の応答を先に取り出す。
		response, _ := c.Response().(*echo.Response)
		start := time.Now()
		err := next(c)
		status := responseStatus(response, err)
		span.SetAttributes(semconv.HTTPResponseStatusCode(status))
		if status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, "")
			span.SetAttributes(semconv.ErrorTypeKey.String(strconv.Itoa(status)))
		}
		if instruments != nil {
			instruments.record(ctx, status, time.Since(start))
		}
		return err
	}
}

// unobservedPaths は、オーケストレーターと Prometheus が短い間隔で呼び続ける経路である。
var unobservedPaths = map[string]bool{"/livez": true, "/readyz": true, "/startupz": true, "/health": true, "/metrics": true}

// responseStatus は、応答の状態コードを返す。エラーの応答は外側のエラーハンドラが書くので、エラーから導く。
func responseStatus(response *echo.Response, err error) int {
	if response != nil && response.Committed && response.Status != 0 {
		return response.Status
	}
	if err != nil {
		if status := echo.StatusCode(err); status != 0 {
			return status
		}
		return http.StatusInternalServerError
	}
	return http.StatusOK
}

type endpointInstruments struct {
	requests metric.Int64Counter
	duration metric.Float64Histogram
}

func (i *endpointInstruments) record(ctx context.Context, status int, elapsed time.Duration) {
	result := "success"
	if status >= http.StatusBadRequest {
		result = "error"
	}
	attributes := metric.WithAttributes(
		attribute.String("result", result),
		attribute.Int("http.response.status_code", status),
	)
	i.requests.Add(ctx, 1, attributes)
	i.duration.Record(ctx, elapsed.Seconds(), attributes)
}

func newEndpointInstruments(meter metric.Meter) (map[string]*endpointInstruments, error) {
	instruments := map[string]*endpointInstruments{}
	for _, endpoint := range endpointNames {
		requests, err := meter.Int64Counter("oauth2_" + endpoint + "_requests_total")
		if err != nil {
			return nil, err
		}
		duration, err := meter.Float64Histogram("oauth2_"+endpoint+"_request_duration_seconds", metric.WithUnit("s"))
		if err != nil {
			return nil, err
		}
		instruments[endpoint] = &endpointInstruments{requests: requests, duration: duration}
	}
	return instruments, nil
}

var endpointNames = []string{
	"authorize", "par", "token", "introspect", "revoke", "userinfo", "jwks", "register",
	"device_authorization", "backchannel_authentication", "discovery",
}

func endpointName(path string) string {
	switch {
	case strings.HasPrefix(path, "/authorize"):
		return "authorize"
	case strings.HasPrefix(path, "/par"):
		return "par"
	case strings.HasPrefix(path, "/token"):
		return "token"
	case strings.HasPrefix(path, "/introspect"):
		return "introspect"
	case strings.HasPrefix(path, "/revoke"):
		return "revoke"
	case strings.HasPrefix(path, "/userinfo"):
		return "userinfo"
	case strings.HasPrefix(path, "/jwks"):
		return "jwks"
	case strings.HasPrefix(path, "/register"):
		return "register"
	case strings.HasPrefix(path, "/device_authorization"):
		return "device_authorization"
	case strings.HasPrefix(path, "/bc-authorize"):
		return "backchannel_authentication"
	case strings.HasPrefix(path, "/.well-known/"):
		return "discovery"
	default:
		return ""
	}
}
