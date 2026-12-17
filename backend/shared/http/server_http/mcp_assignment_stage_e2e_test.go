package server_http_test

import (
	"context"
	"net/http"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

//spec:covers REQ-OAUTH2-083, REQ-AUTHORIZATION-016, REQ-MCPGATEWAY-010: 接続先の割当の段階はツールの変更度で効き、対象で判定を変えず、段階の変更と取消が次の評価に効く。
func TestConnectionStageCoversToolsByImpact(t *testing.T) {
	f := newMcpGatewayFixture(t, true)
	ctx := context.Background()
	server, err := f.s.McpResourceServers.FindByResource(ctx, tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	personal := false
	server.AccessRules = []oauthdomain.ResourceAccessRule{
		{
			ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"tools:read"},
			Tool: &oauthdomain.ResourceAccessTool{ID: "operation-read", Name: "read_document", DisplayName: "閲覧", ResourceIDArgument: "document_id", Impact: &oauthdomain.PermissionImpact{Changes: "none", PersonalData: &personal}},
		},
		{
			// 変更度を登録していないツールは「すべて」の段階にだけ含む。
			ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"tools:read"},
			Tool: &oauthdomain.ResourceAccessTool{ID: "operation-delete", Name: "delete_document", DisplayName: "削除"},
		},
	}
	if err := f.s.McpResourceServers.Save(ctx, server); err != nil {
		t.Fatal(err)
	}
	tuple := func(relation string) map[string]any {
		return map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server.ID, "relation": relation, "subject_type": "agent", "subject_id": "A1"}
	}
	change := func(key string, tuples ...map[string]any) {
		t.Helper()
		items := make([]any, len(tuples))
		for index, item := range tuples {
			items[index] = item
		}
		f.adminSession(t, "/api/admin/v1/authorization/relation-tuples", map[string]any{key: items})
	}
	var token string
	expect := func(tool, documentID string, want int) {
		t.Helper()
		before := f.effects.Load() + f.deleted.Load()
		response, body := f.postDocument(t, tool, documentID, gatewayBearer(token))
		executed := f.effects.Load()+f.deleted.Load() > before
		if response.StatusCode != want || executed != (want == http.StatusOK) {
			t.Fatalf("tool=%s document=%s status=%d executed=%v body=%s, want %d", tool, documentID, response.StatusCode, executed, body, want)
		}
	}

	// 読み取りの段階は、変更しないツールをどの対象でも許し、変更度のないツールを許さない。
	change("writes", tuple("use_read"))
	token = f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	_ = f.connect(t, token)
	expect("read_document", "d1", http.StatusOK)
	expect("read_document", "d2", http.StatusOK)
	expect("delete_document", "d1", http.StatusForbidden)

	// 「すべて」へ置き換えると、変更度のないツールも許す。
	f.adminSession(t, "/api/admin/v1/authorization/relation-tuples", map[string]any{"writes": []any{tuple("use_all")}, "deletes": []any{tuple("use_read")}})
	expect("delete_document", "d1", http.StatusOK)
	expect("read_document", "d1", http.StatusOK)

	// 取り消すと、既発行のトークンでも次の評価から拒否する。
	change("deletes", tuple("use_all"))
	expect("read_document", "d1", http.StatusForbidden)
}
