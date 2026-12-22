package server_http_test

import (
	"context"
	"net/http"
	"testing"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

//spec:covers REQ-OAUTH2-083, REQ-OAUTH2-124, REQ-AUTHORIZATION-016, REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-019: 段階はツールの変更度で効き、対象で判定を変えない。縮小と取消は既発行のトークンにも次の評価から効き、拡大は次に発行するトークンから効く。
func TestConnectionStageCoversToolsByImpact(t *testing.T) {
	t.Parallel()
	f := newStagedMcpGatewayFixture(t)
	ctx := context.Background()
	server, err := f.s.McpResourceServers.FindByResource(ctx, tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	tuple := func(relation string) map[string]any {
		return map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server.ID, "relation": relation, "subject_type": "agent", "subject_id": "A1"}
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
	f.writeAssignments(t, map[string]any{"writes": []any{tuple("use_read")}})
	token = f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	_ = f.connect(t, token)
	expect("read_document", "d1", http.StatusOK)
	expect("read_document", "d2", http.StatusOK)
	expect("delete_document", "d1", http.StatusForbidden)

	// 「すべて」へ広げても、既発行のトークンは読み取りの段階のスコープしか持たない。
	f.writeAssignments(t, map[string]any{"writes": []any{tuple("use_all")}, "deletes": []any{tuple("use_read")}})
	expect("delete_document", "d1", http.StatusForbidden)
	token = f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	expect("delete_document", "d1", http.StatusOK)
	expect("read_document", "d1", http.StatusOK)

	// 読み取りへ縮めると、次の発行で段階を狭める。
	f.writeAssignments(t, map[string]any{"writes": []any{tuple("use_read")}, "deletes": []any{tuple("use_all")}})
	expect("delete_document", "d1", http.StatusOK)
	token = f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	expect("delete_document", "d1", http.StatusForbidden)
	expect("read_document", "d1", http.StatusOK)
	f.writeAssignments(t, map[string]any{"deletes": []any{tuple("use_read")}})
	expect("read_document", "d1", http.StatusOK)
	token = f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	expect("read_document", "d1", http.StatusForbidden)
}
