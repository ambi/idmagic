package server_http_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func gatewayEvaluationForm(token string, outcome rules.Outcome, limits []rules.Limit) url.Values {
	result, err := json.Marshal(rules.Result{Version: strings.Repeat("a", 64), Outcome: outcome, Limits: limits})
	if err != nil {
		panic(err)
	}
	return url.Values{
		"token": {token}, "resource_type": {spec.ResourceTypeMcpOperation},
		"resource_id": {approvedToolName}, "relation": {spec.RelationMcpInvoke}, "gateway_rule": {string(result)},
	}
}

func (f *approvedOperationFixture) lastEvaluated(t *testing.T) *oauthdomain.ResourceAccessEvaluated {
	t.Helper()
	for _, recorded := range slices.Backward(f.s.Events.All()) {
		if event, ok := recorded.(*oauthdomain.ResourceAccessEvaluated); ok {
			return event
		}
	}
	t.Fatal("ResourceAccessEvaluated が発行されていない")
	return nil
}

//spec:covers REQ-OAUTH2-062: Gateway の拒否と評価不能を記録し、申告の不正な形は 400 で拒否する。
func TestEvaluateGatewayRuleDeniesAndFailsClosed(t *testing.T) {
	f := newApprovedOperationFixture(t)
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	for outcome, reason := range map[rules.Outcome]string{
		rules.Deny: oauthdomain.ReasonConditionDenied, rules.Indeterminate: oauthdomain.ReasonConditionIndeterminate,
	} {
		form := gatewayEvaluationForm(token, outcome, nil)
		_, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
		requireReason(t, body, reason)
		event := f.lastEvaluated(t)
		if event.GatewayRuleVersion != strings.Repeat("a", 64) || event.GatewayRuleOutcome != string(outcome) {
			t.Fatalf("監査: %+v", event)
		}
	}
	for name, raw := range map[string]string{
		"null": `null`, "malformed": `{`, "unknown field": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"deny","extra":true}`,
		"invalid version": `{"version":"bad","outcome":"deny"}`,
		"invalid outcome": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"maybe"}`,
		"oversized":       `{"version":"` + strings.Repeat("a", 4096) + `","outcome":"deny"}`,
	} {
		t.Run(name, func(t *testing.T) {
			form := gatewayEvaluationForm(token, rules.Allow, nil)
			form.Set("gateway_rule", raw)
			response, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
			if response.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
				t.Fatalf("status=%d body=%v", response.Code, body)
			}
		})
	}
}
