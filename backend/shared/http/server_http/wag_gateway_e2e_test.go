package server_http_test

// WAG で得た外部ワークロードのトークンを、独立配布の Gateway と実際の MCP SDK の間で確かめる。
// 割当は発行ポリシーへ付け、上流での実行回数で許可と拒否を読む。

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

type wagGatewayFixture struct {
	*mcpGatewayFixture
	wag      *wagFixture
	server   *oauthdomain.McpResourceServer
	provider string
	policy   string
}

func newWAGGatewayFixture(t *testing.T) *wagGatewayFixture {
	t.Helper()
	gateway := newMcpGatewayFixture(t, true)
	server, err := gateway.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	// 削除は変更度を登録せず「すべて」の段階にだけ含め、閲覧と書き込みは読み取りの段階に含める。
	tool := func(id, name, scope string) oauthdomain.ResourceAccessRule {
		rule := oauthdomain.ResourceAccessRule{
			ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{scope},
			Tool: &oauthdomain.ResourceAccessTool{ID: id, Name: name, DisplayName: name},
		}
		if id != "delete" {
			rule.Tool.Impact = &oauthdomain.PermissionImpact{Changes: "none", PersonalData: new(bool)}
		}
		return rule
	}
	server.Scopes = []string{"tools:read", "tools:write"}
	server.AccessRules = []oauthdomain.ResourceAccessRule{
		tool("read", "read_document", "tools:read"), tool("delete", "delete_document", "tools:read"), tool("write", "write_document", "tools:write"),
	}
	if err := gateway.s.McpResourceServers.Save(t.Context(), server); err != nil {
		t.Fatal(err)
	}
	wag := &wagFixture{t: t, stack: gateway.s, key: newWAGKey(t), cookies: map[string]*http.Cookie{
		wagRealm: gateway.cookie, stack.OtherRealm: gateway.s.AdminSessionCookie(t, stack.OtherRealm),
	}}
	wag.setEnabled(wagRealm, true)
	created := requireWAGStatus(t, wag.admin(wagRealm, http.MethodPost, wagProvidersPath, wagGatewayProvider(wag, wagRealm)), http.StatusCreated)
	policies := created["policies"].([]any)
	f := &wagGatewayFixture{
		mcpGatewayFixture: gateway, wag: wag, server: server, provider: created["id"].(string),
		policy: policies[0].(map[string]any)["id"].(string),
	}
	if f.policy == "" {
		t.Fatalf("policy has no id: %+v", created)
	}
	return f
}

func wagGatewayProvider(f *wagFixture, realm string) map[string]any {
	provider := map[string]any{
		"name": "Gateway workloads", "issuer": wagProviderIssuer,
		"issuer_partition": map[string]string{"name": "tenant", "value": realm}, "audience_tenant": "account-" + realm,
		"jwks": wagPublicKeys(f.key),
		"policies": []map[string]any{{
			"resource": agentRevocationResource, "scopes": []string{"tools:read", "tools:write"}, "default_scopes": []string{"tools:read"},
			"claims": []map[string]string{{"name": "workspace", "value": "engineering"}},
		}},
	}
	return provider
}

// assign は接続先の「読み取り」の段階を発行ポリシーへ割り当て、取り消しに使う関係を返す。
func (f *wagGatewayFixture) assign(t *testing.T) map[string]any {
	t.Helper()
	tuple := map[string]any{
		"resource_type": "idmagic_mcp_operation", "resource_id": f.server.ID, "relation": "use_read",
		"subject_type": "wag_policy", "subject_id": f.provider + "/" + f.policy,
	}
	f.adminSession(t, "/api/admin/v1/authorization/relation-tuples", map[string]any{"writes": []any{tuple}})
	return tuple
}

// token は発行ポリシーのデフォルトスコープでアクセストークンを得る。
func (f *wagGatewayFixture) token(t *testing.T, jti string) string {
	t.Helper()
	assertion := f.wag.assertion(wagRealm, f.wag.key, jti, func(_, claims map[string]any) { claims["scope"] = "tools:read tools:write" })
	issued := requireWAGStatus(t, f.wag.exchange(wagRealm, assertion, agentRevocationResource, ""), http.StatusOK)
	return issued["access_token"].(string)
}

