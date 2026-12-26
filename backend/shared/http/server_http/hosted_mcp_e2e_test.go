package server_http_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
)

const (
	vaultAPIOrigin    = "https://api.upstream.example"
	vaultTokenURL     = "https://idp.upstream.example/token"
	vaultAuthorizeURL = "https://idp.upstream.example/authorize"
	vaultRevokeURL    = "https://idp.upstream.example/revoke"
)

type managedMcpTransport func(*http.Request) (*http.Response, error)

func (f managedMcpTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// readOnlyGatewayRules はマネージド型の規則で、read_document に read のスコープだけを求める。
var readOnlyGatewayRules = map[string]any{"tools": map[string]any{"read_document": map[string]any{"scopes": []string{"read"}}}}

type managedMcpTrackedBody struct {
	io.ReadCloser
	closed *bool
}

func (b managedMcpTrackedBody) Close() error {
	*b.closed = true
	return b.ReadCloser.Close()
}

func managedMcpCall(t *testing.T, f *publicSetupPath, resource, token, name string, want int, arguments ...string) *httptest.ResponseRecorder {
	t.Helper()
	args := "{}"
	if len(arguments) > 0 {
		args = arguments[0]
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request := httptest.NewRequest(http.MethodPost, resource, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "tools/call")
	request.Header.Set("Mcp-Name", name)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Cookie", "private=session")
	request.Header.Set("X-Request-ID", "caller-chosen")
	request.Header.Set("Forwarded", "for=internal")
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	if recorder.Code != want {
		t.Fatalf("managed MCP %s: status=%d, body=%s; want %d", resource, recorder.Code, recorder.Body.String(), want)
	}
	return recorder
}

//spec:covers REQ-OAUTH2-091, REQ-OAUTH2-092, REQ-OAUTH2-127, REQ-OAUTH2-130, REQ-OAUTH2-131, REQ-OAUTH2-132: 二つの公開 URL と集約から上流ごとの資格情報で呼び出し、割当取消と上流の故障を独立に扱い、集約の同意に上流の接続先名を示す。
func TestHostedMcpMultipleUpstreamsAndAggregation(t *testing.T) {
	t.Parallel()
	const first = "https://first.example/mcp"
	const second = "https://second.example/mcp"
	var firstUnavailable atomic.Bool
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == first && firstUnavailable.Load() {
			return nil, fmt.Errorf("first upstream unavailable")
		}
		if r.URL.String() != first && r.URL.String() != second {
			t.Errorf("unexpected upstream: %s", r.URL)
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "DPoP ")
		claims := unverifiedClaims(t, token)
		if claims["aud"] != r.URL.String() || r.Header.Get("DPoP") == "" {
			t.Errorf("wrong upstream credential: %v", claims)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		result := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"result":{"upstream":%q}}`, r.URL.String())
		if strings.Contains(string(body), `"method":"tools/list"`) {
			result = `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"read_document","inputSchema":{"type":"object"}}]}}`
		} else if r.Header.Get("Mcp-Name") != "read_document" || !strings.Contains(string(body), `"name":"read_document"`) {
			t.Errorf("tool name not restored: %s", body)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(result))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	owner := f.user(t, "aggregate-owner")
	agentClient, key := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	register := func(name, resource string) map[string]any {
		return f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": name, "resource": resource, "scopes": []string{"read"}}, f.admin, 201)
	}
	register("First upstream", first)
	register("Second upstream", second)
	base := stack.Issuer + "/realms/default/mcp/"
	a, b, all := register("First", base+"first"), register("Second", base+"second"), register("All", base+"all")
	upstream := func(path, url string, resource map[string]any) map[string]any {
		return map[string]any{"path": path, "resource_server_id": resource["id"], "upstream_url": url, "authentication": "token_exchange", "gateway_rules": readOnlyGatewayRules}
	}
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{
		"name": "Multiple upstreams", "hosting": "managed", "client_id": gatewayClient,
		"upstreams":    []any{upstream("first", first, a), upstream("second", second, b)},
		"aggregations": []any{map[string]any{"path": "all", "resource_server_id": all["id"], "members": []any{map[string]any{"upstream_path": "first"}, map[string]any{"upstream_path": "second"}}}},
	}, f.admin, 201)
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": all["id"], "relation": "use", "subject_type": "user", "subject_id": owner}}}, f.admin, 200)
	browserClient, _ := f.keyClient(t, "read", "authorization_code")
	browser := f.s.Browser(t, "default")
	_ = browser.Authorize(t, stack.AuthorizationQuery(setupVerifier, map[string]string{
		"client_id": browserClient, "redirect_uri": setupRedirect, "scope": "read", "resource": base + "all", "prompt": "consent",
	})).Body.Close()
	browser.SignIn(t, "aggregate-owner", setupPassword)
	transaction := browser.Transaction(t)
	if !reflectStrings(transaction["aggregation_resource_names"], "First", "Second") {
		t.Fatalf("aggregation consent: %v", transaction)
	}
	browser.Consent(t, "allow")
	assignment := func(server map[string]any) map[string]any {
		return map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "scopes": []string{"read"}, "subject_type": "agent", "subject_id": agent}
	}
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{assignment(a), assignment(b), assignment(all)}}, f.admin, 200)
	issue := func(path string) string {
		return setupString(t, f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {base + path}}, 200), "access_token")
	}
	at, bt, aggregateToken := issue("first"), issue("second"), issue("all")
	call := func(path, token, name, expected string) {
		t.Helper()
		rec := managedMcpCall(t, f, base+path, token, name, 200)
		if !strings.Contains(rec.Body.String(), expected) {
			t.Fatalf("wrong upstream response: %s", rec.Body)
		}
	}
	list := func(want ...string) {
		t.Helper()
		req := httptest.NewRequest("POST", base+"all", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Mcp-Protocol-Version", "2026-07-28")
		req.Header.Set("Mcp-Method", "tools/list")
		req.Header.Set("Authorization", "Bearer "+aggregateToken)
		rec := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(rec, req)
		var result struct {
			Result struct{ Tools []struct{ Name string } }
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Result.Tools) != len(want) {
			t.Fatalf("aggregate list: %d %s", rec.Code, rec.Body)
		}
		for i, name := range want {
			if result.Result.Tools[i].Name != name {
				t.Fatalf("aggregate tool name: %v, want %s", result.Result.Tools, name)
			}
		}
	}
	call("first", at, "read_document", first)
	call("second", bt, "read_document", second)
	list("first_read_document", "second_read_document")
	call("all", aggregateToken, "first_read_document", first)
	call("all", aggregateToken, "second_read_document", second)
	firstUnavailable.Store(true)
	list("second_read_document")
	call("all", aggregateToken, "second_read_document", second)
	firstUnavailable.Store(false)
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"deletes": []any{assignment(a)}}, f.admin, 200)
	call("first", at, "read_document", first)
	managedMcpCall(t, f, base+"all", aggregateToken, "first_read_document", 403)
	call("second", bt, "read_document", second)
	list("second_read_document")
}

//spec:covers REQ-OAUTH2-140, REQ-OAUTH2-092: 接続先を一度登録するだけで、利用を割り当てた Agent が公開 URL のトークンで上流のツールを呼び、上流は自分宛ての DPoP 付きトークンを受ける。
//verify:operation CreateAdminMcpResourceServer: relay を指定した登録から上流の呼び出しまで
func TestHostedMcpRelayRegisteredInOneStep(t *testing.T) {
	t.Parallel()
	const upstream = "https://wiki.example/mcp"
	var reached atomic.Int32
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		claims := unverifiedClaims(t, strings.TrimPrefix(r.Header.Get("Authorization"), "DPoP "))
		if r.URL.String() != upstream || claims["aud"] != upstream || r.Header.Get("DPoP") == "" {
			t.Errorf("wrong upstream request: %s %v", r.URL, claims)
		}
		reached.Add(1)
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{"from":"wiki"}}`)),
		}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	owner := f.user(t, "relay-owner")
	agentClient, key := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Wiki", "scopes": []string{"read"}, "dpop_bound_access_tokens_required": false,
		"relay": map[string]any{"path": "wiki", "upstream_url": upstream, "authentication": "token_exchange", "gateway_rules": readOnlyGatewayRules},
	}, f.admin, http.StatusCreated)
	resource := setupString(t, server, "resource")
	if resource != stack.Issuer+"/realms/default/mcp/wiki" {
		t.Fatalf("public URL = %s", resource)
	}
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{
		"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "scopes": []string{"read"}, "subject_type": "agent", "subject_id": agent,
	}}}, f.admin, http.StatusOK)
	token := setupString(t, f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, http.StatusOK), "access_token")
	if response := managedMcpCall(t, f, resource, token, "read_document", http.StatusOK); !strings.Contains(response.Body.String(), `"from":"wiki"`) || reached.Load() != 1 {
		t.Fatalf("upstream reached %d times: %s", reached.Load(), response.Body)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-016, REQ-OAUTH2-092, REQ-OAUTH2-101: 本人の連携と復旧の案内を通し、別本人の接続へ退避せず、401 の MCP 操作を再送しない。
func TestHostedMcpUsesOnlyTheDelegatingUsersVaultConnection(t *testing.T) {
	t.Parallel()
	testHostedMcpUsesOnlyTheDelegatingUsersConnection(t, false)
}

//spec:covers REQ-OAUTH2-135, REQ-OAUTH2-136: REST の上流は登録した操作だけを実行し、本人の接続とツールに必要なスコープの両方を求める。
func TestHostedRESTUsesOnlyTheDelegatingUsersConnection(t *testing.T) {
	t.Parallel()
	testHostedMcpUsesOnlyTheDelegatingUsersConnection(t, true)
}

func testHostedMcpUsesOnlyTheDelegatingUsersConnection(t *testing.T, rest bool) {
	t.Helper()
	var sent []string
	refreshes := 0
	status := http.StatusOK
	rejectedBodyClosed := false
	unreachable := false
	upstream := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		recorder.Header().Set("Content-Type", "application/json")
		switch r.URL.String() {
		case vaultTokenURL:
			_ = r.ParseForm()
			if r.PostForm.Get("grant_type") == "refresh_token" {
				refreshes++
				recorder.WriteHeader(400)
				_, _ = recorder.WriteString(`{"error":"invalid_grant"}`)
				return recorder.Result(), nil
			}
			lifetime := 3600
			if r.PostForm.Get("code") == "expired" {
				lifetime = 1
			}
			_, _ = fmt.Fprintf(recorder, `{"access_token":%q,"refresh_token":"refresh","token_type":"Bearer","expires_in":%d,"scope":"read"}`, "stored-"+r.PostForm.Get("code"), lifetime)
		case vaultRevokeURL:
			recorder.WriteHeader(200)
		default:
			// 本人のトークンは、登録した上流の URL と、登録した REST の操作にだけ送る。
			target := vaultAPIOrigin + "/mcp"
			if rest {
				target += "/document"
			}
			if r.URL.String() != target && (!rest || r.URL.String() != vaultAPIOrigin+"/mcp/items/a%3Fb") || rest && r.Method != http.MethodGet {
				t.Errorf("the user's token was sent to an unregistered destination: %s %s", r.Method, r.URL)
			}
			if unreachable {
				return nil, fmt.Errorf("upstream unreachable")
			}
			sent = append(sent, r.Header.Get("Authorization"))
			if status == http.StatusUnauthorized {
				recorder.Header().Set("WWW-Authenticate", `Bearer realm="private-upstream"`)
				recorder.WriteHeader(status)
				_, _ = recorder.WriteString(`{"private":"stored-upstream-secret"}`)
				response := recorder.Result()
				response.Body = managedMcpTrackedBody{ReadCloser: response.Body, closed: &rejectedBodyClosed}
				return response, nil
			}
			recorder.WriteHeader(status)
			_, _ = recorder.WriteString(`{"jsonrpc":"2.0","id":1,"result":{}}`)
		}
		return recorder.Result(), nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithUpstreamOAuth(upstream), stack.WithAudit())
	alice := f.user(t, "managed-alice")
	f.user(t, "managed-bob")
	agentClient, agentKey := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	agent := f.agent(t, alice, agentClient, "autonomous")
	connector := f.request(t, "POST", "/api/admin/v1/upstream-oauth/connectors", map[string]any{
		"name": "Managed upstream", "authorization_endpoint": vaultAuthorizeURL, "token_endpoint": vaultTokenURL, "revocation_endpoint": vaultRevokeURL, "client_id": "vault-client", "client_secret": "vault-secret", "allowed_scopes": []string{"read"},
	}, f.admin, 201)
	connectorID := setupString(t, connector, "id")
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Managed vault", "resource": stack.Issuer + "/realms/default/mcp/vault", "scopes": []string{"read", "write"}}, f.admin, 201)
	upstreamRegistration := map[string]any{"path": "vault", "resource_server_id": server["id"], "upstream_url": vaultAPIOrigin + "/mcp", "authentication": "upstream_oauth", "connector_id": connectorID, "gateway_rules": readOnlyGatewayRules}
	if rest {
		upstreamRegistration["rest"] = map[string]any{"openapi": `{"openapi":"3.1.0","paths":{"/document":{"get":{"operationId":"read"},"delete":{"operationId":"delete"}},"/items/{id}":{"get":{"operationId":"item","parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]}},"/private":{"get":{"operationId":"unpublished"}}}}`, "tools": []any{map[string]string{"operation_id": "read", "name": "read_document", "description": "Read document"}, map[string]string{"operation_id": "delete", "name": "delete_document", "description": "Delete document"}, map[string]string{"operation_id": "item", "name": "read_item", "description": "Read item"}}}
		upstreamRegistration["gateway_rules"] = map[string]any{"tools": map[string]any{"read_document": map[string]any{"scopes": []string{"read"}}, "delete_document": map[string]any{"scopes": []string{"write"}}, "read_item": map[string]any{"scopes": []string{"read"}}}}
	}
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{"name": "Managed vault", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{upstreamRegistration}}, f.admin, 201)
	resource := setupString(t, server, "resource")
	for _, subject := range []struct{ kind, id string }{{"user", alice}, {"agent", agent}} {
		f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "subject_type": subject.kind, "subject_id": subject.id}}}, f.admin, 200)
	}
	browserClient, browserKey := f.keyClient(t, "openid read", "authorization_code")
	// 接続先のスコープは宛先に結び付くので、本人のトークンを接続先宛てに取り、代行の付与にも含める。
	code, aliceCookie := f.login(t, "managed-alice", browserClient, "read", map[string]string{"resource": resource})
	subject := f.signedForm(t, browserKey, browserClient, "/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect}, "code_verifier": {setupVerifier}, "resource": {resource}}, 200)
	_, bobCookie := f.login(t, "managed-bob", browserClient, "openid read")
	link := func(cookie *http.Cookie, code string) {
		t.Helper()
		result := f.request(t, "POST", "/api/account/v1/upstream-oauth/connections/"+connectorID+"/authorize", map[string]any{}, cookie, 200)
		authorization, err := url.Parse(setupString(t, result, "authorization_url"))
		if err != nil {
			t.Fatal(err)
		}
		query := url.Values{"state": {authorization.Query().Get("state")}, "code": {code}}
		request := httptest.NewRequest("GET", stack.Issuer+"/realms/default/api/upstream-oauth/v1/callback/"+connectorID+"?"+query.Encode(), http.NoBody)
		request.AddCookie(cookie)
		recorder := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(recorder, request)
		if recorder.Code != 302 || !strings.Contains(recorder.Header().Get("Location"), "result=linked") {
			t.Fatalf("link %s: %d %s %s", code, recorder.Code, recorder.Header().Get("Location"), recorder.Body.String())
		}
	}
	link(bobCookie, "bob")
	f.request(t, "POST", "/api/account/v1/agent-delegations", map[string]any{"agent_id": agent, "scopes": []string{"read"}}, aliceCookie, 201)
	issued := f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "subject_token": {setupString(t, subject, "access_token")}, "resource": {resource}, "scope": {"read"}}, 200)
	token := setupString(t, issued, "access_token")
	assertRemediation := func(response *httptest.ResponseRecorder, reason string) {
		t.Helper()
		var result struct {
			Error struct {
				Data struct {
					Connection struct {
						Reason      string `json:"reason"`
						ConnectorID string `json:"connector_id"`
						URI         string `json:"uri"`
					} `json:"upstream_connection"`
				} `json:"data"`
			} `json:"error"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		connection := result.Error.Data.Connection
		if connection.Reason != reason || connection.ConnectorID != connectorID || connection.URI != stack.Issuer+"/realms/default/account/connections" {
			t.Fatalf("missing safe connection remediation: %s", response.Body.String())
		}
		if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("WWW-Authenticate") != "" || strings.Contains(response.Body.String(), "stored-") {
			t.Fatalf("unsafe remediation: %v %s", response.Header(), response.Body.String())
		}
	}
	assertRemediation(managedMcpCall(t, f, resource, token, "read_document", 403), "connection_required")
	unknownStatus := 403
	if rest {
		unknownStatus = 200
	}
	denied := managedMcpCall(t, f, resource, token, "unpublished", unknownStatus)
	if strings.Contains(denied.Body.String(), "upstream_connection") {
		t.Fatal("disclosed a connection to an unauthorized operation")
	}
	if len(sent) != 0 {
		t.Fatal("used another user's connection")
	}
	f.s.Events.AssertEmitted(t, "UpstreamOAuthExecutionDenied")
	link(aliceCookie, "alice")
	if rest {
		managedMcpCall(t, f, resource, token, "delete_document", 403)
		if len(sent) != 0 {
			t.Fatal("a tool outside the token scope reached the REST upstream")
		}
		req := httptest.NewRequest("POST", resource, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Mcp-Protocol-Version", "2026-07-28")
		req.Header.Set("Mcp-Method", "tools/list")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "read_document") || strings.Contains(rec.Body.String(), "delete_document") || strings.Contains(rec.Body.String(), "unpublished") || len(sent) != 0 {
			t.Fatalf("unexpected REST tools/list: %d %s", rec.Code, rec.Body)
		}
	}
	if rest {
		for _, id := range []string{"..", "../private", `..\\private`, "%2e%2e%2fprivate", "//attacker.example/", "\\u0000"} {
			managedMcpCall(t, f, resource, token, "read_item", 200, `{"id":"`+id+`"}`)
		}
		managedMcpCall(t, f, resource, token, "read_document", 200, `{"url":"https://attacker.example/","host":"attacker.example"}`)
		if len(sent) != 0 {
			t.Fatal("arguments that leave the registered operation reached an upstream")
		}
		// パスの区切りにならない文字は符号化して、登録した操作の中の値にする。
		managedMcpCall(t, f, resource, token, "read_item", 200, `{"id":"a?b"}`)
		if len(sent) != 1 {
			t.Fatalf("a legitimate argument was not sent: %v", sent)
		}
		sent = nil
	}
	managedMcpCall(t, f, resource, token, "read_document", 200)
	if len(sent) != 1 || sent[0] != "Bearer stored-alice" {
		t.Fatalf("wrong user's credentials: %v", sent)
	}
	f.s.Events.AssertEmitted(t, "UpstreamOAuthExecutionPerformed")
	status = 401
	assertRemediation(managedMcpCall(t, f, resource, token, "read_document", 403), "upstream_credentials_rejected")
	if len(sent) != 2 || refreshes != 0 {
		t.Fatalf("MCP replay after 401: sends=%v refreshes=%d", sent, refreshes)
	}
	if !rejectedBodyClosed {
		t.Fatal("kept the rejected upstream body open")
	}
	connections := f.request(t, "GET", "/api/account/v1/upstream-oauth/connections", nil, aliceCookie, 200)
	if got := connections["items"].([]any)[0].(map[string]any)["status"]; got != "active" {
		t.Fatalf("changed connection state solely on an upstream 401: %v", got)
	}
	status = 200
	link(aliceCookie, "expired")
	assertRemediation(managedMcpCall(t, f, resource, token, "read_document", 403), "reauthorization_required")
	if len(sent) != 2 || refreshes != 1 {
		t.Fatalf("sent after rejected refresh: sends=%v refreshes=%d", sent, refreshes)
	}
	link(aliceCookie, "recovered")
	managedMcpCall(t, f, resource, token, "read_document", 200)
	if len(sent) != 3 || sent[2] != "Bearer stored-recovered" {
		t.Fatalf("did not recover with the user's new connection: %v", sent)
	}
	unreachable = true
	unavailable := managedMcpCall(t, f, resource, token, "read_document", 503)
	if strings.Contains(unavailable.Body.String(), "upstream_connection") {
		t.Fatal("turned a connection failure into a reauthorization request")
	}
	unreachable = false
	f.request(t, "DELETE", "/api/account/v1/upstream-oauth/connections/"+connectorID, nil, aliceCookie, 204)
	assertRemediation(managedMcpCall(t, f, resource, token, "read_document", 403), "connection_required")
	if len(sent) != 3 {
		t.Fatal("disconnected user's request was sent")
	}
	f.request(t, "PATCH", "/api/admin/v1/upstream-oauth/connectors/"+connectorID, map[string]any{"status": "disabled"}, f.admin, 200)
	stopped := managedMcpCall(t, f, resource, token, "read_document", 403)
	if strings.Contains(stopped.Body.String(), "upstream_connection") {
		t.Fatal("suggested linking a connector stopped by an administrator")
	}
	f.request(t, "PATCH", "/api/admin/v1/upstream-oauth/connectors/"+connectorID, map[string]any{"status": "active"}, f.admin, 200)
	link(aliceCookie, "alice")
	managedMcpCall(t, f, resource, setupString(t, subject, "access_token"), "read_document", 200)
	if len(sent) != 4 || sent[3] != "Bearer stored-alice" {
		t.Fatalf("direct user token: %v", sent)
	}
}

//spec:covers REQ-OAUTH2-091, REQ-OAUTH2-092, REQ-SIGNINGKEYS-014: 公開登録から割当と取消までを通し、同じ入力資格情報を上流へ渡さず宛先と鍵を分ける。
//verify:operation HostedMcpRequest: 登録と正式なトークンから転送と拒否を観測する。
//verify:operation HostedMcpMetadata: issuer 配下の公開資源のメタデータを観測する。
//verify:operation HostedMcpPathMetadata: origin 直下の経路形式のメタデータを観測する。
//spec:covers REQ-OAUTH2-136: トークン交換の REST の上流は登録した宛先へ実際のメソッドの証明で届け、上流の資格情報を返さない。
func TestHostedRESTTokenExchange(t *testing.T) {
	t.Parallel()
	var upstreamToken, upstreamProof, upstreamTarget, upstreamMethod string
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		for _, name := range []string{"Cookie", "Forwarded", "X-Request-ID"} {
			if r.Header.Get(name) != "" {
				t.Fatalf("forwarded private header %s", name)
			}
		}
		upstreamMethod, upstreamTarget = r.Method, r.URL.String()
		upstreamToken = strings.TrimPrefix(r.Header.Get("Authorization"), "DPoP ")
		upstreamProof = r.Header.Get("DPoP")
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"upstream=secret"}, "Authorization": {"Bearer upstream-secret"}}, Body: io.NopCloser(strings.NewReader(`{"title":"t"}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client))
	owner := f.user(t, "rest-owner")
	agentClient, key := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "REST upstream", "resource": "https://upstream.example/api", "scopes": []string{"read"}}, f.admin, 201)
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Managed REST", "resource": stack.Issuer + "/realms/default/mcp/documents", "scopes": []string{"read"}}, f.admin, 201)
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{"name": "Managed REST", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{map[string]any{
		"path": "documents", "resource_server_id": server["id"], "upstream_url": "https://upstream.example/api", "authentication": "token_exchange",
		"rest":          map[string]any{"openapi": `{"openapi":"3.1.0","paths":{"/documents/{id}":{"get":{"operationId":"read","parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"verbose","in":"query","schema":{"type":"boolean"}}]}}}}`, "tools": []any{map[string]string{"operation_id": "read", "name": "read_document", "description": "Read document"}}},
		"gateway_rules": readOnlyGatewayRules,
	}}}, f.admin, 201)
	resource := setupString(t, server, "resource")
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "scopes": []string{"read"}, "subject_type": "agent", "subject_id": agent}}}, f.admin, 200)
	issued := f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, 200)
	token := setupString(t, issued, "access_token")
	response := managedMcpCall(t, f, resource, token, "read_document", 200, `{"id":"7","verbose":true}`)
	if upstreamMethod != http.MethodGet || upstreamTarget != "https://upstream.example/api/documents/7?verbose=true" {
		t.Fatalf("upstream request = %s %s", upstreamMethod, upstreamTarget)
	}
	claims := unverifiedClaims(t, upstreamToken)
	if claims["aud"] != "https://upstream.example/api" || upstreamToken == token {
		t.Fatalf("wrong exchange audience or reused credential: %v", claims)
	}
	proof := unverifiedClaims(t, upstreamProof)
	if proof["htm"] != "GET" || proof["htu"] != "https://upstream.example/api/documents/7" {
		t.Fatalf("wrong DPoP binding: %v", proof)
	}
	body := response.Body.String()
	if !strings.Contains(body, `\"title\":\"t\"`) || response.Header().Get("Set-Cookie") != "" || response.Header().Get("Authorization") != "" {
		t.Fatalf("upstream credentials were exposed or body was lost: %s", body)
	}
}

