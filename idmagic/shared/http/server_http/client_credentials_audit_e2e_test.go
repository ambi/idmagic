package server_http_test

import (
	"net/http"
	"net/url"
	"testing"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

//spec:covers REQ-OAUTH2-026: クライアントを主体とするトークンの AccessTokenIssued は、client_credentials とそのトークン交換のどちらでも、userId を空にし、クライアントと Agent の識別子を載せて監査に残る。
func TestClientPrincipalIssuanceIsAuditedWithoutAUser(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t, stack.WithAudit(), stack.WithApiTokens(), stack.WithAccessControl())
	const exchange = "urn:ietf:params:oauth:grant-type:token-exchange"
	client, key := f.keyClient(t, "read", "client_credentials", exchange)
	agent := f.agent(t, f.user(t, "audit-owner"), client, "autonomous")
	gateway, _ := f.keyClient(t, "read", "client_credentials")
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{
		"dpop_bound_access_tokens_required": false, "name": "Documents", "resource": setupResource,
		"scopes": []string{"read"}, "client_id": gateway,
	}, f.admin, http.StatusCreated)
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{
		"resource_type": "idmagic_mcp_operation", "resource_id": setupString(t, server, "id"), "relation": "use",
		"scopes": []string{"read"}, "subject_type": "agent", "subject_id": agent,
	}}}, f.admin, http.StatusOK)
	issued := f.signedForm(t, key, client, "/token", url.Values{"grant_type": {"client_credentials"}, "scope": {"read"}, "resource": {setupResource}}, http.StatusOK)
	f.signedForm(t, key, client, "/token", url.Values{
		"grant_type": {exchange}, "subject_token": {setupString(t, issued, "access_token")},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "resource": {setupResource},
	}, http.StatusOK)

	log := f.request(t, http.MethodGet, "/api/admin/v1/audit-events?type=AccessTokenIssued", nil, f.admin, http.StatusOK)
	events, ok := log["events"].([]any)
	if !ok || len(events) != 2 {
		t.Fatalf("issuance audit=%v", log)
	}
	for _, item := range events {
		payload, ok := item.(map[string]any)["payload"].(map[string]any)
		if !ok || payload["userId"] != "" || payload["clientId"] != client || payload["agentId"] != agent {
			t.Fatalf("issuance audit names a user or loses the client or the agent: %v", item)
		}
	}
}
