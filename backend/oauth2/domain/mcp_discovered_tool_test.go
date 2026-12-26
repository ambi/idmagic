package domain

import (
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
)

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
	if err != nil || complete || len(tools) != 100 {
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
