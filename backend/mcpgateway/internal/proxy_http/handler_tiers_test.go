package proxy_http

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/mcpgateway/internal/verification_http"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// tierRules は変更度の異なる三つのツールの規則である。drop は変更度を持たず、最上位の段階を求める。
func tierRules(t *testing.T) *rules.Set {
	t.Helper()
	set, err := rules.New(map[string]rules.ToolRule{
		"read":  {Impact: rules.ImpactNone, DenyWhen: `arguments.amount > 100.0`},
		"write": {Impact: rules.ImpactReversible},
	})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func listedTools(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":"list-1","result":{"tools":[{"name":"read"},{"name":"write"},{"name":"drop"}]}}`)
}

func listRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	request := toolRequest(t, target, "read")
	body := `{"jsonrpc":"2.0","id":"list-1","method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request.Body = io.NopCloser(strings.NewReader(body))
	request.ContentLength = int64(len(body))
	request.Header.Set("Mcp-Method", "tools/list")
	request.Header.Del("Mcp-Name")
	return request
}

func callRequest(t *testing.T, target, name, arguments string) *http.Request {
	t.Helper()
	request := toolRequest(t, target, name)
	body := `{"jsonrpc":"2.0","id":"call-1","method":"tools/call","params":{"name":"` + name + `","arguments":` + arguments +
		`,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request.Body = io.NopCloser(strings.NewReader(body))
	request.ContentLength = int64(len(body))
	return request
}

func listedNames(t *testing.T, body map[string]any) []string {
	t.Helper()
	result, _ := body["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	names := []string{}
	for _, tool := range tools {
		name, _ := tool.(map[string]any)["name"].(string)
		names = append(names, name)
	}
	return names
}

//spec:covers REQ-MCPGATEWAY-018: 手元で検証できないトークンは 401、検証の材料を取れなければ 503 で、評価も上流も呼ばない
func TestUnverifiedTokensStopBeforeEvaluation(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		status int
		code   float64
	}{
		"invalid":     {verification_http.ErrInvalidToken, http.StatusUnauthorized, codeUnauthenticated},
		"unavailable": {verification_http.ErrUnavailable, http.StatusServiceUnavailable, codeUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, accepted, nil)
			h.tokens.err = tc.err
			response, body := do(t, toolRequest(t, h.gateway.URL, "read"))
			if response.StatusCode != tc.status || errorCode(body) != tc.code || h.evaluator.calls.Load() != 0 || h.calls.Load() != 0 {
				t.Fatalf("status=%d body=%v evaluations=%d upstream=%d", response.StatusCode, body, h.evaluator.calls.Load(), h.calls.Load())
			}
			if tc.status == http.StatusUnauthorized && !strings.Contains(response.Header.Get("WWW-Authenticate"), `error="invalid_token"`) {
				t.Fatalf("challenge = %q", response.Header.Get("WWW-Authenticate"))
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-018: Authorization の方式と DPoP の証明を検証へ渡す
func TestVerificationReceivesSchemeAndProof(t *testing.T) {
	h := newHarness(t, accepted, nil)
	request := toolRequest(t, h.gateway.URL, "read")
	request.Header.Set("Authorization", "DPoP secret-token")
	request.Header.Set("DPoP", "proof-jwt")
	if response, body := do(t, request); response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%v", response.StatusCode, body)
	}
	if h.tokens.scheme != "DPoP" || h.tokens.proof != "proof-jwt" {
		t.Fatalf("scheme=%q proof=%q", h.tokens.scheme, h.tokens.proof)
	}
}

//spec:covers REQ-MCPGATEWAY-019: ツールの変更度が求める段階のスコープがなければ、評価の前に 403 と求めるスコープで拒否する
func TestToolCallsNeedTheirTierScope(t *testing.T) {
	h := newHarness(t, accepted, func(options *Options) { options.Rules = tierRules(t) })
	h.tokens.scopes = []string{"docs:read", "mcp.read"}
	for tool, want := range map[string]string{"write": "mcp.write", "drop": "mcp.destructive"} {
		response, body := do(t, toolRequest(t, h.gateway.URL, tool))
		challenge := response.Header.Get("WWW-Authenticate")
		if response.StatusCode != http.StatusForbidden || errorCode(body) != codeForbidden ||
			!strings.Contains(challenge, `error="insufficient_scope"`) || !strings.Contains(challenge, `scope="`+want+`"`) {
			t.Fatalf("tool=%s status=%d challenge=%q body=%v", tool, response.StatusCode, challenge, body)
		}
	}
	if h.evaluator.calls.Load() != 0 || h.calls.Load() != 0 {
		t.Fatalf("evaluations=%d upstream=%d, want none", h.evaluator.calls.Load(), h.calls.Load())
	}
	if response, body := do(t, toolRequest(t, h.gateway.URL, "read")); response.StatusCode != http.StatusOK || h.evaluator.calls.Load() != 1 {
		t.Fatalf("read: status=%d body=%v evaluations=%d", response.StatusCode, body, h.evaluator.calls.Load())
	}
	if got := h.evaluator.last.ToolImpact; got != rules.ImpactNone {
		t.Fatalf("declared impact = %q", got)
	}
}

//spec:covers REQ-MCPGATEWAY-019: ツールの呼び出し以外の方法は、どれかの段階のスコープを求め、なければ mcp.read を示して拒否する
func TestOtherMethodsNeedSomeTierScope(t *testing.T) {
	h := newHarness(t, listedTools, nil)
	h.tokens.scopes = []string{"docs:read"}
	response, _ := do(t, listRequest(t, h.gateway.URL))
	if response.StatusCode != http.StatusForbidden || !strings.Contains(response.Header.Get("WWW-Authenticate"), `scope="mcp.read"`) || h.evaluator.calls.Load() != 0 {
		t.Fatalf("status=%d challenge=%q evaluations=%d", response.StatusCode, response.Header.Get("WWW-Authenticate"), h.evaluator.calls.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-015: 一覧は、評価の scope とトークンの scope の両方にある段階のスコープが求めるツールだけに絞る
func TestToolListUsesTiersInBothTokenAndEvaluation(t *testing.T) {
	h := newHarness(t, listedTools, func(options *Options) { options.Rules = tierRules(t) })
	h.tokens.scopes = []string{"mcp.read", "mcp.write"}
	evaluated := "mcp.read mcp.destructive"
	h.evaluator.result.Scope = &evaluated
	response, body := do(t, listRequest(t, h.gateway.URL))
	if got := listedNames(t, body); response.StatusCode != http.StatusOK || !slices.Equal(got, []string{"read"}) {
		t.Fatalf("status=%d tools=%v", response.StatusCode, got)
	}
}

//spec:covers REQ-MCPGATEWAY-020: 評価を呼ばない構成は、手元の判定と deny_when だけで転送し、一覧をトークンの段階で絞る
func TestWithoutEvaluationTheGatewayDecidesLocally(t *testing.T) {
	h := newHarness(t, listedTools, func(options *Options) {
		options.Rules = tierRules(t)
		options.Evaluator = nil
	})
	h.tokens.scopes = []string{"mcp.read", "mcp.write"}
	if response, body := do(t, callRequest(t, h.gateway.URL, "read", `{"amount":1}`)); response.StatusCode != http.StatusOK || h.calls.Load() != 1 {
		t.Fatalf("permitted call: status=%d body=%v upstream=%d", response.StatusCode, body, h.calls.Load())
	}
	if response, body := do(t, callRequest(t, h.gateway.URL, "read", `{"amount":101}`)); response.StatusCode != http.StatusForbidden || h.calls.Load() != 1 {
		t.Fatalf("denied call: status=%d body=%v upstream=%d", response.StatusCode, body, h.calls.Load())
	}
	if response, _ := do(t, toolRequest(t, h.gateway.URL, "drop")); response.StatusCode != http.StatusForbidden || h.calls.Load() != 1 {
		t.Fatalf("drop without mcp.destructive: status=%d upstream=%d", response.StatusCode, h.calls.Load())
	}
	response, body := do(t, listRequest(t, h.gateway.URL))
	if got := listedNames(t, body); response.StatusCode != http.StatusOK || !slices.Equal(got, []string{"read", "write"}) {
		t.Fatalf("status=%d tools=%v", response.StatusCode, got)
	}
	if h.evaluator.calls.Load() != 0 {
		t.Fatalf("evaluations=%d, want none", h.evaluator.calls.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-003: 評価が insufficient_scope で拒否したら、手元の判定と同じ 403 と求めるスコープを返す
func TestEvaluatedInsufficientScopeNamesTheRequiredTier(t *testing.T) {
	h := newHarness(t, accepted, func(options *Options) { options.Rules = tierRules(t) })
	h.evaluator.result.Permitted, h.evaluator.result.Reasons = false, []string{"insufficient_scope"}
	response, body := do(t, toolRequest(t, h.gateway.URL, "write"))
	challenge := response.Header.Get("WWW-Authenticate")
	if response.StatusCode != http.StatusForbidden || errorCode(body) != codeForbidden ||
		!strings.Contains(challenge, `error="insufficient_scope"`) || !strings.Contains(challenge, `scope="mcp.write"`) || h.calls.Load() != 0 {
		t.Fatalf("status=%d challenge=%q body=%v upstream=%d", response.StatusCode, challenge, body, h.calls.Load())
	}
}
