package server_http_test

// マネージド型の Gateway が保存した規則の上限を、評価の途中で数えることを正式な入口で確かめる (REQ-OAUTH2-092)。

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

func limitedHosting(maxRequests int) map[string]any {
	return map[string]any{
		"upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange",
		"gateway_rules": map[string]any{"tools": map[string]any{"read_document": map[string]any{
			"impact": "none",
			"limits": []any{map[string]any{"by": []string{"agent"}, "max_requests": maxRequests, "window_seconds": 3600}},
		}}},
	}
}

func lastManagedEvaluation(t *testing.T, f *publicSetupPath) *oauthdomain.ResourceAccessEvaluated {
	t.Helper()
	for _, recorded := range slices.Backward(f.s.Events.All()) {
		if event, ok := recorded.(*oauthdomain.ResourceAccessEvaluated); ok {
			return event
		}
	}
	t.Fatal("ResourceAccessEvaluated が発行されていない")
	return nil
}

//spec:covers REQ-OAUTH2-092: マネージド型は保存した規則の上限を数え、超えた呼び出しを転送せず監査に残し、規則の変更を次の要求から使うこと
func TestHostedMcpCountsTheSavedLimits(t *testing.T) {
	t.Parallel()
	forwarded := 0
	client := &http.Client{Transport: managedMcpTransport(func(*http.Request) (*http.Response, error) {
		forwarded++
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	owner := f.user(t, "limited-owner")
	agentClient, key := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Limited documents", "resource": stack.Issuer + "/realms/default/mcp/documents", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	upstream := func(limit int) map[string]any {
		result := limitedHosting(limit)
		result["path"] = "documents"
		result["resource_server_id"] = server["id"]
		return result
	}
	gateway := f.request(t, http.MethodPost, "/api/admin/v1/mcp-gateways", map[string]any{"name": "Limited documents", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{upstream(2)}}, f.admin, http.StatusCreated)
	resource := setupString(t, server, "resource")
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use_read", "subject_type": "agent", "subject_id": agent},
	}}, f.admin, http.StatusOK)
	issued := f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, http.StatusOK)
	token := setupString(t, issued, "access_token")

	for range 2 {
		managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	}
	response := managedMcpCall(t, f, resource, token, "read_document", http.StatusForbidden)
	if forwarded != 2 || strings.Contains(response.Body.String(), "3600") || response.Header().Get("Retry-After") != "" {
		t.Fatalf("超過: forwarded=%d body=%s", forwarded, response.Body)
	}
	event := lastManagedEvaluation(t, f)
	if event.Permitted || !slices.Contains(event.Reasons, oauthdomain.ReasonLimitExceeded) ||
		!slices.Equal(event.ExceededLimitBy, []rules.LimitUnit{rules.LimitByAgent}) || event.ExceededLimitWindowSeconds != 3600 {
		t.Fatalf("超過の監査: %+v", event)
	}

	// max_requests の変更は今の窓の回数のまま次の要求から効く。超えた呼び出しも回数に含むので、窓の回数は 3 である。
	f.request(t, http.MethodPatch, "/api/admin/v1/mcp-gateways/"+setupString(t, gateway, "id"), map[string]any{"upstreams": []any{upstream(4)}}, f.admin, http.StatusOK)
	managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	managedMcpCall(t, f, resource, token, "read_document", http.StatusForbidden)
	if forwarded != 3 {
		t.Fatalf("変更の後: forwarded=%d", forwarded)
	}
}
