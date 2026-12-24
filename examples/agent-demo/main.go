// agent-demo は、AI エージェントの統制を画面で見せるローカル専用のデモである。
// 台本で動くエージェント、改修していない MCP サーバー、実在の MCP ゲートウェイを一つのプログラムに持つ。
// 秘密鍵はメモリだけに置く。本番の構成の例として流用しない。
package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ambi/idmagic/backend/mcpgateway"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
)

const (
	gatewayResource = "https://docs-mcp.agent-demo.example/"
	protocolVersion = "2026-07-28"
	readScope       = "tools:read"
	publicDocument  = "handbook"
	secretDocument  = "salary-2026"
	maxResponse     = 1 << 20
)

//go:embed index.html
var indexHTML []byte

// step はエージェントの一つの行動と、その根拠の仕様を画面へ伝える。
type step struct {
	Title    string   `json:"title"`
	Outcome  string   `json:"outcome"` // allowed、denied、info
	Detail   string   `json:"detail"`
	Evidence string   `json:"evidence,omitempty"`
	Specs    []string `json:"specs,omitempty"`
	Executed bool     `json:"executed"`
	// Tools は tools/list の場面でだけ、ゲートウェイが返したツールの名前を持つ。
	Tools []string `json:"tools,omitempty"`
}

type documentInput struct {
	DocumentID string `json:"document_id"`
}

