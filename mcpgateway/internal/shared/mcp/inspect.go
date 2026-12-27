// Package mcp は、MCP の要求の構文検査を作用のない計算として持つ。
package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// ProtocolVersion は、要求ごとに _meta でバージョンを宣言する MCP のバージョンである。
const ProtocolVersion = "2026-07-28"

// legacyVersions は、initialize で接続を始める従来のバージョンのうち受け付けるものである (REQ-MCPGATEWAY-042)。
var legacyVersions = []string{"2025-11-25", "2025-06-18"}

// SupportedVersions は受け付けるバージョンを新しい順に返す。
func SupportedVersions() []string { return append([]string{ProtocolVersion}, legacyVersions...) }

const (
	MethodToolsCall = "tools/call"

	methodInitialize   = "initialize"
	notificationPrefix = "notifications/"

	protocolVersionMetaKey = "io.modelcontextprotocol/protocolVersion"
)

// JSON-RPC のエラーコード。-32020 と -32022 は MCP の仕様が割り当てる。
const (
	CodeParseError         = -32700
	CodeInvalidRequest     = -32600
	CodeMethodNotFound     = -32601
	CodeHeaderMismatch     = -32020
	CodeUnsupportedVersion = -32022
)

// Headers はヘッダーの名前から値の一覧を返す。名前の大文字と小文字は区別しない。
type Headers func(name string) []string

// Message は解釈できた一つの JSON-RPC の要求である。
type Message struct {
	// ID は応答へそのまま返す JSON の値で、通知では空である。
	ID json.RawMessage
	// Legacy は従来のバージョンの要求を表す (REQ-MCPGATEWAY-042)。
	Legacy bool
	// Version は要求が示した MCP のバージョンである。従来のバージョンの要求がヘッダーを省くと空になる。
	Version   string
	Method    string
	ToolName  string
	Arguments map[string]json.RawMessage
	// ElicitationURL は、要求の _meta の clientCapabilities が elicitation の url をオブジェクトで宣言したことを表す。
	ElicitationURL bool
	// RequestState と InputResponses は、MRTR の再送が運ぶ値である。どちらも呼び出し元の入力として扱う。
	RequestState   string
	InputResponses map[string]json.RawMessage
	// HasCursor は params が cursor を持つことを表す。集約は一覧を一つの応答で返すので、カーソルを受けない。
	HasCursor bool
}

// Notification は応答を求めない通知かを返す。通知は従来のバージョンにだけある。
func (m Message) Notification() bool { return m.Legacy && m.ID == nil }

const clientCapabilitiesMetaKey = "io.modelcontextprotocol/clientCapabilities"

