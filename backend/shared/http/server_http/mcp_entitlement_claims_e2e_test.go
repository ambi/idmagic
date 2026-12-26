package server_http_test

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

// userApplicationPath は、ユーザーがサインインするアプリケーションと MCP サーバーを組み立てる。
type userApplicationPath struct {
	*publicSetupPath
	appID, clientID, secret, serverID string
}

func newUserApplicationPath(t *testing.T) *userApplicationPath {
	t.Helper()
	f := &userApplicationPath{publicSetupPath: newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl())}
	created := f.request(t, http.MethodPost, "/api/admin/v1/applications", map[string]any{
		"name": "User app", "type": "oidc", "redirect_uris": []string{setupRedirect}, "scope": "read offline_access",
	}, f.admin, http.StatusCreated)
	f.appID = setupString(t, created["application"].(map[string]any), "id")
	f.clientID, f.secret = setupString(t, created, "client_id"), setupString(t, created, "client_secret")
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	f.resource(t, gatewayClient)
	f.serverID = f.mcpServerID
	return f
}

func (f *userApplicationPath) authorize(t *testing.T, username string, extra map[string]string) url.Values {
	t.Helper()
	overrides := map[string]string{"client_id": f.clientID, "redirect_uri": setupRedirect, "scope": "read offline_access"}
	maps.Copy(overrides, extra)
	return authorizeWithConsent(t, f.publicSetupPath, username, overrides)
}

