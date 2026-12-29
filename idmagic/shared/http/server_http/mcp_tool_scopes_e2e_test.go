package server_http_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// ツールの呼び出しは、規則が決めたスコープを持つトークンでだけ上流へ届く。必要なスコープを決めていないツールは、
// 接続先に登録したすべてのスコープを求める。割当の変更は次に発行するトークンから効く。
//
//spec:covers REQ-OAUTH2-083, REQ-OAUTH2-124, REQ-AUTHORIZATION-016, REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-019: 不足するスコープの呼び出しを上流へ送らず、403 と insufficient_scope で必要なスコープを示し、一覧にも載せない
func TestGatewayRequiresTheScopesOfEachTool(t *testing.T) {
	t.Parallel()
	f := newUnassignedMcpGatewayFixture(t)
	var token string
	expect := func(tool, wantScope string) {
		t.Helper()
		before := f.effects.Load() + f.deleted.Load()
		response, body := f.postDocument(t, tool, "d1", gatewayBearer(token))
		executed := f.effects.Load()+f.deleted.Load() > before
		if wantScope == "" {
			if response.StatusCode != http.StatusOK || !executed {
				t.Fatalf("tool=%s status=%d executed=%v body=%s", tool, response.StatusCode, executed, body)
			}
			return
		}
		challenge := response.Header.Get("WWW-Authenticate")
		if response.StatusCode != http.StatusForbidden || executed ||
			!strings.Contains(challenge, `error="insufficient_scope"`) || !strings.Contains(challenge, `scope="`+wantScope+`"`) {
			t.Fatalf("tool=%s status=%d executed=%v challenge=%q, want insufficient_scope with %q", tool, response.StatusCode, executed, challenge, wantScope)
		}
	}
	listed := func(want ...string) {
		t.Helper()
		result, err := f.connect(t, token).ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range result.Tools {
			names = append(names, tool.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Fatalf("tools/list=%v, want %v", names, want)
		}
	}
	issue := func(scopes ...string) {
		t.Helper()
		f.assignScopes(t, f.serverID, "agent", fixtureAgentA1, scopes...)
		token = f.resourceToken(t, agentClientID(fixtureAgentA1), nil)
	}

	issue("tools:read")
	expect("read_document", "")
	expect("delete_document", "tools:read tools:write")
	listed("read_document")

	issue("tools:write")
	expect("read_document", "tools:read")
	expect("delete_document", "tools:read tools:write")
	listed()

	// 割当の拡大は、発行済みのトークンの範囲を広げない。
	f.assignEverything(t, f.serverID, "agent", fixtureAgentA1)
	expect("read_document", "tools:read")
	token = f.resourceToken(t, agentClientID(fixtureAgentA1), nil)
	expect("read_document", "")
	expect("delete_document", "")
	listed("delete_document", "read_document")

	// 割当の取消も、発行済みのトークンの範囲を変えない。
	f.unassign(t, f.serverID, "agent", fixtureAgentA1)
	expect("delete_document", "")
}
