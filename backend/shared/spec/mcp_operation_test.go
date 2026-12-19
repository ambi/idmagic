package spec

import (
	"slices"
	"testing"
)

//spec:covers REQ-OAUTH2-124: 段階の関係ごとに、下位の段階を含めて累積した段階のスコープを返す。
func TestMcpStageScopesAreCumulative(t *testing.T) {
	cases := map[string][]string{
		RelationMcpUseRead:       {ScopeMcpRead},
		RelationMcpUseReversible: {ScopeMcpRead, ScopeMcpWrite},
		RelationMcpUseAll:        {ScopeMcpRead, ScopeMcpWrite, ScopeMcpDestructive},
		"invoke":                 nil,
	}
	for relation, want := range cases {
		if got := McpStageScopes(relation); !slices.Equal(got, want) {
			t.Errorf("McpStageScopes(%q) = %v, want %v", relation, got, want)
		}
	}
}

//spec:covers REQ-OAUTH2-083, REQ-MCPGATEWAY-019: 変更度から求める段階のスコープと関係を選び、未知か空の変更度は最も広い段階にする。
func TestMcpToolStageFromImpact(t *testing.T) {
	cases := []struct{ impact, scope, relation string }{
		{"none", ScopeMcpRead, RelationMcpUseRead},
		{"reversible", ScopeMcpWrite, RelationMcpUseReversible},
		{"irreversible", ScopeMcpDestructive, RelationMcpUseAll},
		{"", ScopeMcpDestructive, RelationMcpUseAll},
		{"unknown", ScopeMcpDestructive, RelationMcpUseAll},
	}
	for _, c := range cases {
		if got := McpRequiredScope(c.impact); got != c.scope {
			t.Errorf("McpRequiredScope(%q) = %q, want %q", c.impact, got, c.scope)
		}
		if got := McpStageRelationForImpact(c.impact); got != c.relation {
			t.Errorf("McpStageRelationForImpact(%q) = %q, want %q", c.impact, got, c.relation)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-019: 上位の段階のスコープだけを持つトークンでも下位の段階を満たし、下位では上位を満たさない。
func TestMcpScopeHolds(t *testing.T) {
	cases := []struct {
		granted  []string
		required string
		want     bool
	}{
		{[]string{ScopeMcpRead}, ScopeMcpRead, true},
		{[]string{ScopeMcpRead}, ScopeMcpWrite, false},
		{[]string{ScopeMcpWrite}, ScopeMcpRead, true},
		{[]string{ScopeMcpDestructive}, ScopeMcpWrite, true},
		{[]string{ScopeMcpWrite}, ScopeMcpDestructive, false},
		{[]string{"openid"}, ScopeMcpRead, false},
		{nil, ScopeMcpRead, false},
		{[]string{ScopeMcpDestructive}, "openid", false},
	}
	for _, c := range cases {
		if got := McpScopeHolds(c.granted, c.required); got != c.want {
			t.Errorf("McpScopeHolds(%v, %q) = %v, want %v", c.granted, c.required, got, c.want)
		}
	}
}

func TestIsMcpTierScope(t *testing.T) {
	for _, scope := range McpTierScopes {
		if !IsMcpTierScope(scope) {
			t.Errorf("IsMcpTierScope(%q) = false", scope)
		}
	}
	if IsMcpTierScope("mcp") || IsMcpTierScope("mcp.admin") {
		t.Error("IsMcpTierScope accepted a scope outside the tiers")
	}
}

//spec:covers REQ-OAUTH2-124: 段階のスコープはクライアントの登録の外でも、交換の方針のスコープの部分集合の判定を通る。
func TestTokenExchangePolicyExemptsTierScopesFromTheClientScope(t *testing.T) {
	request := AuthZRequest{
		Subject:  AuthZSubject{Type: "Client", ID: "gateway", Properties: AuthZSubjectProps{GrantTypes: []GrantType{GrantTokenExchange}, Scopes: []string{"files.read"}}},
		Action:   ActionTokenGrantTokenExchange,
		Resource: AuthZResource{Type: "AccessToken", ID: "https://mcp.example/", Properties: AuthZResourceProps{Scopes: []string{"files.read", ScopeMcpWrite}}},
		Context:  AuthZContext{Audience: "https://mcp.example/"},
	}
	if result := Evaluate(request); !result.Permit {
		t.Fatalf("tier scope denied: %v", result.Reasons)
	}
	request.Resource.Properties.Scopes = []string{"files.write"}
	if result := Evaluate(request); result.Permit {
		t.Fatal("an unregistered scope was permitted")
	}
}
