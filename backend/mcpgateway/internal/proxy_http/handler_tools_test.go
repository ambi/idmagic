package proxy_http

import (
	"net/http"
	"testing"
)

//spec:covers REQ-MCPGATEWAY-015: 一覧の絞り込みは承認の API の可用性に依存しない。
func TestToolListDoesNotCallApproval(t *testing.T) {
	h := newHarness(t, listedTools, func(options *Options) { options.Rules = docsRules(t) })
	h.evaluator.result.Available = false
	response, _ := do(t, listRequest(t, h.gateway.URL))
	if response.StatusCode != http.StatusOK || h.calls.Load() != 1 || h.evaluator.calls.Load() != 0 {
		t.Fatalf("list: %d calls=%d approval=%d", response.StatusCode, h.calls.Load(), h.evaluator.calls.Load())
	}
}
