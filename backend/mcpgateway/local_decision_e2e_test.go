package mcpgateway_test

// Gateway を、無改修の MCP サーバーの手前に置き、手元の判定だけで決まる振る舞いを確かめる。
// IdMagic は Discovery と JWKS だけを答えるダブルで、アクセストークンはテストが署名する。
// IdMagic が発行したトークンが Gateway で通ることは、組み立て地点のテストが確かめる。

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ambi/idmagic/backend/mcpgateway"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"
)

const (
	mcpProtocolVersion    = "2026-07-28"
	localDecisionResource = "https://mcp.local-decision.example/"
	localDecisionAgent    = "A1"
	localDecisionKeyID    = "local-decision-key"
	sendPaymentMemo       = "memo-not-for-evaluation"
)

// localDecisionRules は、ツールの変更度と引数の条件と上限を宣言する。
const localDecisionRules = `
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

// gatewayAudit は、待ち受けの goroutine が書く監査ログをテストから読む。
type gatewayAudit struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (a *gatewayAudit) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.buffer.Write(p)
}

func (a *gatewayAudit) String() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.buffer.String()
}

func (a *gatewayAudit) lastLine(t *testing.T) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(a.String()), "\n")
	line := map[string]any{}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &line); err != nil {
		t.Fatalf("audit line %q: %v", lines[len(lines)-1], err)
	}
	return line
}

type localDecisionFixture struct {
	key     *rsa.PrivateKey
	idmagic *httptest.Server
	config  string
	gateway *httptest.Server
	audit   *gatewayAudit
	// approvals は Discovery と JWKS のほかに IdMagic へ届いた要求の数である。
	approvals atomic.Int32
	read      atomic.Int32
	paid      atomic.Int32
}

func newLocalDecisionFixture(t *testing.T) *localDecisionFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &localDecisionFixture{key: key, audit: &gatewayAudit{}}
	f.idmagic = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/default/.well-known/openid-configuration":
			if err := json.NewEncoder(w).Encode(map[string]any{"issuer": f.issuer(), "jwks_uri": f.issuer() + "/jwks"}); err != nil {
				t.Error(err)
			}
		case "/realms/default/jwks":
			if err := json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
				Key: &key.PublicKey, KeyID: localDecisionKeyID, Use: "sig", Algorithm: "PS256",
			}}}); err != nil {
				t.Error(err)
			}
		default:
			f.approvals.Add(1)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.idmagic.Close)

	server := mcp.NewServer(&mcp.Implementation{Name: "unmodified", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "read_document"}, func(context.Context, *mcp.CallToolRequest, readDocumentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		f.read.Add(1)
		return nil, readDocumentOutput{Title: "d1"}, nil
	})
	mcp.AddTool(server, &mcp.Tool{Name: "send_payment"}, func(context.Context, *mcp.CallToolRequest, sendPaymentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		f.paid.Add(1)
		return nil, readDocumentOutput{}, nil
	})
	upstream := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true}))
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
    rules:%sidmagic:
  realm_url: %s
  ca_file: %s
  client_id: gateway
  client_secret_file: %s
`, localDecisionResource, upstream.URL, localDecisionRules, f.issuer(),
		write("ca.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.idmagic.Certificate().Raw})),
		write("secret", []byte("secret\n"))))
	f.gateway = f.startGateway(t, f.audit)
	return f
}

func (f *localDecisionFixture) issuer() string { return f.idmagic.URL + "/realms/default" }

