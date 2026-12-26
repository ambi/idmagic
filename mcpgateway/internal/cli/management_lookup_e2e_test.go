package cli_test

// 管理画面からの検出、自動登録、ツール名の取得と、流量の制限を、管理の構成の正式な入口で確かめる。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const (
	notesUpstream = "https://notes.example/mcp"
	notesIssuer   = "https://login.example"
)

// answer は URL の応答を差し替える。
func (f *managedFixture) answer(target string, handler http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.answers == nil {
		f.answers = map[string]http.HandlerFunc{}
	}
	f.answers[target] = handler
}

func document(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// publishNotes は、認可サーバーを宣言する MCP サーバーを演じる。metadata は認可サーバーのメタデータに足す項目である。
func (f *managedFixture) publishNotes(authorizationServer, metadata string) {
	f.answer(notesUpstream, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer notes-access" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"search","annotations":{"readOnlyHint":true}}]}}`))
	})
	f.answer("https://notes.example/.well-known/oauth-protected-resource/mcp", document(http.StatusOK,
		fmt.Sprintf(`{"resource":%q,"authorization_servers":[%q],"scopes_supported":["notes.read"]}`, notesUpstream, authorizationServer)))
	f.answer(notesIssuer+"/.well-known/oauth-authorization-server", document(http.StatusOK, fmt.Sprintf(
		`{"issuer":%[1]q,"authorization_endpoint":"%[1]s/authorize","token_endpoint":"%[1]s/token","code_challenge_methods_supported":["S256"],"authorization_response_iss_parameter_supported":true%[2]s}`, notesIssuer, metadata)))
	f.answer(notesIssuer+"/token", document(http.StatusOK, `{"access_token":"notes-access","token_type":"Bearer","refresh_token":"notes-refresh","expires_in":3600}`))
}

type connectorView struct {
	ID                 string `json:"id"`
	ClientID           string `json:"client_id"`
	Issuer             string `json:"issuer"`
	RegistrationMethod string `json:"registration_method"`
	TokenEndpoint      string `json:"token_endpoint"`
}

// connect は管理者と同じ本人として外部サービスへ接続する。認可応答の iss は issuer である。
func (f *managedFixture) connect(tenant, connector, issuer string, claims map[string]any) (redirect string) {
	f.t.Helper()
	_, cookie := f.login(tenant, "connections", claims)
	if cookie == nil {
		f.t.Fatal("接続画面のセッションがない")
	}
	screen := managedPublic + "/t/" + tenant + "/connections"
	send := func(r *http.Request) *httptest.ResponseRecorder {
		r.AddCookie(cookie)
		return serve(f.first, r)
	}
	csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(send(httptest.NewRequest(http.MethodGet, screen, http.NoBody)).Body.String())
	if csrf == nil {
		f.t.Fatal("接続画面に CSRF の値がない")
	}
	start := httptest.NewRequest(http.MethodPost, screen+"/"+connector+"/authorize", strings.NewReader(url.Values{"csrf": {csrf[1]}}.Encode()))
	start.Header.Set("Origin", managedPublic)
	start.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	location, err := url.Parse(send(start).Header().Get("Location"))
	if err != nil {
		f.t.Fatal(err)
	}
	callback := url.Values{"code": {"c"}, "state": {location.Query().Get("state")}}
	if issuer != "" {
		callback.Set("iss", issuer)
	}
	return send(httptest.NewRequest(http.MethodGet, screen+"/"+connector+"/callback?"+callback.Encode(), http.NoBody)).Header().Get("Location")
}

