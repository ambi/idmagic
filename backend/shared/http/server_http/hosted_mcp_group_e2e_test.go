package server_http_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

//spec:covers REQ-OAUTH2-083, REQ-AUTHORIZATION-016: 管理 API で Group へ割り当てた操作を、所属する本人の委任で実行でき、所属を外すと次の呼び出しで拒否する。
func TestHostedMcpGroupAssignmentFollowsMembership(t *testing.T) {
	forwarded := 0
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		forwarded++
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	alice := f.user(t, "group-alice")
	agentClient, agentKey := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	agent := f.agent(t, alice, agentClient, "autonomous")
	evaluator, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Group documents", "scopes": []string{"read"}, "client_id": evaluator,
		"hosting":      map[string]any{"upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange"},
		"access_rules": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "relation": "invoke", "scopes": []string{"read"}, "token_exchange_resources": []string{"https://upstream.example/mcp"}, "tool": map[string]any{"name": "read_document", "display_name": "Read documents"}}},
	}, f.admin, http.StatusCreated)
	resource := setupString(t, server, "resource")
	operation := server["access_rules"].([]any)[0].(map[string]any)["tool"].(map[string]any)["assignment_resource_id"]
	group := setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Document readers"}, f.admin, http.StatusCreated), "id")
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/members/"+alice, nil, f.admin, http.StatusNoContent)
	f.request(t, http.MethodPost, "/api/admin/v1/authorization/relation-tuples", map[string]any{"writes": []any{
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": operation, "relation": "invoke", "subject_type": "group", "subject_id": group, "subject_relation": "member"},
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": operation, "relation": "invoke", "subject_type": "agent", "subject_id": agent},
	}}, f.admin, http.StatusOK)

	browserClient, browserKey := f.keyClient(t, "openid read", "authorization_code")
	code, aliceCookie := f.login(t, "group-alice", browserClient, "openid read")
	subject := f.signedForm(t, browserKey, browserClient, "/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect}, "code_verifier": {setupVerifier}}, http.StatusOK)
	f.request(t, http.MethodPost, "/api/account/v1/agent-delegations", map[string]any{"agent_id": agent, "scopes": []string{"read"}}, aliceCookie, http.StatusCreated)
	issued := f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "subject_token": {setupString(t, subject, "access_token")}, "resource": {resource}, "scope": {"read"}}, http.StatusOK)
	token := setupString(t, issued, "access_token")

	managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	f.request(t, http.MethodDelete, "/api/admin/v1/groups/"+group+"/members/"+alice, nil, f.admin, http.StatusNoContent)
	managedMcpCall(t, f, resource, token, "read_document", http.StatusForbidden)
	if forwarded != 1 {
		t.Fatalf("forwarded %d requests, want only the one made while alice was a member", forwarded)
	}
}