// startGateway は同じ設定の Gateway をもう一つ起動する。
func (f *localDecisionFixture) startGateway(t *testing.T, audit io.Writer) *httptest.Server {
	t.Helper()
	loaded, err := mcpgateway.Load(f.config, audit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(loaded.Close)
	server := httptest.NewServer(loaded.Handler())
	t.Cleanup(server.Close)
	return server
}

// token はすべての段階のスコープを持つ Agent のアクセストークンに署名する。
func (f *localDecisionFixture) token(t *testing.T, changes map[string]any) string {
	t.Helper()
	claims := map[string]any{
		"iss": f.issuer(), "aud": localDecisionResource, "sub": "agent-client-a1", "client_id": "agent-client-a1",
		"principal_type": "agent", "agent_id": localDecisionAgent,
		"scope": strings.Join([]string{spec.ScopeMcpRead, spec.ScopeMcpWrite, spec.ScopeMcpDestructive}, " "),
		"iat":   time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
	maps.Copy(claims, changes)
	token, err := tokens_jose.SignJWT(f.key, "PS256", map[string]any{"typ": "at+jwt", "kid": localDecisionKeyID}, claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// dpopHolder は送信者制約付きのトークンの持ち主である。
type dpopHolder struct {
	key *rsa.PrivateKey
	jwk map[string]any
	jkt string
}

func newDPoPHolder(t *testing.T) dpopHolder {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwk := map[string]any{
		"kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}
	jkt, err := tokens_jose.ValidatePublicSigningJWK(jwk)
	if err != nil {
		t.Fatal(err)
	}
	return dpopHolder{key: key, jwk: jwk, jkt: jkt}
}

func (h dpopHolder) proof(t *testing.T, token, jti string) string {
	t.Helper()
	proof, err := tokens_jose.SignJWT(h.key, "PS256", map[string]any{"typ": "dpop+jwt", "jwk": h.jwk}, map[string]any{
		"htm": http.MethodPost, "htu": localDecisionResource, "iat": time.Now().Unix(), "jti": jti,
		"ath": tokens_jose.AccessTokenHash(token),
	})
	if err != nil {
		t.Fatal(err)
	}
	return proof
}

func bearer(token string) func(*http.Request) {
	return func(request *http.Request) { request.Header.Set("Authorization", "Bearer "+token) }
}

func (f *localDecisionFixture) send(t *testing.T, gateway *httptest.Server, method, body string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, gateway.URL+"/", strings.NewReader(body))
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
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return response, text.String()
}

// call は一つの tools/call を SDK を通さずに送る。
func (f *localDecisionFixture) call(t *testing.T, gateway *httptest.Server, tool, arguments string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":%q,"arguments":%s,`+
		`"_meta":{"io.modelcontextprotocol/protocolVersion":%q,"io.modelcontextprotocol/clientCapabilities":{}}}}`, tool, arguments, mcpProtocolVersion)
	return f.send(t, gateway, http.MethodPost, body, func(request *http.Request) {
		request.Header.Set("Mcp-Protocol-Version", mcpProtocolVersion)
		request.Header.Set("Mcp-Method", "tools/call")
		request.Header.Set("Mcp-Name", tool)
		if change != nil {
			change(request)
		}
	})
}

func (f *localDecisionFixture) readDocument(t *testing.T, documentID string, change func(*http.Request)) (*http.Response, string) {
	t.Helper()
	return f.call(t, f.gateway, "read_document", fmt.Sprintf(`{"document_id":%q}`, documentID), change)
}

func (f *localDecisionFixture) pay(t *testing.T, gateway *httptest.Server, token string, amount int) (*http.Response, string) {
	t.Helper()
	return f.call(t, gateway, "send_payment", fmt.Sprintf(`{"document_id":"d1","amount":%d,"memo":%q}`, amount, sendPaymentMemo), bearer(token))
}

// 通常の要求の拒否は Gateway のログに残り、承認の API を呼ばない。
//
//spec:covers REQ-MCPGATEWAY-006, REQ-MCPGATEWAY-018: 規則で拒否した要求と相関 ID を記録し、資格情報を記録せず、証明のないトークンや別の audience を手元で拒否する。
func TestMcpGatewayAuditsLocalDecisions(t *testing.T) {
	t.Parallel()
	f := newLocalDecisionFixture(t)
	token := f.token(t, nil)

	response, _ := f.readDocument(t, "d2", bearer(token))
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status=%d", response.StatusCode)
	}
	line := f.audit.lastLine(t)
	if line["kind"] != "mcp_gateway_request" || line["tool"] != "read_document" || line["outcome"] != "denied" ||
		line["correlation_id"] != response.Header.Get("X-Request-ID") || line["correlation_id"] == "" {
		t.Fatalf("audit line: %v (X-Request-ID %q)", line, response.Header.Get("X-Request-ID"))
	}
	if line["evaluation_request_id"] != "" {
		t.Fatalf("通常の拒否が評価の要求 ID を持つ: %v", line)
	}
	if strings.Contains(f.audit.String(), token) {
		t.Fatal("ログにトークンがある")
	}

	other := f.token(t, map[string]any{"aud": "https://other.example/"})
	if response, _ := f.readDocument(t, "d1", bearer(other)); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("別の audience: status=%d", response.StatusCode)
	}
	bound := f.token(t, map[string]any{"cnf": map[string]any{"jkt": newDPoPHolder(t).jkt}})
	if response, _ := f.readDocument(t, "d1", bearer(bound)); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("証明なし: status=%d", response.StatusCode)
	}
	if got := f.approvals.Load(); got != 0 {
		t.Fatalf("手元で拒否した要求が承認の API へ送られた: %d", got)
	}
	if response, body := f.readDocument(t, "d1", bearer(token)); response.StatusCode != http.StatusOK || f.read.Load() != 1 {
		t.Fatalf("許可の対照: status=%d body=%s read=%d", response.StatusCode, body, f.read.Load())
	}
}

