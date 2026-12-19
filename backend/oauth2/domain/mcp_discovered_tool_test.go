package domain

import (
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

//spec:covers REQ-OAUTH2-095: 変更度は注釈から提案し、省略は MCP のデフォルトで読む。
func TestSuggestToolImpactFollowsTheAnnotationTable(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name                  string
		readOnly, destructive *bool
		want                  rules.Impact
	}{
		{"読み取り", &yes, nil, rules.ImpactNone},
		{"読み取りなら destructive を読まない", &yes, &yes, rules.ImpactNone},
		{"取り消せる変更", &no, &no, rules.ImpactReversible},
		{"readOnly の省略は偽", nil, &no, rules.ImpactReversible},
		{"destructive の明示", &no, &yes, rules.ImpactIrreversible},
		{"注釈なし", nil, nil, rules.ImpactIrreversible},
	} {
		if got := SuggestToolImpact(tc.readOnly, tc.destructive); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

//spec:covers REQ-OAUTH2-095: 100 件を超えた分を捨てて complete を偽にし、空、長すぎる、重複した名前は一覧全体を拒否する。
func TestDiscoveredToolsFromListedAppliesLimits(t *testing.T) {
	many := make([]mcp.ListedTool, 101)
	for i := range many {
		many[i] = mcp.ListedTool{Name: "tool" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)}
	}
	titled, _, err := DiscoveredToolsFromListed([]mcp.ListedTool{{Name: "search", Title: strings.Repeat("題", 300)}})
	if err != nil || len([]rune(titled[0].Title)) != 256 {
		t.Fatalf("title = %d runes, err=%v", len([]rune(titled[0].Title)), err)
	}
	tools, complete, err := DiscoveredToolsFromListed(many)
	if err != nil || complete || len(tools) != 100 || tools[0].SuggestedImpact != rules.ImpactIrreversible {
		t.Fatalf("tools=%d complete=%v err=%v", len(tools), complete, err)
	}
	for name, listed := range map[string][]mcp.ListedTool{
		"空の名前":   {{Name: ""}},
		"129 文字": {{Name: strings.Repeat("a", 129)}},
		"重複":     {{Name: "a"}, {Name: "a"}},
	} {
		if _, _, err := DiscoveredToolsFromListed(listed); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

//spec:covers REQ-OAUTH2-095: 取得の宛先はセルフホスト型の resource か token_exchange の上流 URL で、ほかのマネージド型は取得しない。
func TestDiscoveryTargetFollowsTheHosting(t *testing.T) {
	selfHosted := McpResourceServer{Resource: "https://mcp.example/"}
	if target, ok := selfHosted.DiscoveryTarget(); !ok || target != "https://mcp.example/" {
		t.Fatalf("self-hosted = %q %v", target, ok)
	}
	exchange := McpResourceServer{Resource: "https://idp.example/mcp/1", Hosting: &HostedMcpConfiguration{UpstreamURL: "https://upstream.example/mcp", Authentication: "token_exchange"}}
	if target, ok := exchange.DiscoveryTarget(); !ok || target != "https://upstream.example/mcp" {
		t.Fatalf("token_exchange = %q %v", target, ok)
	}
	vault := McpResourceServer{Hosting: &HostedMcpConfiguration{UpstreamURL: "https://upstream.example/mcp", Authentication: "token_vault"}}
	if _, ok := vault.DiscoveryTarget(); ok {
		t.Fatal("token_vault is discoverable")
	}
}
