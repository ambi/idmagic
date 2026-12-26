package mcp

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// CodeInvalidParams は JSON-RPC の不正な引数のエラーコードである。
const CodeInvalidParams = -32602

// ToolsListPage は上流の一ページを検査し、keep が真を返す名前の定義と次のカーソルを返す (REQ-MCPGATEWAY-034)。
// 応答の検査は FilterToolsListResponse と同じで、本文は閉じる。
func ToolsListPage(response *http.Response, id json.RawMessage, keep func(name string) bool) ([]json.RawMessage, *string, error) {
	if response == nil || response.Body == nil {
		return nil, nil, errors.New("tools/list has no response body")
	}
	defer func() { _ = response.Body.Close() }()
	content, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || response.StatusCode != http.StatusOK || keep == nil || (response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity") {
		return nil, nil, errors.New("tools/list response is not supported")
	}
	raw, err := readToolsListBody(response.Body, 30*time.Second)
	if err != nil {
		return nil, nil, err
	}
	message, err := toolsListMessage(raw, content)
	if err != nil {
		return nil, nil, err
	}
	filtered, err := filterToolsListMessage(message, id, keep)
	if err != nil {
		return nil, nil, err
	}
	var envelope struct {
		Result struct {
			Tools      []json.RawMessage `json:"tools"`
			NextCursor *string           `json:"nextCursor"`
		} `json:"result"`
	}
	if err := json.Unmarshal(filtered, &envelope); err != nil {
		return nil, nil, err
	}
	return envelope.Result.Tools, envelope.Result.NextCursor, nil
}

// WithToolsListCursor は検査済みの tools/list の要求の本文に params.cursor を設定した本文を返す。ほかの項目は変えない。
func WithToolsListCursor(body []byte, cursor string) ([]byte, error) {
	return withParam(body, "cursor", cursor)
}

// WithToolName は検査済みの tools/call の要求の本文の params.name だけを変えた本文を返す (REQ-MCPGATEWAY-034)。
func WithToolName(body []byte, name string) ([]byte, error) {
	return withParam(body, "name", name)
}

func withParam(body []byte, key, value string) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	params := map[string]json.RawMessage{}
	if raw, ok := envelope["params"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	params[key] = encoded
	if envelope["params"], err = json.Marshal(params); err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

// RenameTool はツールの定義の name だけを変えた定義を返す。
func RenameTool(definition json.RawMessage, name string) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(definition, &fields); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(name)
	if err != nil {
		return nil, err
	}
	fields["name"] = encoded
	return json.Marshal(fields)
}

// ToolName はツールの定義の name を返す。定義は ToolsListPage が検査済みである。
func ToolName(definition json.RawMessage) string {
	var fields struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(definition, &fields)
	return fields.Name
}

// MirroredHeaderValue は Mcp-Name のような本文を写すヘッダーの値を返す。印字可能な ASCII でない値と、前後に
// 空白を持つ値は =?base64?...?= の形にする。
func MirroredHeaderValue(value string) string {
	plain := value != "" && strings.TrimSpace(value) == value
	for _, r := range value {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) {
			plain = false
			break
		}
	}
	if plain && !strings.HasPrefix(value, "=?base64?") {
		return value
	}
	return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
}
