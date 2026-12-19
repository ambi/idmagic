package server_http_test

// MCP ゲートウェイを、製品の評価の経路と実在の MCP SDK のサーバーの間に置いて確かめる。
// 上流のサーバーはゲートウェイを知らず、保証はツールの実行回数で読む。

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ambi/idmagic/backend/mcpgateway"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	ratelimitmemory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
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
	paid     atomic.Int32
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

type sendPaymentInput struct {
	DocumentID string  `json:"document_id"`
	Amount     float64 `json:"amount"`
	Memo       string  `json:"memo"`
}

// gatewayRules は既定の Gateway の規則で、ツールの変更度と引数の条件と上限を宣言する。delete_document は変更度を
// 持たず、最上位の段階を求める。
const gatewayRules = `rules:
  tools:
    read_document:
      impact: none
      deny_when: 'arguments.document_id != "d1"'
    send_payment:
      impact: irreversible
      deny_when: 'arguments.amount > 100.0'
      limits:
        - {by: [agent], max_requests: 2, window_seconds: 3600}
`

// newMcpGatewayFixture は A1 にすべての段階を割り当て、既定の規則で Gateway を組む。
func newMcpGatewayFixture(t *testing.T) *mcpGatewayFixture {
	t.Helper()
	return newGatewayFixture(t, true, gatewayRules)
}

// newStagedMcpGatewayFixture は段階を割り当てず、変更度だけを宣言した規則で Gateway を組む。段階はテストが割り当てる。
func newStagedMcpGatewayFixture(t *testing.T) *mcpGatewayFixture {
	t.Helper()
	return newGatewayFixture(t, false, "rules:\n  tools:\n    read_document:\n      impact: none\n")
}

