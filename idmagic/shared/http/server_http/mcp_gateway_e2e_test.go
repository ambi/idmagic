package server_http_test

// MCP ゲートウェイを、製品の評価の経路と実在の MCP SDK のサーバーの間に置いて確かめる。
// 上流のサーバーはゲートウェイを知らず、保証はツールの実行回数で読む。

import (
	"bufio"
	"bytes"
	"context"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	ratelimitpostgres "github.com/ambi/idmagic/idmagic/shared/ratelimit/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/mcpgateway"
)

const mcpProtocolVersion = "2026-07-28"

type mcpGatewayFixture struct {
	*resourceAccessFixture
	idmagic  *httptest.Server
	gateway  *httptest.Server
	loaded   *mcpgateway.Server
	serverID string
	config   string
	audit    *bytes.Buffer
	effects  atomic.Int32
	deleted  atomic.Int32
	upstream atomic.Value
	// mcp は上流の MCP サーバーで、テストがツールを足して変更通知を起こす。
	mcp *mcp.Server
}

type readDocumentInput struct {
	DocumentID string `json:"document_id"`
}

type readDocumentOutput struct {
	Title string `json:"title"`
}

// gatewayRules は既定の Gateway の規則で、ツールに必要なスコープと引数の条件と上限を宣言する。delete_document は
// 必要なスコープを持たず、接続先のすべてのスコープを求める。
const gatewayRules = `rules:
  tools:
    read_document:
      scopes: [tools:read]
      deny_when: 'arguments.document_id != "d1"'
    send_payment:
      scopes: [tools:write]
      deny_when: 'arguments.amount > 100.0'
      limits:
        - {by: [agent], max_requests: 2, window_seconds: 3600}
`

// newMcpGatewayFixture は A1 に接続先の「すべて」を割り当て、既定の規則で Gateway を組む。
func newMcpGatewayFixture(t *testing.T) *mcpGatewayFixture {
	t.Helper()
	return newGatewayFixture(t, true, gatewayRules)
}

// newUnassignedMcpGatewayFixture は割り当てず、必要なスコープだけを宣言した規則で Gateway を組む。スコープはテストが割り当てる。
func newUnassignedMcpGatewayFixture(t *testing.T) *mcpGatewayFixture {
	t.Helper()
	return newGatewayFixture(t, false, "rules:\n  tools:\n    read_document:\n      scopes: [tools:read]\n")
}

func newGatewayFixture(t *testing.T, grant bool, settings string) *mcpGatewayFixture {
	t.Helper()
	f := &mcpGatewayFixture{
		resourceAccessFixture: newResourceAccessFixtureWithLimiter(t, routeLimitsOpen{&ratelimitpostgres.RateLimiter{Pool: rows.Isolated(t)}}, fixtureAgentA1),
		audit:                 &bytes.Buffer{},
	}
	serverRegistration, err := f.s.McpResourceServers.FindByResource(t.Context(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || serverRegistration == nil {
		t.Fatalf("resource server: %v %v", serverRegistration, err)
	}
	f.serverID = serverRegistration.ID
	if grant {
		f.assignEverything(t, serverRegistration.ID, "agent", fixtureAgentA1)
	}
	// 本番の cmd/idmagic と同じく要求 ID を入口で付ける。受信した値は信頼しない。
	f.s.Echo.Use(support.RequestIDMiddleware(false))
	f.idmagic = httptest.NewTLSServer(f.s.Echo)
	t.Cleanup(f.idmagic.Close)

	server := mcp.NewServer(&mcp.Implementation{Name: "unmodified", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "read_document"}, func(context.Context, *mcp.CallToolRequest, readDocumentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		f.effects.Add(1)
		return nil, readDocumentOutput{Title: "d1"}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "delete_document"}, func(context.Context, *mcp.CallToolRequest, readDocumentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		f.deleted.Add(1)
		return nil, readDocumentOutput{}, nil
	})
	f.mcp = server
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.upstream.Store(r.Header.Clone())
		sdk.ServeHTTP(w, r)
	}))
	t.Cleanup(upstream.Close)

	dir := t.TempDir()
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	f.config = write("config.yaml", fmt.Appendf(nil, `listen: 127.0.0.1:0
upstreams:
  - resource: %s
    upstream: %s/
    scopes: [tools:read, tools:write]
%s
idmagic:
  realm_url: %s/realms/default
  ca_file: %s
  client_id: %s
  client_secret_file: %s
`, agentRevocationResource, upstream.URL, "    "+strings.ReplaceAll(strings.TrimSuffix(settings, "\n"), "\n", "\n    "), f.idmagic.URL,
		write("ca.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.idmagic.Certificate().Raw})),
		evalResourceServerClient, write("secret", []byte(evalResourceServerSecret+"\n"))))
	gateway, err := mcpgateway.Load(f.config, f.audit, localIdMagic(f.idmagic))
	if err != nil {
		t.Fatal(err)
	}
	f.loaded = gateway
	f.gateway = httptest.NewServer(gateway.Handler())
	t.Cleanup(f.gateway.Close)
	return f
}

// assignEverything は主体に接続先の「すべて」を割り当てる。
func (f *resourceAccessFixture) assignEverything(t *testing.T, serverID, subjectType, subjectID string) {
	t.Helper()
	f.writeAssignments(t, map[string]any{"writes": []map[string]any{{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": serverID, "relation": spec.RelationMcpUse,
		"subject_type": subjectType, "subject_id": subjectID,
	}}})
}

// assignScopes は主体の割当を、選んだスコープだけに置き換える。
func (f *resourceAccessFixture) assignScopes(t *testing.T, serverID, subjectType, subjectID string, scopes ...string) {
	t.Helper()
	f.writeAssignments(t, map[string]any{"writes": []map[string]any{{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": serverID, "relation": spec.RelationMcpUse,
		"subject_type": subjectType, "subject_id": subjectID, "scopes": scopes,
	}}})
}

