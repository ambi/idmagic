package server_http_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

//spec:covers REQ-OAUTH2-083, REQ-OAUTH2-124, REQ-AUTHORIZATION-016: 正式な登録からモデル発行なしで、割当の段階を段階のスコープとして発行し、段階を超える変更度のツールと取消後の旧トークンを拒否する。
func TestAgentOperationStagesPublicSetup(t *testing.T) {
	f := newPublicSetupPath(t, stack.WithAccessControl())
	f.request(t, http.MethodGet, "/api/admin/v1/authorization/model", nil, f.admin, http.StatusNotFound)
	owner := f.user(t, "stage-owner")
	client, key := f.keyClient(t, "openid read write", "client_credentials")
	agent := f.agent(t, owner, client, "autonomous")
	evaluator, evaluatorKey := f.keyClient(t, "read", "client_credentials")
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"name": "Documents", "resource": setupResource, "scopes": []string{"read", "write"}}, f.admin, http.StatusCreated)
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-gateways", map[string]any{"name": "Documents", "hosting": "self_hosted", "client_id": evaluator, "upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"]}}}, f.admin, http.StatusCreated)
	assignment := map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": setupString(t, server, "id"), "relation": "use_read", "subject_type": "agent", "subject_id": agent}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{assignment}}, f.admin, http.StatusOK)
	issue := func(scope string, status int) map[string]any {
		form := url.Values{"grant_type": {"client_credentials"}, "resource": {setupResource}}
		if scope != "" {
			form.Set("scope", scope)
		}
		return f.signedForm(t, key, client, "/token", form, status)
	}
	tiers := func(issued map[string]any) []string {
		scope, _ := issued["scope"].(string)
		return slices.DeleteFunc(strings.Fields(scope), func(s string) bool { return !strings.HasPrefix(s, "mcp.") })
	}
	issued := issue("", http.StatusOK)
	if got := tiers(issued); !slices.Equal(got, []string{"mcp.read"}) {
		t.Fatalf("scope=%v, want only the read tier", issued["scope"])
	}
	token := setupString(t, issued, "access_token")
	evaluate := func(tool, impact string, want bool) {
		t.Helper()
		form := url.Values{"token": {token}, "resource": {setupResource}, "resource_type": {"idmagic_mcp_operation"}, "relation": {"invoke"}, "resource_id": {tool}}
		if impact != "" {
			form.Set("tool_impact", impact)
		}
		result := f.signedForm(t, evaluatorKey, evaluator, "/resource-access/evaluate", form, http.StatusOK)
		if result["decision"] != want {
			t.Fatalf("tool=%s result=%v want=%v", tool, result, want)
		}
	}
	evaluate("read_document", "none", true)
	evaluate("write_document", "reversible", false)
	evaluate("delete_document", "", false)
	if denied := issue("mcp.write", http.StatusBadRequest); denied["error"] != "invalid_scope" {
		t.Fatalf("tier outside the assigned stage: %v", denied)
	}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"deletes": []any{assignment}}, f.admin, http.StatusOK)
	evaluate("read_document", "none", false)
	if got := tiers(issue("", http.StatusOK)); len(got) != 0 {
		t.Fatalf("tiers after revocation: %v", got)
	}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{assignment}}, f.admin, http.StatusOK)
	evaluate("read_document", "none", true)
	f.request(t, http.MethodGet, "/api/admin/v1/authorization/model", nil, f.admin, http.StatusNotFound)
}
