package tracing

import (
	"net/http"
	"strconv"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

// dependencyKey は、外部の依存先の論理名である。接続先のホスト名はテナントの設定に由来し得るので載せない。
const dependencyKey = attribute.Key("idmagic.dependency")

// Transport は、base による外部 HTTP の呼び出しごとに子のスパンを作り、文脈を送信ヘッダーへ加える RoundTripper を返す。
// base が nil なら http.DefaultTransport を使う。スパンは応答のヘッダーを受け取った時点で終わる。
func Transport(dependency string, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &transport{dependency: dependency, base: base}
}

// Client は、client による呼び出しを dependency への呼び出しとして記録するようにして、同じ client を返す。
func Client(dependency string, client *http.Client) *http.Client {
	client.Transport = Transport(dependency, client.Transport)
	return client
}

// Dependency は、Transport に dependency を与えた関数を返す。
func Dependency(dependency string) func(http.RoundTripper) http.RoundTripper {
	return func(base http.RoundTripper) http.RoundTripper { return Transport(dependency, base) }
}

type transport struct {
	dependency string
	base       http.RoundTripper
}

func (t *transport) RoundTrip(request *http.Request) (*http.Response, error) {
	if !trace.SpanContextFromContext(request.Context()).IsValid() {
		return t.base.RoundTrip(request)
	}
	method := KnownMethod(request.Method)
	ctx, span := StartChild(request.Context(), trace.SpanKindClient, method+" "+t.dependency,
		dependencyKey.String(t.dependency), semconv.HTTPRequestMethodKey.String(method))
	// RoundTripper は受け取った要求を変えてはならないので、複製のヘッダーへ加える。
	// Baggage は要求元が任意の値を入れられるので、外部へは送らない。
	request = request.Clone(ctx)
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(request.Header))
	response, err := t.base.RoundTrip(request)
	if err == nil {
		span.SetAttributes(semconv.HTTPResponseStatusCode(response.StatusCode))
		if response.StatusCode >= http.StatusBadRequest {
			span.Fail(strconv.Itoa(response.StatusCode))
		}
	}
	span.End(err)
	return response, err
}

// CloseIdleConnections は、http.Client.CloseIdleConnections を base へ伝える。
func (t *transport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

// KnownMethod は、HTTP が定めるメソッドだけをそのまま返す。要求元が決めた任意の語をスパンに載せないためである。
func KnownMethod(method string) string {
	switch method {
	case "":
		return http.MethodGet
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	}
	return semconv.HTTPRequestMethodOther.Value.AsString()
}