// unassign は主体の割当を取り消す。
func (f *resourceAccessFixture) unassign(t *testing.T, serverID, subjectType, subjectID string) {
	t.Helper()
	f.writeAssignments(t, map[string]any{"deletes": []map[string]any{{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": serverID, "relation": spec.RelationMcpUse,
		"subject_type": subjectType, "subject_id": subjectID,
	}}})
}

// toLocalIdMagic は Gateway の IdMagic への通信を手元の IdMagic へ向ける。Discovery の jwks_uri は発行者の名前
// (stack.Issuer) を指し、テストではその名前を解決できないためである。
type toLocalIdMagic struct{ server *httptest.Server }

func (l toLocalIdMagic) RoundTrip(request *http.Request) (*http.Response, error) {
	target, err := url.Parse(l.server.URL)
	if err != nil {
		return nil, err
	}
	local := request.Clone(request.Context())
	local.URL.Scheme, local.URL.Host, local.Host = target.Scheme, target.Host, ""
	return l.server.Client().Transport.RoundTrip(local)
}

func localIdMagic(server *httptest.Server) mcpgateway.Option {
	return mcpgateway.WithIdMagicTransport(toLocalIdMagic{server: server})
}

type presentToken struct{ token string }

func (p presentToken) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", "Bearer "+p.token)
	return http.DefaultTransport.RoundTrip(request)
}

func (f *mcpGatewayFixture) connect(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: f.gateway.URL + "/", HTTPClient: &http.Client{Transport: presentToken{token}},
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// post は一つの tools/call を SDK を通さずに送る。
func (f *mcpGatewayFixture) post(t *testing.T, tool string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	return f.postDocument(t, tool, "d1", change)
}

// postDocument は文書 ID を引数に渡してツールを呼ぶ。
func (f *mcpGatewayFixture) postDocument(t *testing.T, tool, documentID string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	return f.postArguments(t, tool, fmt.Sprintf(`{"document_id":%q}`, documentID), change)
}

// postArguments は JSON のオブジェクトの引数でツールを呼ぶ。
func (f *mcpGatewayFixture) postArguments(t *testing.T, tool, arguments string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":%q,"arguments":%s,`+
		`"_meta":{"io.modelcontextprotocol/protocolVersion":%q,"io.modelcontextprotocol/clientCapabilities":{}}}}`, tool, arguments, mcpProtocolVersion)
	return f.send(t, http.MethodPost, body, func(request *http.Request) {
		request.Header.Set("Mcp-Protocol-Version", mcpProtocolVersion)
		request.Header.Set("Mcp-Method", "tools/call")
		request.Header.Set("Mcp-Name", tool)
		if change != nil {
			change(request)
		}
	})
}

func (f *mcpGatewayFixture) send(t *testing.T, method, body string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, f.gateway.URL+"/", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if change != nil {
		change(request)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var text strings.Builder
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		text.WriteString(scanner.Text())
	}
	return response, text.String()
}

func gatewayBearer(token string) func(*http.Request) {
	return func(request *http.Request) { request.Header.Set("Authorization", "Bearer "+token) }
}

// 無改修のサーバーのツールは、Gateway の手元の判定を通った呼び出しでだけ実行される。
//
//spec:covers REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-004, REQ-MCPGATEWAY-019, EX-MCPGATEWAY-003-01: SDK の実クライアントと実サーバーの間で、手元の許可と拒否、割り当てたスコープを超えるツールの拒否、IdMagic の接続断後の通常の転送と資格情報の除去を観測する。
func TestMcpGatewayRunsOnlyPermittedToolCalls(t *testing.T) {
	t.Parallel()
	f := newMcpGatewayFixture(t)
	// tools:read だけへ狭め、必要なスコープを決めていない delete_document を範囲の外に置く。
	f.assignScopes(t, f.serverID, "agent", fixtureAgentA1, "tools:read")
	token := f.resourceToken(t, agentClientID(fixtureAgentA1), nil)
	session := f.connect(t, token)

	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_document", Arguments: readDocumentInput{DocumentID: "d1"}})
	if err != nil || result.IsError || f.effects.Load() != 1 {
		t.Fatalf("許可の対照: result=%+v err=%v effects=%d", result, err, f.effects.Load())
	}
	headers := f.upstream.Load().(http.Header)
	if headers.Get("Authorization") != "" {
		t.Fatalf("上流へトークンが渡った: %v", headers)
	}

	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_document", Arguments: readDocumentInput{DocumentID: "d2"}}); err == nil {
		t.Fatal("権限のない資源が成功した")
	}
	if got := f.effects.Load(); got != 1 {
		t.Fatalf("権限のない資源で実行された: %d", got)
	}

	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "delete_document", Arguments: readDocumentInput{DocumentID: "d1"}}); err == nil {
		t.Fatal("割り当てを超えるツールが成功した")
	}
	if got := f.deleted.Load(); got != 0 {
		t.Fatalf("割り当てを超えるツールが実行された: %d", got)
	}

	f.idmagic.Close()
	response, body := f.post(t, "read_document", gatewayBearer(token))
	if response.StatusCode != http.StatusOK || f.effects.Load() != 2 {
		t.Fatalf("手元の判定: status=%d body=%s effects=%d", response.StatusCode, body, f.effects.Load())
	}
}

// evaluatedCount は IdMagic が記録した評価の数である。
func (f *mcpGatewayFixture) evaluatedCount() int {
	count := 0
	for _, recorded := range f.s.Events.All() {
		if _, ok := recorded.(*oauthdomain.ResourceAccessEvaluated); ok {
			count++
		}
	}
	return count
}
