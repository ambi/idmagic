package cli_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/mcpgateway"
	"github.com/ambi/idmagic/backend/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	"github.com/go-jose/go-jose/v4"
)

const (
	externalAPIOrigin    = "https://api.upstream.example"
	externalTokenURL     = "https://idp.upstream.example/token"
	externalAuthorizeURL = "https://idp.upstream.example/authorize"
	externalRevokeURL    = "https://idp.upstream.example/revoke"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// externalService は外部サービスの認可サーバーと API を演じる。回転した更新トークンの再送を拒否する。
type externalService struct {
	mu           sync.Mutex
	refreshes    int
	apiAuth      []string
	refreshToken string
	accessToken  string
	expiresIn    int
	// refreshDelay は更新の応答を遅らせ、並行した要求を更新に重ねる。
	refreshDelay time.Duration
}

func (u *externalService) RoundTrip(request *http.Request) (*http.Response, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	recorder := httptest.NewRecorder()
	switch request.URL.String() {
	case externalTokenURL:
		u.token(recorder, request)
	case externalRevokeURL:
	default:
		u.apiAuth = append(u.apiAuth, request.Header.Get("Authorization"))
		recorder.Header().Set("Set-Cookie", "upstream=1")
		recorder.Header().Set("Content-Type", "application/json")
		_, _ = recorder.WriteString(`{"ok":true}`)
	}
	return recorder.Result(), nil
}

func (u *externalService) token(w http.ResponseWriter, request *http.Request) {
	_ = request.ParseForm()
	w.Header().Set("Content-Type", "application/json")
	if request.PostForm.Get("grant_type") == "authorization_code" {
		u.accessToken, u.refreshToken = "upstream-access-1", "upstream-refresh-1"
	} else {
		if request.PostForm.Get("refresh_token") != u.refreshToken {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		u.refreshes++
		time.Sleep(u.refreshDelay)
		u.accessToken, u.refreshToken = "upstream-access-refreshed", "upstream-refresh-rotated"
	}
	_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","refresh_token":%q,"expires_in":%d,"scope":"read"}`,
		u.accessToken, u.refreshToken, u.expiresIn)
}

//spec:covers REQ-UPSTREAMOAUTH-018, REQ-UPSTREAMOAUTH-016, REQ-UPSTREAMOAUTH-012, REQ-UPSTREAMOAUTH-017: 正式な設定で起動した二台の Gateway で、本人の連携、更新の排他、別人の拒否、永久削除を確認する。
func TestSelfHostedUpstreamOAuthConnection(t *testing.T) {
	testSelfHostedUpstreamOAuthConnection(t, false)
}

//spec:covers REQ-MCPGATEWAY-023, REQ-MCPGATEWAY-024: 正式な設定と接続操作を通し、選択した REST 操作を本人の接続と段階、規則、回数で制限する。
func TestSelfHostedRESTUpstreamOAuthConnection(t *testing.T) {
	testSelfHostedUpstreamOAuthConnection(t, true)
}

func testSelfHostedUpstreamOAuthConnection(t *testing.T, rest bool) {
	t.Helper()
	const issuer = "https://idp.example/realms/default"
	const public = "https://gateway.example"
	const resource = public + "/mcp"
	const alice = "11111111-1111-4111-8111-111111111111"
	const bob = "22222222-2222-4222-8222-222222222222"
	const connector = "33333333-3333-4333-8333-333333333333"
	pool := pgtest.Require(t)
	schemaName := "gateway_connections"
	if rest {
		schemaName = "gateway_rest_connections"
	}
	schema, err := os.ReadFile("../../../upstreamoauth/selfhost/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err = tx.Exec(t.Context(), "CREATE SCHEMA "+schemaName+"; SET LOCAL search_path TO "+schemaName); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(t.Context(), string(schema)); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(pool.Config().ConnConfig.ConnString())
	if err != nil {
		t.Fatal(err)
	}
	query := dsn.Query()
	query.Set("search_path", schemaName)
	dsn.RawQuery = query.Encode()
	dir := t.TempDir()
	write := func(name string, contents []byte) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	keyset, err := envelope_cleartext.GenerateKeysetJSON()
	if err != nil {
		t.Fatal(err)
	}
	config := write("gateway.yaml", []byte(fmt.Sprintf(`listen: 127.0.0.1:0
idmagic:
  realm_url: %s
upstreams:
  - resource: %s
    upstream: %s/mcp
    connector_id: %s
    rules:
      tools:
        read_document: {impact: none}
upstream_oauth:
  public_url: %s
  database_url_file: %s
  keyset_file: %s
  login_client_id: browser
  login_client_secret_file: %s
  connectors:
    - id: %s
      name: Example
      authorization_endpoint: %s
      token_endpoint: %s
      revocation_endpoint: %s
      client_id: external
      client_secret_file: %s
      allowed_scopes: [read]
      rules:
        - {id: mcp, method: POST, origin: %s, path_prefix: /mcp, required_scopes: [read]}
`, issuer, resource, externalAPIOrigin, connector, public, write("database", []byte(dsn.String())), write("keyset", keyset), write("login-secret", []byte("browser-secret")), connector, externalAuthorizeURL, externalTokenURL, externalRevokeURL, write("external-secret", []byte("external-secret")), externalAPIOrigin)))
	if rest {
		content, err := os.ReadFile(config)
		if err != nil {
			t.Fatal(err)
		}
		settings := `    rest:
      openapi: '{"openapi":"3.1.0","paths":{"/document":{"get":{"operationId":"read"},"delete":{"operationId":"delete"}},"/private":{"get":{"operationId":"unpublished"}}}}'
      tools:
        - {operation_id: read, name: read_document, description: 文書を読む}
        - {operation_id: delete, name: delete_document, description: 文書を削除する}
        - {operation_id: read, name: blocked_document, description: 拒否する操作}
        - {operation_id: read, name: limited_document, description: 回数を制限する操作}
`
		text := strings.Replace(string(content), "upstream_oauth:", settings+"upstream_oauth:", 1)
		text = strings.Replace(text, "method: POST", "method: GET", 1)
		text = strings.Replace(text, "        read_document: {impact: none}", `        read_document: {impact: none}
        delete_document: {impact: irreversible}
        blocked_document: {impact: none, deny_when: 'true'}
        limited_document: {impact: none, limits: [{max_requests: 1, window_seconds: 3600}]}`, 1)
		config = write("rest-gateway.yaml", []byte(text))
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(algorithm, typ string, claims map[string]any) string {
		t.Helper()
		token, err := tokens_jose.SignJWT(key, algorithm, map[string]any{"kid": "key", "typ": typ}, claims)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	var nonce string
	idmagic := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.URL.Path {
		case "/realms/default/.well-known/openid-configuration":
			if err := json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "jwks_uri": issuer + "/jwks"}); err != nil {
				t.Fatal(err)
			}
		case "/realms/default/jwks":
			if err := json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "key", Use: "sig"}}}); err != nil {
				t.Fatal(err)
			}
		case "/realms/default/token":
			if err := json.NewEncoder(w).Encode(map[string]any{"id_token": sign("RS256", "JWT", map[string]any{"iss": issuer, "aud": "browser", "sub": alice, "nonce": nonce, "token_use": "id_token", "exp": time.Now().Add(time.Minute).Unix()})}); err != nil {
				t.Fatal(err)
			}
		default:
			w.WriteHeader(404)
		}
		return w.Result(), nil
	})
	upstream := &externalService{expiresIn: 1}
	var transport http.RoundTripper = upstream
	if rest {
		transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == strings.TrimPrefix(externalAPIOrigin, "https://") && (r.Method != http.MethodGet || r.URL.Path != "/mcp/document" || r.Header.Get("Cookie") != "") {
				t.Errorf("unexpected REST request: %s %s", r.Method, r.URL)
			}
			return upstream.RoundTrip(r)
		})
	}
	open := func() *mcpgateway.Server {
		t.Helper()
		s, err := mcpgateway.Load(config, io.Discard, mcpgateway.WithIdMagicTransport(idmagic), mcpgateway.WithUpstreamTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	first, second := open(), open()
	request := func(s *mcpgateway.Server, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, public+path, strings.NewReader(body))
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		r.Header.Set("Origin", public)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	login := request(first, "GET", "/connections/login", "")
	location, err := url.Parse(login.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	nonce = location.Query().Get("nonce")
	if login.Code != 303 || nonce == "" {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	callback := request(second, "GET", "/connections/login/callback?"+url.Values{"code": {"login"}, "state": {location.Query().Get("state")}}.Encode(), "", login.Result().Cookies()...)
	if callback.Code != 303 {
		t.Fatalf("login callback: %d %s", callback.Code, callback.Body.String())
	}
	var session *http.Cookie
	for _, cookie := range callback.Result().Cookies() {
		if cookie.Name == "__Host-gateway-connections" {
			session = cookie
		}
	}
	if session == nil {
		t.Fatal("no session")
	}
	page := request(first, "GET", "/connections", "", session)
	csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
	if len(csrf) != 2 {
		t.Fatalf("connection screen: %d %s", page.Code, page.Body.String())
	}
	access := func(sub string) string {
		return sign("PS256", "at+jwt", map[string]any{"iss": issuer, "aud": resource, "sub": sub, "client_id": "ai-app", "scope": "mcp.read", "exp": time.Now().Add(time.Minute).Unix()})
	}
	call := func(s *mcpgateway.Server, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", resource, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_document","arguments":{},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Mcp-Protocol-Version", "2026-07-28")
		r.Header.Set("Mcp-Method", "tools/call")
		r.Header.Set("Mcp-Name", "read_document")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	aliceToken, bobToken := access(alice), access(bob)
	if w := call(first, aliceToken); w.Code != 403 {
		t.Fatalf("missing connection: %d %s", w.Code, w.Body.String())
	}
	auth := request(second, "POST", "/connections/"+connector+"/authorize", url.Values{"csrf": {csrf[1]}}.Encode(), session)
	location, err = url.Parse(auth.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if auth.Code != 303 {
		t.Fatalf("authorize: %d", auth.Code)
	}
	linked := request(first, "GET", "/connections/"+connector+"/callback?"+url.Values{"code": {"link"}, "state": {location.Query().Get("state")}}.Encode(), "", session)
	if !strings.Contains(linked.Header().Get("Location"), "result=linked") {
		t.Fatalf("link: %d %s", linked.Code, linked.Body.String())
	}
	if w := call(second, bobToken); w.Code != 403 || len(upstream.apiAuth) != 0 {
		t.Fatalf("other user: %d %s", w.Code, w.Body.String())
	}
	upstream.expiresIn = 3600
	upstream.refreshDelay = 200 * time.Millisecond
	var group sync.WaitGroup
	for _, s := range []*mcpgateway.Server{first, second} {
		group.Go(func() {
			if w := call(s, aliceToken); w.Code != 200 {
				t.Errorf("MCP: %d %s", w.Code, w.Body.String())
			}
		})
	}
	group.Wait()
	if upstream.refreshes != 1 || len(upstream.apiAuth) != 2 || upstream.refreshToken != "upstream-refresh-rotated" {
		t.Fatalf("refreshes=%d sends=%v", upstream.refreshes, upstream.apiAuth)
	}
	for _, token := range upstream.apiAuth {
		if token != "Bearer upstream-access-refreshed" {
			t.Fatalf("wrong upstream token %q", token)
		}
	}
	// 二台目が保存された更新トークンを読み直す経路を観測する。
	if _, err := pool.Exec(t.Context(), "UPDATE "+schemaName+".upstream_oauth_connections SET expires_at=$1 WHERE user_id=$2", time.Now().Add(-time.Minute), alice); err != nil {
		t.Fatal(err)
	}
	if w := call(second, aliceToken); w.Code != 200 || upstream.refreshes != 2 || len(upstream.apiAuth) != 3 {
		t.Fatalf("rotated token was not usable: %d %s", w.Code, w.Body.String())
	}
	sendEvent := func(kind string, at time.Time) {
		t.Helper()
		event := sign("PS256", "secevent+jwt", map[string]any{"iss": issuer, "aud": public + "/connections/security-events", "jti": kind, "iat": time.Now().Unix(), "toe": at.Unix(), "sub_id": map[string]any{"format": "iss_sub", "iss": issuer, "sub": alice}, "events": map[string]any{"https://schemas.openid.net/secevent/risc/event-type/" + kind: map[string]any{}}})
		r := httptest.NewRequest("POST", public+"/connections/security-events", strings.NewReader(event))
		r.Header.Set("Content-Type", "application/secevent+jwt")
		w := httptest.NewRecorder()
		second.Handler().ServeHTTP(w, r)
		if w.Code != 202 {
			t.Fatalf("SET: %d %s", w.Code, w.Body.String())
		}
	}
	now := time.Now()
	sendEvent("account-disabled", now.Add(-2*time.Second))
	if w := call(first, aliceToken); w.Code != 403 || len(upstream.apiAuth) != 3 {
		t.Fatalf("disabled: %d %s", w.Code, w.Body.String())
	}
	sendEvent("account-enabled", now.Add(-time.Second))
	if w := call(first, aliceToken); w.Code != 200 || len(upstream.apiAuth) != 4 {
		t.Fatalf("enabled: %d %s", w.Code, w.Body.String())
	}
	if rest {
		invoke := func(method, name, token string, status int) *httptest.ResponseRecorder {
			t.Helper()
			body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{"name":%q,"arguments":{},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, method, name)
			r := httptest.NewRequest("POST", resource, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Mcp-Protocol-Version", "2026-07-28")
			r.Header.Set("Mcp-Method", method)
			if method == "tools/call" {
				r.Header.Set("Mcp-Name", name)
			}
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			first.Handler().ServeHTTP(w, r)
			if w.Code != status {
				t.Fatalf("%s %s: %d %s", method, name, w.Code, w.Body.String())
			}
			return w
		}
		before := len(upstream.apiAuth)
		listed := invoke("tools/list", "", aliceToken, 200)
		if !strings.Contains(listed.Body.String(), "read_document") || strings.Contains(listed.Body.String(), "delete_document") || strings.Contains(listed.Body.String(), "unpublished") {
			t.Fatalf("unexpected REST list: %s", listed.Body.String())
		}
		invoke("tools/call", "delete_document", aliceToken, 403)
		invoke("tools/call", "blocked_document", aliceToken, 403)
		unknown := invoke("tools/call", "unpublished", aliceToken, 200)
		if !strings.Contains(unknown.Body.String(), `"code":-32602`) {
			t.Fatalf("unpublished operation: %s", unknown.Body.String())
		}
		noAssignment := sign("PS256", "at+jwt", map[string]any{"iss": issuer, "aud": resource, "sub": alice, "client_id": "ai-app", "scope": "read", "exp": time.Now().Add(time.Minute).Unix()})
		invoke("tools/call", "read_document", noAssignment, 403)
		if len(upstream.apiAuth) != before {
			t.Fatal("refused REST operation reached upstream")
		}
		invoke("tools/call", "limited_document", aliceToken, 200)
		invoke("tools/call", "limited_document", aliceToken, 403)
		if len(upstream.apiAuth) != before+1 {
			t.Fatal("REST limit did not stop the second call")
		}
	}
	sentBeforePurge := len(upstream.apiAuth)
	sendEvent("account-purged", now)
	sendEvent("account-enabled", now)
	if w := call(first, aliceToken); w.Code != 403 || len(upstream.apiAuth) != sentBeforePurge {
		t.Fatalf("purged: %d %s", w.Code, w.Body.String())
	}
	var remaining int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM "+schemaName+".upstream_oauth_connections WHERE user_id=$1", alice).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("purged connection remains: %d %v", remaining, err)
	}
}