// declaresElicitationURL は clientCapabilities.elicitation.url がオブジェクトかを返す。読めない宣言は宣言なしとして扱う。
func declaresElicitationURL(meta map[string]json.RawMessage) bool {
	var capabilities struct {
		Elicitation *struct {
			URL json.RawMessage `json:"url"`
		} `json:"elicitation"`
	}
	if raw, ok := meta[clientCapabilitiesMetaKey]; !ok || json.Unmarshal(raw, &capabilities) != nil || capabilities.Elicitation == nil {
		return false
	}
	trimmed := bytes.TrimSpace(capabilities.Elicitation.URL)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// Violation は Inspect の拒否で、どれも 400 で応答する。ID は読めたときだけ持つ。
type Violation struct {
	Code                    int
	Message                 string
	ID                      json.RawMessage
	UnsupportedVersionError bool
}

// Inspect は本文とヘッダーを MCP の要求として解釈する (REQ-MCPGATEWAY-002)。ここを通らない要求は
// 評価も転送もしないので、解釈が一意でない入力はすべて拒否する。
func Inspect(headers Headers, body []byte) (Message, *Violation) {
	if !utf8.Valid(body) {
		return Message{}, &Violation{Code: CodeParseError, Message: "the body is not UTF-8"}
	}
	if err := rejectAmbiguousKeys(body); err != nil {
		if errors.Is(err, errAmbiguousKey) {
			return Message{}, invalidRequest(nil, "the body has ambiguous keys")
		}
		return Message{}, &Violation{Code: CodeParseError, Message: "the body is not JSON"}
	}
	if first := bytes.TrimLeft(body, " \t\r\n"); len(first) == 0 || first[0] != '{' {
		return Message{}, invalidRequest(nil, "the body must be a single JSON-RPC request")
	}
	var envelope struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  *string         `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return Message{}, invalidRequest(nil, "the request has wrongly typed members")
	}
	id := validID(envelope.ID)
	if envelope.JSONRPC != "2.0" || envelope.Method == nil {
		return Message{}, invalidRequest(id, "the body must be a JSON-RPC 2.0 request with an id")
	}
	var params struct {
		Name           *string                    `json:"name"`
		Arguments      map[string]json.RawMessage `json:"arguments"`
		Meta           map[string]json.RawMessage `json:"_meta"`
		RequestState   *string                    `json:"requestState"`
		InputResponses map[string]json.RawMessage `json:"inputResponses"`
		Cursor         json.RawMessage            `json:"cursor"`
		Version        json.RawMessage            `json:"protocolVersion"`
	}
	if len(envelope.Params) > 0 {
		if err := json.Unmarshal(envelope.Params, &params); err != nil {
			return Message{}, invalidRequest(id, "params must be an object with well-typed members")
		}
	}
	_, claimed := params.Meta[protocolVersionMetaKey]
	legacy := !claimed && allowsLegacy(headers)
	notification := legacy && envelope.ID == nil && strings.HasPrefix(*envelope.Method, notificationPrefix)
	if id == nil && !notification {
		return Message{}, invalidRequest(nil, "the body must be a JSON-RPC 2.0 request with an id")
	}
	message := Message{
		ID: id, Method: *envelope.Method, Arguments: params.Arguments,
		ElicitationURL: declaresElicitationURL(params.Meta), InputResponses: params.InputResponses,
		HasCursor: params.Cursor != nil,
	}
	if params.RequestState != nil {
		message.RequestState = *params.RequestState
	}
	if message.Method == MethodToolsCall {
		if params.Name == nil || *params.Name == "" {
			return Message{}, invalidRequest(id, "tools/call requires params.name")
		}
		message.ToolName = *params.Name
	}
	if legacy {
		// 従来のバージョンは能力を initialize で一度だけ宣言するので、要求の _meta の宣言を使わない。
		message.ElicitationURL = false
		version, violation := legacyVersion(headers, message, params.Version)
		if violation != nil {
			return Message{}, violation
		}
		message.Legacy, message.Version = true, version
		return message, nil
	}
	if violation := checkMirroredHeaders(headers, message, params.Meta); violation != nil {
		return Message{}, violation
	}
	message.Version = ProtocolVersion
	return message, nil
}

// allowsLegacy は、_meta にバージョンのない要求を従来のバージョンとみなせるヘッダーかを返す。
// initialize の後にヘッダーを付けない製品があるので、ヘッダーのない要求も含める。
func allowsLegacy(headers Headers) bool {
	values := headers(versionHeader)
	return len(values) == 0 || (len(values) == 1 && values[0] != ProtocolVersion)
}

// legacyVersion は従来のバージョンの要求のヘッダーを検査し、要求の示すバージョンを返す。示さなければ空を返す (REQ-MCPGATEWAY-042)。
func legacyVersion(headers Headers, message Message, requested json.RawMessage) (string, *Violation) {
	version, declared := singleHeader(headers, versionHeader)
	if message.Method == methodInitialize {
		var body string
		if err := json.Unmarshal(requested, &body); err != nil || (declared && body != version) {
			return "", headerMismatch(message, "initialize requires params.protocolVersion that matches MCP-Protocol-Version")
		}
		version, declared = body, true
	}
	if declared && !slices.Contains(legacyVersions, version) {
		return "", unsupportedVersion(message)
	}
	if len(headers(methodHeader)) != 0 {
		if violation := checkMethodHeader(headers, message); violation != nil {
			return "", violation
		}
	}
	if len(headers(nameHeader)) != 0 && message.Method == MethodToolsCall {
		if violation := checkNameHeader(headers, message); violation != nil {
			return "", violation
		}
	}
	return version, nil
}

func invalidRequest(id json.RawMessage, text string) *Violation {
	return &Violation{Code: CodeInvalidRequest, Message: text, ID: id}
}

// validID は文字列か数の id だけを返す。
func validID(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] == '{' || trimmed[0] == '[' || trimmed[0] == 't' || trimmed[0] == 'f' || trimmed[0] == 'n' {
		return nil
	}
	return trimmed
}

const (
	versionHeader = "MCP-Protocol-Version"
	methodHeader  = "Mcp-Method"
	nameHeader    = "Mcp-Name"
)

func headerMismatch(message Message, text string) *Violation {
	return &Violation{Code: CodeHeaderMismatch, Message: text, ID: message.ID}
}

func unsupportedVersion(message Message) *Violation {
	return &Violation{
		Code: CodeUnsupportedVersion, Message: "unsupported protocol version",
		ID: message.ID, UnsupportedVersionError: true,
	}
}

func checkMirroredHeaders(headers Headers, message Message, meta map[string]json.RawMessage) *Violation {
	headerVersion, ok := singleHeader(headers, versionHeader)
	if !ok {
		return headerMismatch(message, "exactly one MCP-Protocol-Version header is required")
	}
	if violation := checkMethodHeader(headers, message); violation != nil {
		return violation
	}
	if message.Method == MethodToolsCall {
		if violation := checkNameHeader(headers, message); violation != nil {
			return violation
		}
	}
	var bodyVersion string
	if err := json.Unmarshal(meta[protocolVersionMetaKey], &bodyVersion); err != nil || bodyVersion != headerVersion {
		return headerMismatch(message, "MCP-Protocol-Version must match params._meta")
	}
	if bodyVersion != ProtocolVersion {
		return unsupportedVersion(message)
	}
	return nil
}

func checkMethodHeader(headers Headers, message Message) *Violation {
	if method, ok := singleHeader(headers, methodHeader); !ok || method != message.Method {
		return headerMismatch(message, "Mcp-Method must match the body")
	}
	return nil
}

func checkNameHeader(headers Headers, message Message) *Violation {
	name, ok := singleHeader(headers, nameHeader)
	if !ok {
		return headerMismatch(message, "exactly one Mcp-Name header is required")
	}
	decoded, ok := decodeMirrored(name)
	if !ok || decoded != message.ToolName {
		return headerMismatch(message, "Mcp-Name must match the body")
	}
	return nil
}

func singleHeader(headers Headers, name string) (string, bool) {
	values := headers(name)
	if len(values) != 1 {
		return "", false
	}
	return values[0], true
}

// decodeMirrored は MCP の =?base64?...?= の形を復号する。
func decodeMirrored(value string) (string, bool) {
	encoded, found := strings.CutPrefix(value, "=?base64?")
	if !found {
		return value, true
	}
	encoded, found = strings.CutSuffix(encoded, "?=")
	if !found {
		return "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !utf8.Valid(decoded) {
		return "", false
	}
	return string(decoded), true
}

var errAmbiguousKey = errors.New("ambiguous key")

// rejectAmbiguousKeys は本文を一度だけ読み切り、構文の誤り、後続のデータ、大文字と小文字を区別せずに
// 同じになるキーの重複を拒否する。encoding/json は重複を後勝ちで読み、キーの大文字と小文字も区別しない。
// 別の実装の上流が別の値を読む余地を残さない。
func rejectAmbiguousKeys(body []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := walkValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

func walkValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if delimiter == '[' {
		for decoder.More() {
			if err := walkValue(decoder); err != nil {
				return err
			}
		}
		_, err := decoder.Token()
		return err
	}
	seen := map[string]bool{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok {
			return errors.New("object key is not a string")
		}
		folded := strings.ToLower(name)
		if seen[folded] {
			return errAmbiguousKey
		}
		seen[folded] = true
		if err := walkValue(decoder); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}