func (f *wagGatewayFixture) callRead(t *testing.T, token string) int {
	t.Helper()
	response, _ := f.post(t, "read_document", gatewayBearer(token))
	return response.StatusCode
}

//spec:covers REQ-OAUTH2-115, REQ-OAUTH2-099, REQ-AUTHORIZATION-016, REQ-WORKLOADIDENTITY-020, REQ-MCPGATEWAY-004: 発行ポリシーへの割当で一覧と実行を許し、割当のない操作、スコープの不足、交換の許可を拒否して、上流へ提示トークンを渡さない。
func TestWAGWorkloadUsesGatewayOperationsAssignedToItsPolicy(t *testing.T) {
	f := newWAGGatewayFixture(t)
	f.assign(t)
	token := f.token(t, "assigned")

	session := f.connect(t, token)
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil || len(listed.Tools) != 1 || listed.Tools[0].Name != "read_document" {
		t.Fatalf("list=%+v err=%v", listed, err)
	}
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_document", Arguments: map[string]any{"document_id": "d1"}}); err != nil {
		t.Fatalf("assigned call: %v", err)
	}
	if f.effects.Load() != 1 {
		t.Fatalf("assigned tool ran %d times", f.effects.Load())
	}
	if headers, _ := f.upstream.Load().(http.Header); headers.Get("Authorization") != "" || headers.Get("DPoP") != "" {
		t.Fatalf("presented credentials reached upstream: %v", headers)
	}
	event := f.lastEvaluated(t)
	if !event.Permitted || event.ExternalSubject == "" || event.WAGProviderID != f.provider || event.WAGPolicyID != f.policy ||
		event.UserID != "" || event.AgentID != "" {
		t.Fatalf("audit does not name the verified external workload and policy: %+v", event)
	}

	if response, _ := f.post(t, "delete_document", gatewayBearer(token)); response.StatusCode != http.StatusForbidden {
		t.Fatalf("unassigned operation: status=%d", response.StatusCode)
	}
	if response, _ := f.post(t, "write_document", gatewayBearer(token)); response.StatusCode != http.StatusForbidden {
		t.Fatalf("operation without the granted scope: status=%d", response.StatusCode)
	}
	if f.deleted.Load() != 0 {
		t.Fatal("unassigned operation reached upstream")
	}

	_, decision := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, url.Values{
		"token": {token}, "resource_type": {"idmagic_mcp_operation"}, "relation": {"invoke"}, "resource_id": {"read_document"},
		"token_exchange_resource": {agentRevocationResource},
	})
	if decision["decision"] != false || decision["token_exchange_grant"] != nil ||
		!containsReason(decision, oauthdomain.ReasonTokenExchangeNotPermitted) {
		t.Fatalf("external workload received an exchange grant: %+v", decision)
	}
}

