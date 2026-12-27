package tracing_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"go.opentelemetry.io/otel/baggage"
)

func call(ctx context.Context, t *testing.T, client *http.Client, url string) {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err == nil {
		_ = response.Body.Close()
	}
}

//spec:covers REQ-SYSTEM-039: 外部 HTTP の呼び出しを子のスパンにし、文脈を送信ヘッダーへ加える。
//spec:covers REQ-SYSTEM-040: URL、エラーの本文、要求元の Baggage を、スパンにも外部にも渡さない。
func TestTransportRecordsAChildWithoutTheDestination(t *testing.T) {
	recorder := testing_tracing.Start(t)
	var received http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.Header.Clone()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	client := &http.Client{Transport: tracing.Transport("jwks", nil)}
	ctx, parent := tracing.StartRun(t.Context(), "test run")
	member, err := baggage.NewMember("user", "secret-baggage")
	if err != nil {
		t.Fatal(err)
	}
	bag, err := baggage.New(member)
	if err != nil {
		t.Fatal(err)
	}
	ctx = baggage.ContextWithBaggage(ctx, bag)
	call(ctx, t, client, server.URL+"/users/secret-path?token=secret-query")
	address := strings.TrimPrefix(server.URL, "http://")
	server.Close()
	call(ctx, t, client, server.URL+"/users/secret-path")
	parent.End(nil)

	spans := recorder.Named("GET jwks")
	if len(spans) != 2 {
		t.Fatalf("spans:\n%s", recorder.Dump())
	}
	root := recorder.One(t, "test run")
	for _, span := range spans {
		if span.Parent().SpanID() != root.SpanContext().SpanID() {
			t.Errorf("%s is not a child of the run", span.Name())
		}
	}
	if got := testing_tracing.Attribute(spans[0], "error.type"); got != "503" {
		t.Errorf("status error.type = %q", got)
	}
	if got := testing_tracing.Attribute(spans[1], "error.type"); got != "_OTHER" {
		t.Errorf("transport error.type = %q", got)
	}
	if !strings.Contains(received.Get("Traceparent"), spans[0].SpanContext().SpanID().String()) {
		t.Errorf("traceparent = %q", received.Get("Traceparent"))
	}
	if received.Get("Baggage") != "" {
		t.Errorf("baggage left the process: %q", received.Get("Baggage"))
	}
	for _, forbidden := range []string{"secret", address} {
		if strings.Contains(recorder.Dump(), forbidden) {
			t.Errorf("spans contain %q:\n%s", forbidden, recorder.Dump())
		}
	}
}

func TestTransportWithoutAParentRecordsNothing(t *testing.T) {
	recorder := testing_tracing.Start(t)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Traceparent") != "" {
			t.Error("traceparent was sent without a trace")
		}
	}))
	defer server.Close()
	call(t.Context(), t, &http.Client{Transport: tracing.Transport("jwks", nil)}, server.URL)
	if dump := recorder.Dump(); dump != "" {
		t.Fatalf("spans:\n%s", dump)
	}
}

//spec:covers REQ-SYSTEM-040: 保存された文脈が欠落または不正でも、link のない新しいトレースで実行する。
func TestStartJobRunIgnoresAnUnusableTraceParent(t *testing.T) {
	recorder := testing_tracing.Start(t)
	for _, stored := range []string{"", "garbage", "00-00000000000000000000000000000000-0000000000000000-01"} {
		_, span := tracing.StartJobRun(t.Context(), "noop_echo", "default", 1, stored)
		span.End(nil)
	}
	spans := recorder.Named("process noop_echo")
	if len(spans) != 3 {
		t.Fatalf("spans:\n%s", recorder.Dump())
	}
	for _, span := range spans {
		if len(span.Links()) != 0 || span.Parent().IsValid() {
			t.Errorf("links=%v parent=%v", span.Links(), span.Parent())
		}
	}
}

//spec:covers REQ-SYSTEM-039: Provider がなければ、スパンも保存する文脈も作らない。
func TestWithoutAProviderNothingIsPropagated(t *testing.T) {
	_, span, traceParent := tracing.StartJobEnqueue(t.Context(), "noop_echo", "default")
	span.End(errors.New("boom"))
	if traceParent != "" {
		t.Fatalf("traceparent = %q", traceParent)
	}
}

func TestErrorClass(t *testing.T) {
	for want, err := range map[string]error{
		"timeout": context.DeadlineExceeded, "canceled": context.Canceled, "_OTHER": errors.New("password=secret"),
	} {
		if got := tracing.ErrorClass(err); got != want {
			t.Errorf("ErrorClass(%v) = %q, want %q", err, got, want)
		}
	}
}
