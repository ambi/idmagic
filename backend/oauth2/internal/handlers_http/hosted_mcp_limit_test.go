package handlers_http_test

// マネージド型の Gateway が保存した規則の上限を、評価の途中で数えることを正式な入口で確かめる (REQ-OAUTH2-092)。
// 接続先の割当は固定の許可を返すダブルで満たす。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	ratememory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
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

func lastManagedEvaluation(t *testing.T, f *resourceAccessFixture) *oauthdomain.ResourceAccessEvaluated {
	t.Helper()
	for _, recorded := range slices.Backward(f.Events.All()) {
		if event, ok := recorded.(*oauthdomain.ResourceAccessEvaluated); ok {
			return event
		}
	}
	t.Fatal("ResourceAccessEvaluated が発行されていない")
	return nil
}

// callReadDocument はマネージド型の Gateway の公開 URL で read_document を呼ぶ。
func (f *resourceAccessFixture) callReadDocument(t *testing.T, resource, token string, want int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, resource, strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_document","arguments":{},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "tools/call")
	request.Header.Set("Mcp-Name", "read_document")
	request.Header.Set("Authorization", "Bearer "+token)
	recorder, _ := f.serve(request)
	if recorder.Code != want {
		t.Fatalf("read_document: status=%d body=%s, want %d", recorder.Code, recorder.Body.String(), want)
	}
	return recorder
}

//spec:covers REQ-OAUTH2-092: マネージド型は保存した規則の上限を数え、超えた呼び出しを転送せず監査に残し、規則の変更を次の要求から使うこと
func TestHostedMcpCountsTheSavedLimits(t *testing.T) {
	t.Parallel()
	forwarded := 0
	client := &http.Client{Transport: mcpServerTransport(func(*http.Request) (*http.Response, error) {
		forwarded++
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`))}, nil
	})}
	f := newResourceAccessFixture(t, routeLimitsOpen{ratememory.NewRateLimiter(nil)}, func(s *oauthStack) {
		s.deps.OAuth2 = s.deps.OAuth2.WithManagedMcpHTTPClient(client)
	})
	const gatewayClient = "managed-gateway"
	f.addKeyClient(t, gatewayClient)
	f.mustAdmin(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"tools:read"}}, http.StatusCreated)
	server := f.mustAdmin(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Limited documents", "resource": stackIssuer + "/realms/default/mcp/documents", "scopes": []string{"tools:read"}}, http.StatusCreated)
	upstream := func(limit int) map[string]any {
		result := limitedHosting(limit)
		result["path"] = "documents"
		result["resource_server_id"] = server["id"]
		return result
	}
	gateway := f.mustAdmin(t, http.MethodPost, "/api/admin/v1/mcp-gateways", map[string]any{"name": "Limited documents", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{upstream(2)}}, http.StatusCreated)
	resource := requireString(t, server, "resource")
	token := f.resourceToken(t, resource)

	for range 2 {
		f.callReadDocument(t, resource, token, http.StatusOK)
	}
	response := f.callReadDocument(t, resource, token, http.StatusForbidden)
	if forwarded != 2 || strings.Contains(response.Body.String(), "3600") || response.Header().Get("Retry-After") != "" {
		t.Fatalf("超過: forwarded=%d body=%s", forwarded, response.Body)
	}
	event := lastManagedEvaluation(t, f)
	if event.Permitted || !slices.Contains(event.Reasons, oauthdomain.ReasonLimitExceeded) ||
		!slices.Equal(event.ExceededLimitBy, []rules.LimitUnit{rules.LimitByAgent}) || event.ExceededLimitWindowSeconds != 3600 {
		t.Fatalf("超過の監査: %+v", event)
	}

	// max_requests の変更は今の窓の回数のまま次の要求から効く。超えた呼び出しも回数に含むので、窓の回数は 3 である。
	f.mustAdmin(t, http.MethodPatch, "/api/admin/v1/mcp-gateways/"+requireString(t, gateway, "id"), map[string]any{"upstreams": []any{upstream(4)}}, http.StatusOK)
	f.callReadDocument(t, resource, token, http.StatusOK)
	f.callReadDocument(t, resource, token, http.StatusForbidden)
	if forwarded != 3 {
		t.Fatalf("変更の後: forwarded=%d", forwarded)
	}
}
