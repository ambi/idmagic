package domain

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func toolCallHeaders(name string) http.Header {
	headers := http.Header{}
	headers.Set("Mcp-Protocol-Version", ProtocolVersion)
	headers.Set("Mcp-Method", MethodToolsCall)
	headers.Set("Mcp-Name", name)
	return headers
}

const validToolCall = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"id":"d1"},` +
	`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`

func TestInspectReadsAToolCall(t *testing.T) {
	message, violation := Inspect(toolCallHeaders("read").Values, []byte(validToolCall))
	if violation != nil {
		t.Fatalf("violation: %+v", violation)
	}
	if message.Method != MethodToolsCall || message.ToolName != "read" || string(message.Arguments["id"]) != `"d1"` {
		t.Fatalf("message = %+v", message)
	}
}

func TestInspectDecodesAnEncodedName(t *testing.T) {
	name := "=?base64?" + base64.StdEncoding.EncodeToString([]byte("read")) + "?="
	if _, violation := Inspect(toolCallHeaders(name).Values, []byte(validToolCall)); violation != nil {
		t.Fatalf("violation: %+v", violation)
	}
}

// 実装ごとに読み方が割れる入力は、どれも拒否する。
//
//spec:covers REQ-MCPGATEWAY-002, EX-MCPGATEWAY-002-01: バッチ、重複キー、大文字と小文字の違うキー、不正な UTF-8、後続データ、ヘッダーの不一致、古いバージョンの拒否と JSON-RPC のコード
func TestInspectRejectsAmbiguousRequests(t *testing.T) {
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`
	cases := []struct {
		name    string
		body    string
		headers func(http.Header)
		code    int
	}{
		{name: "batch", body: `[` + validToolCall + `]`, code: CodeInvalidRequest},
		{name: "duplicate method", body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","method":"tools/call","params":{"name":"read",` + meta + `}}`, code: CodeInvalidRequest},
		{name: "case variant name", body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","NAME":"delete",` + meta + `}}`, code: CodeInvalidRequest},
		{name: "case variant in arguments", body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"id":"a","ID":"b"},` + meta + `}}`, code: CodeInvalidRequest},
		{name: "invalid utf-8", body: "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"re\xffad\"}}", code: CodeParseError},
		{name: "trailing data", body: validToolCall + `{}`, code: CodeParseError},
		{name: "not json", body: `{`, code: CodeParseError},
		{name: "empty", body: ``, code: CodeParseError},
		{name: "notification", body: `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"read",` + meta + `}}`, code: CodeInvalidRequest},
		{name: "null id", body: `{"jsonrpc":"2.0","id":null,"method":"tools/call","params":{"name":"read",` + meta + `}}`, code: CodeInvalidRequest},
		{name: "wrong jsonrpc", body: `{"jsonrpc":"1.0","id":1,"method":"tools/call","params":{"name":"read",` + meta + `}}`, code: CodeInvalidRequest},
		{name: "array params", body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":[]}`, code: CodeInvalidRequest},
		{name: "no tool name", body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + meta + `}}`, code: CodeInvalidRequest},
		{name: "method header differs", body: validToolCall, headers: func(h http.Header) { h.Set("Mcp-Method", "tools/list") }, code: CodeHeaderMismatch},
		{name: "name header differs", body: validToolCall, headers: func(h http.Header) { h.Set("Mcp-Name", "delete") }, code: CodeHeaderMismatch},
		{name: "two name headers", body: validToolCall, headers: func(h http.Header) { h.Add("Mcp-Name", "read") }, code: CodeHeaderMismatch},
		{name: "no version header", body: validToolCall, headers: func(h http.Header) { h.Del("Mcp-Protocol-Version") }, code: CodeHeaderMismatch},
		{name: "broken encoded name", body: validToolCall, headers: func(h http.Header) { h.Set("Mcp-Name", "=?base64?***?=") }, code: CodeHeaderMismatch},
		{name: "version header differs from body", body: validToolCall, headers: func(h http.Header) { h.Set("Mcp-Protocol-Version", "2025-11-25") }, code: CodeHeaderMismatch},
		{
			name:    "older version",
			body:    `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","_meta":{"io.modelcontextprotocol/protocolVersion":"2025-11-25"}}}`,
			headers: func(h http.Header) { h.Set("Mcp-Protocol-Version", "2025-11-25") },
			code:    CodeUnsupportedVersion,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			headers := toolCallHeaders("read")
			if tc.headers != nil {
				tc.headers(headers)
			}
			_, violation := Inspect(headers.Values, []byte(tc.body))
			if violation == nil {
				t.Fatal("accepted")
			}
			if violation.Code != tc.code {
				t.Fatalf("violation = %+v, want code %d", violation, tc.code)
			}
		})
	}
}