func TestHostedMcpPublicSetupEnforcesAssignments(t *testing.T) {
	t.Parallel()
	var forwarded int
	var downstreamToken, downstreamProof string
	expectedArguments := "{}"
	var hold atomic.Bool
	opened := make(chan struct{}, 8)
	finish := make(chan struct{})
	finishStreams := sync.OnceFunc(func() { close(finish) })
	defer finishStreams()
	client := &http.Client{Transport: managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		if hold.Load() {
			reader, writer := io.Pipe()
			go func() {
				_, _ = io.WriteString(writer, "data: waiting\n\n")
				select {
				case <-finish:
				case <-r.Context().Done():
				}
				_ = writer.Close()
			}()
			opened <- struct{}{}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: reader}, nil
		}
		forwarded++
		if r.URL.String() != "https://upstream.example/mcp" || r.Method != http.MethodPost {
			t.Fatalf("unexpected upstream %s %s", r.Method, r.URL)
		}
		for _, name := range []string{"Cookie", "Forwarded", "X-Request-ID"} {
			if r.Header.Get(name) != "" {
				t.Fatalf("forwarded private header %s", name)
			}
		}
		downstreamToken = strings.TrimPrefix(r.Header.Get("Authorization"), "DPoP ")
		downstreamProof = r.Header.Get("DPoP")
		if r.GetBody != nil {
			t.Fatal("POST can be replayed by the transport")
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"arguments":`+expectedArguments) {
			t.Fatalf("rewritten body: %s", body)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"upstream=secret"}, "Authorization": {"Bearer upstream-secret"}}, Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`))}, nil
	})}
	f := newPublicSetupPath(t, stack.WithAccessControl(), stack.WithManagedMcpHTTPClient(client), stack.WithAdmissionBudget(support.AdmissionBudget{Enabled: true, MaxConcurrent: 9, ManagementLimit: 8, ManagementBulkLimit: 4}))
	owner := f.user(t, "managed-owner")
	agentClient, key := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Upstream", "resource": "https://upstream.example/mcp", "scopes": []string{"read"}}, f.admin, 201)
	// delete_document は必要なスコープを決めていないので、read と write の両方を求める。
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "Managed documents", "resource": stack.Issuer + "/realms/default/mcp/documents", "scopes": []string{"read", "write"}}, f.admin, 201)
	gateway := f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{"name": "Managed documents", "hosting": "managed", "client_id": gatewayClient, "upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"], "upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange", "gateway_rules": readOnlyGatewayRules}}}, f.admin, 201)
	resource := setupString(t, server, "resource")
	if !strings.HasPrefix(resource, stack.Issuer+"/realms/default/mcp/") {
		t.Fatalf("non-canonical resource: %s", resource)
	}
	jwk := gateway["gateway_dpop_jwk"].(map[string]any)
	jkt, err := tokens_jose.ValidatePublicSigningJWK(jwk)
	if err != nil {
		t.Fatalf("private or invalid gateway key: %v", err)
	}
	assignment := map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "scopes": []string{"read"}, "subject_type": "agent", "subject_id": agent}
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{assignment}}, f.admin, 200)
	issued := f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, 200)
	token := setupString(t, issued, "access_token")
	response := managedMcpCall(t, f, resource, token, "read_document", 200)
	if forwarded != 1 || downstreamToken == token || downstreamProof == "" {
		t.Fatalf("forwarded=%d, reused incoming credential=%v, proof missing=%v", forwarded, downstreamToken == token, downstreamProof == "")
	}
	claims := unverifiedClaims(t, downstreamToken)
	if claims["aud"] != "https://upstream.example/mcp" || claims["cnf"].(map[string]any)["jkt"] != jkt {
		t.Fatalf("wrong audience or key binding: %v", claims)
	}
	if response.Header().Get("Set-Cookie") != "" || response.Header().Get("Authorization") != "" {
		t.Fatal("upstream credentials were exposed")
	}
	// 本番と共通の経路分類と入場制御を通す。これは受付枠の局所検証であり、
	// 本番規模の混合負荷の SLO を測ったものではない。
	hold.Store(true)
	results := make(chan *httptest.ResponseRecorder, 8)
	for range 8 {
		go func() {
			body := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"read_document","arguments":{},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
			req := httptest.NewRequest("POST", resource, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Mcp-Protocol-Version", "2026-07-28")
			req.Header.Set("Mcp-Method", "tools/call")
			req.Header.Set("Mcp-Name", "read_document")
			rec := httptest.NewRecorder()
			f.s.Echo.ServeHTTP(rec, req)
			results <- rec
		}()
	}
	for range 8 {
		select {
		case <-opened:
		case <-time.After(3 * time.Second):
			finishStreams()
			t.Fatal("streams did not enter the gateway")
		}
	}
	// 長い接続が下位の枠を満たしていても、正式な token 発行の入口は受け付ける。
	f.signedForm(t, key, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, 200)
	managedMcpCall(t, f, resource, token, "read_document", 503)
	finishStreams()
	for range 8 {
		select {
		case rec := <-results:
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), "data: waiting") {
				t.Fatalf("held stream: %d %s", rec.Code, rec.Body.String())
			}
		case <-time.After(3 * time.Second):
			t.Fatal("stream did not finish")
		}
	}
	hold.Store(false)
	path := "/api/admin/v1/mcp-gateways/" + setupString(t, gateway, "id")
	// read_document に必要なスコープを保ったまま、条件だけを替える。
	hosting := func(toolRule map[string]any) map[string]any {
		rule := maps.Clone(toolRule)
		rule["scopes"] = []string{"read"}
		return map[string]any{"upstreams": []any{map[string]any{
			"path": "documents", "resource_server_id": server["id"],
			"upstream_url": "https://upstream.example/mcp", "authentication": "token_exchange",
			"gateway_rules": map[string]any{"tools": map[string]any{"read_document": rule}},
		}}}
	}
	lastVersion := ""
	for _, tc := range []struct {
		fields    map[string]any
		arguments string
		want      int
		approval  bool
	}{
		{map[string]any{"deny_when": "false"}, "{}", 200, false},
		{map[string]any{"deny_when": "true"}, "{}", 403, false},
		{map[string]any{"deny_when": "arguments.missing > 0.0"}, "{}", 403, false},
		{map[string]any{"deny_when": "arguments.amount > 101.0"}, `{"amount":5}`, 200, false},
		{map[string]any{"deny_when": "arguments.amount > 100.0"}, `{"amount":150}`, 403, false},
		{map[string]any{"require_approval_when": "arguments.amount > 100.0"}, `{"amount":5}`, 200, false},
		{map[string]any{"require_approval_when": "arguments.amount > 90.0"}, `{"amount":150}`, 403, true},
		{map[string]any{"require_approval": true}, "{}", 403, true},
	} {
		updated := f.request(t, "PATCH", path, hosting(tc.fields), f.admin, 200)
		saved := updated["upstreams"].([]any)[0].(map[string]any)["gateway_rules"].(map[string]any)
		version := setupString(t, saved, "version")
		if len(version) != 64 || version == lastVersion {
			t.Fatalf("rule version: %q, previous %q", version, lastVersion)
		}
		lastVersion = version
		expectedArguments = tc.arguments
		response := managedMcpCall(t, f, resource, token, "read_document", tc.want, tc.arguments)
		if strings.Contains(response.Body.String(), `"type":"idmagic_approved_operation"`) != tc.approval {
			t.Fatalf("approval remediation: %s", response.Body.String())
		}
	}
	if forwarded != 4 {
		t.Fatalf("condition evaluation forwarded %d requests, want 4", forwarded)
	}
	f.request(t, "PATCH", path, hosting(map[string]any{"unknown": true}), f.admin, 400)
	f.request(t, "PATCH", path, hosting(map[string]any{"deny_when": "false" + strings.Repeat(" ", 1020)}), f.admin, 422)
	saved := f.request(t, "GET", path, nil, f.admin, 200)["upstreams"].([]any)[0].(map[string]any)["gateway_rules"].(map[string]any)
	if saved["version"] != lastVersion {
		t.Fatalf("invalid update changed the rule version: %v", saved)
	}
	f.request(t, "PATCH", path, hosting(map[string]any{"limits": []map[string]any{{"by": []string{"agent"}, "max_requests": 1, "window_seconds": 3600}}}), f.admin, 200)
	expectedArguments = "{}"
	managedMcpCall(t, f, resource, token, "read_document", 200)
	managedMcpCall(t, f, resource, token, "read_document", 403)
	managedMcpCall(t, f, resource, token, "delete_document", 403)
	managedMcpCall(t, f, resource, token, "missing", 403)
	f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"deletes": []any{assignment}}, f.admin, 200)
	managedMcpCall(t, f, resource, token, "read_document", 403)
	if forwarded != 5 {
		t.Fatalf("denied requests reached upstream: %d", forwarded)
	}
	for _, path := range []string{stack.Issuer + "/.well-known/oauth-protected-resource" + strings.TrimPrefix(resource, stack.Issuer), strings.Replace(resource, "/mcp/", "/.well-known/oauth-protected-resource/mcp/", 1)} {
		req := httptest.NewRequest("GET", path, http.NoBody)
		rec := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(rec, req)
		var metadata map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &metadata); err != nil || rec.Code != 200 || metadata["resource"] != resource {
			t.Fatalf("metadata %s: %d %s error=%v", path, rec.Code, rec.Body.String(), err)
		}
	}
	managedMcpCall(t, f, strings.Replace(resource, "/realms/default/", "/realms/other/", 1), token, "read_document", 404)
	f.request(t, "PATCH", "/api/admin/v1/mcp-resource-servers/"+setupString(t, server, "id"), map[string]any{"state": "disabled"}, f.admin, 200)
	managedMcpCall(t, f, resource, token, "read_document", 404)
	if forwarded != 5 {
		t.Fatal("disabled or cross-tenant request was forwarded")
	}
}

func reflectStrings(value any, want ...string) bool {
	items, ok := value.([]any)
	if !ok || len(items) != len(want) {
		return false
	}
	for index, item := range items {
		if item != want[index] {
			return false
		}
	}
	return true
}