// 証明の再利用、未認証の要求、解釈できない要求は上流へ届かない。
//
//spec:covers REQ-MCPGATEWAY-002, REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-005, REQ-OAUTH2-063: DPoP の公開 URL を htu にした検証、証明の再利用、バッチ、古い方法、未認証の 401 と保護リソースのメタデータ
func TestMcpGatewayRejectsWhatItCannotAuthorize(t *testing.T) {
	t.Parallel()
	f := newLocalDecisionFixture(t)
	holder := newDPoPHolder(t)
	token := f.token(t, map[string]any{"cnf": map[string]any{"jkt": holder.jkt}})
	withProof := func(value string) func(*http.Request) {
		return func(request *http.Request) {
			request.Header.Set("Authorization", "DPoP "+token)
			request.Header.Set("DPoP", value)
		}
	}
	first := holder.proof(t, token, "first")
	if response, body := f.readDocument(t, "d1", withProof(first)); response.StatusCode != http.StatusOK || f.read.Load() != 1 {
		t.Fatalf("許可の対照: status=%d body=%s read=%d", response.StatusCode, body, f.read.Load())
	}
	if response, _ := f.readDocument(t, "d1", withProof(first)); response.StatusCode != http.StatusUnauthorized || f.read.Load() != 1 {
		t.Fatalf("証明の再利用: status=%d read=%d", response.StatusCode, f.read.Load())
	}
	if response, _ := f.readDocument(t, "d1", withProof(holder.proof(t, token, "second"))); response.StatusCode != http.StatusOK || f.read.Load() != 2 {
		t.Fatalf("新しい証明の再送: status=%d read=%d", response.StatusCode, f.read.Load())
	}

	response, _ := f.readDocument(t, "d1", nil)
	challenge := response.Header.Get("WWW-Authenticate")
	if response.StatusCode != http.StatusUnauthorized || !strings.Contains(challenge, `resource_metadata="`+localDecisionResource+`.well-known/oauth-protected-resource"`) {
		t.Fatalf("未認証: status=%d challenge=%q", response.StatusCode, challenge)
	}
	got, body := f.send(t, f.gateway, http.MethodGet, "", nil)
	if got.StatusCode != http.StatusMethodNotAllowed || got.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET: status=%d body=%s", got.StatusCode, body)
	}

	batch := `[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_document","arguments":{"document_id":"d1"},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}]`
	if response, _ := f.send(t, f.gateway, http.MethodPost, batch, func(request *http.Request) {
		request.Header.Set("Authorization", "Bearer "+f.token(t, nil))
		request.Header.Set("Mcp-Protocol-Version", mcpProtocolVersion)
		request.Header.Set("Mcp-Method", "tools/call")
		request.Header.Set("Mcp-Name", "read_document")
	}); response.StatusCode != http.StatusBadRequest || f.read.Load() != 2 {
		t.Fatalf("バッチ: status=%d read=%d", response.StatusCode, f.read.Load())
	}
	if got := f.approvals.Load(); got != 0 {
		t.Fatalf("拒否した要求が承認の API へ送られた: %d", got)
	}
}

