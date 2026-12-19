package proxy_http

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/evaluation_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/verification_http"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

const resourceURL = "https://mcp.example.test/mcp"

type stubEvaluator struct {
	result evaluation_http.Result
	err    error
	calls  atomic.Int32
	last   evaluation_http.Request
}

func (s *stubEvaluator) Evaluate(_ context.Context, in evaluation_http.Request) (evaluation_http.Result, error) {
	s.calls.Add(1)
	s.last = in
	return s.result, s.err
}

// stubVerifier は手元の検証の代役で、既定ではすべての段階のスコープを持つトークンとして通す。
type stubVerifier struct {
	scopes    []string
	principal mcpgatewaydomain.Principal
	err       error
	calls     atomic.Int32
	scheme    string
	proof     string
}

func (s *stubVerifier) Verify(_ context.Context, scheme, _, proof string) (verification_http.Verified, error) {
	s.calls.Add(1)
	s.scheme, s.proof = scheme, proof
	return verification_http.Verified{Scopes: s.scopes, Principal: s.principal}, s.err
}

type harness struct {
	gateway   *httptest.Server
	evaluator *stubEvaluator
	tokens    *stubVerifier
	calls     *atomic.Int32
	received  *atomic.Value
	audit     *bytes.Buffer
	metrics   *Metrics
	// 監査記録は応答を返したあとの defer で書かれるので、読む前に処理中の要求の終わりを待つ。
	inflight sync.WaitGroup
}

func (h *harness) auditLog() string {
	h.inflight.Wait()
	return h.audit.String()
}

func newHarness(t *testing.T, upstream http.HandlerFunc, change func(*Options)) *harness {
	t.Helper()
	h := &harness{
		evaluator: &stubEvaluator{result: evaluation_http.Result{Available: true, Permitted: true, RequestID: "eval-1"}},
		tokens:    &stubVerifier{scopes: []string{"mcp.read", "mcp.write", "mcp.destructive"}},
		calls:     &atomic.Int32{}, received: &atomic.Value{}, audit: &bytes.Buffer{}, metrics: NewMetrics(),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.calls.Add(1)
		h.received.Store(r.Clone(r.Context()))
		upstream(w, r)
	}))
	t.Cleanup(server.Close)
	upstreamURL, _ := url.Parse(server.URL + "/internal")
	resource, _ := url.Parse(resourceURL)
	options := Options{
		Resource: resource, Upstream: upstreamURL, RealmURL: "https://id.example.test/realms/default",
		MaxBodyBytes: 4096,
		Rules:        harnessRules(t),
		Limits:       &mcpgatewaydomain.LimitCounter{},
		Tokens:       h.tokens,
		Evaluator:    h.evaluator, Audit: slog.New(slog.NewJSONHandler(h.audit, nil)), Metrics: h.metrics,
		Transport: http.DefaultTransport,
	}
	if change != nil {
		change(&options)
	}
	handler, err := NewHandler(options)
	if err != nil {
		t.Fatal(err)
	}
	h.gateway = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.inflight.Add(1)
		defer h.inflight.Done()
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(h.gateway.Close)
	return h
}

// harnessRules は read に承認の条件を持つ規則である。ほかのツールは規則を持たない。
func harnessRules(t *testing.T) *rules.Set {
	t.Helper()
	set, err := rules.New(map[string]rules.ToolRule{"read": {RequireApprovalWhen: "arguments.amount > 50"}})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func toolBody(name string) string {
	return `{"jsonrpc":"2.0","id":"call-1","method":"tools/call","params":{"name":"` + name +
		`","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
}

func toolRequest(t *testing.T, target, name string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target+"/mcp", strings.NewReader(toolBody(name)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer secret-token")
	request.Header.Set("Mcp-Protocol-Version", mcpgatewaydomain.ProtocolVersion)
	request.Header.Set("Mcp-Method", mcpgatewaydomain.MethodToolsCall)
	request.Header.Set("Mcp-Name", name)
	return request
}

func do(t *testing.T, request *http.Request) (*http.Response, map[string]any) {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	_ = json.Unmarshal(raw, &body)
	return response, body
}

func errorCode(body map[string]any) float64 {
	failure, _ := body["error"].(map[string]any)
	code, _ := failure["code"].(float64)
	return code
}

func accepted(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{}`) }

