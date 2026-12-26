package proxy_http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
)

type restResponseBody struct {
	io.Reader
	closed *atomic.Bool
}

func (b restResponseBody) Close() error {
	b.closed.Store(true)
	return nil
}

type restFailedReader struct{}

func (restFailedReader) Read([]byte) (int, error) { return 0, errors.New("private read failure") }

//spec:covers REQ-MCPGATEWAY-024: REST の一覧のカーソルでは交換せず、交換が失敗した呼び出しは上流へ送らない。
func TestRESTRejectsCursorAndFailedExchange(t *testing.T) {
	tools, err := (mcp.RESTConfig{OpenAPI: `{"openapi":"3.1.0","paths":{"/document":{"get":{"operationId":"read"}}}}`, Tools: []mcp.RESTSelection{{OperationID: "read", Name: "read", Description: "文書を読む"}}}).Compile()
	if err != nil {
		t.Fatal(err)
	}
	var exchanges atomic.Int32
	h := newHarness(t, accepted, func(options *Options) {
		options.Upstream, _ = url.Parse("https://api.example/v1")
		options.REST = tools
		options.Rules, err = rules.New(map[string]rules.ToolRule{"read": {DenyWhen: "false"}})
		if err != nil {
			t.Fatal(err)
		}
		options.Downstream = &stubExchanger{}
		options.RESTExchange = func(context.Context, string, string, string, string) (exchange_http.Credential, error) {
			exchanges.Add(1)
			return exchange_http.Credential{}, errors.New("exchange unavailable")
		}
	})
	request := listRequest(t, h.gateway.URL)
	body := `{"jsonrpc":"2.0","id":"list-1","method":"tools/list","params":{"cursor":"next","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request.Body, request.ContentLength = io.NopCloser(strings.NewReader(body)), int64(len(body))
	response, result := do(t, request)
	if response.StatusCode != 200 || errorCode(result) != mcp.CodeInvalidParams || exchanges.Load() != 0 {
		t.Fatalf("cursor response: %d %v exchanges=%d", response.StatusCode, result, exchanges.Load())
	}
	response, result = do(t, toolRequest(t, h.gateway.URL, "read"))
	if response.StatusCode != 503 || errorCode(result) != codeUnavailable || exchanges.Load() != 1 || h.calls.Load() != 0 {
		t.Fatalf("exchange failure: %d %v exchanges=%d calls=%d", response.StatusCode, result, exchanges.Load(), h.calls.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-024: REST の応答上限と通信障害を観測し、一回だけ送り、本文を閉じ、上流 URL や引数をログへ出さない。
func TestRESTForwardBudgetsAndFailures(t *testing.T) {
	tools, err := (mcp.RESTConfig{OpenAPI: `{"openapi":"3.1.0","paths":{"/document":{"get":{"operationId":"read"}}}}`, Tools: []mcp.RESTSelection{{OperationID: "read", Name: "read", Description: "文書を読む"}}}).Compile()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		reader   io.Reader
		err      error
		approved bool
		status   int
		code     int
	}{
		{name: "exact limit", reader: strings.NewReader(strings.Repeat("x", restResponseLimit)), status: 200},
		{name: "over limit", reader: strings.NewReader(strings.Repeat("x", restResponseLimit+1)), status: 502, code: codeUpstreamFailed},
		{name: "read failure", reader: restFailedReader{}, status: 502, code: codeUpstreamFailed},
		{name: "transport failure", err: errors.New("private query and credentials"), status: 502, code: codeUpstreamFailed},
		{name: "approved transport failure", approved: true, err: errors.New("private query and credentials"), status: 502, code: codeApprovalOutcomeUnknown},
		{name: "connection missing", err: selfhost.ErrConnectionRequired, status: 403, code: codeForbidden},
		{name: "connection denied", err: selfhost.ErrAccessDenied, status: 403, code: codeForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			var closed atomic.Bool
			h := newHarness(t, accepted, func(options *Options) {
				options.Upstream, _ = url.Parse("https://api.example/v1")
				options.REST = tools
				options.Rules, err = rules.New(map[string]rules.ToolRule{"read": {DenyWhen: "false", RequireApproval: test.approved}})
				if err != nil {
					t.Fatal(err)
				}
				options.UpstreamOAuth = func(ctx context.Context, _ mcpgatewaydomain.Principal, request *http.Request) (*http.Response, error) {
					calls.Add(1)
					deadline, ok := ctx.Deadline()
					if !ok || time.Until(deadline) > restTimeout || time.Until(deadline) <= 0 {
						t.Error("REST request has no bounded deadline")
					}
					if request.Method != "GET" || request.URL.String() != "https://api.example/v1/document" || request.Header.Get("X-Request-ID") == "" {
						t.Errorf("REST request: %s %s %v", request.Method, request.URL, request.Header)
					}
					if test.err != nil {
						return nil, test.err
					}
					return &http.Response{StatusCode: 200, Body: restResponseBody{Reader: test.reader, closed: &closed}}, nil
				}
			})
			response, body := do(t, toolRequest(t, h.gateway.URL, "read"))
			if response.StatusCode != test.status || errorCode(body) != float64(test.code) {
				t.Fatalf("REST status=%d code=%v", response.StatusCode, errorCode(body))
			}
			if test.err == nil && !closed.Load() {
				t.Fatal("REST response body was not closed")
			}
			if calls.Load() != 1 || strings.Contains(h.auditLog(), "private") {
				t.Fatalf("REST retried or exposed private data: calls=%d audit=%s", calls.Load(), h.auditLog())
			}
		})
	}
}
