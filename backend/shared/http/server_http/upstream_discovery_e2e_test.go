package server_http_test

// 中継先の URL から認可サーバーを検出し、クライアントを自動で登録し、本人の連携を経てツールを
// 呼ぶまでを、管理者と本人の公開の操作だけで通す。

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

const (
	discoveredResource = "https://notes.example/mcp"
	discoveredIssuer   = "https://login.notes.example/tenant"
	discoveredSecret   = "issued-by-the-authorization-server"
)

// discoveredUpstream は、保護リソースのメタデータを持つ MCP サーバーと、その認可サーバーを演じる。
// 認可サーバーは、登録したクライアント、リダイレクト URL、resource、PKCE を照合する。
type discoveredUpstream struct {
	t *testing.T
	// cimd は、CIMD に対応し、動的な登録に対応しない認可サーバーを演じることを表す。
	cimd bool
	// document は、認可サーバーが IdMagic からクライアント ID の文書を読む口である。
	document  func(clientID string) map[string]any
	redirects map[string]string
	challenge string
	calls     []string
}

func (u *discoveredUpstream) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	reply := func(status int, body map[string]any) {
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(body); err != nil {
			u.t.Error(err)
		}
	}
	switch r.URL.String() {
	case discoveredResource:
		authorization := r.Header.Get("Authorization")
		if authorization == "" {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://notes.example/.well-known/custom", scope="notes.read"`)
			reply(http.StatusUnauthorized, map[string]any{})
			break
		}
		u.calls = append(u.calls, authorization)
		reply(http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{}})
	case "https://notes.example/.well-known/custom":
		reply(http.StatusOK, map[string]any{"resource": discoveredResource, "authorization_servers": []string{discoveredIssuer}, "scopes_supported": []string{"notes.read", "notes.write"}})
	case "https://login.notes.example/.well-known/oauth-authorization-server/tenant":
		metadata := map[string]any{
			"issuer": discoveredIssuer, "authorization_endpoint": discoveredIssuer + "/authorize", "token_endpoint": discoveredIssuer + "/token",
			"code_challenge_methods_supported": []string{"S256"}, "authorization_response_iss_parameter_supported": true,
		}
		if u.cimd {
			metadata["client_id_metadata_document_supported"] = true
			metadata["token_endpoint_auth_methods_supported"] = []string{"none"}
		} else {
			metadata["registration_endpoint"] = discoveredIssuer + "/register"
			metadata["token_endpoint_auth_methods_supported"] = []string{"client_secret_post"}
		}
		reply(http.StatusOK, metadata)
	case discoveredIssuer + "/register":
		var body struct {
			RedirectURIs []string `json:"redirect_uris"`
			AuthMethod   string   `json:"token_endpoint_auth_method"`
			Application  string   `json:"application_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.RedirectURIs) != 1 || body.AuthMethod != "client_secret_post" || body.Application != "web" {
			u.t.Errorf("registration request: %+v, %v", body, err)
		}
		u.redirects["dynamic-client"] = body.RedirectURIs[0]
		reply(http.StatusCreated, map[string]any{"client_id": "dynamic-client", "client_secret": discoveredSecret, "client_secret_expires_at": 0})
	case discoveredIssuer + "/token":
		_ = r.ParseForm()
		verifier := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		redirect, registered := u.redirects[r.PostForm.Get("client_id")]
		if !registered || redirect != r.PostForm.Get("redirect_uri") || r.PostForm.Get("resource") != discoveredResource ||
			base64.RawURLEncoding.EncodeToString(verifier[:]) != u.challenge || u.cimd == (r.PostForm.Get("client_secret") == discoveredSecret) || r.Header.Get("Authorization") != "" {
			reply(http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
			break
		}
		reply(http.StatusOK, map[string]any{"access_token": "notes-token", "token_type": "Bearer", "expires_in": 3600})
	default:
		return nil, fmt.Errorf("unexpected upstream request: %s", r.URL)
	}
	return w.Result(), nil
}

// authorize は利用者の同意の後の戻りを演じ、コールバックのクエリを返す。
func (u *discoveredUpstream) authorize(rawURL string) url.Values {
	u.t.Helper()
	authorization, err := url.Parse(rawURL)
	if err != nil {
		u.t.Fatal(err)
	}
	query := authorization.Query()
	clientID := query.Get("client_id")
	if u.cimd {
		document := u.document(clientID)
		if document["client_id"] != clientID || document["token_endpoint_auth_method"] != "none" {
			u.t.Fatalf("client metadata document: %v", document)
		}
		u.redirects[clientID] = document["redirect_uris"].([]any)[0].(string)
	}
	if !strings.HasPrefix(rawURL, discoveredIssuer+"/authorize?") || u.redirects[clientID] != query.Get("redirect_uri") || query.Get("resource") != discoveredResource || query.Get("scope") != "notes.read" {
		u.t.Fatalf("authorization request: %s", rawURL)
	}
	u.challenge = query.Get("code_challenge")
	return url.Values{"state": {query.Get("state")}, "code": {"code"}, "iss": {discoveredIssuer}}
}

//spec:covers REQ-UPSTREAMOAUTH-020, REQ-UPSTREAMOAUTH-021, REQ-UPSTREAMOAUTH-022, REQ-UPSTREAMOAUTH-004, REQ-UPSTREAMOAUTH-005: クライアント ID の文書に対応する認可サーバーを検出して登録し、本人の連携の後にツールを呼べる。
func TestDiscoveredUpstreamConnectsWithAClientMetadataDocument(t *testing.T) {
	t.Parallel()
	testDiscoveredUpstream(t, "client_id_metadata_document")
}

//spec:covers REQ-UPSTREAMOAUTH-020, REQ-UPSTREAMOAUTH-021: 動的な登録だけに対応する認可サーバーを検出して登録し、本人の連携の後にツールを呼べる。
func TestDiscoveredUpstreamConnectsWithDynamicRegistration(t *testing.T) {
	t.Parallel()
	testDiscoveredUpstream(t, "dynamic")
}

func testDiscoveredUpstream(t *testing.T, method string) {
	t.Helper()
	upstream := &discoveredUpstream{t: t, cimd: method == "client_id_metadata_document", redirects: map[string]string{}}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithUpstreamOAuth(&http.Client{Transport: upstream}), stack.WithAudit())
	upstream.document = func(clientID string) map[string]any {
		recorder := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, clientID, http.NoBody))
		var document map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &document); err != nil || recorder.Code != http.StatusOK {
			t.Fatalf("client metadata document: %d %s", recorder.Code, recorder.Body.String())
		}
		return document
	}
	discovery := f.request(t, "POST", "/api/admin/v1/upstream-oauth/discoveries", map[string]any{"url": discoveredResource}, f.admin, 200)
	server, _ := discovery["authorization_server"].(map[string]any)
	if discovery["authentication"] != "upstream_oauth" || server["issuer"] != discoveredIssuer || server["registration_method"] != method || fmt.Sprint(server["scopes"]) != "[notes.read]" {
		t.Fatalf("discovery: %v", discovery)
	}
	created := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Notes", "dpop_bound_access_tokens_required": false,
		"relay": map[string]any{
			"path": "notes", "upstream_url": discoveredResource, "authentication": "upstream_oauth", "gateway_rules": readOnlyGatewayRules,
			"discovered_connector": map[string]any{"name": "Notes", "issuer": server["issuer"], "allowed_scopes": server["scopes"]},
		},
	}, f.admin, 201)
	connectors := f.request(t, "GET", "/api/admin/v1/upstream-oauth/connectors", nil, f.admin, 200)["items"].([]any)
	if shown := fmt.Sprint(connectors, created); len(connectors) != 1 || strings.Contains(shown, discoveredSecret) {
		t.Fatalf("connectors: %s", shown)
	}
	connector := connectors[0].(map[string]any)
	if connector["registration_method"] != method || connector["issuer"] != discoveredIssuer || connector["resource"] != discoveredResource {
		t.Fatalf("connector: %v", connector)
	}
	alice := f.user(t, "notes-alice")
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": created["id"], "relation": "use_all", "subject_type": "user", "subject_id": alice}}}, f.admin, 200)
	resource := setupString(t, created, "resource")
	client, key := f.keyClient(t, "mcp.read", "authorization_code")
	code, cookie := f.login(t, "notes-alice", client, "mcp.read", map[string]string{"resource": resource})
	issued := f.signedForm(t, key, client, "/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect}, "code_verifier": {setupVerifier}, "resource": {resource}}, 200)
	token := setupString(t, issued, "access_token")
	managedMcpCall(t, f, resource, token, "read_document", http.StatusForbidden)

	connectorID := setupString(t, connector, "id")
	start := f.request(t, "POST", "/api/account/v1/upstream-oauth/connections/"+connectorID+"/authorize", map[string]any{}, cookie, 200)
	callback := httptest.NewRequest("GET", stack.Issuer+"/realms/default/api/upstream-oauth/v1/callback/"+connectorID+"?"+upstream.authorize(setupString(t, start, "authorization_url")).Encode(), http.NoBody)
	callback.AddCookie(cookie)
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, callback)
	if !strings.Contains(recorder.Header().Get("Location"), "result=linked") {
		t.Fatalf("callback: %d %s", recorder.Code, recorder.Header().Get("Location"))
	}
	managedMcpCall(t, f, resource, token, "read_document", http.StatusOK)
	if len(upstream.calls) != 1 || upstream.calls[0] != "Bearer notes-token" {
		t.Fatalf("upstream calls: %v", upstream.calls)
	}
}