//spec:covers REQ-MCPGATEWAY-004: 本文を変えず、資格情報、クエリ、クライアントの相関 ID を上流へ渡さない
func TestForwardDropsCredentialsAndKeepsTheBody(t *testing.T) {
	var forwarded atomic.Value
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		forwarded.Store(string(raw))
		w.Header().Set("X-Request-ID", "from-upstream")
		w.Header().Set("X-Upstream", "kept")
		w.WriteHeader(http.StatusAccepted)
	}, nil)
	request := toolRequest(t, h.gateway.URL, "read")
	request.URL.RawQuery = "x=1"
	request.Header.Set("DPoP", "proof")
	request.Header.Set("Cookie", "a=b")
	request.Header.Set("X-Request-ID", "from-client")
	response, _ := do(t, request)

	if response.StatusCode != http.StatusAccepted || response.Header.Get("X-Upstream") != "kept" {
		t.Fatalf("status=%d headers=%v", response.StatusCode, response.Header)
	}
	got := h.received.Load().(*http.Request)
	for _, name := range []string{"Authorization", "DPoP", "Cookie"} {
		if got.Header.Get(name) != "" {
			t.Errorf("%s reached the upstream", name)
		}
	}
	if got.URL.Path != "/internal" || got.URL.RawQuery != "" {
		t.Errorf("upstream URL = %s", got.URL)
	}
	correlation := response.Header.Get("X-Request-ID")
	if correlation == "" || correlation == "from-client" || correlation == "from-upstream" || got.Header.Get("X-Request-ID") != correlation {
		t.Errorf("correlation: response=%q upstream=%q", correlation, got.Header.Get("X-Request-ID"))
	}
	if h.evaluator.last.CorrelationID != correlation {
		t.Errorf("evaluation correlation = %q", h.evaluator.last.CorrelationID)
	}
	if forwarded.Load() != toolBody("read") {
		t.Errorf("body changed: %v", forwarded.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-013, REQ-MCPGATEWAY-017: 同じ本文の要求でも鍵が異なり、全引数を承認に結び付け、規則の結果を評価に添えること
func TestToolCallsUseNewKeysAndBindAllArguments(t *testing.T) {
	h := newHarness(t, accepted, nil)
	keys := map[string]bool{}
	for range 2 {
		request := toolRequest(t, h.gateway.URL, "read")
		request.Body = io.NopCloser(strings.NewReader(strings.Replace(toolBody("read"), `"name":"read"`, `"name":"read","arguments":{"amount":100,"currency":"JPY"}`, 1)))
		request.ContentLength = -1
		response, body := do(t, request)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("status=%d body=%v", response.StatusCode, body)
		}
		in := h.evaluator.last
		if len(in.OperationKey) != 32 || keys[in.OperationKey] || in.OperationKey == response.Header.Get("X-Request-ID") {
			t.Fatalf("operation key reused or logged as correlation: %q", in.OperationKey)
		}
		keys[in.OperationKey] = true
		if in.OperationParameters != `{"amount":100,"currency":"JPY"}` {
			t.Fatalf("parameters=%s", in.OperationParameters)
		}
		if in.GatewayRule == nil || in.GatewayRule.Outcome != rules.RequireApproval || in.GatewayRule.Version != harnessRules(t).Version() {
			t.Fatalf("gateway_rule=%+v", in.GatewayRule)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-013: 明示された同じ鍵の再送許可も上流への転送には使わないこと
func TestReplayedApprovalIsNeverForwarded(t *testing.T) {
	for _, mode := range []bool{false, true} {
		h := newHarness(t, accepted, func(options *Options) { options.EnvoyExtAuthz = mode })
		h.evaluator.result.ApprovedOperation = &evaluation_http.ApprovedOperationUse{
			ApprovalRequestID: "a1", OperationDigest: strings.Repeat("a", 64), Replayed: true,
		}
		request := toolRequest(t, h.gateway.URL, "read")
		if mode {
			request.Header.Set(envoyPartialBodyHeader, "false")
		}
		response, body := do(t, request)
		if response.StatusCode != http.StatusForbidden || errorCode(body) != codeApprovalUsed || h.calls.Load() != 0 {
			t.Fatalf("envoy=%t status=%d body=%v calls=%d", mode, response.StatusCode, body, h.calls.Load())
		}
	}
}

//spec:covers REQ-MCPGATEWAY-013, REQ-MCPGATEWAY-006: 応答開始後の上流の切断でも再試行せず、結果不明を監査すること
func TestApprovedResponseInterruptedAfterHeadersIsUnknown(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		connection, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer func() { _ = connection.Close() }()
		_, _ = buffer.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"jsonrpc\":")
		_ = buffer.Flush()
	}, nil)
	h.evaluator.result.ApprovedOperation = &evaluation_http.ApprovedOperationUse{
		ApprovalRequestID: "a1", OperationDigest: strings.Repeat("a", 64),
	}
	response, err := http.DefaultClient.Do(toolRequest(t, h.gateway.URL, "read"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	_, err = io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || err == nil || h.calls.Load() != 1 {
		t.Fatalf("status=%d read error=%v calls=%d", response.StatusCode, err, h.calls.Load())
	}
	if !strings.Contains(h.auditLog(), `"outcome":"approval_outcome_unknown"`) {
		t.Fatalf("audit=%s", h.auditLog())
	}
}

//spec:covers REQ-MCPGATEWAY-013: 引数の 64 KiB の境界を両側で検査し、超過時は評価と転送をしないこと
func TestOperationParametersSizeBoundary(t *testing.T) {
	for _, size := range []int{64 << 10, (64 << 10) + 1} {
		h := newHarness(t, accepted, func(options *Options) { options.MaxBodyBytes = 128 << 10 })
		parameters := `{"value":"` + strings.Repeat("x", size-len(`{"value":""}`)) + `"}`
		request := toolRequest(t, h.gateway.URL, "read")
		request.Body = io.NopCloser(strings.NewReader(strings.Replace(toolBody("read"), `"name":"read"`, `"name":"read","arguments":`+parameters, 1)))
		request.ContentLength = -1
		response, body := do(t, request)
		if size == 64<<10 {
			if response.StatusCode != http.StatusOK || h.evaluator.calls.Load() != 1 || h.calls.Load() != 1 {
				t.Fatalf("at boundary: status=%d body=%v", response.StatusCode, body)
			}
		} else if response.StatusCode != http.StatusForbidden || h.evaluator.calls.Load() != 0 || h.calls.Load() != 0 {
			t.Fatalf("over boundary: status=%d body=%v evaluations=%d calls=%d", response.StatusCode, body, h.evaluator.calls.Load(), h.calls.Load())
		}
	}
}

// 評価の前にも評価の失敗でも、上流を呼ばず、理由を返さない。
//
//spec:covers REQ-MCPGATEWAY-002, REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-005: 要求の形、不許可、評価不能の応答と、上流と評価の呼び出し回数
func TestNothingReachesTheUpstreamWithoutAPermit(t *testing.T) {
	cases := []struct {
		name        string
		result      evaluation_http.Result
		err         error
		change      func(*http.Request)
		status      int
		code        float64
		evaluations int32
		outcome     string
	}{
		{name: "denied", result: evaluation_http.Result{Available: true, Reasons: []string{"relation_denied"}}, status: 403, code: -32000, evaluations: 1, outcome: outcomeDenied},
		{name: "token rejected", result: evaluation_http.Result{Available: true, Reasons: []string{"token_rejected"}}, status: 401, code: -32001, evaluations: 1, outcome: outcomeUnauthenticated},
		{name: "sender proof", result: evaluation_http.Result{Available: true, Reasons: []string{"sender_proof_invalid"}}, status: 401, code: -32001, evaluations: 1, outcome: outcomeUnauthenticated},
		{name: "evaluation failed", err: errors.New("down"), status: 503, code: -32002, evaluations: 1, outcome: outcomeUnavailable},
		{name: "no decision", result: evaluation_http.Result{}, status: 503, code: -32002, evaluations: 1, outcome: outcomeUnavailable},
		{name: "no token", change: func(r *http.Request) { r.Header.Del("Authorization") }, status: 401, code: -32001, outcome: outcomeUnauthenticated},
		{name: "basic scheme", change: func(r *http.Request) { r.Header.Set("Authorization", "Basic abc") }, status: 401, code: -32001, outcome: outcomeUnauthenticated},
		{name: "two tokens", change: func(r *http.Request) { r.Header.Add("Authorization", "Bearer other") }, status: 401, code: -32001, outcome: outcomeUnauthenticated},
		{name: "two proofs", change: func(r *http.Request) { r.Header.Add("DPoP", "a"); r.Header.Add("DPoP", "b") }, status: 401, code: -32001, outcome: outcomeUnauthenticated},
		{name: "bad origin", change: func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, status: 403, outcome: outcomeInvalid},
		{name: "gzip", change: func(r *http.Request) { r.Header.Set("Content-Encoding", "gzip") }, status: 415, outcome: outcomeInvalid},
		{name: "not json", change: func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, status: 415, outcome: outcomeInvalid},
		{name: "other path", change: func(r *http.Request) { r.URL.Path = "/mcp/other" }, status: 404, outcome: outcomeInvalid},
		{name: "get", change: func(r *http.Request) { r.Method = http.MethodGet }, status: 405, outcome: outcomeInvalid},
		{name: "delete", change: func(r *http.Request) { r.Method = http.MethodDelete }, status: 405, outcome: outcomeInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, accepted, nil)
			h.evaluator.result, h.evaluator.err = tc.result, tc.err
			request := toolRequest(t, h.gateway.URL, "read")
			if tc.change != nil {
				tc.change(request)
			}
			response, body := do(t, request)
			if response.StatusCode != tc.status || errorCode(body) != tc.code {
				t.Fatalf("status=%d body=%v", response.StatusCode, body)
			}
			if h.calls.Load() != 0 {
				t.Fatalf("upstream called %d times", h.calls.Load())
			}
			if h.evaluator.calls.Load() != tc.evaluations {
				t.Fatalf("evaluated %d times", h.evaluator.calls.Load())
			}
			if strings.Contains(strings.ToLower(body2string(body)), "reason") || strings.Contains(body2string(body), "relation_denied") {
				t.Fatalf("reason leaked: %v", body)
			}
			if !strings.Contains(h.auditLog(), `"outcome":"`+tc.outcome+`"`) {
				t.Fatalf("audit = %s", h.auditLog())
			}
			if strings.Contains(h.auditLog(), "secret-token") {
				t.Fatal("token logged")
			}
		})
	}
}

func body2string(body map[string]any) string {
	raw, err := json.Marshal(body)
	if err != nil {
		return err.Error()
	}
	return string(raw)
}

//spec:covers REQ-MCPGATEWAY-017, REQ-MCPGATEWAY-006: 規則のないツールは許可の結果と規則の版を添えて評価し、指標のラベルを unmapped にする
func TestToolWithoutRuleIsEvaluatedWithAllow(t *testing.T) {
	h := newHarness(t, accepted, nil)
	response, body := do(t, toolRequest(t, h.gateway.URL, "drop_table"))
	if response.StatusCode != http.StatusOK || h.calls.Load() != 1 {
		t.Fatalf("status=%d body=%v upstream=%d", response.StatusCode, body, h.calls.Load())
	}
	in := h.evaluator.last
	if in.Operation != (mcpgatewaydomain.Operation{ResourceType: "idmagic_mcp_operation", Relation: "invoke", ResourceID: "drop_table"}) {
		t.Fatalf("operation = %+v", in.Operation)
	}
	if in.GatewayRule == nil || in.GatewayRule.Outcome != rules.Allow || in.GatewayRule.Version != harnessRules(t).Version() {
		t.Fatalf("gateway_rule = %+v", in.GatewayRule)
	}
	if got := testutil.ToFloat64(h.metrics.requests.WithLabelValues("tools/call", mcpgatewaydomain.UnmappedTool, outcomeForwarded)); got != 1 {
		t.Fatalf("metric = %v", got)
	}
}

//spec:covers REQ-MCPGATEWAY-017: 規則の拒否と評価不能も IdMagic へ送り、評価の不許可に従って転送しない
func TestRuleOutcomeIsLeftToTheEvaluation(t *testing.T) {
	h := newHarness(t, accepted, func(options *Options) {
		set, err := rules.New(map[string]rules.ToolRule{"read": {DenyWhen: "arguments.amount > 50"}})
		if err != nil {
			t.Fatal(err)
		}
		options.Rules = set
	})
	h.evaluator.result = evaluation_http.Result{Available: true, Reasons: []string{"condition_denied"}}
	for arguments, want := range map[string]rules.Outcome{`{"amount":100}`: rules.Deny, `{"amount":9007199254740993}`: rules.Indeterminate} {
		request := toolRequest(t, h.gateway.URL, "read")
		request.Body = io.NopCloser(strings.NewReader(strings.Replace(toolBody("read"), `"name":"read"`, `"name":"read","arguments":`+arguments, 1)))
		request.ContentLength = -1
		response, body := do(t, request)
		if response.StatusCode != http.StatusForbidden || errorCode(body) != -32000 || h.calls.Load() != 0 {
			t.Fatalf("%s: status=%d body=%v upstream=%d", arguments, response.StatusCode, body, h.calls.Load())
		}
		if got := h.evaluator.last.GatewayRule; got == nil || got.Outcome != want {
			t.Fatalf("%s: gateway_rule = %+v", arguments, got)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-003, REQ-OAUTH2-062: 429 の Retry-After を 503 へ写し、上流を呼ばない
func TestRateLimitedEvaluationKeepsRetryAfter(t *testing.T) {
	h := newHarness(t, accepted, nil)
	h.evaluator.result, h.evaluator.err = evaluation_http.Result{RetryAfter: "7", RequestID: "eval-2"}, errors.New("status 429")
	response, _ := do(t, toolRequest(t, h.gateway.URL, "read"))
	if response.StatusCode != http.StatusServiceUnavailable || response.Header.Get("Retry-After") != "7" || h.calls.Load() != 0 {
		t.Fatalf("status=%d retry=%q upstream=%d", response.StatusCode, response.Header.Get("Retry-After"), h.calls.Load())
	}
	if !strings.Contains(h.auditLog(), `"evaluation_request_id":"eval-2"`) {
		t.Fatalf("audit = %s", h.auditLog())
	}
}

//spec:covers REQ-MCPGATEWAY-002: 本文の上限は 413、未知の方法は 404 と -32601、古いバージョンは -32022 と supported
func TestProtocolRejections(t *testing.T) {
	h := newHarness(t, accepted, func(o *Options) { o.MaxBodyBytes = 300 })
	large := toolRequest(t, h.gateway.URL, "read")
	large.Body = io.NopCloser(strings.NewReader(strings.Repeat(" ", 400) + toolBody("read")))
	large.ContentLength = -1
	if response, _ := do(t, large); response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("large: status=%d", response.StatusCode)
	}

	unknown := `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, h.gateway.URL+"/mcp", strings.NewReader(unknown))
	request.Header = toolRequest(t, h.gateway.URL, "read").Header.Clone()
	request.Header.Set("Mcp-Method", "resources/read")
	response, body := do(t, request)
	if response.StatusCode != http.StatusNotFound || errorCode(body) != mcpgatewaydomain.CodeMethodNotFound {
		t.Fatalf("unknown method: status=%d body=%v", response.StatusCode, body)
	}
	if h.evaluator.calls.Load() != 0 || h.calls.Load() != 0 {
		t.Fatalf("evaluated=%d upstream=%d", h.evaluator.calls.Load(), h.calls.Load())
	}

	older := strings.ReplaceAll(toolBody("read"), "2026-07-28", "2025-11-25")
	request, _ = http.NewRequestWithContext(t.Context(), http.MethodPost, h.gateway.URL+"/mcp", strings.NewReader(older))
	request.Header = toolRequest(t, h.gateway.URL, "read").Header.Clone()
	request.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	response, body = do(t, request)
	failure, _ := body["error"].(map[string]any)
	if response.StatusCode != http.StatusBadRequest || errorCode(body) != mcpgatewaydomain.CodeUnsupportedVersion || !strings.Contains(body2string(failure), `"supported":["2026-07-28"]`) {
		t.Fatalf("older: status=%d body=%v", response.StatusCode, body)
	}
}

// 最終の応答を待たずに、途中のイベントがクライアントへ届く。
//
//spec:covers REQ-MCPGATEWAY-004: text/event-stream をためずに書き出す
func TestStreamingEventsArriveBeforeTheStreamEnds(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: progress\n\n")
		w.(http.Flusher).Flush()
		<-release
		_, _ = io.WriteString(w, "data: final\n\n")
	}, nil)
	defer close(release)
	response, err := http.DefaultClient.Do(toolRequest(t, h.gateway.URL, "read"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	line := make(chan string, 1)
	go func() {
		text, _ := bufio.NewReader(response.Body).ReadString('\n')
		line <- text
	}()
	select {
	case text := <-line:
		if text != "data: progress\n" {
			t.Fatalf("first line = %q", text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the event was buffered")
	}
}

//spec:covers REQ-MCPGATEWAY-004: クライアントの切断で上流の要求を取り消す
func TestClientDisconnectCancelsTheUpstream(t *testing.T) {
	cancelled := make(chan struct{})
	started := make(chan struct{})
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
		close(cancelled)
	}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	response, err := http.DefaultClient.Do(toolRequest(t, h.gateway.URL, "read").WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	<-started
	cancel()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the upstream was not cancelled")
	}
}

//spec:covers REQ-MCPGATEWAY-004: 上流へ接続できないときは 502 と -32003 で、再送しない
func TestUpstreamFailureIsReported(t *testing.T) {
	var attempts atomic.Int32
	h := newHarness(t, accepted, func(o *Options) {
		o.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			attempts.Add(1)
			return nil, errors.New("refused")
		})
	})
	response, body := do(t, toolRequest(t, h.gateway.URL, "read"))
	if response.StatusCode != http.StatusBadGateway || errorCode(body) != -32003 || attempts.Load() != 1 {
		t.Fatalf("status=%d body=%v attempts=%d", response.StatusCode, body, attempts.Load())
	}
	if !strings.Contains(h.auditLog(), `"outcome":"upstream_failed"`) {
		t.Fatalf("audit = %s", h.auditLog())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

//spec:covers REQ-MCPGATEWAY-005: 経路つきの保護リソースのメタデータと 401 の resource_metadata の一致、評価を呼ばないこと
func TestMetadataNamesTheResourceAndRealm(t *testing.T) {
	h := newHarness(t, accepted, nil)
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource"} {
		request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, h.gateway.URL+path, http.NoBody)
		response, body := do(t, request)
		if response.StatusCode != http.StatusOK || body["resource"] != resourceURL {
			t.Fatalf("%s: status=%d body=%v", path, response.StatusCode, body)
		}
		servers, _ := body["authorization_servers"].([]any)
		if len(servers) != 1 || servers[0] != "https://id.example.test/realms/default" {
			t.Fatalf("authorization_servers = %v", servers)
		}
	}
	if h.evaluator.calls.Load() != 0 {
		t.Fatal("metadata was evaluated")
	}
	request := toolRequest(t, h.gateway.URL, "read")
	request.Header.Del("Authorization")
	response, _ := do(t, request)
	want := `resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource/mcp"`
	if !strings.Contains(response.Header.Get("WWW-Authenticate"), want) {
		t.Fatalf("challenge = %q", response.Header.Get("WWW-Authenticate"))
	}
}

//spec:covers REQ-MCPGATEWAY-003: DPoP の証明と公開 URL の htu をそのまま評価へ渡す
func TestEvaluationReceivesTheProofAgainstThePublicURL(t *testing.T) {
	h := newHarness(t, accepted, nil)
	request := toolRequest(t, h.gateway.URL, "read")
	request.Header.Set("Authorization", "DPoP bound-token")
	request.Header.Set("DPoP", "the-proof")
	if response, _ := do(t, request); response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", response.StatusCode)
	}
	last := h.evaluator.last
	if last.Token != "bound-token" || last.DPoPProof != "the-proof" || last.HTU != resourceURL {
		t.Fatalf("evaluation = %+v", last)
	}
}

//spec:covers REQ-MCPGATEWAY-006: 呼び出し元が決める長い値をログへそのまま書かない
func TestAuditBoundsCallerControlledValues(t *testing.T) {
	h := newHarness(t, accepted, nil)
	method := strings.Repeat("m", 1000)
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, h.gateway.URL+"/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`))
	request.Header = toolRequest(t, h.gateway.URL, "read").Header.Clone()
	request.Header.Set("Mcp-Method", method)
	if response, _ := do(t, request); response.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", response.StatusCode)
	}
	if strings.Contains(h.auditLog(), strings.Repeat("m", 129)) || !strings.Contains(h.auditLog(), strings.Repeat("m", 128)) {
		t.Fatalf("audit = %s", h.auditLog())
	}
}

func envoyMode(options *Options) {
	options.EnvoyExtAuthz = true
	options.Upstream = nil
}

func envoyCheck(t *testing.T, target, name string) *http.Request {
	t.Helper()
	request := toolRequest(t, target, name)
	request.Header.Set(envoyPartialBodyHeader, "false")
	return request
}

//spec:covers REQ-MCPGATEWAY-007: 許可は本文のない 200 と除くヘッダーだけを返し、ゲートウェイ自身は転送しない
func TestEnvoyExtAuthzAnswersWithoutForwarding(t *testing.T) {
	h := newHarness(t, accepted, envoyMode)
	response, err := http.DefaultClient.Do(envoyCheck(t, h.gateway.URL, "read"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)

	if response.StatusCode != http.StatusOK || len(body) != 0 {
		t.Fatalf("status=%d body=%q", response.StatusCode, body)
	}
	if got := response.Header.Get("X-Envoy-Auth-Headers-To-Remove"); got != "authorization, dpop, cookie" {
		t.Fatalf("headers to remove = %q", got)
	}
	if h.calls.Load() != 0 {
		t.Fatal("the gateway forwarded the request itself")
	}
	if !strings.Contains(h.auditLog(), `"outcome":"permitted"`) {
		t.Fatalf("audit = %s", h.auditLog())
	}
	if got := testutil.ToFloat64(h.metrics.requests.WithLabelValues("tools/call", "read", "permitted")); got != 1 {
		t.Fatalf("permitted requests = %v", got)
	}
}

//spec:covers REQ-MCPGATEWAY-007: 断片の本文、クエリ、Envoy 経由のメタデータと、評価の不許可は Envoy へ許可を返さない
func TestEnvoyExtAuthzNeverPermitsWhatItDidNotDecide(t *testing.T) {
	cases := []struct {
		name       string
		change     func(*http.Request)
		denied     bool
		status     int
		evaluation bool
	}{
		{name: "partial body", change: func(r *http.Request) { r.Header.Set(envoyPartialBodyHeader, "true") }, status: http.StatusRequestEntityTooLarge},
		{name: "unknown partial marker", change: func(r *http.Request) { r.Header.Set(envoyPartialBodyHeader, "False ") }, status: http.StatusRequestEntityTooLarge},
		{name: "no partial marker", change: func(r *http.Request) { r.Header.Del(envoyPartialBodyHeader) }, status: http.StatusRequestEntityTooLarge},
		{name: "query", change: func(r *http.Request) { r.URL.RawQuery = "a=b" }, status: http.StatusNotFound},
		{name: "denied", denied: true, status: http.StatusForbidden, evaluation: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, accepted, envoyMode)
			if c.denied {
				h.evaluator.result.Permitted = false
			}
			request := envoyCheck(t, h.gateway.URL, "read")
			if c.change != nil {
				c.change(request)
			}
			response, _ := do(t, request)
			if response.StatusCode != c.status {
				t.Fatalf("status = %d, want %d", response.StatusCode, c.status)
			}
			if response.Header.Get("X-Envoy-Auth-Headers-To-Remove") != "" {
				t.Fatal("a refusal told Envoy to remove headers")
			}
			if (h.evaluator.calls.Load() == 1) != c.evaluation {
				t.Fatalf("evaluations = %d", h.evaluator.calls.Load())
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-007: Envoy の判定の呼び出しへメタデータの 200 を返さず、判定を通らない直接の GET にだけ返す
func TestEnvoyExtAuthzKeepsMetadataOutOfTheDecision(t *testing.T) {
	h := newHarness(t, accepted, envoyMode)
	for _, path := range []string{metadataPath, metadataPath + "/mcp"} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.gateway.URL+path, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		direct, _ := do(t, request.Clone(t.Context()))
		if direct.StatusCode != http.StatusOK {
			t.Fatalf("direct metadata status = %d", direct.StatusCode)
		}
		request.Header.Set(envoyPartialBodyHeader, "false")
		check, _ := do(t, request)
		if check.StatusCode != http.StatusNotFound {
			t.Fatalf("metadata through ext_authz status = %d", check.StatusCode)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-003: Envoy が連結した複数の値は、評価へ送らず未認証として拒否する
func TestCommaJoinedCredentialsAreNotEvaluated(t *testing.T) {
	cases := []struct {
		name      string
		change    func(*http.Request)
		parameter string
	}{
		{name: "authorization", change: func(r *http.Request) { r.Header.Set("Authorization", "Bearer a,Bearer b") }},
		{name: "proof", change: func(r *http.Request) { r.Header.Set("DPoP", "a,b") }, parameter: `error="invalid_token"`},
		{name: "two proofs", change: func(r *http.Request) { r.Header.Add("DPoP", "a"); r.Header.Add("DPoP", "b") }, parameter: `error="invalid_token"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, accepted, nil)
			request := toolRequest(t, h.gateway.URL, "read")
			c.change(request)
			response, body := do(t, request)
			if response.StatusCode != http.StatusUnauthorized || errorCode(body) != codeUnauthenticated {
				t.Fatalf("status=%d body=%v", response.StatusCode, body)
			}
			if !strings.Contains(response.Header.Get("WWW-Authenticate"), c.parameter) {
				t.Fatalf("WWW-Authenticate = %q", response.Header.Get("WWW-Authenticate"))
			}
			if h.evaluator.calls.Load() != 0 || h.calls.Load() != 0 {
				t.Fatalf("evaluations=%d upstream=%d", h.evaluator.calls.Load(), h.calls.Load())
			}
		})
	}
}

type stubExchanger struct {
	credential exchange_http.Credential
	err        error
	calls      atomic.Int32
}

func (s *stubExchanger) Exchange(context.Context, string, string, string) (exchange_http.Credential, error) {
	s.calls.Add(1)
	return s.credential, s.err
}

func downstreamMode(exchanger Exchanger) func(*Options) {
	return func(options *Options) {
		options.DownstreamResource, options.Downstream = "https://down.example/mcp", exchanger
	}
}

//spec:covers REQ-MCPGATEWAY-008: 許可の値か交換がなければ上流へ送らず、差し替えた資格情報だけを渡し、値をログへ出さない
func TestDownstreamCredentialReplacesThePresentedToken(t *testing.T) {
	exchanger := &stubExchanger{credential: exchange_http.Credential{Token: "downstream-token", Proof: "downstream-proof"}}
	h := newHarness(t, accepted, downstreamMode(exchanger))
	h.evaluator.result.TokenExchangeGrant = "grant-value"
	request := toolRequest(t, h.gateway.URL, "read")
	request.Header.Set("DPoP", "agent-proof")
	response, _ := do(t, request)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	got := h.received.Load().(*http.Request)
	if got.Header.Get("Authorization") != "DPoP downstream-token" || got.Header.Get("DPoP") != "downstream-proof" {
		t.Fatalf("headers = %v", got.Header)
	}
	if h.evaluator.last.TokenExchangeResource != "https://down.example/mcp" {
		t.Fatalf("evaluation = %+v", h.evaluator.last)
	}
	for _, secret := range []string{"downstream-token", "downstream-proof", "grant-value"} {
		if strings.Contains(h.auditLog(), secret) {
			t.Fatalf("%s in audit: %s", secret, h.auditLog())
		}
	}

	t.Run("no grant", func(t *testing.T) {
		h := newHarness(t, accepted, downstreamMode(exchanger))
		response, body := do(t, toolRequest(t, h.gateway.URL, "read"))
		if response.StatusCode != http.StatusServiceUnavailable || errorCode(body) != codeUnavailable || h.calls.Load() != 0 {
			t.Fatalf("status=%d body=%v upstream=%d", response.StatusCode, body, h.calls.Load())
		}
		if !strings.Contains(h.auditLog(), "token_exchange_failed") {
			t.Fatalf("audit = %s", h.auditLog())
		}
	})
	t.Run("exchange failure", func(t *testing.T) {
		h := newHarness(t, accepted, downstreamMode(&stubExchanger{err: errors.New("status 400")}))
		h.evaluator.result.TokenExchangeGrant = "grant-value"
		response, body := do(t, toolRequest(t, h.gateway.URL, "read"))
		if response.StatusCode != http.StatusServiceUnavailable || errorCode(body) != codeUnavailable || h.calls.Load() != 0 {
			t.Fatalf("status=%d body=%v upstream=%d", response.StatusCode, body, h.calls.Load())
		}
	})
	t.Run("tool without a rule can exchange a credential", func(t *testing.T) {
		exchanger := &stubExchanger{}
		h := newHarness(t, accepted, downstreamMode(exchanger))
		h.evaluator.result.TokenExchangeGrant = "grant-value"
		response, _ := do(t, toolRequest(t, h.gateway.URL, "unknown"))
		if response.StatusCode != http.StatusOK || h.evaluator.last.TokenExchangeResource != "https://down.example/mcp" || exchanger.calls.Load() != 1 {
			t.Fatalf("status=%d evaluation=%+v", response.StatusCode, h.evaluator.last)
		}
	})
}

// 承認に求める明細は、チャレンジと error.data の両方で返し、上流へは送らない。符号化した値が
// 8 KiB を超えるとヘッダーから除く。境界の直前、その値、直後を、符号化の長さから逆算して作る。
//
//spec:covers REQ-MCPGATEWAY-003, RARREM-REMEDIATION-SIZE: 明細を 403 のチャレンジと error.data で返し、8 KiB を超える明細はヘッダーから除くこと
//spec:covers RARREM-ERROR-CODE, RARREM-REMEDIATION, RARREM-STATUS: insufficient_authorization と base64url の authorization_remediation
func TestRemediationIsReturnedAsAChallenge(t *testing.T) {
	// {"authorization_details":[{"type":"<pad>"}]} の符号化した長さが encodedLength になる pad を作る。
	remediationOfEncodedLength := func(encodedLength int) json.RawMessage {
		prefix, suffix := `{"authorization_details":[{"type":"`, `"}]}`
		rawLength := encodedLength * 3 / 4
		raw := prefix + strings.Repeat("a", rawLength-len(prefix)-len(suffix)) + suffix
		if got := len(base64.RawURLEncoding.EncodeToString([]byte(raw))); got != encodedLength {
			t.Fatalf("encoded length = %d, want %d", got, encodedLength)
		}
		return json.RawMessage(raw)
	}
	cases := []struct {
		name          string
		encodedLength int
		inHeader      bool
	}{
		{name: "below the limit", encodedLength: 8188, inHeader: true},
		{name: "at the limit", encodedLength: 8192, inHeader: true},
		{name: "above the limit", encodedLength: 8196, inHeader: false},
	}
	for _, mode := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("envoy=%t/%s", mode, tc.name), func(t *testing.T) {
				h := newHarness(t, accepted, func(options *Options) { options.EnvoyExtAuthz = mode })
				remediation := remediationOfEncodedLength(tc.encodedLength)
				h.evaluator.result = evaluation_http.Result{Available: true, Reasons: []string{"approval_required"}, Remediation: remediation}
				request := toolRequest(t, h.gateway.URL, "read")
				if mode {
					request.Header.Set(envoyPartialBodyHeader, "false")
				}
				response, body := do(t, request)
				if response.StatusCode != http.StatusForbidden || errorCode(body) != codeForbidden || h.calls.Load() != 0 {
					t.Fatalf("status=%d body=%v calls=%d", response.StatusCode, body, h.calls.Load())
				}
				challenge := response.Header.Get("WWW-Authenticate")
				if !strings.HasPrefix(challenge, `Bearer error="insufficient_authorization"`) || !strings.Contains(challenge, `resource_metadata="`) {
					t.Fatalf("challenge=%q", challenge)
				}
				encoded := base64.RawURLEncoding.EncodeToString(remediation)
				if got := strings.Contains(challenge, `authorization_remediation="`+encoded+`"`); got != tc.inHeader {
					t.Fatalf("remediation in header = %t, want %t", got, tc.inHeader)
				}
				data, _ := body["error"].(map[string]any)["data"].(map[string]any)
				got, _ := json.Marshal(data["authorization_remediation"])
				if string(got) != string(remediation) {
					t.Fatalf("error.data remediation = %s", got)
				}
				if strings.Contains(h.auditLog(), "authorization_remediation") {
					t.Fatalf("remediation logged: %s", h.auditLog())
				}
			})
		}
	}
}
