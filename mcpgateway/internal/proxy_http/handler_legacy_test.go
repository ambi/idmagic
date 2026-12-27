package proxy_http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
)

const legacyInitialize = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`

// legacyRequest は、従来のバージョンのクライアントが送る形の要求を作る。version が空ならヘッダーを付けない。
func legacyRequest(t *testing.T, target, version, body string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target+"/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer secret-token")
	if version != "" {
		request.Header.Set("Mcp-Protocol-Version", version)
	}
	return request
}

func legacyCall(tool, arguments string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + arguments + `,"_meta":{"progressToken":1}}}`
}

// send は本文が JSON でない応答も読む。
func send(t *testing.T, request *http.Request) (*http.Response, string) {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

// legacyUpstream はセッションを発行する従来のバージョンの MCP サーバーの代役で、受けた本文を記録する。
func legacyUpstream(bodies *[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		*bodies = append(*bodies, body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(body, `"initialize"`):
			w.Header().Set("Mcp-Session-Id", "session-1")
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"s","version":"1"}}}`)
		case r.Header.Get("Mcp-Session-Id") != "session-1":
			http.Error(w, "private session detail", http.StatusNotFound)
		case strings.Contains(body, `"notifications/`):
			w.WriteHeader(http.StatusAccepted)
		case strings.Contains(body, `"tools/list"`):
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"read"},{"name":"write"}]}}`)
		default:
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":2,"result":{"content":[]}}`)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-042, EX-MCPGATEWAY-042-01, REQ-MCPGATEWAY-015: 従来のバージョンの接続の一連を変えずに送り、セッションを保ち、一覧と呼び出しをトークンのスコープと規則に絞る
func TestLegacyClientsUseOnlyTheirAssignedTools(t *testing.T) {
	for _, c := range []struct{ name, version, header string }{
		{"2025-11-25", "2025-11-25", "2025-11-25"},
		{"2025-06-18", "2025-06-18", "2025-06-18"},
		// initialize の後にバージョンのヘッダーを付けない製品がある。
		{"without the version header", "2025-11-25", ""},
	} {
		version := c.header
		t.Run(c.name, func(t *testing.T) {
			var bodies []string
			h := newHarness(t, legacyUpstream(&bodies), func(o *Options) { o.Scopes, o.Rules = docsScopes, docsRules(t) })
			h.tokens.scopes = []string{"docs.read"}
			post := func(header, body string, session bool) (*http.Response, string) {
				t.Helper()
				request := legacyRequest(t, h.gateway.URL, header, body)
				if session {
					request.Header.Set("Mcp-Session-Id", "session-1")
				}
				return send(t, request)
			}
			initialize := strings.ReplaceAll(legacyInitialize, "2025-11-25", c.version)
			response, body := post("", initialize, false)
			if response.StatusCode != http.StatusOK || response.Header.Get("Mcp-Session-Id") != "session-1" || !strings.Contains(body, `"protocolVersion"`) {
				t.Fatalf("initialize: %d %v %s", response.StatusCode, response.Header, body)
			}
			initialized := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
			cancelled := `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`
			for _, notification := range []string{initialized, cancelled} {
				if response, body = post(version, notification, true); response.StatusCode != http.StatusAccepted || body != "" {
					t.Fatalf("%s: %d %q", notification, response.StatusCode, body)
				}
			}
			list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
			if response, body = post(version, list, true); response.StatusCode != http.StatusOK || !strings.Contains(body, `"read"`) || strings.Contains(body, `"write"`) {
				t.Fatalf("list: %d %s", response.StatusCode, body)
			}
			call := legacyCall("read", `{"amount":1}`)
			if response, body = post(version, call, true); response.StatusCode != http.StatusOK || !strings.Contains(body, `"content"`) {
				t.Fatalf("read: %d %s", response.StatusCode, body)
			}
			if want := []string{initialize, initialized, cancelled, list, call}; !slices.Equal(bodies, want) {
				t.Fatalf("upstream bodies = %q, want %q", bodies, want)
			}
			received := h.received.Load().(*http.Request)
			if received.Header.Get("Mcp-Protocol-Version") != version || received.Header.Get("Authorization") != "" {
				t.Fatalf("upstream headers = %v", received.Header)
			}
			if response, body = post(version, legacyCall("write", `{}`), true); response.StatusCode != http.StatusForbidden || !strings.Contains(response.Header.Get("WWW-Authenticate"), "insufficient_scope") {
				t.Fatalf("write: %d %s", response.StatusCode, body)
			}
			if response, body = post(version, legacyCall("read", `{"amount":101}`), true); response.StatusCode != http.StatusForbidden {
				t.Fatalf("rule: %d %s", response.StatusCode, body)
			}
			if h.calls.Load() != 5 {
				t.Fatalf("upstream calls = %d", h.calls.Load())
			}
			// セッションの終わりは 404 のまま伝え、上流の本文は返さない。
			if response, body = post(version, list, false); response.StatusCode != http.StatusNotFound || body != "" {
				t.Fatalf("expired session: %d %q", response.StatusCode, body)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-042, REQ-MCPGATEWAY-002: バージョンを確かめられないか食い違う要求は、判定も転送もしない
func TestLegacyRequestsMustDeclareOneSupportedVersion(t *testing.T) {
	call := legacyCall("write", `{}`)
	cases := []struct {
		name, version, body string
		change              func(http.Header)
		code                int
	}{
		{name: "batch without a version", body: `[` + call + `]`, code: mcpgatewaydomain.CodeInvalidRequest},
		{name: "call without an id or a version", body: strings.Replace(call, `"id":2,`, "", 1), code: mcpgatewaydomain.CodeInvalidRequest},
		{name: "name header differs without a version", body: call, change: func(h http.Header) { h.Set("Mcp-Name", "read") }, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "claim without its header", body: toolBody("write"), code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "two versions", version: "2025-11-25", body: call, change: func(h http.Header) { h.Add("Mcp-Protocol-Version", "2025-06-18") }, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "too old", version: "2025-03-26", body: call, code: mcpgatewaydomain.CodeUnsupportedVersion},
		{name: "current version without its claim", version: "2026-07-28", body: call, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "old initialize", body: strings.ReplaceAll(legacyInitialize, "2025-11-25", "2025-03-26"), code: mcpgatewaydomain.CodeUnsupportedVersion},
		{name: "initialize without a version", body: `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{}}`, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "initialize differs from the header", version: "2025-06-18", body: legacyInitialize, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "method header differs", version: "2025-11-25", body: call, change: func(h http.Header) { h.Set("Mcp-Method", "tools/list") }, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "name header differs", version: "2025-11-25", body: call, change: func(h http.Header) { h.Set("Mcp-Name", "read") }, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "two name headers", version: "2025-11-25", body: call, change: func(h http.Header) { h.Add("Mcp-Name", "write"); h.Add("Mcp-Name", "write") }, code: mcpgatewaydomain.CodeHeaderMismatch},
		{name: "batch", version: "2025-11-25", body: `[` + call + `]`, code: mcpgatewaydomain.CodeInvalidRequest},
		{name: "call without an id", version: "2025-11-25", body: strings.Replace(call, `"id":2,`, "", 1), code: mcpgatewaydomain.CodeInvalidRequest},
		{name: "null id", version: "2025-11-25", body: `{"jsonrpc":"2.0","id":null,"method":"notifications/initialized"}`, code: mcpgatewaydomain.CodeInvalidRequest},
		{name: "client response", version: "2025-11-25", body: `{"jsonrpc":"2.0","id":2,"result":{}}`, code: mcpgatewaydomain.CodeInvalidRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, accepted, nil)
			request := legacyRequest(t, h.gateway.URL, c.version, c.body)
			if c.change != nil {
				c.change(request.Header)
			}
			response, body := do(t, request)
			if response.StatusCode != http.StatusBadRequest || errorCode(body) != float64(c.code) {
				t.Fatalf("status=%d body=%v, want %d", response.StatusCode, body, c.code)
			}
			if failure, _ := body["error"].(map[string]any); c.code == mcpgatewaydomain.CodeUnsupportedVersion && !strings.Contains(body2string(failure), `"supported":["2026-07-28","2025-11-25","2025-06-18"]`) {
				t.Fatalf("body=%v", body)
			}
			if h.calls.Load() != 0 || h.tokens.calls.Load() != 0 {
				t.Fatalf("upstream=%d verified=%d", h.calls.Load(), h.tokens.calls.Load())
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-042: 知らない方法は上流へ送らず、proxy ではセッションの終わりと読める 404 を返さず、Envoy には許可と読める 200 を返さない
func TestLegacyUnknownMethodsNeverReachTheUpstream(t *testing.T) {
	request := `{"jsonrpc":"2.0","id":3,"method":"resources/list"}`
	notification := `{"jsonrpc":"2.0","method":"notifications/roots/list_changed"}`
	cases := []struct {
		name, body string
		change     func(*Options)
		status     int
		empty      bool
	}{
		{name: "request", body: request, status: http.StatusOK},
		{name: "notification", body: notification, status: http.StatusAccepted, empty: true},
		{name: "request behind envoy", body: request, change: envoyMode, status: http.StatusNotFound},
		{name: "notification behind envoy", body: notification, change: envoyMode, status: http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, accepted, c.change)
			r := legacyRequest(t, h.gateway.URL, "2025-11-25", c.body)
			r.Header.Set(envoyPartialBodyHeader, "false")
			response, body := send(t, r)
			if response.StatusCode != c.status || (c.empty && body != "") || (!c.empty && !strings.Contains(body, "-32601")) {
				t.Fatalf("status=%d body=%q", response.StatusCode, body)
			}
			if h.calls.Load() != 0 {
				t.Fatal("the request reached the upstream")
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-042, REQ-MCPGATEWAY-024: 上流へ送らずに答える構成は、要求のバージョンで initialize に答え、通知に本文のない 202 を返す
func TestLocalAnswersFollowTheLegacyVersion(t *testing.T) {
	tools, err := (mcp.RESTConfig{OpenAPI: `{"openapi":"3.1.0","paths":{"/document":{"get":{"operationId":"read"}}}}`, Tools: []mcp.RESTSelection{{OperationID: "read", Name: "read", Description: "文書を読む"}}}).Compile()
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, accepted, func(o *Options) {
		o.REST, o.Downstream = tools, &stubExchanger{}
		o.RESTExchange = func(context.Context, string, string, string, string) (exchange_http.Credential, error) {
			return exchange_http.Credential{}, errors.New("unexpected exchange")
		}
		o.Rules, _ = rules.New(nil)
	})
	for _, version := range []string{"2025-11-25", "2025-06-18"} {
		response, body := send(t, legacyRequest(t, h.gateway.URL, "", strings.ReplaceAll(legacyInitialize, "2025-11-25", version)))
		if response.StatusCode != http.StatusOK || !strings.Contains(body, `"protocolVersion":"`+version+`"`) {
			t.Fatalf("initialize: %d %s", response.StatusCode, body)
		}
		response, body = send(t, legacyRequest(t, h.gateway.URL, version, `{"jsonrpc":"2.0","method":"notifications/initialized"}`))
		if response.StatusCode != http.StatusAccepted || body != "" {
			t.Fatalf("initialized: %d %q", response.StatusCode, body)
		}
		response, body = send(t, legacyRequest(t, h.gateway.URL, version, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		if response.StatusCode != http.StatusOK || !strings.Contains(body, `"name":"read"`) {
			t.Fatalf("list: %d %s", response.StatusCode, body)
		}
	}
	if h.calls.Load() != 0 {
		t.Fatalf("upstream calls = %d", h.calls.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-042, REQ-MCPGATEWAY-014: 承認が要る従来のバージョンの呼び出しは、_meta の宣言によらず承認を起票せず、403 と明細を返す
func TestLegacyCallsDoNotStartApprovals(t *testing.T) {
	h := newHarness(t, accepted, nil)
	h.evaluator.result.Permitted, h.evaluator.result.ApprovedOperation = false, nil
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"read","_meta":{"io.modelcontextprotocol/clientCapabilities":{"elicitation":{"url":{}}}}}}`
	response, _ := do(t, legacyRequest(t, h.gateway.URL, "2025-11-25", body))
	if response.StatusCode != http.StatusForbidden || h.evaluator.calls.Load() != 1 || h.evaluator.last.ApprovalStart || h.calls.Load() != 0 {
		t.Fatalf("status=%d evaluations=%d start=%v upstream=%d", response.StatusCode, h.evaluator.calls.Load(), h.evaluator.last.ApprovalStart, h.calls.Load())
	}
}
