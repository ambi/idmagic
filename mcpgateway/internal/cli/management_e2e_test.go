package cli_test

// IdMagic を動かさずに、管理の構成のゲートウェイを正式な設定と PostgreSQL で起動して確かめる。

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"maps"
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

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/mcpgateway"
	"github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5/pgxpool"
)

const managedPublic = "https://gateway.example"

// managedIssuers はテナントごとの発行者で、corp だけが IdMagic である。
var managedIssuers = map[string]string{
	"acme": "https://idp-a.example", "beta": "https://idp-b.example", "corp": "https://idp.example/realms/default",
}

// lockedBuffer は並行した監査ログの書き込みを受ける。
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

type managedFixture struct {
	t      *testing.T
	pool   *pgxpool.Pool
	schema string
	config string
	key    *rsa.PrivateKey
	audit  *lockedBuffer
	first  *mcpgateway.Server
	second *mcpgateway.Server

	mu sync.Mutex
	// idToken は次のログインで IdP が返す ID トークンのクレームである。
	idToken map[string]any
	// sent は上流が受けた要求で、「ホスト メソッド 名前 Authorization」の形で並ぶ。
	sent    []string
	revoked int
	// failing は接続を失敗させる上流のホストである。
	failing string
	// answers は URL ごとの応答で、あれば既定の演じ方より先に使う。ロックを持たずに呼ぶ。
	answers map[string]http.HandlerFunc
}

func newManagedFixture(t *testing.T, schema string) *managedFixture {
	t.Helper()
	f := &managedFixture{t: t, pool: pgtest.Require(t), schema: schema, audit: &lockedBuffer{}}
	var err error
	if f.key, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	f.config = f.writeConfig(t.TempDir())
	f.first, f.second = f.open(), f.open()
	return f
}

func (f *managedFixture) writeConfig(dir string) string {
	t := f.t
	t.Helper()
	statements := "CREATE SCHEMA " + f.schema + "; SET LOCAL search_path TO " + f.schema + ";\n"
	for _, path := range []string{"../upstreamoauth/selfhost/schema.sql", "../upstreamoauth/selfhost/connectors.sql", "../../schema.sql"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		statements += string(raw)
	}
	tx, err := f.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), statements); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(f.pool.Config().ConnConfig.ConnString())
	if err != nil {
		t.Fatal(err)
	}
	query := dsn.Query()
	query.Set("search_path", f.schema)
	dsn.RawQuery = query.Encode()
	write := func(name string, contents []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	keyset, err := envelope_cleartext.GenerateKeysetJSON()
	if err != nil {
		t.Fatal(err)
	}
	login := fmt.Sprintf(`      login:
        client_id: gateway-screen
        client_secret_file: %s
        admin_claim: roles
        admin_values: [gateway-admin]
        subject_claim: %%s
`, write("login-secret", []byte("screen-secret")))
	return write("gateway.yaml", fmt.Appendf(nil, `listen: 127.0.0.1:0
management:
  public_url: %s
  database_url_file: %s
  keyset_file: %s
  tenants:
    - name: acme
      identity_provider: {issuer: %q, subject_claim: uid}
      max_concurrent_requests: 2
%s    - name: beta
      identity_provider: {issuer: %q}
%s    - name: corp
      idmagic: {realm_url: %q}
%s`, managedPublic, write("database", []byte(dsn.String())), write("keyset", keyset),
		managedIssuers["acme"], fmt.Sprintf(login, "oid"), managedIssuers["beta"], fmt.Sprintf(login, "sub"), managedIssuers["corp"], fmt.Sprintf(login, "sub")))
}

func (f *managedFixture) open() *mcpgateway.Server {
	f.t.Helper()
	server, err := mcpgateway.LoadContext(f.t.Context(), f.config, f.audit,
		mcpgateway.WithIdMagicTransport(roundTripFunc(f.identityProvider)), mcpgateway.WithUpstreamTransport(roundTripFunc(f.upstream)))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(server.Close)
	return server
}

func (f *managedFixture) sign(algorithm, typ string, claims map[string]any) string {
	f.t.Helper()
	all := map[string]any{"exp": time.Now().Add(time.Hour).Unix()}
	maps.Copy(all, claims)
	token, err := tokens_jose.SignJWT(f.key, algorithm, map[string]any{"kid": "key", "typ": typ}, all)
	if err != nil {
		f.t.Fatal(err)
	}
	return token
}

// identityProvider は三つの IdP を演じる。鍵を共有するので、発行者の検証がなければ別のテナントのトークンが通る。
func (f *managedFixture) identityProvider(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	var document any
	for _, issuer := range managedIssuers {
		switch r.URL.String() {
		case issuer + "/.well-known/openid-configuration":
			document = map[string]any{"issuer": issuer, "jwks_uri": issuer + "/jwks", "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token"}
		case issuer + "/jwks":
			document = jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &f.key.PublicKey, KeyID: "key", Use: "sig"}}}
		case issuer + "/token":
			f.mu.Lock()
			document = map[string]any{"id_token": f.sign("RS256", "JWT", f.idToken)}
			f.mu.Unlock()
		}
	}
	if document == nil {
		w.WriteHeader(http.StatusNotFound)
		return w.Result(), nil
	}
	err := json.NewEncoder(w).Encode(document)
	return w.Result(), err
}