//spec:covers REQ-OAUTH2-114, REQ-OAUTH2-115, REQ-OAUTH2-083, REQ-AUTHORIZATION-016: 割当の取消、発行元の無効化と設定変更、テナントの受け入れの無効化の後は、発行済みトークンによる次の評価を拒否する。
func TestWAGWorkloadLosesGatewayAccessOnTheNextEvaluation(t *testing.T) {
	f := newWAGGatewayFixture(t)
	assignment := f.assign(t)
	token := f.token(t, "revocation")
	if status := f.callRead(t, token); status != http.StatusOK {
		t.Fatalf("before revocation: %d", status)
	}

	f.adminSession(t, "/api/admin/v1/authorization/relation-tuples", map[string]any{"deletes": []any{assignment}})
	if status := f.callRead(t, token); status != http.StatusForbidden {
		t.Fatalf("after assignment revocation: %d", status)
	}
	f.assign(t)
	if status := f.callRead(t, token); status != http.StatusOK {
		t.Fatalf("after reassignment: %d", status)
	}

	providerPath := wagProvidersPath + "/" + f.provider
	requireWAGStatus(t, f.wag.admin(wagRealm, http.MethodPatch, providerPath, map[string]any{"name": "Renamed workloads"}), http.StatusOK)
	if status := f.callRead(t, token); status != http.StatusUnauthorized {
		t.Fatalf("after provider change: %d", status)
	}
	token = f.token(t, "after-change")
	requireWAGStatus(t, f.wag.admin(wagRealm, http.MethodPatch, providerPath, map[string]any{"enabled": false}), http.StatusOK)
	if status := f.callRead(t, token); status != http.StatusUnauthorized {
		t.Fatalf("after provider disablement: %d", status)
	}
	requireWAGStatus(t, f.wag.admin(wagRealm, http.MethodPatch, providerPath, map[string]any{"enabled": true}), http.StatusOK)
	token = f.token(t, "after-enable")
	f.wag.setEnabled(wagRealm, false)
	if status := f.callRead(t, token); status != http.StatusUnauthorized {
		t.Fatalf("after tenant disablement: %d", status)
	}
	if f.effects.Load() != 2 {
		t.Fatalf("revoked token reached upstream: %d", f.effects.Load())
	}
}

//spec:covers REQ-OAUTH2-062, REQ-OAUTH2-115, REQ-AUTHORIZATION-006, REQ-WORKLOADIDENTITY-020: 別テナントの同じ発行元とポリシーの割当とトークンは Gateway の判定に寄与しない。
func TestWAGWorkloadCannotCrossTenantsThroughTheGateway(t *testing.T) {
	f := newWAGGatewayFixture(t)
	f.assign(t)
	otherKey := newWAGKey(t)
	other := &wagFixture{t: t, stack: f.s, key: otherKey, cookies: f.wag.cookies}
	other.setEnabled(stack.OtherRealm, true)
	requireWAGStatus(t, other.admin(stack.OtherRealm, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Other tenant resource", "resource": agentRevocationResource, "scopes": []string{"tools:read"}, "client_id": stack.ResourceServerClientID,
	}), http.StatusCreated)
	created := requireWAGStatus(t, other.admin(stack.OtherRealm, http.MethodPost, wagProvidersPath, wagGatewayProvider(other, stack.OtherRealm)), http.StatusCreated)
	if created["policies"].([]any)[0].(map[string]any)["id"] == f.policy {
		t.Fatal("policy id is shared across tenants")
	}
	assertion := other.assertion(stack.OtherRealm, otherKey, "other-tenant", nil)
	issued := requireWAGStatus(t, other.exchange(stack.OtherRealm, assertion, agentRevocationResource, "tools:read"), http.StatusOK)
	if status := f.callRead(t, issued["access_token"].(string)); status != http.StatusUnauthorized {
		t.Fatalf("other tenant token: %d", status)
	}
	// 他テナントで同じ主体の文字列へ割り当てても、このテナントの判定は変わらない。
	otherAssignment := map[string]any{"writes": []any{map[string]any{
		"resource_type": "idmagic_mcp_operation", "resource_id": f.server.ID,
		"relation": "use_all", "subject_type": "wag_policy", "subject_id": f.provider + "/" + f.policy,
	}}}
	requireWAGStatus(t, other.admin(stack.OtherRealm, http.MethodPost, "/api/admin/v1/authorization/relation-tuples", otherAssignment), http.StatusOK)
	if response, _ := f.post(t, "delete_document", gatewayBearer(f.token(t, "cross-assignment"))); response.StatusCode != http.StatusForbidden {
		t.Fatalf("assignment from another tenant: %d", response.StatusCode)
	}
	if f.effects.Load() != 0 || f.deleted.Load() != 0 {
		t.Fatal("cross-tenant request reached upstream")
	}
}

func containsReason(decision map[string]any, reason string) bool {
	reasons, _ := decision["reasons"].([]any)
	for _, value := range reasons {
		if value == reason {
			return true
		}
	}
	return false
}
