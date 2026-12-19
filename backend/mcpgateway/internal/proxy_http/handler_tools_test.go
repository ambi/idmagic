package proxy_http

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

//spec:covers REQ-MCPGATEWAY-015: 許可の評価の応答の scope が欠落か文字列でない場合、上流を呼ぶ前に 503 で止める。
func TestToolListRequiresEvaluatedScope(t *testing.T) {
	h := newHarness(t, accepted, nil)
	h.evaluator.result.Scope = nil
	request := toolRequest(t, h.gateway.URL, "read")
	body := `{"jsonrpc":"2.0","id":"call-1","method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request.Body = io.NopCloser(strings.NewReader(body))
	request.ContentLength = int64(len(body))
	request.Header.Set("Mcp-Method", "tools/list")
	request.Header.Del("Mcp-Name")
	response, _ := do(t, request)
	if response.StatusCode != http.StatusServiceUnavailable || h.calls.Load() != 0 {
		t.Fatalf("an unscoped list reached upstream: %d calls=%d", response.StatusCode, h.calls.Load())
	}
}
