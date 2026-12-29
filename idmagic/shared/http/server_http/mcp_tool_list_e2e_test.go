package server_http_test

import (
	"testing"
)

//spec:covers REQ-MCPGATEWAY-015: 独立配布の Gateway と実際の MCP SDK がトークンのスコープで一覧を絞り、割当の取消は次に発行するトークンから効く。
func TestGatewayToolListFollowsTokenScopes(t *testing.T) {
	t.Parallel()
	f := newUnassignedMcpGatewayFixture(t)
	f.assignScopes(t, f.serverID, "agent", fixtureAgentA1, "tools:read")
	token := f.resourceToken(t, agentClientID(fixtureAgentA1), nil)
	session := f.connect(t, token)
	result, err := session.ListTools(t.Context(), nil)
	if err != nil || len(result.Tools) != 1 || result.Tools[0].Name != "read_document" {
		t.Fatalf("list=%+v err=%v", result, err)
	}
	f.unassign(t, f.serverID, "agent", fixtureAgentA1)
	if result, err := session.ListTools(t.Context(), nil); err != nil || len(result.Tools) != 1 {
		t.Fatalf("発行済みのトークンのスコープ: %v %v", result, err)
	}
	if f.effects.Load() != 0 || f.deleted.Load() != 0 {
		t.Fatal("tool discovery executed a business operation")
	}
}