// 規則の条件は名指したツールの引数を読み、閾値を超える呼び出しは無改修のサーバーで実行されない。
//
//spec:covers REQ-MCPGATEWAY-017, EX-MCPGATEWAY-017-01: 引数の条件で手元で拒否し、承認の API に送らないこと
func TestMcpGatewayAppliesArgumentRule(t *testing.T) {
	t.Parallel()
	f := newLocalDecisionFixture(t)
	token := f.token(t, nil)

	if response, body := f.pay(t, f.gateway, token, 80); response.StatusCode != http.StatusOK || strings.Contains(body, `"isError":true`) || f.paid.Load() != 1 {
		t.Fatalf("閾値以下: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	if response, body := f.pay(t, f.gateway, token, 150); response.StatusCode != http.StatusForbidden || f.paid.Load() != 1 {
		t.Fatalf("閾値超過: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	if f.approvals.Load() != 0 {
		t.Fatal("通常の許可と拒否が承認の API に届いた")
	}
	line := f.audit.lastLine(t)
	if reasons, _ := line["reasons"].([]any); line["outcome"] != "denied" || !slices.Equal(reasons, []any{"gateway_rule_deny"}) {
		t.Fatalf("規則の拒否の監査: %v", line)
	}
	if strings.Contains(f.audit.String(), sendPaymentMemo) {
		t.Fatal("ログに引数がある")
	}
}

// 二つの Gateway はそれぞれ自分の回数を数え、上限を超えた呼び出しは無改修のサーバーで実行されない。
// 拒否は Gateway の監査ログにだけ残る。
//
//spec:covers REQ-MCPGATEWAY-021, EX-MCPGATEWAY-021-01: 許可した呼び出しを配置ごとに数え、超えた呼び出しを上流へ送らないこと
func TestMcpGatewaysCountLimitsSeparately(t *testing.T) {
	t.Parallel()
	f := newLocalDecisionFixture(t)
	second := f.startGateway(t, io.Discard)
	token := f.token(t, nil)

	// 規則の拒否は許可していないので数えない。
	if response, body := f.pay(t, f.gateway, token, 150); response.StatusCode != http.StatusForbidden || f.paid.Load() != 0 {
		t.Fatalf("規則の拒否: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	for i := range int32(2) {
		if response, body := f.pay(t, f.gateway, token, 90); response.StatusCode != http.StatusOK || f.paid.Load() != i+1 {
			t.Fatalf("一つ目の %d 回目: status=%d body=%s paid=%d", i+1, response.StatusCode, body, f.paid.Load())
		}
	}
	response, body := f.pay(t, f.gateway, token, 90)
	if response.StatusCode != http.StatusForbidden || f.paid.Load() != 2 || !strings.Contains(body, `"code":-32000`) || strings.Contains(body, "3600") {
		t.Fatalf("一つ目の三回目: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	line := f.audit.lastLine(t)
	reasons, _ := line["reasons"].([]any)
	by, _ := line["exceeded_limit_by"].([]any)
	if line["outcome"] != "denied" || !slices.Equal(reasons, []any{"limit_exceeded"}) ||
		line["exceeded_limit_window_seconds"] != float64(3600) || !slices.Equal(by, []any{"agent"}) {
		t.Fatalf("監査ログ: %v", line)
	}
	if raw, err := json.Marshal(line); err != nil || strings.Contains(string(raw), `"`+localDecisionAgent+`"`) {
		t.Fatalf("監査ログに単位の値がある: %s", raw)
	}

	if response, body := f.pay(t, second, token, 90); response.StatusCode != http.StatusOK || f.paid.Load() != 3 {
		t.Fatalf("二つ目の Gateway: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
	}
	if f.approvals.Load() != 0 {
		t.Fatal("上限の判定が承認の API に届いた")
	}
}
