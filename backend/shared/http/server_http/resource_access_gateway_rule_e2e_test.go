package server_http_test

import (
	"net/http"
	"strings"
	"testing"
)

//spec:covers REQ-OAUTH2-062: Gateway の拒否と評価不能を記録し、申告の不正な形は 400 で拒否する。
func TestApprovalEndpointRejectsGatewayRuleResults(t *testing.T) {
	t.Parallel()
	f := newApprovedOperationFixture(t)
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	for name, raw := range map[string]string{
		"valid rule": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"allow"}`,
		"null":       `null`, "malformed": `{`, "unknown field": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"deny","extra":true}`,
		"invalid version": `{"version":"bad","outcome":"deny"}`,
		"invalid outcome": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"maybe"}`,
		"oversized":       `{"version":"` + strings.Repeat("a", 4096) + `","outcome":"deny"}`,
	} {
		t.Run(name, func(t *testing.T) {
			form := approvedForm(token, "key", approvedParameters)
			form.Set("gateway_rule", raw)
			response, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
			if response.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
				t.Fatalf("status=%d body=%v", response.Code, body)
			}
		})
	}
}