//spec:covers REQ-UPSTREAMOAUTH-020, REQ-UPSTREAMOAUTH-021, REQ-UPSTREAMOAUTH-022, REQ-UPSTREAMOAUTH-004, REQ-MCPGATEWAY-039: 管理者が接続先の URL だけから認可サーバーを検出し、確かめた発行者へ文書で登録し、iss を照合して接続し、自分の接続でツール名を取得できる
func TestManagedDiscoveryRegistersAndConnects(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_discovery")
	admin := f.administrator("acme")
	f.publishNotes(notesIssuer, `,"client_id_metadata_document_supported":true`)

	found := string(admin.call(http.MethodPost, "discoveries", `{"url":"`+notesUpstream+`"}`, http.StatusOK))
	for _, expected := range []string{`"authentication":"upstream_oauth"`, `"issuer":"` + notesIssuer + `"`, `"registration_method":"client_id_metadata_document"`, `"scopes":["notes.read"]`} {
		if !strings.Contains(found, expected) {
			t.Fatalf("検出に %s がない: %s", expected, found)
		}
	}
	if listed := string(admin.call(http.MethodGet, "connectors", nil, http.StatusOK)); strings.Contains(listed, "notes") {
		t.Fatalf("検出がコネクタを保存した: %s", listed)
	}
	registration := func(issuer string) string {
		return fmt.Sprintf(`{"name":"Notes","upstream":%q,"issuer":%q,"allowed_scopes":["notes.read"]}`, notesUpstream, issuer)
	}
	if refused := string(admin.call(http.MethodPost, "connectors/discovered", registration("https://other.example"), http.StatusConflict)); !strings.Contains(refused, "authorization_server_changed") {
		t.Fatalf("確かめていない発行者: %s", refused)
	}
	var connector connectorView
	if err := json.Unmarshal(admin.call(http.MethodPost, "connectors/discovered", registration(notesIssuer), http.StatusCreated), &connector); err != nil {
		t.Fatal(err)
	}
	screen := managedPublic + "/t/acme/connections/" + connector.ID
	if connector.ClientID != screen+"/client" || connector.Issuer != notesIssuer || connector.TokenEndpoint != notesIssuer+"/token" {
		t.Fatalf("登録したコネクタ: %+v", connector)
	}
	// 認可サーバーは、認証なしで文書を読む。
	published := serve(f.second, httptest.NewRequest(http.MethodGet, connector.ClientID, http.NoBody))
	want(t, "クライアントの文書", published, http.StatusOK, `"redirect_uris":["`+screen+`/callback"]`)
	if body := published.Body.String(); !strings.Contains(body, `"client_id":"`+connector.ClientID+`"`) || !strings.Contains(body, `"token_endpoint_auth_method":"none"`) || strings.Contains(body, "Notes") || strings.Contains(body, "notes.read") {
		t.Fatalf("クライアントの文書: %s", body)
	}
	manual := admin.createConnector()
	for name, path := range map[string]string{
		"別のテナント": "/t/beta/connections/" + connector.ID, "手で登録したコネクタ": "/t/acme/connections/" + manual, "識別子でない値": "/t/acme/connections/x",
	} {
		want(t, name, serve(f.first, httptest.NewRequest(http.MethodGet, managedPublic+path+"/client", http.NoBody)), http.StatusNotFound, "")
	}
	bound := fmt.Sprintf(`{"version":1,"name":"Notes","status":"active","authorization_endpoint":"%[1]s/authorize","token_endpoint":"https://attacker.example/token","client_id":%[2]q,"token_endpoint_auth_method":"none","allowed_scopes":["notes.read"]}`, notesIssuer, connector.ClientID)
	admin.call(http.MethodPut, "connectors/"+connector.ID, bound, http.StatusBadRequest)
	admin.call(http.MethodPut, "connectors/"+connector.ID, strings.Replace(bound, "https://attacker.example/token", notesIssuer+"/token", 1), http.StatusOK)

	listing := fmt.Sprintf(`{"upstream":%q,"connector_id":%q}`, notesUpstream, connector.ID)
	if before := string(admin.call(http.MethodPost, "tool-listings", listing, http.StatusOK)); !strings.Contains(before, `"status":"connection_required"`) && !strings.Contains(before, `"status":"forbidden"`) {
		t.Fatalf("接続の前: %s", before)
	}
	for _, issuer := range []string{"", "https://other.example"} {
		if location := f.connect("acme", connector.ID, issuer, map[string]any{"oid": "root"}); strings.Contains(location, "result=linked") {
			t.Fatalf("iss=%q の応答を受け入れた: %s", issuer, location)
		}
	}
	if location := f.connect("acme", connector.ID, notesIssuer, map[string]any{"oid": "root"}); !strings.Contains(location, "result=linked") {
		t.Fatalf("接続: %s", location)
	}
	// 管理画面のログインは、接続画面と同じクレームで本人を選ぶ。
	_, cookie := f.login("acme", "admin", map[string]any{"roles": "gateway-admin", "oid": "root"})
	owner := &administrator{f: f, tenant: "acme", cookie: cookie}
	var session struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(owner.call(http.MethodGet, "session", nil, http.StatusOK), &session); err != nil {
		t.Fatal(err)
	}
	owner.csrf = session.CSRF
	want := `{"status":"fetched","tools":[{"name":"search","read_only_hint":true}],"complete":true}`
	if listed := strings.TrimSpace(string(owner.call(http.MethodPost, "tool-listings", listing, http.StatusOK))); listed != want {
		t.Fatalf("本人の接続での取得: %s", listed)
	}
	if other := string(admin.call(http.MethodPost, "tool-listings", listing, http.StatusOK)); strings.Contains(other, "fetched") {
		t.Fatalf("本人を表すクレームのない管理者が、ほかの本人の接続を使った: %s", other)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-020: テナントの IdP を信頼する接続先を見分け、検出できない理由と、使えない URL を区別する
func TestManagedDiscoveryOutcomes(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_discovery_outcomes")
	admin := f.administrator("acme")
	f.publishNotes(managedIssuers["acme"], "")
	discover := func(target string, status int) string {
		return string(admin.call(http.MethodPost, "discoveries", fmt.Sprintf(`{"url":%q}`, target), status))
	}
	if found := discover(notesUpstream, http.StatusOK); !strings.Contains(found, `"authentication":"tenant_token"`) {
		t.Fatalf("テナントの IdP: %s", found)
	}
	f.publishNotes(notesIssuer, `,"issuer":"https://other.example"`)
	if found := discover(notesUpstream, http.StatusOK); !strings.Contains(found, `"failure":"issuer_mismatch"`) {
		t.Fatalf("発行者の不一致: %s", found)
	}
	for _, target := range []string{"http://notes.example/mcp", "https://127.0.0.1/mcp", ""} {
		if refused := discover(target, http.StatusBadRequest); !strings.Contains(refused, "invalid_request") {
			t.Fatalf("%q: %s", target, refused)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-039: 資格情報を付けずにページをたどり、取得できない理由を分け、管理者ごとに回数を制限する
func TestManagedToolListing(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_tools")
	admin := f.administrator("acme")
	list := func(target string) string {
		return strings.TrimSpace(string(admin.call(http.MethodPost, "tool-listings", fmt.Sprintf(`{"upstream":%q}`, target), http.StatusOK)))
	}
	if listed := list("https://docs.example/mcp"); !strings.HasPrefix(listed, `{"status":"fetched","tools":[{"name":"read"},{"name":"write"},`) || !strings.HasSuffix(listed, `"complete":true}`) {
		t.Fatalf("二ページの一覧: %s", listed)
	}
	if last := f.sent[len(f.sent)-1]; last != "docs.example tools/list" {
		t.Fatalf("上流へ送った要求: %q", last)
	}
	tools := func(names ...string) string {
		listed := []string{}
		for _, name := range names {
			listed = append(listed, fmt.Sprintf(`{"name":%q}`, name))
		}
		return `{"jsonrpc":"2.0","id":1,"result":{"tools":[` + strings.Join(listed, ",") + `]}}`
	}
	many := []string{}
	for i := range 101 {
		many = append(many, fmt.Sprintf("tool-%d", i))
	}
	endless := 0
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"401":     {document(http.StatusUnauthorized, ""), `{"status":"unauthorized","complete":false}`},
		"403":     {document(http.StatusForbidden, ""), `{"status":"forbidden","complete":false}`},
		"500":     {document(http.StatusInternalServerError, ""), `{"status":"invalid_response","complete":false}`},
		"本文の誤り":   {document(http.StatusOK, "<html>"), `{"status":"invalid_response","complete":false}`},
		"大きすぎる本文": {document(http.StatusOK, strings.Repeat(" ", 4<<20)+tools("a")), `{"status":"invalid_response","complete":false}`},
		"空の名前":    {document(http.StatusOK, tools("a", "")), `{"status":"invalid_response","complete":false}`},
		"長い名前":    {document(http.StatusOK, tools(strings.Repeat("x", 129))), `{"status":"invalid_response","complete":false}`},
		"名前の重複":   {document(http.StatusOK, tools("a", "a")), `{"status":"invalid_response","complete":false}`},
		"101 件":   {document(http.StatusOK, tools(many...)), `{"name":"tool-99"}],"complete":false}`},
		"終わらない一覧": {func(w http.ResponseWriter, _ *http.Request) {
			endless++
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"t%d"}],"nextCursor":"more"}}`, endless)
		}, `{"name":"t10"}],"complete":false}`},
	} {
		f.answer("https://odd.example/mcp", tc.handler)
		if listed := list("https://odd.example/mcp"); !strings.HasSuffix(listed, tc.want) {
			t.Errorf("%s: %.300s", name, listed)
		}
	}
	f.mu.Lock()
	f.failing = "docs.example"
	f.mu.Unlock()
	if listed := list("https://docs.example/mcp"); !strings.Contains(listed, `"status":"unreachable"`) {
		t.Fatalf("届かない上流: %s", listed)
	}
	for _, target := range []string{"ftp://docs.example", "https://user@docs.example/mcp", "/mcp"} {
		admin.call(http.MethodPost, "tool-listings", fmt.Sprintf(`{"upstream":%q}`, target), http.StatusBadRequest)
	}

	// ここまでに 15 回使った。検出と合わせて 20 回を超えると、外へ接続しない。
	for range 5 {
		admin.call(http.MethodPost, "discoveries", `{"url":""}`, http.StatusBadRequest)
	}
	sent := f.sentCount()
	limited := serve(f.first, admin.request(http.MethodPost, "tool-listings", `{"upstream":"https://docs.example/mcp"}`))
	requireContract(t, http.MethodPost, "tool-listings", limited)
	want(t, "回数の超過", limited, http.StatusTooManyRequests, "too_many_requests")
	if limited.Header().Get("Retry-After") == "" || f.sentCount() != sent {
		t.Fatalf("回数の超過: %v", limited.Header())
	}
	f.administrator("beta").call(http.MethodPost, "tool-listings", `{"upstream":"https://chat.example/mcp"}`, http.StatusOK)
}

//spec:covers REQ-MCPGATEWAY-040: 一つのテナントが同時の要求を使い切っても、ほかのテナントの中継は続き、終わった要求の分を再び受け付ける
func TestManagedTenantConcurrencyDoesNotStopOthers(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_concurrency")
	const scope = "docs.read docs.write"
	entered, finish := make(chan struct{}), make(chan struct{})
	f.answer("https://slow.example/mcp", func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-finish
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	})
	for _, tenant := range []string{"acme", "beta"} {
		f.administrator(tenant).save(0, `{"upstreams":[{"path":"slow","upstream":"https://slow.example/mcp","scopes":["docs.read"]},{"path":"docs","upstream":"https://docs.example/mcp","scopes":["docs.read"]}],"aggregations":[]}`, http.StatusOK)
	}
	slow := f.token("acme", "slow", scope, nil)
	done := make(chan int, 2)
	for range 2 {
		go func() { done <- f.tool(f.first, "acme", "slow", "read", slow).Code }()
		<-entered
	}
	docs := f.token("acme", "docs", scope, nil)
	want(t, "上限に達したテナント", f.tool(f.first, "acme", "docs", "read", docs), http.StatusTooManyRequests, "-32000")
	want(t, "ほかのテナント", f.tool(f.first, "beta", "docs", "read", f.token("beta", "docs", scope, nil)), http.StatusOK, "docs.example:read")
	want(t, "無効なトークン", f.tool(f.first, "acme", "docs", "read", "invalid"), http.StatusUnauthorized, "")
	close(finish)
	for range 2 {
		if status := <-done; status != http.StatusOK {
			t.Fatalf("進行中だった要求: %d", status)
		}
	}
	want(t, "終わった後", f.tool(f.first, "acme", "docs", "read", docs), http.StatusOK, "")
}

//spec:covers REQ-MCPGATEWAY-040: 公開パスごとの回数を超えた要求を上流へ送らず、無効なトークンの要求を数えず、ほかの公開パスとテナントを止めない
func TestManagedRequestRateIsPerPublicPath(t *testing.T) {
	t.Parallel()
	f := newManagedFixture(t, "gateway_managed_rate")
	const scope = "docs.read docs.write"
	upstreams := `{"upstreams":[` + fmt.Sprintf(docsUpstream, "") + `,` + strings.Replace(fmt.Sprintf(docsUpstream, ""), `"path":"docs"`, `"path":"other"`, 1) + `],"aggregations":[]}`
	f.administrator("acme").save(0, upstreams, http.StatusOK)
	f.administrator("beta").save(0, upstreams, http.StatusOK)
	token := f.token("acme", "docs", scope, nil)
	for range 5 {
		want(t, "無効なトークン", f.tool(f.first, "acme", "docs", "read", "invalid"), http.StatusUnauthorized, "")
	}
	for range 60 {
		want(t, "上限の中", f.tool(f.first, "acme", "docs", "read", token), http.StatusOK, "")
	}
	sent := f.sentCount()
	limited := f.tool(f.first, "acme", "docs", "read", token)
	want(t, "超過", limited, http.StatusTooManyRequests, "-32000")
	if limited.Header().Get("Retry-After") == "" || f.sentCount() != sent {
		t.Fatalf("超過: %v", limited.Header())
	}
	want(t, "ほかの公開パス", f.tool(f.first, "acme", "other", "read", f.token("acme", "other", scope, nil)), http.StatusOK, "")
	want(t, "ほかのテナント", f.tool(f.first, "beta", "docs", "read", f.token("beta", "docs", scope, nil)), http.StatusOK, "")
}
