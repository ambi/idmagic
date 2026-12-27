package server_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-jose/go-jose/v4"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-OAUTH2-052, REQ-OAUTH2-064: ゲートウェイを置かず、承認と交換の設定のない接続先を登録し、認可コードで発行したトークンを直接 MCP サーバーで検証する。
func TestDirectMcpConnectionWithoutGateway(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl())
	user := f.user(t, "direct-mcp-owner")
	const resource = "https://direct.example/mcp"
	const scope = "tools:read"
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Direct MCP", "resource": resource, "scopes": []string{scope}}, f.admin, 201)
	for _, field := range []string{"client_id", "hosting", "downstream", "gateway_rules", "gateway_dpop_jwk"} {
		if _, exists := server[field]; exists {
			t.Fatalf("resource registration contains the field %s", field)
		}
	}
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "subject_type": "user", "subject_id": user}}}, f.admin, 200)
	client, key := f.keyClient(t, scope, "authorization_code")
	bindClientToApplication(t, f.s, tenancydomain.DefaultTenantID, client, user)
	code, _ := f.login(t, "direct-mcp-owner", client, scope, map[string]string{"resource": resource})
	issued := f.signedForm(t, key, client, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect},
		"code_verifier": {setupVerifier}, "resource": {resource},
	}, 200)
	issuer := stack.Issuer + "/realms/default"
	rec := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, issuer+"/jwks", http.NoBody))
	var keys jose.JSONWebKeySet
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &keys) != nil {
		t.Fatalf("jwks: %d %s", rec.Code, rec.Body)
	}
	claims := exerciseMCPResource(t, setupString(t, issued, "access_token"), keys, issuer, resource, scope)
	if claims.Subject != user {
		t.Fatalf("unexpected subject: %s", claims.Subject)
	}
}
