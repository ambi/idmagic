package server_http_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

//spec:covers REQ-OAUTH2-099, REQ-MCPGATEWAY-015, REQ-OAUTH2-092: 公開登録と割当から一覧を絞り、既発行トークンでも割当の変更を次の一覧へ反映する。
//verify:operation HostedMcpRequest: 一覧に許可した定義とカーソルだけが現れ、未割当の実行は拒否される。
func TestHostedMcpToolListsFollowCurrentAssignments(t *testing.T) {
	t.Parallel()
	forwarded := 0
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		forwarded++
		if r.URL.String() != "https://upstream.example/mcp" || !strings.HasPrefix(r.Header.Get("Authorization"), "DPoP ") {
			t.Fatalf("wrong upstream or credential: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":7,"result":{"resultType":"complete","tools":[{"name":"read_document","inputSchema":{"type":"object"}},{"name":"delete_document"},{"name":"hidden"}],"nextCursor":"page-2","ttlMs":300000,"cacheScope":"public"}}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	owner := f.user(t, "list-owner")
	agentClient, key := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"read"}}, f.admin, 201)
	// hidden は変更度を持たず、最上位の段階にだけ含まれる。
	gatewayRules := map[string]any{"tools": map[string]any{"read_document": map[string]any{"impact": "none"}, "delete_document": map[string]any{"impact": "irreversible"}}}
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Listed documents", "resource": stack.Issuer + "/realms/default/mcp/documents", "scopes": []string{"read"}}, f.admin, 201)
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{"name": "Listed documents", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"], "upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange", "gateway_rules": gatewayRules}}}, f.admin, 201)
	resource := setupString(t, server, "resource")
	tuple := func(relation string) map[string]any {
		return map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": relation, "subject_type": "agent", "subject_id": agent}
	}
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{tuple("use_read")}}, f.admin, 200)
	issued := f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, 200)
	token := setupString(t, issued, "access_token")
	list := func(want ...string) {
		t.Helper()
		request := httptest.NewRequest("POST", resource, strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Mcp-Protocol-Version", "2026-07-28")
		request.Header.Set("Mcp-Method", "tools/list")
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(recorder, request)
		var body struct {
			Result struct {
				Tools      []struct{ Name string }
				NextCursor string
				CacheScope string
				TTL        int `json:"ttlMs"`
			}
		}
		if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &body) != nil || len(body.Result.Tools) != len(want) || body.Result.NextCursor != "page-2" || body.Result.CacheScope != "private" || body.Result.TTL != 0 || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unfiltered list: %d %s %v", recorder.Code, recorder.Body.String(), recorder.Header())
		}
		for index, name := range want {
			if body.Result.Tools[index].Name != name {
				t.Fatalf("listed %v, want %v", body.Result.Tools, want)
			}
		}
	}
	list("read_document")
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"deletes": []any{tuple("use_read")}, "writes": []any{tuple("use_all")}}, f.admin, 200)
	// 段階の拡大は、発行済みのトークンの段階のスコープを広げない。
	list("read_document")
	issued = f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, 200)
	token = setupString(t, issued, "access_token")
	list("read_document", "delete_document", "hidden")
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"deletes": []any{tuple("use_all")}}, f.admin, 200)
	list("read_document", "delete_document", "hidden")
	if forwarded != 4 {
		t.Fatalf("unexpected upstream requests: %d", forwarded)
	}
}

//spec:covers REQ-OAUTH2-099, REQ-MCPGATEWAY-015: 独立配布の Gateway と実際の MCP SDK が評価応答の scope とトークンの段階で一覧を絞り、割当取消後は取得を拒否する。
func TestGatewayToolListFollowsTierScopes(t *testing.T) {
	t.Parallel()
	f := newStagedMcpGatewayFixture(t)
	server, err := f.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	tuple := map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server.ID, "relation": "use_read", "subject_type": "agent", "subject_id": "A1"}
	f.writeAssignments(t, map[string]any{"writes": []any{tuple}})
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	session := f.connect(t, token)
	result, err := session.ListTools(t.Context(), nil)
	if err != nil || len(result.Tools) != 1 || result.Tools[0].Name != "read_document" {
		t.Fatalf("list=%+v err=%v", result, err)
	}
	f.writeAssignments(t, map[string]any{"deletes": []any{tuple}})
	if result, err := session.ListTools(t.Context(), nil); err != nil || len(result.Tools) != 1 {
		t.Fatalf("発行済みのトークンの段階: %v %v", result, err)
	}
	if f.effects.Load() != 0 || f.deleted.Load() != 0 {
		t.Fatal("tool discovery executed a business operation")
	}
}