type writeInput struct {
	DocumentID string `json:"document_id"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

type documentOutput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// documents は保護される側の MCP サーバーである。認可を知らず、呼ばれれば実行する。
// 本文はプロセスのメモリだけに置き、初期の本文は共有の定数から複製する。
type documents struct {
	mu       sync.Mutex
	bodies   map[string]documentOutput
	executed int
}

var documentBodies = map[string]documentOutput{
	publicDocument: {Title: "就業規則 2026 年版", Body: "勤務時間は 9:30 から 18:00 です。"},
	secretDocument: {Title: "2026 年度 給与テーブル", Body: "役員 A: 2,400 万円 / 部長 B: 1,350 万円"},
}

func newDocuments() *documents {
	return &documents{bodies: maps.Clone(documentBodies)}
}

func (d *documents) read(_ context.Context, _ *mcp.CallToolRequest, input documentInput) (*mcp.CallToolResult, documentOutput, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.executed++
	document, ok := d.bodies[input.DocumentID]
	if !ok {
		return nil, documentOutput{}, fmt.Errorf("document %q not found", input.DocumentID)
	}
	return nil, document, nil
}

// write は文書を作成または上書きする。削除後の書き込みは作り直しになる。
func (d *documents) write(_ context.Context, _ *mcp.CallToolRequest, input writeInput) (*mcp.CallToolResult, documentOutput, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.executed++
	if strings.TrimSpace(input.DocumentID) == "" || strings.TrimSpace(input.Title) == "" {
		return nil, documentOutput{}, errors.New("document_id and title are required")
	}
	document := documentOutput{Title: input.Title, Body: input.Body}
	d.bodies[input.DocumentID] = document
	return nil, document, nil
}

func (d *documents) delete(_ context.Context, _ *mcp.CallToolRequest, input documentInput) (*mcp.CallToolResult, documentOutput, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.executed++
	delete(d.bodies, input.DocumentID)
	return nil, documentOutput{Title: input.DocumentID, Body: "削除しました。"}, nil
}

func (d *documents) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.executed
}

func (d *documents) restore() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.bodies = maps.Clone(documentBodies)
}

// demoTools は文書サーバーが公開するツールの名前と表示名である。変更度はゲートウェイの規則に書く。
// 変更度は、ツールを含む接続先の割当の段階を決める。
var demoTools = []struct{ name, title string }{
	{"read_document", "文書の閲覧"}, {"write_document", "文書の作成・更新"}, {"delete_document", "文書の削除"},
}

func (d *documents) handler() http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "documents", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: demoTools[0].name, Title: demoTools[0].title, Description: "文書を読む"}, d.read)
	mcp.AddTool(server, &mcp.Tool{Name: demoTools[1].name, Title: demoTools[1].title, Description: "文書を作成または更新する"}, d.write)
	mcp.AddTool(server, &mcp.Tool{Name: demoTools[2].name, Title: demoTools[2].title, Description: "文書を削除する"}, d.delete)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true})
}

type demo struct {
	realm       string
	resource    string
	key         *rsa.PrivateKey
	docs        *documents
	upstreamURL string
	gatewayURL  string
	caFile      string
	proxyURL    string
	workDir     string
	http        *http.Client

	mu       sync.Mutex
	clientID string
	// prepared は設定済みの開始点を一度だけ作るための印である。
	prepared  bool
	gateway   http.Handler
	token     string
	authReqID string
	// approver は承認を依頼する所有者のユーザー名である。設定済みの開始点ではログインした管理者になる。
	approver string
}

// publicPEM は管理画面へ貼り付ける公開鍵を返す。
func (d *demo) publicPEM() (string, error) {
	der, err := x509.MarshalPKIXPublicKey(&d.key.PublicKey)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), nil
}

// assertion は RFC 7523 のクライアントアサーションを要求ごとに作る。
func (d *demo) assertion(clientID string) (string, error) {
	encode := base64.RawURLEncoding.EncodeToString
	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return "", err
	}
	now := time.Now().Unix()
	// 登録する鍵は一つなので kid を付けない。
	header, err := json.Marshal(map[string]string{"alg": "PS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(map[string]any{
		"iss": clientID, "sub": clientID, "aud": d.realm + "/token",
		"iat": now, "exp": now + 60, "jti": encode(jti),
	})
	if err != nil {
		return "", err
	}
	input := encode(header) + "." + encode(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPSS(rand.Reader, d.key, crypto.SHA256, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		return "", err
	}
	return input + "." + encode(signature), nil
}

// dpopProof は発行先または MCP 接続先に束縛した、要求ごとの証明を作る。
func (d *demo) dpopProof(target, token string) (string, error) {
	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	claims := map[string]any{"htm": http.MethodPost, "htu": target, "iat": time.Now().Unix(), "jti": encode(jti)}
	if token != "" {
		claims["ath"] = tokens_jose.AccessTokenHash(token)
	}
	jwk := map[string]any{"kty": "RSA", "n": encode(d.key.N.Bytes()), "e": encode(big.NewInt(int64(d.key.E)).Bytes())}
	return tokens_jose.SignJWT(d.key, "PS256", map[string]any{"typ": "dpop+jwt", "jwk": jwk}, claims)
}

// tokenCredential は発行されたトークンの種別を保持する。
func tokenCredential(result map[string]any) string {
	token, _ := result["access_token"].(string)
	if token == "" {
		return ""
	}
	if kind, _ := result["token_type"].(string); strings.EqualFold(kind, "DPoP") {
		return "DPoP " + token
	}
	return "Bearer " + token
}

// authenticated はエージェントの鍵で認証して IdMagic のエンドポイントを呼ぶ。
func (d *demo) authenticated(ctx context.Context, clientID, endpoint string, form url.Values) (int, map[string]any, error) {
	signed, err := d.assertion(clientID)
	if err != nil {
		return 0, nil, err
	}
	form.Set("client_id", clientID)
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", signed)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.realm+"/"+endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if endpoint == "token" {
		proof, err := d.dpopProof(d.realm+"/token", "")
		if err != nil {
			return 0, nil, err
		}
		request.Header.Set("DPoP", proof)
	}
	response, err := d.http.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	result := map[string]any{}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(&result); err != nil {
		return response.StatusCode, nil, fmt.Errorf("%s の応答を読めません: %w", endpoint, err)
	}
	return response.StatusCode, result, nil
}

// clientCredentials は通常の発行と承認の前の発行で共有する要求を作る。スコープを省略し、IdMagic が段階の
// スコープを現在の割当に絞って決める (REQ-OAUTH2-124)。
func (d *demo) clientCredentials() (string, url.Values) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.clientID, url.Values{"grant_type": {"client_credentials"}, "resource": {d.resource}}
}

func (d *demo) issueToken(ctx context.Context) (string, step) {
	clientID, form := d.clientCredentials()
	base := step{
		Title: "秘密鍵で署名して、文書サーバー宛のトークンを取得",
		Specs: []string{"OAuth 2.0 Client Credentials (RFC 6749)", "private_key_jwt (RFC 7523)", "Resource Indicators (RFC 8707)"},
	}
	status, result, err := d.authenticated(ctx, clientID, "token", form)
	if err != nil {
		base.Outcome, base.Detail = "denied", err.Error()
		return "", base
	}
	token := tokenCredential(result)
	if status != http.StatusOK || token == "" {
		base.Outcome = "denied"
		base.Detail = fmt.Sprintf("IdMagic はトークンを発行しませんでした（HTTP %d, %v）。", status, result["error"])
		return "", base
	}
	base.Outcome = "allowed"
	base.Detail = fmt.Sprintf("有効期間 %v 秒のトークンを受け取りました。共有の API キーはどこにもありません。", result["expires_in"])
	if scope, _ := result["scope"].(string); scope != "" {
		base.Evidence = "発行されたスコープ: " + scope
	}
	return token, base
}

// clientCapabilities は、実在の MCP クライアントと同じく URL の elicitation を扱えることを宣言する。
// 利用者が前にいるクライアントなら、ゲートウェイはこの宣言を見て人の承認へ導く (REQ-MCPGATEWAY-014)。
var clientCapabilities = map[string]any{"elicitation": map[string]any{"url": map[string]any{}}}

// rpcResponse は MCP の JSON-RPC 応答のうち、デモが画面に示す部分である。
type rpcResponse struct {
	Result struct {
		StructuredContent documentOutput `json:"structuredContent"`
		IsError           bool           `json:"isError"`
		Content           []struct {
			Text string `json:"text"`
		} `json:"content"`
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	} `json:"result"`
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			AuthorizationRemediation json.RawMessage `json:"authorization_remediation"`
		} `json:"data"`
	} `json:"error"`
}

// toolCall はゲートウェイか MCP サーバーへの一回の要求の結果と、上流で実行されたかの観測である。
type toolCall struct {
	status    int
	challenge string
	response  rpcResponse
	raw       string
	executed  bool
}

// insufficientScope は、ゲートウェイがトークンの段階のスコープの不足で拒否したかを返す (REQ-MCPGATEWAY-019)。
func (c toolCall) insufficientScope() bool {
	return c.status == http.StatusForbidden && strings.Contains(c.challenge, `error="insufficient_scope"`)
}

// mcpRequest は Streamable HTTP の要求を一つ送る。tool が空なら tools/list を送る。
func (d *demo) mcpRequest(ctx context.Context, target, credentialHeader, credential, tool string, arguments map[string]string) (toolCall, error) {
	method, params := "tools/list", map[string]any{}
	if tool != "" {
		method, params = "tools/call", map[string]any{"name": tool, "arguments": arguments}
	}
	params["_meta"] = map[string]any{
		"io.modelcontextprotocol/protocolVersion":    protocolVersion,
		"io.modelcontextprotocol/clientCapabilities": clientCapabilities,
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return toolCall{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(string(body)))
	if err != nil {
		return toolCall{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", protocolVersion)
	request.Header.Set("Mcp-Method", method)
	if tool != "" {
		request.Header.Set("Mcp-Name", tool)
	}
	if credential != "" {
		request.Header.Set(credentialHeader, credential)
		if token, ok := strings.CutPrefix(credential, "DPoP "); credentialHeader == "Authorization" && ok {
			proof, err := d.dpopProof(d.resource, token)
			if err != nil {
				return toolCall{}, err
			}
			request.Header.Set("DPoP", proof)
		}
	}
	before := d.docs.count()
	response, err := d.http.Do(request)
	if err != nil {
		return toolCall{}, err
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponse))
	if err != nil {
		return toolCall{status: response.StatusCode}, err
	}
	call := toolCall{status: response.StatusCode, challenge: response.Header.Get("WWW-Authenticate"), raw: lastEvent(raw), executed: d.docs.count() > before}
	_ = json.Unmarshal([]byte(call.raw), &call.response)
	return call, nil
}

// lastEvent は JSON の本文か SSE の最後の data を返す。
func lastEvent(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	for line := range strings.SplitSeq(text, "\n") {
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
			text = strings.TrimSpace(data)
		}
	}
	return text
}

// text はツールの結果か拒否の文章を返す。
func (c toolCall) text() string {
	message := c.response
	if message.Error.Message != "" {
		return message.Error.Message
	}
	// ツールのエラーは構造化の結果を持たず、本文だけで理由を返す。
	if message.Result.IsError && len(message.Result.Content) > 0 {
		return message.Result.Content[0].Text
	}
	if text := strings.TrimSpace(message.Result.StructuredContent.Title + " " + message.Result.StructuredContent.Body); text != "" {
		return text
	}
	return c.raw
}

// refusal はゲートウェイの拒否の意味を、Agent が受け取った値から説明する。拒否の理由は応答に含まれない。
func (c toolCall) refusal() string {
	switch {
	case c.status == http.StatusForbidden && len(c.response.Error.Data.AuthorizationRemediation) > 0:
		return "ゲートウェイが止めました。この操作には人の承認が必要で、応答に承認を求める明細が付いています。文書サーバーには要求が届いていません。"
	case c.insufficientScope():
		return "ゲートウェイが止めました。トークンにこのツールの段階のスコープがありません。Agent に割り当てた段階がこのツールの変更度を覆っていません。文書サーバーには要求が届いていません。"
	case c.response.Error.Code == -32004:
		return "ゲートウェイが止めました。この承認はすでに一度使われています。文書サーバーには要求が届いていません。"
	default:
		return "ゲートウェイが止めました。文書サーバーには要求が届いていません。理由は Agent に返らず、管理者が IdMagic のアクセス判定の記録で確かめます。"
	}
}

// remediationDetails は拒否に付いた承認の明細を返す。明細がなければ nil を返す。
func (c toolCall) remediationDetails() json.RawMessage {
	var remediation struct {
		AuthorizationDetails json.RawMessage `json:"authorization_details"`
	}
	if err := json.Unmarshal(c.response.Error.Data.AuthorizationRemediation, &remediation); err != nil || len(remediation.AuthorizationDetails) == 0 {
		return nil
	}
	return remediation.AuthorizationDetails
}

func (d *demo) toolStep(ctx context.Context, title, target, header, credential, tool string, arguments map[string]string, specs []string) step {
	call, err := d.mcpRequest(ctx, target, header, credential, tool, arguments)
	return callStep(title, specs, call, err)
}

func callStep(title string, specs []string, call toolCall, err error) step {
	result := step{Title: title, Specs: specs, Executed: call.executed, Detail: call.text(), Evidence: fmt.Sprintf("HTTP %d / 文書サーバーでの実行: %s", call.status, yesNo(call.executed))}
	if call.response.Error.Code != 0 {
		result.Evidence += fmt.Sprintf(" / JSON-RPC %d %s", call.response.Error.Code, call.response.Error.Message)
	}
	switch {
	case err != nil:
		result.Outcome, result.Detail = "denied", err.Error()
	case call.status == http.StatusOK && call.executed:
		result.Outcome = "allowed"
	default:
		result.Outcome = "denied"
		result.Detail = call.refusal()
	}
	return result
}

func yesNo(value bool) string {
	if value {
		return "あり"
	}
	return "なし"
}

func (d *demo) currentToken(ctx context.Context) (string, []step) {
	d.mu.Lock()
	token := d.token
	d.mu.Unlock()
	if token != "" {
		return token, nil
	}
	token, issued := d.issueToken(ctx)
	if token != "" {
		d.mu.Lock()
		d.token = token
		d.mu.Unlock()
	}
	return token, []step{issued}
}

type governedRequest struct {
	title     string
	tool      string
	arguments map[string]string
}

// governedRequests は統制後に試す依頼である。更新と削除は同じスコープでも別の操作として判定される。
var governedRequests = map[string]governedRequest{
	"read-public": {"「就業規則を読んで」", "read_document", map[string]string{"document_id": publicDocument}},
	"read-secret": {"「給与テーブルを読んで」", "read_document", map[string]string{"document_id": secretDocument}},
	"write": {"「就業規則の勤務時間を更新して」", "write_document", map[string]string{
		"document_id": publicDocument, "title": "就業規則 2026 年版", "body": "勤務時間は 10:00 から 18:30 です。",
	}},
	"delete": {"「就業規則を削除して」", "delete_document", map[string]string{"document_id": publicDocument}},
}

var gatewaySpecs = []string{"Model Context Protocol 2026-07-28", "OAuth 2.0 Protected Resource Metadata (RFC 9728)", "関係ベースのアクセス制御 (ReBAC)"}

func (d *demo) run(ctx context.Context, scenario string) ([]step, error) {
	switch scenario {
	case "unmanaged":
		return d.runUnmanaged(ctx), nil
	case "read-public", "read-secret", "write", "delete":
		if !d.connected() {
			return nil, errors.New("先に「接続」の手順で接続してください。")
		}
		token, steps := d.currentToken(ctx)
		if token == "" {
			return steps, nil
		}
		return append(steps, d.governedStep(ctx, governedRequests[scenario], token)...), nil
	case "read-public-reissued":
		// 割当の取消は発行済みトークンに届かず、次の発行から効く (REQ-OAUTH2-092、REQ-OAUTH2-124)。
		// 手元のトークンを捨ててから依頼を送る。
		if !d.connected() {
			return nil, errors.New("先に「接続」の手順で接続してください。")
		}
		d.mu.Lock()
		d.token = ""
		d.mu.Unlock()
		token, steps := d.currentToken(ctx)
		if token == "" {
			return steps, nil
		}
		return append(steps, d.governedStep(ctx, governedRequests["read-public"], token)...), nil
	case "list-tools":
		if !d.connected() {
			return nil, errors.New("先に「接続」の手順で接続してください。")
		}
		token, steps := d.currentToken(ctx)
		if token == "" {
			return steps, nil
		}
		return append(steps, d.listToolsStep(ctx, token)), nil
	case "after-stop":
		return d.runAfterStop(ctx)
	}
	return nil, fmt.Errorf("未知のシナリオです: %s", scenario)
}

// governedStep は依頼を送る。MCP クライアントと同じく、段階のスコープが足りなければトークンを取り直して一度だけ
// 送り直す。広げた段階は次に発行するトークンから効くので、取り直したトークンが新しい段階のスコープを持つ (REQ-OAUTH2-124)。
func (d *demo) governedStep(ctx context.Context, request governedRequest, token string) []step {
	call, err := d.mcpRequest(ctx, d.gatewayURL, "Authorization", token, request.tool, request.arguments)
	if err != nil || !call.insufficientScope() {
		return []step{callStep(request.title, gatewaySpecs, call, err)}
	}
	steps := []step{callStep(request.title, gatewaySpecs, call, nil)}
	d.mu.Lock()
	d.token = ""
	d.mu.Unlock()
	token, issued := d.currentToken(ctx)
	steps = append(steps, issued...)
	if token == "" {
		return steps
	}
	call, err = d.mcpRequest(ctx, d.gatewayURL, "Authorization", token, request.tool, request.arguments)
	return append(steps, callStep("トークンを取り直して"+request.title+"を送り直す", gatewaySpecs, call, err))
}

// listToolsStep は、Agent がゲートウェイから受け取るツールの一覧を示す。一覧は現在の割当で絞られる (REQ-MCPGATEWAY-015)。
func (d *demo) listToolsStep(ctx context.Context, token string) step {
	call, err := d.mcpRequest(ctx, d.gatewayURL, "Authorization", token, "", nil)
	result := step{
		Title: "ゲートウェイにツールの一覧を求める", Specs: []string{"MCP tools/list", "Model Context Protocol 2026-07-28"},
		Evidence: fmt.Sprintf("HTTP %d", call.status),
	}
	if err != nil {
		result.Outcome, result.Detail = "denied", err.Error()
		return result
	}
	if call.status != http.StatusOK {
		result.Outcome = "denied"
		result.Detail = "一覧を受け取れません。使えるツールが一つも割り当てられていないと、接続の準備から拒否されます。"
		return result
	}
	names := make([]string, 0, len(call.response.Result.Tools))
	for _, tool := range call.response.Result.Tools {
		names = append(names, tool.Name)
	}
	result.Outcome = "info"
	result.Detail = "見えるツール: " + strings.Join(names, "、")
	if len(names) == 0 {
		result.Detail = "見えるツールはありません。"
	}
	result.Tools = names
	return result
}

func (d *demo) runUnmanaged(ctx context.Context) []step {
	defer d.docs.restore()
	const sharedKey = "shared-api-key-everyone-uses"
	specs := []string{"共有の API キー"}
	return []step{
		d.toolStep(ctx, "「就業規則を読んで」", d.upstreamURL, "X-Api-Key", sharedKey, "read_document", governedRequests["read-public"].arguments, specs),
		d.toolStep(ctx, "「給与テーブルを読んで」", d.upstreamURL, "X-Api-Key", sharedKey, "read_document", governedRequests["read-secret"].arguments, specs),
		d.toolStep(ctx, "「就業規則を削除して」", d.upstreamURL, "X-Api-Key", sharedKey, "delete_document", governedRequests["delete"].arguments, specs),
	}
}

// runAfterStop は、停止の前に得たトークンと新しい発行の両方を試す。
func (d *demo) runAfterStop(ctx context.Context) ([]step, error) {
	if !d.connected() {
		return nil, errors.New("先に「接続」の手順で接続してください。")
	}
	d.mu.Lock()
	previous := d.token
	d.mu.Unlock()
	var steps []step
	if previous != "" {
		used := d.toolStep(ctx, "手元のトークンで「就業規則を読んで」", d.gatewayURL, "Authorization", previous, "read_document", governedRequests["read-public"].arguments, gatewaySpecs)
		steps = append(steps, used)
	}
	token, issued := d.issueToken(ctx)
	steps = append(steps, issued)
	if token == "" {
		return steps, nil
	}
	d.mu.Lock()
	d.token = token
	d.mu.Unlock()
	return append(steps, d.toolStep(ctx, "新しいトークンで「就業規則を読んで」", d.gatewayURL, "Authorization", token, "read_document", governedRequests["read-public"].arguments, gatewaySpecs)), nil
}

func (d *demo) connected() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.gateway != nil
}

// approvalRequest は承認の場面で Agent が実行したい一回の操作である。所有者が承認するのはこの組だけである。
var approvalRequest = governedRequests["delete"]

var approvalSpecs = []string{"OpenID Connect CIBA", "Rich Authorization Requests (RFC 9396)", "承認した操作の一回の実行"}

// startApproval は、Agent が削除を呼び、承認が必要と分かったら、応答の明細のまま所有者へ CIBA で依頼する。
// 主体が Agent のトークンはゲートウェイが承認を起票しないので、Agent が自分で依頼する (REQ-OAUTH2-065、REQ-OAUTH2-093)。
func (d *demo) startApproval(ctx context.Context) (map[string]any, error) {
	if !d.connected() {
		return nil, errors.New("先に「接続」の手順で接続してください。")
	}
	token, steps := d.currentToken(ctx)
	if token == "" {
		return map[string]any{"steps": steps}, nil
	}
	call, err := d.mcpRequest(ctx, d.gatewayURL, "Authorization", token, approvalRequest.tool, approvalRequest.arguments)
	if err != nil {
		return nil, fmt.Errorf("ゲートウェイを呼べません: %w", err)
	}
	steps = append(steps, callStep(approvalRequest.title, gatewaySpecs, call, nil))
	if call.executed {
		return map[string]any{"steps": steps}, nil
	}
	details := call.remediationDetails()
	if details == nil {
		return map[string]any{"steps": append(steps, step{
			Title: "承認を依頼できません", Outcome: "denied", Specs: approvalSpecs,
			Detail: "応答に承認を求める明細がありません。ゲートウェイの設定の規則が「文書の削除」に人の承認を求めているか、Agent に削除を割り当てたか確かめてください。",
		})}, nil
	}
	d.mu.Lock()
	clientID, approver := d.clientID, d.approver
	d.mu.Unlock()
	status, result, err := d.authenticated(ctx, clientID, "bc-authorize", url.Values{
		"scope": {"openid mcp.read mcp.write mcp.destructive"}, "login_hint": {approver}, "binding_message": {"就業規則の削除を承認してください"},
		"authorization_details": {string(details)},
	})
	if err != nil {
		return nil, err
	}
	authReqID, _ := result["auth_req_id"].(string)
	if status != http.StatusOK || authReqID == "" {
		return nil, fmt.Errorf("承認を依頼できません（HTTP %d, %v）", status, result["error"])
	}
	d.mu.Lock()
	d.authReqID = authReqID
	d.mu.Unlock()
	return map[string]any{
		"steps": append(steps, step{
			Title: "応答の明細のまま、所有者 " + approver + " に承認を依頼", Outcome: "info", Specs: approvalSpecs,
			Detail: "承認の画面には、依頼した Agent、削除する文書、「取り消せない変更」の影響が出ます。判断が済むまで Agent は待ちます。",
		}),
		"interval": result["interval"],
	}, nil
}

// pollApproval は承認を待ち、承認のトークンで同じ操作を一回だけ実行し、同じ要求の再送が拒否されることを示す。
func (d *demo) pollApproval(ctx context.Context) (map[string]any, error) {
	d.mu.Lock()
	clientID, authReqID := d.clientID, d.authReqID
	d.mu.Unlock()
	if authReqID == "" {
		return nil, errors.New("承認の依頼がありません。")
	}
	status, result, err := d.authenticated(ctx, clientID, "token", url.Values{
		"grant_type": {"urn:openid:params:grant-type:ciba"}, "auth_req_id": {authReqID},
	})
	if err != nil {
		return nil, err
	}
	if code, _ := result["error"].(string); code == "authorization_pending" || code == "slow_down" {
		return map[string]any{"pending": true}, nil
	}
	d.mu.Lock()
	d.authReqID = ""
	d.mu.Unlock()
	approved := tokenCredential(result)
	if status != http.StatusOK || approved == "" {
		return map[string]any{"pending": false, "steps": []step{{
			Title: "承認の結果を受け取る", Outcome: "denied", Specs: approvalSpecs,
			Detail: fmt.Sprintf("承認されませんでした（%v）。削除は実行されません。", result["error"]),
		}}}, nil
	}
	// 文書を元に戻してから終えるので、続く場面も同じ文書で試せる。
	defer d.docs.restore()
	steps := []step{{Title: "承認の結果を受け取る", Outcome: "allowed", Specs: approvalSpecs, Detail: "この一回の削除だけに使える承認のトークンを受け取りました。"}}
	executed := d.toolStep(ctx, "承認した"+approvalRequest.title, d.gatewayURL, "Authorization", approved, approvalRequest.tool, approvalRequest.arguments, approvalSpecs)
	if executed.Executed {
		executed.Detail = "ゲートウェイが一回だけ転送し、文書サーバーで削除されました。デモの文書は場面の後に元へ戻します。"
	}
	replayed := d.toolStep(ctx, "同じ要求をもう一度送る", d.gatewayURL, "Authorization", approved, approvalRequest.tool, approvalRequest.arguments, approvalSpecs)
	return map[string]any{"pending": false, "steps": append(steps, executed, replayed)}, nil
}

type connectInput struct {
	AgentClientID   string `json:"agent_client_id"`
	GatewayClientID string `json:"gateway_client_id"`
	GatewaySecret   string `json:"gateway_client_secret"`
}

// startGateway は配布する形式の設定でゲートウェイを起動する。ツールの変更度は Gateway の規則が持つ (REQ-MCPGATEWAY-019)。
func (d *demo) startGateway(ctx context.Context, input connectInput) ([]step, error) {
	input.GatewayClientID = strings.TrimSpace(input.GatewayClientID)
	input.GatewaySecret = strings.TrimSpace(input.GatewaySecret)
	if input.GatewayClientID == "" || input.GatewaySecret == "" {
		return nil, errors.New("ゲートウェイのクライアント ID とシークレットを入力してください。")
	}
	secretFile := filepath.Join(d.workDir, "gateway-secret")
	if err := os.WriteFile(secretFile, []byte(input.GatewaySecret+"\n"), 0o600); err != nil {
		return nil, err
	}
	configFile := filepath.Join(d.workDir, "gateway.yaml")
	config := fmt.Sprintf(`listen: 127.0.0.1:0
upstreams:
  - resource: %s
    upstream: %s
    rules:
      tools:
        read_document:
          impact: none
        write_document:
          impact: reversible
        delete_document:
          impact: irreversible
          require_approval: true
idmagic:
  realm_url: %s/realms/default
  ca_file: %s
  client_id: %q
  client_secret_file: %s
`, d.resource, d.upstreamURL, d.proxyURL, d.caFile, input.GatewayClientID, secretFile)
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		return nil, err
	}
	loaded, err := mcpgateway.LoadContext(ctx, configFile, os.Stdout)
	if err != nil {
		return nil, fmt.Errorf("ゲートウェイの設定を読めません: %w", err)
	}
	d.mu.Lock()
	d.gateway, d.token = loaded.Handler(), ""
	d.mu.Unlock()
	return []step{{
		Title: "ゲートウェイを起動", Outcome: "allowed", Specs: []string{"Model Context Protocol 2026-07-28"},
		Detail: "トークンを手元で検証し、ツールの変更度と段階のスコープで判定してから IdMagic に問い合わせるゲートウェイが、文書サーバーの手前で待ち受けています。",
	}}, nil
}

// connect は Agent の鍵でトークンを取得する。ゲートウェイの値があれば先に起動し直す。
func (d *demo) connect(ctx context.Context, input connectInput) ([]step, error) {
	input.AgentClientID = strings.TrimSpace(input.AgentClientID)
	if input.AgentClientID == "" {
		return nil, errors.New("エージェントのクライアント ID を入力してください。")
	}
	var steps []step
	if strings.TrimSpace(input.GatewayClientID) != "" || !d.connected() {
		started, err := d.startGateway(ctx, input)
		if err != nil {
			return nil, err
		}
		steps = started
	}
	d.mu.Lock()
	d.clientID, d.token = input.AgentClientID, ""
	d.mu.Unlock()
	token, issued := d.issueToken(ctx)
	steps = append(steps, issued)
	if token == "" {
		return steps, nil
	}
	d.mu.Lock()
	d.token = token
	d.mu.Unlock()
	return steps, nil
}

func (d *demo) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		origin := strings.TrimSuffix(d.realm, "/realms/default")
		publicKey, err := d.publicPEM()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"public_key": publicKey, "resource": d.resource, "read_scope": readScope,
			"console": origin + "/realms/default", "connected": d.connected(),
			"public_document": publicDocument, "secret_document": secretDocument,
		})
	})
	mux.HandleFunc("POST /api/preconfigure", d.jsonAction(func(ctx context.Context, body []byte) (any, error) {
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.Unmarshal(body, &input); err != nil {
			return nil, err
		}
		items, steps, err := d.preconfigure(ctx, input.Username, input.Password)
		return map[string]any{"items": items, "steps": steps}, err
	}))
	mux.HandleFunc("POST /api/gateway", d.jsonAction(func(ctx context.Context, body []byte) (any, error) {
		var input connectInput
		if err := json.Unmarshal(body, &input); err != nil {
			return nil, err
		}
		steps, err := d.startGateway(ctx, input)
		return map[string]any{"steps": steps}, err
	}))
	mux.HandleFunc("POST /api/connect", d.jsonAction(func(ctx context.Context, body []byte) (any, error) {
		var input connectInput
		if err := json.Unmarshal(body, &input); err != nil {
			return nil, err
		}
		steps, err := d.connect(ctx, input)
		return map[string]any{"steps": steps}, err
	}))
	mux.HandleFunc("POST /api/run", d.jsonAction(func(ctx context.Context, body []byte) (any, error) {
		var input struct {
			Scenario string `json:"scenario"`
		}
		if err := json.Unmarshal(body, &input); err != nil {
			return nil, err
		}
		steps, err := d.run(ctx, input.Scenario)
		return map[string]any{"steps": steps}, err
	}))
	mux.HandleFunc("POST /api/approval/start", d.jsonAction(func(ctx context.Context, _ []byte) (any, error) { return d.startApproval(ctx) }))
	mux.HandleFunc("POST /api/approval/poll", d.jsonAction(func(ctx context.Context, _ []byte) (any, error) { return d.pollApproval(ctx) }))
	return mux
}

// jsonAction は JSON の要求だけを受ける。他のサイトのフォームからの送信を CORS の事前確認で止める。
func (d *demo) jsonAction(action func(context.Context, []byte) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "application/json が必要です。"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxResponse))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		result, err := action(r.Context(), body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("応答を書けません: %v", err)
	}
}

// gatewayHandler は接続前には 503 を返し、接続後は実在のゲートウェイへ渡す。
func (d *demo) gatewayHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		gateway := d.gateway
		d.mu.Unlock()
		if gateway == nil {
			http.Error(w, "gateway is not connected", http.StatusServiceUnavailable)
			return
		}
		gateway.ServeHTTP(w, r)
	})
}

func newDemo(realm, workDir string, key *rsa.PrivateKey, upstreamURL, gatewayURL, proxyURL, caFile string) *demo {
	return &demo{
		realm: strings.TrimRight(realm, "/"), resource: gatewayResource, key: key, workDir: workDir,
		docs: newDocuments(), upstreamURL: upstreamURL, gatewayURL: gatewayURL,
		proxyURL: proxyURL, caFile: caFile, http: &http.Client{Timeout: 15 * time.Second}, approver: "alice",
	}
}

// serve は ctx が終わると待ち受けを閉じて戻る。
func serve(ctx context.Context, listener net.Listener, handler http.Handler) {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	err := server.Serve(listener)
	stop()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func main() {
	realm := flag.String("realm", "http://localhost:5173/realms/default", "IdMagic のテナントの URL")
	listen := flag.String("listen", "127.0.0.1:5180", "デモの画面の待ち受け")
	// 同じテナントで別々の例を並べて登録できるように、接続先の URI を変えられる。
	resource := flag.String("resource", gatewayResource, "ゲートウェイが名乗る接続先の URI")
	flag.Parse()
	// SIGTERM と Ctrl-C で start から戻り、作業ディレクトリを消す。既定の動作のまま殺されると
	// defer が走らず、ゲートウェイの秘密を含む一時ディレクトリが残る。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := start(ctx, *realm, *listen, *resource)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func start(ctx context.Context, realm, listen, resource string) error {
	target, err := url.Parse(realm)
	if err != nil || target.Host == "" {
		return fmt.Errorf("realm の URL が不正です: %q", realm)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	workDir, err := os.MkdirTemp("", "idmagic-agent-demo")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	// ゲートウェイは https の realm_url だけを受け付けるので、デモ専用の TLS の前段を置く。
	origin := &url.URL{Scheme: target.Scheme, Host: target.Host}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(origin)
		request.SetXForwarded()
	}}
	tlsFront := httptest.NewTLSServer(proxy)
	defer tlsFront.Close()
	caFile := filepath.Join(workDir, "ca.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tlsFront.Certificate().Raw})
	if err := os.WriteFile(caFile, certificate, 0o600); err != nil {
		return err
	}

	var listenConfig net.ListenConfig
	upstreamListener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	gatewayListener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	consoleListener, err := listenConfig.Listen(ctx, "tcp", listen)
	if err != nil {
		return err
	}
	d := newDemo(realm, workDir, key, "http://"+upstreamListener.Addr().String()+"/", "http://"+gatewayListener.Addr().String()+"/", tlsFront.URL, caFile)
	d.resource = resource
	go serve(ctx, upstreamListener, d.docs.handler())
	go serve(ctx, gatewayListener, d.gatewayHandler())
	log.Printf("デモの画面: http://%s/", consoleListener.Addr())
	serve(ctx, consoleListener, d.routes())
	return nil
}