// upstream は MCP サーバーと、外部サービスの認可サーバーを演じる。
func (f *managedFixture) upstream(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	answer := f.answers[r.URL.String()]
	f.mu.Unlock()
	if answer != nil {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		answer(w, r)
		response := w.Result()
		response.Request = r
		return response, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.String() {
	case externalTokenURL:
		_, _ = w.WriteString(`{"access_token":"external-access","token_type":"Bearer","refresh_token":"external-refresh","expires_in":3600,"scope":"read"}`)
		return w.Result(), nil
	case externalRevokeURL:
		f.revoked++
		return w.Result(), nil
	}
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name   string `json:"name"`
			Cursor string `json:"cursor"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
		return nil, err
	}
	f.sent = append(f.sent, strings.TrimSpace(strings.Join([]string{r.URL.Host, message.Method, message.Params.Name, r.Header.Get("Authorization")}, " ")))
	if r.URL.Host == f.failing {
		return nil, io.ErrUnexpectedEOF
	}
	result := `{"content":[],"called":"` + r.URL.Host + `:` + message.Params.Name + `"}`
	if message.Method == "tools/list" {
		result = `{"tools":[{"name":"read","inputSchema":{"type":"object"}}],"nextCursor":"2"}`
		if message.Params.Cursor == "2" {
			result = `{"tools":[{"name":"write","inputSchema":{"type":"object"}},{"name":"` + strings.Repeat("x", 126) + `","inputSchema":{"type":"object"}}]}`
		}
	}
	_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, message.ID, result)
	response := w.Result()
	response.Request = r
	return response, nil
}

func (f *managedFixture) sentCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func serve(server *mcpgateway.Server, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, r)
	return w
}

// login は一台目で始めたログインを二台目で終え、コールバックの応答とセッションの cookie を返す。
func (f *managedFixture) login(tenant, screen string, claims map[string]any) (*httptest.ResponseRecorder, *http.Cookie) {
	f.t.Helper()
	path := "/t/" + tenant + "/" + screen
	started := serve(f.first, httptest.NewRequest(http.MethodGet, managedPublic+path+"/login", http.NoBody))
	location, err := url.Parse(started.Header().Get("Location"))
	if err != nil || started.Code != http.StatusSeeOther || !strings.HasPrefix(location.String(), managedIssuers[tenant]+"/authorize?") || location.Query().Get("code_challenge_method") != "S256" {
		f.t.Fatalf("login start: %d %s", started.Code, location)
	}
	all := map[string]any{"iss": managedIssuers[tenant], "aud": "gateway-screen", "sub": "admin-1", "nonce": location.Query().Get("nonce")}
	if tenant == "corp" {
		all["token_use"] = "id_token"
	}
	maps.Copy(all, claims)
	f.mu.Lock()
	f.idToken = all
	f.mu.Unlock()
	callback := httptest.NewRequest(http.MethodGet, managedPublic+path+"/login/callback?"+url.Values{"code": {"c"}, "state": {location.Query().Get("state")}}.Encode(), http.NoBody)
	for _, cookie := range started.Result().Cookies() {
		callback.AddCookie(cookie)
	}
	response := serve(f.second, callback)
	for _, cookie := range response.Result().Cookies() {
		if cookie.MaxAge >= 0 && !strings.Contains(cookie.Name, "-login-") {
			return response, cookie
		}
	}
	return response, nil
}

// administrator は一つのテナントの管理者のセッションである。
type administrator struct {
	f      *managedFixture
	tenant string
	cookie *http.Cookie
	csrf   string
}

func (f *managedFixture) administrator(tenant string) *administrator {
	f.t.Helper()
	response, cookie := f.login(tenant, "admin", map[string]any{"roles": []string{"other", "gateway-admin"}})
	if response.Code != http.StatusSeeOther || cookie == nil {
		f.t.Fatalf("administrator login: %d %s", response.Code, response.Body)
	}
	a := &administrator{f: f, tenant: tenant, cookie: cookie}
	var session struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(a.call(http.MethodGet, "session", nil, http.StatusOK), &session); err != nil || session.CSRF == "" {
		f.t.Fatalf("session: %v", err)
	}
	a.csrf = session.CSRF
	return a
}

func (a *administrator) request(method, path string, body any) *http.Request {
	a.f.t.Helper()
	var reader io.Reader
	if text, ok := body.(string); ok {
		reader = strings.NewReader(text)
	} else if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			a.f.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, managedPublic+"/t/"+a.tenant+"/admin/api/"+path, reader)
	r.AddCookie(a.cookie)
	r.Header.Set("Origin", managedPublic)
	r.Header.Set("X-Csrf-Token", a.csrf)
	return r
}

func (a *administrator) call(method, path string, body any, status int) []byte {
	a.f.t.Helper()
	w := serve(a.f.first, a.request(method, path, body))
	requireContract(a.f.t, method, path, w)
	if w.Code != status {
		a.f.t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, w.Code, status, w.Body)
	}
	return w.Body.Bytes()
}

func (a *administrator) save(version int, settings string, status int) string {
	a.f.t.Helper()
	return string(a.call(http.MethodPut, "settings", fmt.Sprintf(`{"version":%d,"settings":%s}`, version, settings), status))
}

const managedConnector = `{"name":"Example","status":"active","authorization_endpoint":"` + externalAuthorizeURL + `","token_endpoint":"` + externalTokenURL +
	`","revocation_endpoint":"` + externalRevokeURL + `","client_id":"external","client_secret":"connector-secret-value","token_endpoint_auth_method":"client_secret_basic","allowed_scopes":["read"]}`

func (a *administrator) createConnector() string {
	a.f.t.Helper()
	raw := a.call(http.MethodPost, "connectors", managedConnector, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.ID == "" || strings.Contains(string(raw), "connector-secret-value") {
		a.f.t.Fatalf("created connector: %v %s", err, raw)
	}
	return created.ID
}

// token はテナントの IdP のアクセストークンで、宛先は公開パスの公開 URL である。
func (f *managedFixture) token(tenant, path, scope string, claims map[string]any) string {
	f.t.Helper()
	all := map[string]any{"iss": managedIssuers[tenant], "aud": managedPublic + "/t/" + tenant + "/mcp/" + path, "sub": "user-1", "client_id": "ai-app", "scope": scope}
	maps.Copy(all, claims)
	algorithm := "RS256"
	if tenant == "corp" {
		algorithm = "PS256"
	}
	return f.sign(algorithm, "at+jwt", all)
}

func (f *managedFixture) mcp(server *mcpgateway.Server, tenant, path, method, params, token string) *httptest.ResponseRecorder {
	f.t.Helper()
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	name := ""
	if params != "" {
		meta = params + "," + meta
		if match := regexp.MustCompile(`"name":"([^"]*)"`).FindStringSubmatch(params); match != nil {
			name = match[1]
		}
	}
	r := httptest.NewRequest(http.MethodPost, managedPublic+"/t/"+tenant+"/mcp/"+path, strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{%s}}`, method, meta)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	r.Header.Set("Mcp-Method", method)
	if name != "" {
		r.Header.Set("Mcp-Name", name)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	return serve(server, r)
}

// legacyAggregate は、2025-11-25 のクライアントとして集約の公開 URL へ要求を送る。
func (f *managedFixture) legacyAggregate(server *mcpgateway.Server, body, token string) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest(http.MethodPost, managedPublic+"/t/acme/mcp/all", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	r.Header.Set("Mcp-Session-Id", "another-upstream")
	r.Header.Set("Authorization", "Bearer "+token)
	return serve(server, r)
}

func (f *managedFixture) tool(server *mcpgateway.Server, tenant, path, name, token string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.mcp(server, tenant, path, "tools/call", fmt.Sprintf(`"name":%q,"arguments":{}`, name), token)
}

func want(t *testing.T, step string, w *httptest.ResponseRecorder, status int, contains string) {
	t.Helper()
	if w.Code != status || !strings.Contains(w.Body.String(), contains) {
		t.Fatalf("%s: status=%d want=%d containing %q: %s", step, w.Code, status, contains, w.Body)
	}
}

// waitForSettings は、ほかの台が設定の版を確かめるまでの上限の 1 秒を過ぎさせる。
func waitForSettings() { time.Sleep(1100 * time.Millisecond) }

const docsUpstream = `{"path":"docs","upstream":"https://docs.example/mcp","scopes":["docs.read","docs.write"],"tools":{%s}}`

func docsSettings(tools string) string {
	return `{"upstreams":[` + fmt.Sprintf(docsUpstream, tools) + `],"aggregations":[]}`
}

//spec:covers REQ-MCPGATEWAY-027, REQ-MCPGATEWAY-028, REQ-MCPGATEWAY-030, REQ-MCPGATEWAY-031, REQ-MCPGATEWAY-038: 管理者が登録した上流と規則が、再起動せずに二台の中継へ反映され、上限の回数を保ち、版を読めなければ転送しない
func TestManagedSettingsReachEveryReplicaWithoutRestart(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_settings")
	reader := f.token("acme", "docs", "docs.read", nil)
	want(t, "登録の前", f.tool(f.second, "acme", "docs", "read", reader), http.StatusNotFound, "")

	if response, cookie := f.login("acme", "admin", map[string]any{"roles": []string{"viewer"}}); response.Code != http.StatusForbidden || cookie != nil {
		t.Fatalf("管理者でない本人: %d %v", response.Code, cookie)
	}
	if response, cookie := f.login("acme", "admin", map[string]any{"roles": "gateway-admin", "aud": []string{"gateway-screen", "other"}}); response.Code != http.StatusForbidden || cookie != nil {
		t.Fatalf("ほかの宛先を持つ ID トークン: %d %v", response.Code, cookie)
	}
	if response, cookie := f.login("acme", "admin", map[string]any{"roles": "gateway-admin", "nonce": "replayed"}); response.Code != http.StatusForbidden || cookie != nil {
		t.Fatalf("別のログインの ID トークン: %d %v", response.Code, cookie)
	}

	admin := f.administrator("acme")
	limited := `"read":{"scopes":["docs.read"],"limits":[{"max_requests":2,"window_seconds":3600}]}`
	if saved := admin.save(0, docsSettings(limited), http.StatusOK); !strings.Contains(saved, `"version":1`) {
		t.Fatalf("保存: %s", saved)
	}
	want(t, "保存した台", f.tool(f.first, "acme", "docs", "read", reader), http.StatusOK, "docs.example:read")
	want(t, "スコープの不足", f.tool(f.first, "acme", "docs", "write", reader), http.StatusForbidden, "insufficient_scope")
	waitForSettings()
	want(t, "もう一台", f.tool(f.second, "acme", "docs", "read", reader), http.StatusOK, "docs.example:read")

	metadata := serve(f.first, httptest.NewRequest(http.MethodGet, managedPublic+"/.well-known/oauth-protected-resource/t/acme/mcp/docs", http.NoBody))
	want(t, "メタデータ", metadata, http.StatusOK, `"resource":"`+managedPublic+`/t/acme/mcp/docs"`)

	admin.save(0, docsSettings(""), http.StatusConflict)
	admin.save(1, `{"upstreams":[],"unknown":1}`, http.StatusBadRequest)
	admin.save(1, `{"upstreams":["`+strings.Repeat("x", 9<<20)+`"]}`, http.StatusRequestEntityTooLarge)

	// 拒否の規則を足しても、一回使った read の上限は残り一回のままである。
	admin.save(1, docsSettings(limited+`,"write":{"deny_when":"true"}`), http.StatusOK)
	writer := f.token("acme", "docs", "docs.read docs.write", nil)
	want(t, "拒否の規則", f.tool(f.first, "acme", "docs", "write", writer), http.StatusForbidden, "")
	want(t, "上限の残り", f.tool(f.first, "acme", "docs", "read", reader), http.StatusOK, "")
	want(t, "上限", f.tool(f.first, "acme", "docs", "read", reader), http.StatusForbidden, "")

	rename := func(from, to string) {
		t.Helper()
		if _, err := f.pool.Exec(t.Context(), "ALTER TABLE "+f.schema+"."+from+" RENAME TO "+to); err != nil {
			t.Fatal(err)
		}
	}
	waitForSettings()
	rename("mcp_gateway_settings", "hidden_settings")
	sent := f.sentCount()
	want(t, "版を読めない", f.tool(f.second, "acme", "docs", "read", reader), http.StatusServiceUnavailable, "-32002")
	if f.sentCount() != sent {
		t.Fatal("版を読めないのに上流へ送った")
	}
	rename("hidden_settings", "mcp_gateway_settings")
	waitForSettings()
	want(t, "回復", f.tool(f.second, "acme", "docs", "read", reader), http.StatusOK, "")

	audit := f.audit.String()
	for _, expected := range []string{
		`"event":"mcp_gateway_admin_login_denied","tenant":"acme"`,
		`"event":"mcp_gateway_settings_saved","tenant":"acme","actor":"admin-1","version":1`,
		`"tenant":"acme","public_path":"docs"`,
	} {
		if !strings.Contains(audit, expected) {
			t.Errorf("監査ログに %s がない", expected)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-028, REQ-MCPGATEWAY-041: 詳細と編集の URL を直接開くとログインへ送って同じ URL へ戻し、ログイン済みなら画面を配る
func TestManagedScreensHaveTheirOwnURLs(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_screens")
	const screen = "/t/corp/admin/servers/docs/edit"
	get := func(path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, managedPublic+path, http.NoBody)
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		return serve(f.first, r)
	}
	login := "/t/corp/admin/login?" + url.Values{"return_to": {screen}}.Encode()
	if w := get(screen); w.Code != http.StatusSeeOther || w.Header().Get("Location") != login {
		t.Fatalf("without a session: %d %s", w.Code, w.Header().Get("Location"))
	}
	admin := f.administrator("corp")
	// 画面をビルドしていない checkout でも動くよう、画面の中身は frontend の E2E に任せ、画面へ届くことだけを確かめる。
	if w := get(screen, admin.cookie); w.Code != http.StatusOK && !strings.Contains(w.Body.String(), "without the administration screen") {
		t.Fatalf("deep screen: %d %s", w.Code, w.Body.String())
	}
	if w := get("/t/corp/admin/assets/index.html"); w.Code != http.StatusNotFound {
		t.Fatalf("template served as an asset: %d", w.Code)
	}
}

//spec:covers REQ-MCPGATEWAY-029, EX-MCPGATEWAY-029-01: 別のテナントのセッション、トークン、コネクタの識別子では、設定、資格情報、接続を読み書きできない
func TestManagedTenantsAreIsolated(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_tenants")
	acme, beta := f.administrator("acme"), f.administrator("beta")
	connector := acme.createConnector()
	acme.save(0, docsSettings(""), http.StatusOK)
	beta.save(0, docsSettings(""), http.StatusOK)

	// acme の cookie を、そのままと、beta の名前に付け替えて beta へ送る。
	renamed := *acme.cookie
	renamed.Name = beta.cookie.Name
	for name, cookie := range map[string]*http.Cookie{"そのまま": acme.cookie, "名前の付け替え": &renamed} {
		stolen := &administrator{f: f, tenant: "beta", cookie: cookie, csrf: acme.csrf}
		for _, path := range []string{"session", "settings", "connectors", "connections"} {
			if w := serve(f.first, stolen.request(http.MethodGet, path, nil)); w.Code != http.StatusUnauthorized {
				t.Errorf("%s: GET %s = %d", name, path, w.Code)
			}
		}
		if w := serve(f.first, stolen.request(http.MethodPut, "settings", `{"version":1,"settings":{"upstreams":[],"aggregations":[]}}`)); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: PUT settings = %d", name, w.Code)
		}
	}
	// 管理者のセッションを接続画面へ、本人のセッションを管理画面へ使えない。
	_, owner := f.login("acme", "connections", map[string]any{"oid": "alice"})
	crossed := &administrator{f: f, tenant: "acme", cookie: &http.Cookie{Name: acme.cookie.Name, Value: owner.Value}, csrf: acme.csrf}
	if w := serve(f.first, crossed.request(http.MethodGet, "settings", nil)); w.Code != http.StatusUnauthorized {
		t.Errorf("本人のセッションで管理 API = %d", w.Code)
	}

	for name, change := range map[string]func(*http.Request){
		"別のオリジン":    func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"CSRF の値なし": func(r *http.Request) { r.Header.Del("X-Csrf-Token") },
	} {
		r := acme.request(http.MethodPut, "settings", `{"version":1,"settings":{"upstreams":[],"aggregations":[]}}`)
		change(r)
		if w := serve(f.first, r); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}

	// 存在しない識別子と同じ応答になり、acme のコネクタは残る。
	if body := beta.call(http.MethodGet, "connectors", nil, http.StatusOK); string(bytes.TrimSpace(body)) != `{"connectors":[]}` {
		t.Errorf("beta のコネクタ: %s", body)
	}
	update := strings.Replace(managedConnector, "{", `{"version":1,`, 1)
	missing := "44444444-4444-4444-8444-444444444444"
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if own, absent := beta.call(method, "connectors/"+connector, update, http.StatusNotFound), beta.call(method, "connectors/"+missing, update, http.StatusNotFound); !bytes.Equal(own, absent) {
			t.Errorf("%s: 別のテナント=%s 存在しない=%s", method, own, absent)
		}
	}
	foreign := `{"upstreams":[{"path":"docs","upstream":"https://docs.example/mcp","scopes":[],"connector_id":"` + connector + `"}],"aggregations":[]}`
	if refused := beta.save(1, foreign, http.StatusBadRequest); !strings.Contains(refused, "connector_id does not name a connector") {
		t.Errorf("別のテナントのコネクタの参照: %s", refused)
	}
	if body := acme.call(http.MethodGet, "connectors", nil, http.StatusOK); !strings.Contains(string(body), connector) {
		t.Errorf("acme のコネクタ: %s", body)
	}

	acmeToken := f.token("acme", "docs", "docs.read docs.write", nil)
	want(t, "自分のテナント", f.tool(f.first, "acme", "docs", "read", acmeToken), http.StatusOK, "")
	sent := f.sentCount()
	want(t, "別のテナントのトークン", f.tool(f.first, "beta", "docs", "read", acmeToken), http.StatusUnauthorized, "")
	want(t, "別の発行者のトークン", f.tool(f.first, "beta", "docs", "read",
		f.token("acme", "docs", "docs.read docs.write", map[string]any{"aud": managedPublic + "/t/beta/mcp/docs"})), http.StatusUnauthorized, "")
	want(t, "別の公開 URL を宛先とするトークン", f.tool(f.first, "beta", "docs", "read",
		f.token("beta", "docs", "docs.read docs.write", map[string]any{"aud": managedPublic + "/t/acme/mcp/docs"})), http.StatusUnauthorized, "")
	want(t, "存在しないテナント", f.tool(f.first, "gamma", "docs", "read", acmeToken), http.StatusNotFound, "")
	if f.sentCount() != sent {
		t.Fatal("拒否した要求が上流へ届いた")
	}
}

//spec:covers REQ-MCPGATEWAY-032: 別の IdP のテナントと、クライアントのない IdMagic のテナントは、使えない設定を理由とともに拒否し、保存済みの設定を変えない
func TestManagedSettingsRejectUnsupportedFeatures(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_rejections")
	admins := map[string]*administrator{"acme": f.administrator("acme"), "corp": f.administrator("corp")}
	upstream := func(extra string) string {
		return `{"upstreams":[{"path":"docs","upstream":"https://docs.example/mcp","scopes":["docs.read"],` + extra + `}],"aggregations":[]}`
	}
	for _, admin := range admins {
		admin.save(0, docsSettings(""), http.StatusOK)
	}
	for _, tc := range []struct{ name, tenant, settings, reason string }{
		{"承認", "acme", upstream(`"tools":{"pay":{"require_approval":true}}`), "requires human approval, which needs idmagic"},
		{"条件付きの承認", "acme", upstream(`"tools":{"pay":{"require_approval_when":"true"}}`), "requires human approval, which needs idmagic"},
		{"Agent ごとの上限", "acme", upstream(`"tools":{"pay":{"limits":[{"by":["agent"],"max_requests":1,"window_seconds":1}]}}`), "limits by agent, which needs idmagic"},
		{"下流の宛先", "acme", upstream(`"downstream_resource":"https://api.example"`), "needs idmagic"},
		{"IdMagic での宛先", "corp", upstream(`"audience":"api"`), "audience requires identity_provider"},
		{"クライアントのない承認", "corp", upstream(`"tools":{"pay":{"require_approval":true}}`), "idmagic.client_id is required"},
		{"鍵のない下流の宛先", "corp", upstream(`"downstream_resource":"https://api.example"`), "downstream_dpop_key_file"},
		{"公開パスの形", "acme", `{"upstreams":[{"path":"Docs","upstream":"https://docs.example/mcp","scopes":[]}]}`, "upstreams[0].path"},
		{"公開パスの重複", "acme", `{"upstreams":[` + fmt.Sprintf(docsUpstream, "") + `,` + fmt.Sprintf(docsUpstream, "") + `]}`, "already used"},
		{"スコープの省略", "acme", `{"upstreams":[{"path":"docs","upstream":"https://docs.example/mcp"}]}`, "scopes is required"},
		{"規則の誤り", "acme", upstream(`"tools":{"pay":{"deny_when":"1 +"}}`), "upstreams[0].rules"},
		{"コネクタと http", "acme", `{"upstreams":[{"path":"docs","upstream":"http://docs.example/mcp","scopes":[],"connector_id":"44444444-4444-4444-8444-444444444444"}]}`, "requires an HTTPS upstream"},
		{"宛先の重複", "acme", `{"upstreams":[{"path":"a","upstream":"https://a.example","scopes":[],"audience":"api"},{"path":"b","upstream":"https://b.example","scopes":[]}],"aggregations":[{"path":"all","audience":"api","members":[{"upstream_path":"b"}]}]}`, "must not share an audience"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if refused := admins[tc.tenant].save(1, tc.settings, http.StatusBadRequest); !strings.Contains(refused, tc.reason) {
				t.Fatalf("理由 %q がない: %s", tc.reason, refused)
			}
		})
	}
	for tenant, admin := range admins {
		if saved := string(admin.call(http.MethodGet, "settings", nil, http.StatusOK)); !strings.Contains(saved, `"version":1`) {
			t.Errorf("%s の設定が変わった: %s", tenant, saved)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-035, REQ-MCPGATEWAY-036, REQ-MCPGATEWAY-037: 別の IdP の本人が接続し、中継し、解除でき、管理者がコネクタと接続を管理できる
func TestManagedConnectionsWithAnotherIdentityProvider(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_connections")
	admin := f.administrator("acme")
	connector := admin.createConnector()
	admin.call(http.MethodPost, "connectors", managedConnector, http.StatusConflict)
	admin.call(http.MethodPost, "connectors", strings.Replace(strings.Replace(managedConnector, "Example", "Plain", 1), externalTokenURL, "http://idp.upstream.example/token", 1), http.StatusBadRequest)
	// 保存先が受け付けない文字は、障害ではなく入力の誤りとして返す。
	for _, text := range []string{`\u0000`, "\xff"} {
		refused := admin.call(http.MethodPost, "connectors", strings.Replace(managedConnector, "Example", "Bad"+text, 1), http.StatusBadRequest)
		if !strings.Contains(string(refused), "invalid_request") {
			t.Fatalf("保存できない文字の名前: %s", refused)
		}
	}
	admin.save(0, `{"upstreams":[{"path":"mail","upstream":"https://mail.example/mcp","scopes":["mail.read"],"connector_id":"`+connector+`"}],"aggregations":[]}`, http.StatusOK)
	if refused := admin.call(http.MethodDelete, "connectors/"+connector, nil, http.StatusConflict); !strings.Contains(string(refused), `"paths":["mail"]`) {
		t.Fatalf("使っているコネクタの削除: %s", refused)
	}

	// 本人のクレームは、ID トークンでは oid、アクセストークンでは uid にある。
	alice := f.token("acme", "mail", "mail.read", map[string]any{"sub": "alice@login", "uid": "alice"})
	link := func(claims map[string]any) (*http.Cookie, string) {
		t.Helper()
		response, cookie := f.login("acme", "connections", claims)
		if response.Code != http.StatusSeeOther || cookie == nil {
			t.Fatalf("接続画面のログイン: %d %s", response.Code, response.Body)
		}
		page := httptest.NewRequest(http.MethodGet, managedPublic+"/t/acme/connections", http.NoBody)
		page.AddCookie(cookie)
		csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(serve(f.first, page).Body.String())
		if csrf == nil {
			t.Fatal("接続画面に CSRF の値がない")
		}
		return cookie, csrf[1]
	}
	post := func(cookie *http.Cookie, csrf, operation string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, managedPublic+"/t/acme/connections/"+connector+"/"+operation, strings.NewReader(url.Values{"csrf": {csrf}}.Encode()))
		r.AddCookie(cookie)
		r.Header.Set("Origin", managedPublic)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return serve(f.first, r)
	}
	connect := func(claims map[string]any) (*http.Cookie, string) {
		t.Helper()
		cookie, csrf := link(claims)
		location, err := url.Parse(post(cookie, csrf, "authorize").Header().Get("Location"))
		if err != nil || location.Query().Get("redirect_uri") != managedPublic+"/t/acme/connections/"+connector+"/callback" {
			t.Fatalf("連携の開始: %s %v", location, err)
		}
		r := httptest.NewRequest(http.MethodGet, location.Query().Get("redirect_uri")+"?"+url.Values{"code": {"c"}, "state": {location.Query().Get("state")}}.Encode(), http.NoBody)
		r.AddCookie(cookie)
		if w := serve(f.second, r); !strings.Contains(w.Header().Get("Location"), "result=linked") {
			t.Fatalf("連携: %d %s", w.Code, w.Header().Get("Location"))
		}
		return cookie, csrf
	}

	want(t, "接続の前", f.tool(f.first, "acme", "mail", "read", alice), http.StatusForbidden, managedPublic+"/t/acme/connections")
	if response, cookie := f.login("acme", "connections", nil); response.Code != http.StatusForbidden || cookie != nil {
		t.Fatalf("本人のクレームのない ID トークン: %d", response.Code)
	}
	cookie, csrf := connect(map[string]any{"sub": "pairwise", "oid": "alice"})
	want(t, "本人の接続", f.tool(f.second, "acme", "mail", "read", alice), http.StatusOK, "mail.example:read")
	if last := f.sent[len(f.sent)-1]; last != "mail.example tools/call read Bearer external-access" {
		t.Fatalf("上流が受けた資格情報: %s", last)
	}
	sent := f.sentCount()
	want(t, "別の本人", f.tool(f.first, "acme", "mail", "read", f.token("acme", "mail", "mail.read", map[string]any{"uid": "bob"})), http.StatusForbidden, "connection_required")
	want(t, "本人のクレームのないトークン", f.tool(f.first, "acme", "mail", "read", f.token("acme", "mail", "mail.read", map[string]any{"sub": "alice"})), http.StatusForbidden, "-32000")
	if f.sentCount() != sent {
		t.Fatal("拒否した要求が上流へ届いた")
	}

	// 解除と管理者による削除は、それぞれ失効を一度ずつ要求し、本人の識別子を残さない。
	owners := func() int {
		t.Helper()
		var count int
		if err := f.pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM "+f.schema+".mcp_gateway_subjects) + (SELECT count(*) FROM "+f.schema+".upstream_oauth_connections)").Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if w := post(cookie, csrf, "unlink"); !strings.Contains(w.Header().Get("Location"), "result=unlinked") || f.revoked != 1 || owners() != 0 {
		t.Fatalf("解除: %d revoked=%d rows=%d", w.Code, f.revoked, owners())
	}
	want(t, "解除の後", f.tool(f.first, "acme", "mail", "read", alice), http.StatusForbidden, "connection_required")

	connect(map[string]any{"oid": "alice"})
	want(t, "再接続", f.tool(f.first, "acme", "mail", "read", alice), http.StatusOK, "")
	listed := admin.call(http.MethodGet, "connections", nil, http.StatusOK)
	var connections struct {
		Connections []struct {
			UserID     string     `json:"user_id"`
			Subject    string     `json:"subject"`
			Connectors []string   `json:"connectors"`
			LastUsedAt *time.Time `json:"last_used_at"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(listed, &connections); err != nil || len(connections.Connections) != 1 || strings.Contains(string(listed), "external-") {
		t.Fatalf("接続の一覧: %v %s", err, listed)
	}
	item := connections.Connections[0]
	if item.Subject != "alice" || len(item.Connectors) != 1 || item.Connectors[0] != "Example" || item.LastUsedAt == nil {
		t.Fatalf("接続の一覧: %+v", item)
	}
	f.administrator("beta").call(http.MethodDelete, "connections/"+item.UserID, nil, http.StatusNotFound)
	admin.call(http.MethodDelete, "connections/"+item.UserID, nil, http.StatusNoContent)
	if f.revoked != 2 || owners() != 0 {
		t.Fatalf("管理者による削除: revoked=%d rows=%d", f.revoked, owners())
	}
	admin.call(http.MethodDelete, "connections/"+item.UserID, nil, http.StatusNotFound)
	want(t, "管理者による削除の後", f.tool(f.first, "acme", "mail", "read", alice), http.StatusForbidden, "connection_required")

	// シークレットを省いた更新は保存済みの値を保ち、古い版の更新は拒否する。
	update := strings.Replace(strings.Replace(managedConnector, "{", `{"version":1,`, 1), `"client_secret":"connector-secret-value",`, "", 1)
	if body := admin.call(http.MethodPut, "connectors/"+connector, update, http.StatusOK); strings.Contains(string(body), "secret-value") {
		t.Fatalf("更新の応答: %s", body)
	}
	admin.call(http.MethodPut, "connectors/"+connector, update, http.StatusConflict)
	connect(map[string]any{"oid": "alice"})

	// 参照をやめたコネクタの削除は、接続も消す。
	admin.save(1, `{"upstreams":[],"aggregations":[]}`, http.StatusOK)
	admin.call(http.MethodDelete, "connectors/"+connector, nil, http.StatusNoContent)
	var remaining int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM "+f.schema+".upstream_oauth_connections").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("コネクタの削除の後の接続: %d %v", remaining, err)
	}
	if audit := f.audit.String(); strings.Contains(audit, "connector-secret-value") || strings.Contains(audit, "external-access") ||
		!strings.Contains(audit, `"event":"mcp_gateway_connections_deleted","tenant":"acme","actor":"admin-1"`) || !strings.Contains(audit, `"operation":"deleted"`) {
		t.Fatalf("監査ログ: %s", audit)
	}
}

//spec:covers REQ-MCPGATEWAY-034: 集約が二つの上流のツールを束ね、上流の規則、上限、スコープ、資格情報で判定し、載せていないツールを送らない
func TestManagedAggregation(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_aggregation")
	admin := f.administrator("acme")
	upstreams := `"upstreams":[
		{"path":"docs","upstream":"https://docs.example/mcp","scopes":["docs.read","docs.write"],"tools":{"read":{"scopes":["docs.read"],"limits":[{"max_requests":2,"window_seconds":3600}]},"write":{"scopes":["docs.write"]}}},
		{"path":"chat","upstream":"https://chat.example/mcp","scopes":["chat.use"]}]`
	admin.save(0, `{`+upstreams+`,"aggregations":[{"path":"all","members":[{"upstream_path":"docs"},{"upstream_path":"chat","tools":["read"]}]}]}`, http.StatusOK)
	token := f.token("acme", "all", "docs.read chat.use", nil)

	metadata := serve(f.first, httptest.NewRequest(http.MethodGet, managedPublic+"/.well-known/oauth-protected-resource/t/acme/mcp/all", http.NoBody))
	want(t, "メタデータ", metadata, http.StatusOK, `"scopes_supported":["chat.use","docs.read","docs.write"]`)

	names := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		found := []string{}
		for _, match := range regexp.MustCompile(`"name":"([^"]+)"`).FindAllStringSubmatch(w.Body.String(), -1) {
			found = append(found, match[1])
		}
		return strings.Join(found, " ")
	}
	listed := f.mcp(f.first, "acme", "all", "tools/list", "", token)
	want(t, "一覧", listed, http.StatusOK, "")
	if got := names(listed); got != "chat_read docs_read" || strings.Contains(listed.Body.String(), "nextCursor") {
		t.Fatalf("一覧 = %q", got)
	}
	want(t, "カーソル", f.mcp(f.first, "acme", "all", "tools/list", `"cursor":"2"`, token), http.StatusOK, "-32602")
	want(t, "準備", f.mcp(f.first, "acme", "all", "server/discover", "", token), http.StatusOK, `"tools"`)

	want(t, "呼び出し", f.tool(f.first, "acme", "all", "chat_read", token), http.StatusOK, "chat.example:read")
	want(t, "上流のスコープ", f.tool(f.first, "acme", "all", "docs_write", token), http.StatusForbidden, "insufficient_scope")
	// 集約と上流の公開 URL の呼び出しを、同じ回数に数える。
	want(t, "一回目", f.tool(f.first, "acme", "all", "docs_read", token), http.StatusOK, "docs.example:read")
	want(t, "二回目", f.tool(f.first, "acme", "docs", "read", f.token("acme", "docs", "docs.read", nil)), http.StatusOK, "")
	want(t, "上限", f.tool(f.first, "acme", "all", "docs_read", token), http.StatusForbidden, "")

	sent := f.sentCount()
	for _, name := range []string{"chat_write", "other_read", "read", "chat_"} {
		want(t, "載せていないツール "+name, f.tool(f.first, "acme", "all", name, token), http.StatusOK, "-32602")
	}
	want(t, "トークンの宛先が上流", f.tool(f.first, "acme", "all", "chat_read", f.token("acme", "chat", "chat.use", nil)), http.StatusUnauthorized, "")
	want(t, "宛先の違うトークンで未知のツール", f.tool(f.first, "acme", "all", "other", f.token("acme", "chat", "chat.use", nil)), http.StatusUnauthorized, "")
	if f.sentCount() != sent {
		t.Fatal("拒否した要求が上流へ届いた")
	}

	f.mu.Lock()
	f.failing = "docs.example"
	f.mu.Unlock()
	if got := names(f.mcp(f.first, "acme", "all", "tools/list", "", token)); got != "chat_read" {
		t.Fatalf("一方の上流が失敗した一覧 = %q", got)
	}
	if audit := f.audit.String(); !strings.Contains(audit, `"upstream_path":"docs"`) || !strings.Contains(audit, `"aggregated_upstream":"chat"`) {
		t.Fatal("監査ログに、除いた上流か呼び出した上流がない")
	}
}

//spec:covers REQ-MCPGATEWAY-034, REQ-MCPGATEWAY-042: 集約は従来のバージョンの initialize に自分で答え、上流の規則で判定し、セッションの識別子を上流へ渡さない
func TestManagedAggregationServesLegacyClients(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_aggregation_legacy")
	admin := f.administrator("acme")
	admin.save(0, `{"upstreams":[`+fmt.Sprintf(docsUpstream, `"write":{"scopes":["docs.write"]},"read":{"scopes":["docs.read"]}`)+`],"aggregations":[{"path":"all","members":[{"upstream_path":"docs"}]}]}`, http.StatusOK)
	token := f.token("acme", "all", "docs.read", nil)
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	call := func(name string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":{}}}`
	}
	want(t, "接続", f.legacyAggregate(f.first, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`, token), http.StatusOK, `"protocolVersion":"2025-11-25"`)
	want(t, "通知", f.legacyAggregate(f.first, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, token), http.StatusAccepted, "")
	listed := f.legacyAggregate(f.first, list, token)
	want(t, "一覧", listed, http.StatusOK, `"docs_read"`)
	if strings.Contains(listed.Body.String(), "docs_write") {
		t.Fatalf("割当のないツールが一覧にある: %s", listed.Body)
	}
	want(t, "割当のないツール", f.legacyAggregate(f.first, call("docs_write"), token), http.StatusForbidden, "insufficient_scope")
	var session, version string
	f.mu.Lock()
	f.answers = map[string]http.HandlerFunc{"https://docs.example/mcp": func(w http.ResponseWriter, r *http.Request) {
		session, version = r.Header.Get("Mcp-Session-Id"), r.Header.Get("Mcp-Protocol-Version")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[],"called":"docs"}}`))
	}}
	f.mu.Unlock()
	want(t, "呼び出し", f.legacyAggregate(f.first, call("docs_read"), token), http.StatusOK, `"called":"docs"`)
	if session != "" || version != "2025-11-25" {
		t.Fatalf("上流が受けたセッション=%q バージョン=%q", session, version)
	}
}

//spec:covers REQ-MCPGATEWAY-034: 集約に載せられない構成を、理由とともに拒否する
func TestManagedAggregationRejectsUnsupportedMembers(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_aggregation_rejections")
	admin := f.administrator("acme")
	upstreams := []string{}
	members := []string{}
	for i := range 21 {
		upstreams = append(upstreams, fmt.Sprintf(`{"path":"u%d","upstream":"https://u.example/mcp","scopes":[]}`, i))
		members = append(members, fmt.Sprintf(`{"upstream_path":"u%d"}`, i))
	}
	for name, tc := range map[string]struct{ members, reason string }{
		"上流なし":    {"", "members must have 1 to 20 entries"},
		"21 件":    {strings.Join(members, ","), "members must have 1 to 20 entries"},
		"未知の上流":   {`{"upstream_path":"missing"}`, "does not name an upstream"},
		"二度載せる":   {`{"upstream_path":"u0"},{"upstream_path":"u0"}`, "listed twice"},
		"空のツール":   {`{"upstream_path":"u0","tools":[""]}`, "unique tool name"},
		"ツールの重複":  {`{"upstream_path":"u0","tools":["a","a"]}`, "unique tool name"},
		"ツールの空一覧": {`{"upstream_path":"u0","tools":[]}`, "omit it to include every tool"},
	} {
		t.Run(name, func(t *testing.T) {
			settings := `{"upstreams":[` + strings.Join(upstreams, ",") + `],"aggregations":[{"path":"all","members":[` + tc.members + `]}]}`
			if refused := admin.save(0, settings, http.StatusBadRequest); !strings.Contains(refused, tc.reason) {
				t.Fatalf("理由 %q がない: %s", tc.reason, refused)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-031: 起動時の設定と合わない保存済みの文書は、そのテナントの中継だけを止め、管理画面で直せる
func TestManagedInvalidDocumentStopsOnlyItsTenant(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_invalid")
	acme, beta := f.administrator("acme"), f.administrator("beta")
	acme.save(0, docsSettings(""), http.StatusOK)
	beta.save(0, docsSettings(""), http.StatusOK)
	if _, err := f.pool.Exec(t.Context(), "UPDATE "+f.schema+`.mcp_gateway_settings SET version=2, document=jsonb_set(document, '{upstreams,0,tools}', '{"pay":{"require_approval":true}}') WHERE updated_by='admin-1' AND tenant_id=(SELECT min(tenant_id::text)::uuid FROM `+f.schema+".mcp_gateway_settings)"); err != nil {
		t.Fatal(err)
	}
	waitForSettings()
	broken, healthy := acme, beta
	if w := f.tool(f.second, "acme", "docs", "read", f.token("acme", "docs", "docs.read docs.write", nil)); w.Code == http.StatusOK {
		broken, healthy = beta, acme
	}
	scope := "docs.read docs.write"
	want(t, "壊れたテナント", f.tool(f.second, broken.tenant, "docs", "read", f.token(broken.tenant, "docs", scope, nil)), http.StatusServiceUnavailable, "-32002")
	want(t, "ほかのテナント", f.tool(f.second, healthy.tenant, "docs", "read", f.token(healthy.tenant, "docs", scope, nil)), http.StatusOK, "")
	if stored := string(broken.call(http.MethodGet, "settings", nil, http.StatusOK)); !strings.Contains(stored, "require_approval") {
		t.Fatalf("管理画面で読めない: %s", stored)
	}
	broken.save(2, docsSettings(""), http.StatusOK)
	want(t, "直した後", f.tool(f.first, broken.tenant, "docs", "read", f.token(broken.tenant, "docs", scope, nil)), http.StatusOK, "")
}

//spec:covers REQ-MCPGATEWAY-036: IdMagic のテナントの永久削除の通知は、その本人の接続と識別子を消し、別の IdP のテナントは通知の受信口を持たない
func TestManagedSecurityEventPurgesConnections(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_events")
	admin := f.administrator("corp")
	connector := admin.createConnector()
	// 保存先が受け付けない文字は、障害ではなく入力の誤りとして返す。
	for _, text := range []string{`\u0000`, "\xff"} {
		refused := admin.call(http.MethodPost, "connectors", strings.Replace(managedConnector, "Example", "Bad"+text, 1), http.StatusBadRequest)
		if !strings.Contains(string(refused), "invalid_request") {
			t.Fatalf("保存できない文字の名前: %s", refused)
		}
	}
	admin.save(0, `{"upstreams":[{"path":"mail","upstream":"https://mail.example/mcp","scopes":["mail.read"],"connector_id":"`+connector+`"}],"aggregations":[]}`, http.StatusOK)
	const user = "11111111-1111-4111-8111-111111111111"
	_, cookie := f.login("corp", "connections", map[string]any{"sub": user})
	if cookie == nil {
		t.Fatal("接続画面のセッションがない")
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, http.NoBody)
		r.AddCookie(cookie)
		return serve(f.first, r)
	}
	screen := managedPublic + "/t/corp/connections"
	csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(get(screen).Body.String())
	if csrf == nil {
		t.Fatal("接続画面に CSRF の値がない")
	}
	start := httptest.NewRequest(http.MethodPost, screen+"/"+connector+"/authorize", strings.NewReader(url.Values{"csrf": {csrf[1]}}.Encode()))
	start.AddCookie(cookie)
	start.Header.Set("Origin", managedPublic)
	start.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	location, err := url.Parse(serve(f.first, start).Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	get(screen + "/" + connector + "/callback?" + url.Values{"code": {"c"}, "state": {location.Query().Get("state")}}.Encode())
	want(t, "接続した本人", f.tool(f.first, "corp", "mail", "read", f.token("corp", "mail", "mail.read", map[string]any{"sub": user})), http.StatusOK, "")
	want(t, "クライアント自身のトークン", f.tool(f.first, "corp", "mail", "read", f.token("corp", "mail", "mail.read", map[string]any{"sub": user, "client_id": user})), http.StatusForbidden, "")

	event := func(tenant string) *httptest.ResponseRecorder {
		issuer := managedIssuers[tenant]
		receiver := managedPublic + "/t/" + tenant + "/connections/security-events"
		signed := f.sign("PS256", "secevent+jwt", map[string]any{
			"iss": issuer, "aud": receiver, "jti": "purge", "iat": time.Now().Unix(), "sub_id": map[string]any{"format": "iss_sub", "iss": issuer, "sub": user},
			"events": map[string]any{"https://schemas.openid.net/secevent/risc/event-type/account-purged": map[string]any{}},
		})
		r := httptest.NewRequest(http.MethodPost, receiver, strings.NewReader(signed))
		r.Header.Set("Content-Type", "application/secevent+jwt")
		return serve(f.first, r)
	}
	if w := event("acme"); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("別の IdP の受信口: %d", w.Code)
	}
	if w := event("corp"); w.Code != http.StatusAccepted {
		t.Fatalf("SET: %d %s", w.Code, w.Body)
	}
	var remaining int
	if err := f.pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM "+f.schema+".mcp_gateway_subjects) + (SELECT count(*) FROM "+f.schema+".upstream_oauth_connections)").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("永久削除の後の行: %d %v", remaining, err)
	}
}

//spec:covers REQ-MCPGATEWAY-027: 必要なテーブルがなければ起動しない
func TestManagedGatewayNeedsItsSchema(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_schema")
	if _, err := f.pool.Exec(t.Context(), "DROP TABLE "+f.schema+".mcp_gateway_subjects"); err != nil {
		t.Fatal(err)
	}
	if server, err := mcpgateway.LoadContext(t.Context(), f.config, f.audit); err == nil {
		server.Close()
		t.Fatal("テーブルがないのに起動した")
	} else if !strings.Contains(err.Error(), "schema is unavailable") {
		t.Fatal(err)
	}
}
