package domain

import (
	"errors"
	"unicode/utf8"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// DiscoveredTool は、公開された MCP サーバーの tools/list から取得したツールである
// (REQ-OAUTH2-095)。保存せず、Gateway の規則の候補として返す。注釈は上流の自己申告であり、許可の根拠にしない。
type DiscoveredTool struct {
	Name            string `json:"name"`
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"read_only_hint,omitempty"`
	DestructiveHint *bool  `json:"destructive_hint,omitempty"`
}

// 取得の上限は REQ-OAUTH2-095 が定め、Gateway の規則のツール名の上限に揃える。
const (
	maxDiscoveredTools     = 100
	maxDiscoveredToolTitle = 256
)

var errInvalidToolsList = errors.New("invalid tools list")

// DiscoveredToolsFromListed は取得した一覧を候補にする。100 件を超えた分は捨てて complete を偽にし、
// 空か 129 文字以上か重複した名前があれば、一覧全体を不正な応答とする。
func DiscoveredToolsFromListed(listed []mcp.ListedTool) ([]DiscoveredTool, bool, error) {
	seen := make(map[string]bool, len(listed))
	for _, item := range listed {
		if item.Name == "" || utf8.RuneCountInString(item.Name) > rules.MaxToolNameChars || seen[item.Name] {
			return nil, false, errInvalidToolsList
		}
		seen[item.Name] = true
	}
	complete := len(listed) <= maxDiscoveredTools
	listed = listed[:min(len(listed), maxDiscoveredTools)]
	tools := make([]DiscoveredTool, 0, len(listed))
	for _, item := range listed {
		tools = append(tools, DiscoveredTool{
			Name: item.Name, Title: truncateRunes(item.Title, maxDiscoveredToolTitle),
			ReadOnlyHint: item.ReadOnlyHint, DestructiveHint: item.DestructiveHint,
		})
	}
	return tools, complete, nil
}

// DiscoveryTarget は上流からの取得の宛先を返す。セルフホスト型は上流の接続先の resource、token_exchange の
// マネージド型の上流は上流 URL で、ほかのマネージド型の上流は取得できない (REQ-OAUTH2-095)。
func (g McpGateway) DiscoveryTarget(upstream McpGatewayUpstream, server McpResourceServer) (string, bool) {
	if !g.IsManaged() {
		return server.Resource, true
	}
	if upstream.Authentication == "token_exchange" {
		return upstream.UpstreamURL, true
	}
	return "", false
}