// FuzzInspect は、受理した要求の方法とツール名がヘッダーと一致し、重複キーの後勝ちで読み替えられないことを確かめる。
func FuzzInspect(f *testing.F) {
	f.Add([]byte(validToolCall), "tools/call", "read")
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","method":"tools/call"}`), "tools/call", "read")
	f.Fuzz(func(t *testing.T, body []byte, method, name string) {
		headers := http.Header{}
		headers.Set("Mcp-Protocol-Version", ProtocolVersion)
		headers.Set("Mcp-Method", method)
		headers.Set("Mcp-Name", name)
		message, violation := Inspect(headers.Values, body)
		if violation != nil {
			return
		}
		if message.Method != method {
			t.Fatalf("method %q accepted against header %q", message.Method, method)
		}
		if message.Method == MethodToolsCall {
			expected := name
			if encoded, found := strings.CutPrefix(name, "=?base64?"); found {
				decoded, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(encoded, "?="))
				if err != nil {
					t.Fatal(err)
				}
				expected = string(decoded)
			}
			if expected != message.ToolName {
				t.Fatalf("tool %q accepted against header %q", message.ToolName, name)
			}
		}
	})
}

//spec:covers REQ-MCPGATEWAY-003: ツールと準備の方法を固定の操作で評価し、長い名前は評価せずに拒否し、ほかの方法は見つからないとする
func TestDecideSelectsTheOperation(t *testing.T) {
	long := make([]rune, 129)
	for i := range long {
		long[i] = 'x'
	}
	cases := []struct {
		name string
		in   Message
		kind EvaluationKind
		op   Operation
	}{
		{"tool", Message{Method: MethodToolsCall, ToolName: "read", Arguments: map[string]json.RawMessage{"id": json.RawMessage(`"d1"`)}}, EvaluateAndForward, Operation{"idmagic_mcp_operation", "invoke", "read"}},
		{"128 runes is evaluated", Message{Method: MethodToolsCall, ToolName: string(long[:128])}, EvaluateAndForward, Operation{"idmagic_mcp_operation", "invoke", string(long[:128])}},
		{"129 runes is not", Message{Method: MethodToolsCall, ToolName: string(long)}, DenyWithoutEvaluation, Operation{}},
		{"tools/list", Message{Method: "tools/list"}, EvaluateAndForward, Operation{"idmagic_mcp_method", "access", "tools/list"}},
		{"initialize", Message{Method: "initialize"}, EvaluateAndForward, Operation{"idmagic_mcp_method", "access", "initialize"}},
		{"unknown method", Message{Method: "resources/read"}, MethodNotFound, Operation{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Decide(tc.in)
			if got.Kind != tc.kind || got.Operation != tc.op {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-014: elicitation の url をオブジェクトで宣言した要求だけを URL 対応と読み、再送の requestState と inputResponses を取り出すこと
func TestInspectReadsElicitationCapabilityAndRetryState(t *testing.T) {
	body := func(capabilities, retry string) []byte {
		return []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{}` + retry +
			`,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":` + capabilities + `}}}`)
	}
	for capabilities, want := range map[string]bool{
		`{"elicitation":{"url":{}}}`:           true,
		`{"elicitation":{"form":{},"url":{}}}`: true,
		`{"elicitation":{}}`:                   false,
		`{"elicitation":{"form":{}}}`:          false,
		`{"elicitation":{"url":true}}`:         false,
		`{"elicitation":{"url":null}}`:         false,
		`{}`:                                   false,
		`{"elicitation":"url"}`:                false,
	} {
		message, violation := Inspect(toolCallHeaders("read").Values, body(capabilities, ""))
		if violation != nil || message.ElicitationURL != want {
			t.Errorf("capabilities %s: url=%v violation=%+v, want %v", capabilities, message.ElicitationURL, violation, want)
		}
	}
	retry := `,"requestState":"igw1.state","inputResponses":{"idmagic_approval":{"action":"accept"}}`
	message, violation := Inspect(toolCallHeaders("read").Values, body(`{}`, retry))
	if violation != nil || message.RequestState != "igw1.state" || string(message.InputResponses["idmagic_approval"]) != `{"action":"accept"}` {
		t.Fatalf("retry: %+v %+v", message, violation)
	}
	if _, violation := Inspect(toolCallHeaders("read").Values, body(`{}`, `,"requestState":1`)); violation == nil || violation.Code != CodeInvalidRequest {
		t.Fatalf("a numeric requestState was accepted: %+v", violation)
	}
}
