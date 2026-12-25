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
	t.Parallel()
	forwarded := 0
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		forwarded++
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	alice := f.user(t, "group-alice")
	agentClient, agentKey := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	agent := f.agent(t, alice, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Group documents", "resource": stack.Issuer + "/realms/default/mcp/documents", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{"name": "Group documents", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"], "upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange", "gateway_rules": readOnlyGatewayRules}}}, f.admin, 201)
	resource := setupString(t, server, "resource")
	operation := setupString(t, server, "id")
	group := setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Document readers"}, f.admin, http.StatusCreated), "id")
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/members/"+alice, nil, f.admin, http.StatusNoContent)
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": operation, "relation": "use_all", "subject_type": "group", "subject_id": group, "subject_relation": "member"},
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": operation, "relation": "use_all", "subject_type": "agent", "subject_id": agent},
	}}, f.admin, http.StatusOK)

	browserClient, browserKey := f.keyClient(t, "openid read", "authorization_code")
	// 段階のスコープは宛先の接続先に結び付くので、本人のトークンを接続先宛てに取り、代行の付与にも含める。
	code, aliceCookie := f.login(t, "group-alice", browserClient, "read mcp.read", map[string]string{"resource": resource})
	subject := f.signedForm(t, browserKey, browserClient, "/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect}, "code_verifier": {setupVerifier}, "resource": {resource}}, http.StatusOK)
	f.request(t, http.MethodPost, "/api/account/v1/agent-delegations", map[string]any{"agent_id": agent, "scopes": []string{"read", "mcp.read"}}, aliceCookie, http.StatusCreated)
	issued := f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "subject_token": {setupString(t, subject, "access_token")}, "resource": {resource}, "scope": {"read mcp.read"}}, http.StatusOK)
	token := setupString(t, issued, "access_token")

	managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	f.request(t, http.MethodDelete, "/api/admin/v1/groups/"+group+"/members/"+alice, nil, f.admin, http.StatusNoContent)
	// 上流宛ての交換は、割当を失ったユーザーの代理のトークンを有効として扱わない (REQ-OAUTH2-116)。
	managedMcpCall(t, f, resource, token, "read_document", http.StatusUnauthorized)
	issued = f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "subject_token": {setupString(t, subject, "access_token")}, "resource": {resource}, "scope": {"read mcp.read"}}, http.StatusOK)
	managedMcpCall(t, f, resource, setupString(t, issued, "access_token"), "read_document", http.StatusUnauthorized)
	if forwarded != 1 {
		t.Fatalf("forwarded %d requests, want one before the membership ended", forwarded)
	}
}

//spec:covers REQ-IDMANAGEMENT-117, REQ-AUTHORIZATION-016, REQ-OAUTH2-119: エージェントの Group へ割り当てた接続先の段階を所属する Agent が使い、人の Group との混在を拒否し、所属を外すと次の呼び出しで拒否する。
func TestHostedMcpAgentGroupAssignmentFollowsMembership(t *testing.T) {
	t.Parallel()
	forwarded := 0
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		forwarded++
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	owner := f.user(t, "agent-group-owner")
	agentClient, agentKey := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Agent documents", "resource": stack.Issuer + "/realms/default/mcp/documents", "scopes": []string{"read"}}, f.admin, http.StatusCreated)
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{"name": "Agent documents", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"], "upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange", "gateway_rules": readOnlyGatewayRules}}}, f.admin, 201)
	resource := setupString(t, server, "resource")

	bots := f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Document bots", "member_type": "agent"}, f.admin, http.StatusCreated)
	if bots["member_type"] != "agent" {
		t.Fatalf("created group = %v", bots)
	}
	group := setupString(t, bots, "id")
	people := setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Document people"}, f.admin, http.StatusCreated), "id")
	f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Role bots", "member_type": "agent", "roles": []string{"auditor"}}, f.admin, http.StatusUnprocessableEntity)
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/members/"+owner, nil, f.admin, http.StatusUnprocessableEntity)
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+people+"/agent-members/"+agent, nil, f.admin, http.StatusUnprocessableEntity)
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/agent-members/"+owner, nil, f.admin, http.StatusNotFound)
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/agent-members/"+agent, nil, f.admin, http.StatusNoContent)
	detail := f.request(t, http.MethodGet, "/api/admin/v1/groups/"+group, nil, f.admin, http.StatusOK)
	members, _ := detail["agent_members"].([]any)
	if len(members) != 1 || members[0].(map[string]any)["agent_id"] != agent {
		t.Fatalf("agent members = %v", detail["agent_members"])
	}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": setupString(t, server, "id"), "relation": "use_read", "subject_type": "group", "subject_id": group, "subject_relation": "member"},
	}}, f.admin, http.StatusOK)

	issued := f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, http.StatusOK)
	token := setupString(t, issued, "access_token")
	managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	f.request(t, http.MethodDelete, "/api/admin/v1/groups/"+group+"/agent-members/"+agent, nil, f.admin, http.StatusNoContent)
	managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	issued = f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, http.StatusOK)
	managedMcpCall(t, f, resource, setupString(t, issued, "access_token"), "read_document", http.StatusForbidden)
	if forwarded != 2 {
		t.Fatalf("forwarded %d requests, want two using the issued token", forwarded)
	}
}
