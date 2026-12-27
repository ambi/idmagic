package testing_tracing

import (
	"bytes"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	tracev1 "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

// Collector は、OTLP/HTTP で届いたスパンを保持する。プロセスの正式な入口から送信までを確かめるために使う。
type Collector struct {
	mu    sync.Mutex
	spans []ExportedSpan
}

// ExportedSpan は、届いたスパンと、それを送ったサービスである。
type ExportedSpan struct {
	Service string
	*tracev1.Span
}

// StartCollector は、受け口を立てて OTEL_EXPORTER_OTLP_ENDPOINT に置く。
// 定期の送信は止めるので、届くのはプロセスが終了時に送ったスパンである。
func StartCollector(tb testing.TB) *Collector {
	tb.Helper()
	collector := &Collector{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/traces" {
			return
		}
		body, err := io.ReadAll(r.Body)
		// ExportTraceServiceRequest と TracesData は、同じ形で符号化される。
		var data tracev1.TracesData
		if err == nil {
			err = proto.Unmarshal(body, &data)
		}
		if err != nil {
			tb.Errorf("decode OTLP spans: %v", err)
			return
		}
		collector.add(&data)
	}))
	tb.Cleanup(server.Close)
	tb.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	tb.Setenv("OTEL_BSP_SCHEDULE_DELAY", "600000")
	return collector
}

func (c *Collector) add(data *tracev1.TracesData) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, resource := range data.GetResourceSpans() {
		service := ""
		for _, attribute := range resource.GetResource().GetAttributes() {
			if attribute.GetKey() == "service.name" {
				service = attribute.GetValue().GetStringValue()
			}
		}
		for _, scope := range resource.GetScopeSpans() {
			for _, span := range scope.GetSpans() {
				c.spans = append(c.spans, ExportedSpan{Service: service, Span: span})
			}
		}
	}
}

// Named は、prefix で始まる名前の、届いたスパンを返す。
func (c *Collector) Named(prefix string) []ExportedSpan {
	c.mu.Lock()
	defer c.mu.Unlock()
	var matched []ExportedSpan
	for _, span := range c.spans {
		if strings.HasPrefix(span.GetName(), prefix) {
			matched = append(matched, span)
		}
	}
	return matched
}

// ChildrenOf は、parent の直接の子を返す。
func (c *Collector) ChildrenOf(parent ExportedSpan) []ExportedSpan {
	var children []ExportedSpan
	for _, span := range c.Named("") {
		if bytes.Equal(span.GetParentSpanId(), parent.GetSpanId()) && bytes.Equal(span.GetTraceId(), parent.GetTraceId()) {
			children = append(children, span)
		}
	}
	return children
}

// Dump は、届いたスパンのすべての値を含む文字列を返す。
func (c *Collector) Dump() string {
	var out strings.Builder
	for _, span := range c.Named("") {
		out.WriteString(span.Service + " " + span.String() + "\n")
	}
	return out.String()
}

// TraceID は、スパンのトレース ID を 16 進で返す。
func (s ExportedSpan) TraceID() string { return hex.EncodeToString(s.GetTraceId()) }

// LinkedSpanIDs は、link の先のスパン ID を 16 進で返す。
func (s ExportedSpan) LinkedSpanIDs() []string {
	var ids []string
	for _, link := range s.GetLinks() {
		ids = append(ids, hex.EncodeToString(link.GetSpanId()))
	}
	return ids
}