func newGatewayFixture(t *testing.T, grant bool, settings string) *mcpGatewayFixture {
	t.Helper()
	f := &mcpGatewayFixture{
		resourceAccessFixture: newResourceAccessFixtureWithLimiter(t, routeLimitsOpen{ratelimitmemory.NewRateLimiter(nil)}, "A1"),
		audit:                 &bytes.Buffer{},
	}
	serverRegistration, err := f.s.McpResourceServers.FindByResource(t.Context(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || serverRegistration == nil {
		t.Fatalf("resource server: %v %v", serverRegistration, err)
	}
	f.serverID = serverRegistration.ID
	if grant {
		f.grantGatewayStage(t, serverRegistration.ID, "agent", "A1")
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

// grantGatewayStage は主体に接続先のすべての段階（use_all）を割り当てる。
func (f *resourceAccessFixture) grantGatewayStage(t *testing.T, serverID, subjectType, subjectID string) {
	t.Helper()
	f.writeAssignments(t, map[string]any{"writes": []map[string]any{{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": serverID, "relation": spec.RelationMcpUseAll,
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

// auditLines はゲートウェイの監査ログを読む。
func (f *mcpGatewayFixture) auditLines(t *testing.T) []map[string]any {
	t.Helper()
	var lines []map[string]any
	scanner := bufio.NewScanner(bytes.NewReader(f.audit.Bytes()))
	for scanner.Scan() {
		line := map[string]any{}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatalf("audit line %q: %v", scanner.Text(), err)
		}
		lines = append(lines, line)
	}
	return lines
}

func (f *mcpGatewayFixture) lastEvaluated(t *testing.T) *oauthdomain.ResourceAccessEvaluated {
	t.Helper()
	for _, recorded := range slices.Backward(f.s.Events.All()) {
		if event, ok := recorded.(*oauthdomain.ResourceAccessEvaluated); ok {
			return event
		}
	}
	t.Fatal("ResourceAccessEvaluated が発行されていない")
	return nil
}

// 無改修のサーバーのツールは、許可した呼び出しでだけ実行される。評価の通信が切れたら実行されない。
//
//spec:covers REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-004, REQ-MCPGATEWAY-019, EX-MCPGATEWAY-003-01, EX-MCPGATEWAY-003-02: SDK の実クライアントと実サーバーの間で、許可、規則の不許可、段階を超えるツール、評価不能のツールの実行回数と、上流へトークンを渡さないこと
func TestMcpGatewayRunsOnlyPermittedToolCalls(t *testing.T) {
	f := newMcpGatewayFixture(t)
	// 読み取りの段階だけを割り当て、変更度のない delete_document を段階の外に置く。
	stage := func(relation string) map[string]any {
		return map[string]any{"resource_type": spec.ResourceTypeMcpOperation, "resource_id": f.serverID, "relation": relation, "subject_type": "agent", "subject_id": "A1"}
	}
	f.writeAssignments(t, map[string]any{"deletes": []any{stage(spec.RelationMcpUseAll)}, "writes": []any{stage(spec.RelationMcpUseRead)}})
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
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
		t.Fatal("段階を超えるツールが成功した")
	}
	if got := f.deleted.Load(); got != 0 {
		t.Fatalf("段階を超えるツールが実行された: %d", got)
	}

	f.idmagic.Close()
	response, body := f.post(t, "read_document", gatewayBearer(token))
	if response.StatusCode != http.StatusServiceUnavailable || f.effects.Load() != 1 {
		t.Fatalf("評価不能: status=%d body=%s effects=%d", response.StatusCode, body, f.effects.Load())
	}
}

// ゲートウェイのログと IdMagic の記録は同じ ID で結ばれ、主体は検証できた呼び出しにだけ残る。
//
//spec:covers REQ-OAUTH2-062, REQ-MCPGATEWAY-006, REQ-MCPGATEWAY-018: 規則で拒否した試行者、評価の X-Request-ID と requestId の一致、ログに資格情報がないこと、手元で検証できない証明のないトークンと別の audience を評価へ送らないこと
func TestMcpGatewayAuditJoinsToVerifiedPrincipal(t *testing.T) {
	f := newMcpGatewayFixture(t)
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)

	response, _ := f.postDocument(t, "read_document", "d2", gatewayBearer(token))
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status=%d", response.StatusCode)
	}
	event := f.lastEvaluated(t)
	if event.AgentID != "A1" || event.Permitted || !slices.Contains(event.Reasons, oauthdomain.ReasonConditionDenied) {
		t.Fatalf("規則で拒否した試行者が残らない: %+v", event)
	}
	lines := f.auditLines(t)
	line := lines[len(lines)-1]
	if line["kind"] != "mcp_gateway_request" || line["tool"] != "read_document" || line["outcome"] != "denied" ||
		line["correlation_id"] != response.Header.Get("X-Request-ID") || line["correlation_id"] == "" {
		t.Fatalf("audit line: %v (X-Request-ID %q)", line, response.Header.Get("X-Request-ID"))
	}
	if event.RequestID == "" || line["evaluation_request_id"] != event.RequestID {
		t.Fatalf("相関できない: log=%v event=%q", line["evaluation_request_id"], event.RequestID)
	}
	if strings.Contains(f.audit.String(), token) {
		t.Fatal("ログにトークンがある")
	}

	now := time.Now().UTC()
	if err := f.s.McpResourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "mcp-other", Resource: evalOtherResource,
		Name: "other", Scopes: []string{"tools:read"}, State: oauthdomain.McpResourceServerActive,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	evaluated := f.evaluatedCount()
	other := f.resourceToken(t, agentClientID("A1"), evalOtherResource, nil)
	if response, _ := f.post(t, "read_document", gatewayBearer(other)); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("別の audience: status=%d", response.StatusCode)
	}
	key, jwk, _ := tpDPoPKey(t)
	bound := f.dpopToken(t, key, jwk)
	if response, _ := f.post(t, "read_document", gatewayBearer(bound)); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("証明なし: status=%d", response.StatusCode)
	}
	if got := f.evaluatedCount(); got != evaluated {
		t.Fatalf("手元で拒否したトークンが評価へ送られた: %d -> %d", evaluated, got)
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

func (f *mcpGatewayFixture) dpopToken(t *testing.T, key *rsa.PrivateKey, jwk map[string]any) string {
	t.Helper()
	return f.resourceToken(t, agentClientID("A1"), agentRevocationResource, func(request *http.Request) {
		request.Header.Set("DPoP", tpDPoPProof(t, key, jwk, tpDPoPProofInput{
			htm: http.MethodPost, htu: stack.Issuer + "/realms/default/token", jti: "issue", iat: time.Now(),
		}))
	})
}

// 再送は毎回評価し、証明の再利用、別の audience、解釈できない要求は上流へ届かない。
//
//spec:covers REQ-MCPGATEWAY-002, REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-005, REQ-OAUTH2-063: DPoP の公開 URL を htu にした評価、証明の再利用、バッチ、古い方法、未認証の 401 と保護リソースのメタデータ
func TestMcpGatewayRejectsWhatItCannotAuthorize(t *testing.T) {
	f := newMcpGatewayFixture(t)
	key, jwk, _ := tpDPoPKey(t)
	token := f.dpopToken(t, key, jwk)
	digest := sha256.Sum256([]byte(token))
	proof := func(jti string) string {
		return tpDPoPProof(t, key, jwk, tpDPoPProofInput{
			htm: http.MethodPost, htu: agentRevocationResource, jti: jti, iat: time.Now(),
			ath: base64.RawURLEncoding.EncodeToString(digest[:]),
		})
	}
	withProof := func(value string) func(*http.Request) {
		return func(request *http.Request) {
			request.Header.Set("Authorization", "DPoP "+token)
			request.Header.Set("DPoP", value)
		}
	}
	first := proof("first")
	if response, body := f.post(t, "read_document", withProof(first)); response.StatusCode != http.StatusOK || f.effects.Load() != 1 {
		t.Fatalf("許可の対照: status=%d body=%s effects=%d", response.StatusCode, body, f.effects.Load())
	}
	if response, _ := f.post(t, "read_document", withProof(first)); response.StatusCode != http.StatusUnauthorized || f.effects.Load() != 1 {
		t.Fatalf("証明の再利用: status=%d effects=%d", response.StatusCode, f.effects.Load())
	}
	if response, _ := f.post(t, "read_document", withProof(proof("second"))); response.StatusCode != http.StatusOK || f.effects.Load() != 2 {
		t.Fatalf("新しい証明の再送: status=%d effects=%d", response.StatusCode, f.effects.Load())
	}

	response, _ := f.post(t, "read_document", nil)
	challenge := response.Header.Get("WWW-Authenticate")
	if response.StatusCode != http.StatusUnauthorized || !strings.Contains(challenge, `resource_metadata="https://mcp.agent-revocation.example/.well-known/oauth-protected-resource"`) {
		t.Fatalf("未認証: status=%d challenge=%q", response.StatusCode, challenge)
	}
	metadata, body := f.send(t, http.MethodGet, "", nil)
	if metadata.StatusCode != http.StatusMethodNotAllowed || metadata.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET: status=%d body=%s", metadata.StatusCode, body)
	}

	batch := `[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_document","arguments":{"document_id":"d1"},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}]`
	before := len(f.s.Events.All())
	if response, _ := f.send(t, http.MethodPost, batch, func(request *http.Request) {
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Mcp-Protocol-Version", mcpProtocolVersion)
		request.Header.Set("Mcp-Method", "tools/call")
		request.Header.Set("Mcp-Name", "read_document")
	}); response.StatusCode != http.StatusBadRequest || f.effects.Load() != 2 {
		t.Fatalf("バッチ: status=%d effects=%d", response.StatusCode, f.effects.Load())
	}
	if got := len(f.s.Events.All()); got != before {
		t.Fatalf("バッチで評価された: %d -> %d", before, got)
	}
}

// addSendPayment は送金のツールを上流に足し、payFor はそのツールを呼ぶ。ツールの一覧の件数を読むテストと共有する
// 上流なので、使うテストでだけ足す。
func (f *mcpGatewayFixture) addSendPayment() {
	mcp.AddTool(f.mcp, &mcp.Tool{Name: "send_payment"}, func(context.Context, *mcp.CallToolRequest, sendPaymentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		f.paid.Add(1)
		return nil, readDocumentOutput{}, nil
	})
}

const sendPaymentMemo = "memo-not-for-evaluation"

func (f *mcpGatewayFixture) payFor(t *testing.T, token string, amount int) (*http.Response, string) {
	t.Helper()
	return f.postArguments(t, "send_payment", fmt.Sprintf(`{"document_id":"d1","amount":%d,"memo":%q}`, amount, sendPaymentMemo), gatewayBearer(token))
}

// 規則の条件は名指したツールの引数を読み、閾値を超える呼び出しは無改修のサーバーで実行されない。
//
//spec:covers REQ-MCPGATEWAY-017, EX-MCPGATEWAY-017-01: 引数の条件で拒否し、IdMagic に条件の拒否を記録すること
func TestMcpGatewayAppliesArgumentRule(t *testing.T) {
	f := newMcpGatewayFixture(t)
	f.addSendPayment()
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	const memo = sendPaymentMemo
	pay := func(amount int) (*http.Response, string) { return f.payFor(t, token, amount) }

	if response, body := pay(80); response.StatusCode != http.StatusOK || strings.Contains(body, `"isError":true`) || f.paid.Load() != 1 {
		t.Fatalf("閾値以下: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	if event := f.lastEvaluated(t); event.GatewayRuleOutcome != string(rules.Allow) || len(event.GatewayRuleVersion) != 64 {
		t.Fatalf("条件が評価されていない: %+v", event)
	}

	if response, body := pay(150); response.StatusCode != http.StatusForbidden || f.paid.Load() != 1 {
		t.Fatalf("閾値超過: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	if event := f.lastEvaluated(t); event.GatewayRuleOutcome != string(rules.Deny) || !slices.Contains(event.Reasons, oauthdomain.ReasonConditionDenied) {
		t.Fatalf("条件の拒否でない: %+v", event)
	}
	if strings.Contains(f.audit.String(), memo) {
		t.Fatal("ログに引数がある")
	}
}

// 二つのゲートウェイはそれぞれ自分の回数を数え、上限を超えた呼び出しは無改修のサーバーで実行されない。
// IdMagic の評価は許可し、拒否はゲートウェイの監査ログにだけ残る。
//
//spec:covers REQ-MCPGATEWAY-021, EX-MCPGATEWAY-021-01: 許可した呼び出しを配置ごとに数え、超えた呼び出しを上流へ送らないこと
func TestMcpGatewaysCountLimitsSeparately(t *testing.T) {
	f := newMcpGatewayFixture(t)
	f.addSendPayment()
	second, err := mcpgateway.Load(f.config, &approvalGatewayAudit{}, localIdMagic(f.idmagic))
	if err != nil {
		t.Fatal(err)
	}
	otherGateway := httptest.NewServer(second.Handler())
	t.Cleanup(otherGateway.Close)
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)

	// 規則の拒否は許可していないので数えない。
	if response, body := f.payFor(t, token, 150); response.StatusCode != http.StatusForbidden || f.paid.Load() != 0 {
		t.Fatalf("規則の拒否: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	for i := range 2 {
		if response, body := f.payFor(t, token, 90); response.StatusCode != http.StatusOK || f.paid.Load() != int32(i+1) {
			t.Fatalf("一つ目の %d 回目: status=%d body=%s paid=%d", i+1, response.StatusCode, body, f.paid.Load())
		}
	}
	response, body := f.payFor(t, token, 90)
	if response.StatusCode != http.StatusForbidden || f.paid.Load() != 2 || !strings.Contains(body, `"code":-32000`) || strings.Contains(body, "3600") {
		t.Fatalf("一つ目の三回目: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	if event := f.lastEvaluated(t); !event.Permitted || event.ExceededLimitWindowSeconds != 0 {
		t.Fatalf("IdMagic が上限を数えた: %+v", event)
	}
	lines := f.auditLines(t)
	line := lines[len(lines)-1]
	if line["outcome"] != "denied" || !slices.Equal(line["reasons"].([]any), []any{"limit_exceeded"}) ||
		line["exceeded_limit_window_seconds"] != float64(3600) || !slices.Equal(line["exceeded_limit_by"].([]any), []any{"agent"}) {
		t.Fatalf("監査ログ: %v", line)
	}
	if raw, err := json.Marshal(line); err != nil || strings.Contains(string(raw), `"A1"`) {
		t.Fatalf("監査ログに単位の値がある: %s", raw)
	}

	f.gateway = otherGateway
	if response, body := f.payFor(t, token, 90); response.StatusCode != http.StatusOK || f.paid.Load() != 3 {
		t.Fatalf("二つ目の Gateway: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
}
