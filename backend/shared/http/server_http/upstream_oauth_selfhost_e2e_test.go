package server_http_test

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

//spec:covers REQ-UPSTREAMOAUTH-018, REQ-UPSTREAMOAUTH-016, REQ-UPSTREAMOAUTH-012, REQ-UPSTREAMOAUTH-017: 正式な設定で起動した二台の Gateway で、本人の連携、更新の排他、別人の拒否、永久削除を確認する。
func TestSelfHostedUpstreamOAuthConnection(t *testing.T) {
	const issuer = "https://idp.example/realms/default"
	const public = "https://gateway.example"
	const resource = public + "/mcp"
	const alice = "11111111-1111-4111-8111-111111111111"
	const bob = "22222222-2222-4222-8222-222222222222"
	const connector = "33333333-3333-4333-8333-333333333333"
	pool := pgtest.Require(t)
	schema, err := os.ReadFile("../../../upstreamoauth/selfhost/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err = tx.Exec(t.Context(), "CREATE SCHEMA gateway_connections; SET LOCAL search_path TO gateway_connections"); err != nil {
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
	query.Set("search_path", "gateway_connections")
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
`, issuer, resource, vaultAPIOrigin, connector, public, write("database", []byte(dsn.String())), write("keyset", keyset), write("login-secret", []byte("browser-secret")), connector, vaultAuthorizeURL, vaultTokenURL, vaultRevokeURL, write("external-secret", []byte("external-secret")), vaultAPIOrigin)))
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
	idmagic := managedMcpTransport(func(r *http.Request) (*http.Response, error) {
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
	upstream := &vaultUpstream{expiresIn: 1}
	open := func() *mcpgateway.Server {
		t.Helper()
		s, err := mcpgateway.Load(config, io.Discard, mcpgateway.WithIdMagicTransport(idmagic), mcpgateway.WithUpstreamTransport(upstream))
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
	if _, err := pool.Exec(t.Context(), "UPDATE gateway_connections.upstream_oauth_connections SET expires_at=$1 WHERE user_id=$2", time.Now().Add(-time.Minute), alice); err != nil {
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
	sendEvent("account-purged", now)
	sendEvent("account-enabled", now)
	if w := call(first, aliceToken); w.Code != 403 || len(upstream.apiAuth) != 4 {
		t.Fatalf("purged: %d %s", w.Code, w.Body.String())
	}
	var remaining int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM gateway_connections.upstream_oauth_connections WHERE user_id=$1", alice).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("purged connection remains: %d %v", remaining, err)
	}
}
