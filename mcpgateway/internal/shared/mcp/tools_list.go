package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// MethodToolsList は一覧の取得の JSON-RPC のメソッドである。
const MethodToolsList = "tools/list"

// ListedTool は tools/list の一つのツールのうち、カタログに使う項目である。
// Arguments は inputSchema.properties のキーを辞書順に並べたもので、件数と長さは切り詰めない。
type ListedTool struct {
	Name        string
	Title       string
	Description string
	Arguments   []string
	// ReadOnlyHint と DestructiveHint はツールの注釈で、省かれていれば nil である。上流の自己申告であり、
	// 許可の根拠にしない。
	ReadOnlyHint    *bool
	DestructiveHint *bool
}

// ToolsListRequest は一ページ分の tools/list の要求の本文を作る。cursor が nil なら最初のページで、
// 空文字列は有効なカーソルとして送る（MCP 2026-07-28 の server/utilities/pagination）。
func ToolsListRequest(cursor *string) ([]byte, error) {
	params := map[string]any{"_meta": map[string]any{
		protocolVersionMetaKey:                       ProtocolVersion,
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	}}
	if cursor != nil {
		params["cursor"] = *cursor
	}
	return json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": MethodToolsList, "params": params})
}

// ParseToolsListPage は JSON-RPC の応答か、SSE の data 行のうち最後の応答から、ツールと nextCursor を読む。
// エラーの応答と result のない応答は失敗にする。nextCursor がないか null なら、一覧の終わりとして nil を返す。
func ParseToolsListPage(raw []byte) ([]ListedTool, *string, error) {
	text := strings.TrimSpace(string(raw))
	for line := range strings.SplitSeq(text, "\n") {
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
			text = strings.TrimSpace(data)
		}
	}
	var message struct {
		Result *struct {
			Tools []struct {
				Name        string `json:"name"`
				Title       string `json:"title"`
				Description string `json:"description"`
				InputSchema struct {
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"inputSchema"`
				Annotations struct {
					ReadOnlyHint    *bool `json:"readOnlyHint"`
					DestructiveHint *bool `json:"destructiveHint"`
				} `json:"annotations"`
			} `json:"tools"`
			NextCursor *string `json:"nextCursor"`
		} `json:"result"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal([]byte(text), &message); err != nil {
		return nil, nil, fmt.Errorf("tools/list response is not JSON-RPC: %w", err)
	}
	if len(message.Error) > 0 || message.Result == nil {
		return nil, nil, errors.New("tools/list returned no result")
	}
	tools := make([]ListedTool, 0, len(message.Result.Tools))
	for _, listed := range message.Result.Tools {
		arguments := make([]string, 0, len(listed.InputSchema.Properties))
		for name := range listed.InputSchema.Properties {
			arguments = append(arguments, name)
		}
		slices.Sort(arguments)
		tools = append(tools, ListedTool{
			Name: listed.Name, Title: listed.Title, Description: listed.Description, Arguments: arguments,
			ReadOnlyHint: listed.Annotations.ReadOnlyHint, DestructiveHint: listed.Annotations.DestructiveHint,
		})
	}
	return tools, message.Result.NextCursor, nil
}