//spec:covers REQ-APPLICATION-023, REQ-OAUTH2-138: 接続先の選択と現在の利用者の割当を、ID トークンの段階のクレームに反映する。
func TestMCPEntitlementClaimsFollowCurrentAssignments(t *testing.T) {
	t.Parallel()
	f := newUserApplicationPath(t)
	userID := f.user(t, "gateway-user")
	f.request(t, http.MethodPost, "/api/admin/v1/applications/"+f.appID+"/assignments", map[string]any{
		"subject_type": "user", "subject_id": userID,
	}, f.admin, http.StatusCreated)
	config := "/api/admin/v1/applications/" + f.appID + "/oidc"
	f.request(t, http.MethodPatch, config, map[string]any{"scope": "openid"}, f.admin, http.StatusNoContent)
	login := func(clientID, secret string) map[string]any {
		t.Helper()
		code := f.authorize(t, "gateway-user", map[string]string{"client_id": clientID, "scope": "openid"}).Get("code")
		issued := deviceForm(t, f.publicSetupPath, clientID, secret, "/token", url.Values{
			"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect},
			"code_verifier": {setupVerifier},
		}, http.StatusOK)
		token := setupString(t, issued, "id_token")
		if _, err := f.s.Signer.VerifyIDTokenHint(f.s.RealmContext(t, "default"), token); err != nil {
			t.Fatalf("ID token verification: %v", err)
		}
		return unverifiedClaims(t, token)
	}
	tuple := func(serverID, relation string) map[string]any {
		return map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": serverID, "relation": relation, "subject_type": "user", "subject_id": userID}
	}
	const otherResource = "https://other-documents.example/mcp"
	other := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Other documents", "resource": otherResource, "scopes": []string{"read"},
	}, f.admin, http.StatusCreated)
	otherID := setupString(t, other, "id")
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{
		"writes": []any{tuple(f.serverID, "use_all"), tuple(otherID, "use_all")},
	}, f.admin, http.StatusOK)
	// 別テナントの登録を作る。通常の管理 API からは自テナントの接続先だけを指定できる。
	server, err := f.s.McpResourceServers.FindByID(t.Context(), f.s.TenantID(t, "default"), otherID)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	server.ID = "foreign-server"
	server.TenantID = f.s.TenantID(t, stack.OtherRealm)
	if err := f.s.McpResourceServers.Save(t.Context(), server); err != nil {
		t.Fatal(err)
	}
	const claim = "idmagic_mcp_entitlements"
	if _, exists := login(f.clientID, f.secret)[claim]; exists {
		t.Fatal("unconfigured application received entitlements")
	}
	f.request(t, http.MethodPatch, config, map[string]any{"mcp_entitlement_resource_ids": []string{f.serverID}}, f.admin, http.StatusNoContent)
	checkConfig := func(want []any) {
		t.Helper()
		detail := f.request(t, http.MethodGet, "/api/admin/v1/applications/"+f.appID, nil, f.admin, http.StatusOK)
		got, ok := detail["oidc"].(map[string]any)["mcp_entitlement_resource_ids"].([]any)
		if !ok || !slices.Equal(got, want) {
			t.Fatalf("stored selection = %v (%v), want %v", got, ok, want)
		}
	}
	checkConfig([]any{f.serverID})
	f.request(t, http.MethodPatch, config, map[string]any{"scope": "openid profile"}, f.admin, http.StatusNoContent)
	checkConfig([]any{f.serverID})
	for _, ids := range [][]string{{f.serverID, f.serverID}, {server.ID}, {"unknown-server"}} {
		before := f.s.Events.Types()
		problem := f.request(t, http.MethodPatch, config, map[string]any{"mcp_entitlement_resource_ids": ids}, f.admin, http.StatusBadRequest)
		if problem["type"] != "urn:idmagic:error:invalid_request" || !slices.Equal(f.s.Events.Types(), before) {
			t.Fatalf("refused selection changed events or returned the wrong problem: %v", problem)
		}
		checkConfig([]any{f.serverID})
	}
	f.request(t, http.MethodPatch, config, map[string]any{"rules": []any{map[string]any{
		"claim_type": claim, "source": "fixed", "fixed_value": otherResource + "#mcp.destructive",
	}}}, f.admin, http.StatusBadRequest)
	check := func(want []any) {
		t.Helper()
		got, ok := login(f.clientID, f.secret)[claim].([]any)
		if !ok || !slices.Equal(got, want) {
			t.Fatalf("entitlements = %v (%v), want %v", got, ok, want)
		}
	}
	check([]any{setupResource + "#mcp.read", setupResource + "#mcp.write", setupResource + "#mcp.destructive"})
	plain := f.request(t, http.MethodPost, "/api/admin/v1/applications", map[string]any{
		"name": "Unconfigured gateway", "type": "oidc", "redirect_uris": []string{setupRedirect}, "scope": "openid",
	}, f.admin, http.StatusCreated)
	plainID := setupString(t, plain["application"].(map[string]any), "id")
	f.request(t, http.MethodPost, "/api/admin/v1/applications/"+plainID+"/assignments", map[string]any{
		"subject_type": "user", "subject_id": userID,
	}, f.admin, http.StatusCreated)
	if _, exists := login(setupString(t, plain, "client_id"), setupString(t, plain, "client_secret"))[claim]; exists {
		t.Fatal("another application received entitlements")
	}
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{
		"deletes": []any{tuple(f.serverID, "use_all")}, "writes": []any{tuple(f.serverID, "use_read")},
	}, f.admin, http.StatusOK)
	check([]any{setupResource + "#mcp.read"})
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{
		"deletes": []any{tuple(f.serverID, "use_read")},
	}, f.admin, http.StatusOK)
	check([]any{})
	groupID := setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Gateway readers"}, f.admin, http.StatusCreated), "id")
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+groupID+"/members/"+userID, nil, f.admin, http.StatusNoContent)
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{
		"resource_type": "idmagic_mcp_operation", "resource_id": f.serverID, "relation": "use_read", "subject_type": "group", "subject_id": groupID, "subject_relation": "member",
	}}}, f.admin, http.StatusOK)
	check([]any{setupResource + "#mcp.read"})
	f.request(t, http.MethodDelete, "/api/admin/v1/groups/"+groupID+"/members/"+userID, nil, f.admin, http.StatusNoContent)
	check([]any{})
	f.request(t, http.MethodPatch, config, map[string]any{"mcp_entitlement_resource_ids": []string{f.serverID, otherID}}, f.admin, http.StatusNoContent)
	check([]any{otherResource + "#mcp.read", otherResource + "#mcp.write", otherResource + "#mcp.destructive"})
	f.request(t, http.MethodPatch, "/api/admin/v1/mcp-resource-servers/"+otherID, map[string]any{"state": "disabled"}, f.admin, http.StatusOK)
	check([]any{})
	f.request(t, http.MethodDelete, "/api/admin/v1/mcp-resource-servers/"+otherID, nil, f.admin, http.StatusNoContent)
	check([]any{})
	f.request(t, http.MethodPatch, config, map[string]any{"mcp_entitlement_resource_ids": []string{}}, f.admin, http.StatusNoContent)
	checkConfig([]any{})
	if _, exists := login(f.clientID, f.secret)[claim]; exists {
		t.Fatal("cleared application received entitlements")
	}
}
