package server_http_test

import (
	"net/http"
	"net/url"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

//spec:covers REQ-OAUTH2-083, REQ-OAUTH2-124, REQ-AUTHORIZATION-016: 正式な登録からモデル発行なしで、割り当てたスコープだけを発行し、割り当てを超える要求と取消後の発行を拒否する。
func TestAgentAssignedScopesPublicSetup(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t, stack.WithAccessControl())
	f.request(t, http.MethodGet, "/api/admin/v1/authorization/model", nil, f.admin, http.StatusNotFound)
	owner := f.user(t, "scope-owner")
	client, key := f.keyClient(t, "openid read write", "client_credentials")
	agent := f.agent(t, owner, client, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Documents", "resource": setupResource, "scopes": []string{"read", "write"}}, f.admin, http.StatusCreated)
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-gateways", map[string]any{"name": "Documents", "hosting": "self_hosted", "client_id": gatewayClient, "upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"]}}}, f.admin, http.StatusCreated)
	assignment := map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": setupString(t, server, "id"), "relation": "use", "scopes": []string{"read"}, "subject_type": "agent", "subject_id": agent}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{assignment}}, f.admin, http.StatusOK)
	issue := func(scope string, status int) map[string]any {
		form := url.Values{"grant_type": {"client_credentials"}, "resource": {setupResource}}
		if scope != "" {
			form.Set("scope", scope)
		}
		return f.signedForm(t, key, client, "/token", form, status)
	}
	if issued := issue("", http.StatusOK); issued["scope"] != "read" {
		t.Fatalf("scope=%v, want only the assigned scope", issued["scope"])
	}
	if denied := issue("write", http.StatusBadRequest); denied["error"] != "invalid_scope" {
		t.Fatalf("scope outside the assignment: %v", denied)
	}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"deletes": []any{assignment}}, f.admin, http.StatusOK)
	if denied := issue("", http.StatusBadRequest); denied["error"] != "invalid_scope" || denied["access_token"] != nil {
		t.Fatalf("issuance after revocation: %v", denied)
	}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{assignment}}, f.admin, http.StatusOK)
	if issued := issue("", http.StatusOK); issued["scope"] != "read" {
		t.Fatalf("scope after restoring assignment: %v", issued["scope"])
	}
	f.request(t, http.MethodGet, "/api/admin/v1/authorization/model", nil, f.admin, http.StatusNotFound)
}
