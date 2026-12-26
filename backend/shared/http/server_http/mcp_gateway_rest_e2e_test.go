package server_http_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/mcpgateway"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

//spec:covers REQ-MCPGATEWAY-023, REQ-MCPGATEWAY-024: 公開 API で準備した登録と割当を正式な設定で使い、実際の REST URL の証明と上流の宛先を分け、未割当と未公開操作は送らない。
func TestSelfHostedRESTTokenExchange(t *testing.T) {
	t.Parallel()
	const resource = "https://gateway.example/mcp/documents"
	const target = "https://api.example/v1"
	f := newPublicSetupPath(t, stack.WithAccessControl())
	owner := f.user(t, "selfhost-rest-owner")
	agentClient, agentKey := f.keyClient(t, "read", "client_credentials")
	agent := f.agent(t, owner, agentClient, "autonomous")
	registered := f.request(t, "POST", "/api/admin/v1/clients", map[string]any{
		"client_type": "confidential", "grant_types": []string{"client_credentials"},
		"scope": "read", "token_endpoint_auth_method": "client_secret_basic",
	}, f.admin, 201)
	clientID := setupString(t, registered["client"].(map[string]any), "client_id")
	secret := setupString(t, registered, "client_secret")
	server := f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "REST documents", "resource": resource, "scopes": []string{"read", "write"}}, f.admin, 201)
	f.request(t, "POST", "/api/admin/v1/mcp-gateways", map[string]any{
		"name": "Self-hosted REST", "hosting": "self_hosted", "client_id": clientID,
		"upstreams": []any{map[string]any{"path": "documents", "resource_server_id": server["id"], "downstream": map[string]any{"resource": target, "scopes": []string{"read"}}}},
	}, f.admin, 201)
	issue := func() string {
		t.Helper()
		issued := f.signedForm(t, agentKey, agentClient, "/token", url.Values{"grant_type": {"client_credentials"}, "resource": {resource}}, 200)
		return setupString(t, issued, "access_token")
	}
	assign := func(scope string) {
		t.Helper()
		f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "scopes": []string{scope}, "subject_type": "agent", "subject_id": agent}}}, f.admin, 200)
	}
	assign("write")
	writeOnly := issue()
	assign("read")
	token := issue()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, contents []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config := write("gateway.yaml", fmt.Appendf(nil, `listen: 127.0.0.1:0
idmagic:
  realm_url: %s/realms/default
  client_id: %s
  client_secret_file: %s
upstreams:
  - resource: %s
    scopes: [read, write]
    upstream: %s
    downstream:
      resource: %s
      dpop_key_file: %s
    rest:
      openapi: '{"openapi":"3.1.0","paths":{"/documents/{id}":{"get":{"operationId":"read","parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}},{"name":"verbose","in":"query","schema":{"type":"boolean"}}]},"delete":{"operationId":"delete","parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}]}},"/private":{"get":{"operationId":"unpublished"}}}}'
      tools:
        - {operation_id: read, name: read_document, description: 文書を読む}
        - {operation_id: delete, name: delete_document, description: 文書を削除する}
    rules:
      tools:
        read_document: {scopes: [read]}
        delete_document: {scopes: [write]}
`, stack.Issuer, clientID, write("secret", []byte(secret)), resource, target, target, write("key.pem", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))))
	calls, exchanges := 0, 0
	upstreamStatus := 200
	backchannel := managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/realms/default/token" {
			exchanges++
		}
		w := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(w, r)
		return w.Result(), nil
	})
	upstream := managedMcpTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != target+"/documents/a%20b?verbose=true" || r.GetBody != nil {
			t.Errorf("REST request: %s %s replayable=%v", r.Method, r.URL, r.GetBody != nil)
		}
		for _, header := range []string{"Cookie", "Forwarded", "Mcp-Method", "Mcp-Name", "Mcp-Session-Id"} {
			if r.Header.Get(header) != "" {
				t.Errorf("forwarded caller header %s", header)
			}
		}
		upstreamToken := strings.TrimPrefix(r.Header.Get("Authorization"), "DPoP ")
		claims := unverifiedClaims(t, upstreamToken)
		proof := unverifiedClaims(t, r.Header.Get("DPoP"))
		if upstreamToken == token || claims["aud"] != target || proof["htm"] != "GET" || proof["htu"] != target+"/documents/a%20b" {
			t.Errorf("wrong downstream binding: claims=%v proof=%v", claims, proof)
		}
		return &http.Response{StatusCode: upstreamStatus, Header: http.Header{"Location": {"https://redirect.example"}, "Set-Cookie": {"private=value"}, "Authorization": {"Bearer private"}}, Body: io.NopCloser(strings.NewReader(`{"title":"文書"}`))}, nil
	})
	audit := &bytes.Buffer{}
	gateway, err := mcpgateway.Load(config, audit, mcpgateway.WithIdMagicTransport(backchannel), mcpgateway.WithUpstreamTransport(upstream))
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()
	invoke := func(method, name, arguments, credential string, status int) *httptest.ResponseRecorder {
		t.Helper()
		body := fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":%q,"params":{"name":%q,"arguments":%s,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, method, name, arguments)
		r := httptest.NewRequest("POST", resource, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Mcp-Protocol-Version", mcpProtocolVersion)
		r.Header.Set("Mcp-Method", method)
		r.Header.Set("Authorization", "Bearer "+credential)
		r.Header.Set("Cookie", "private=caller")
		r.Header.Set("Forwarded", "for=private")
		if method == "tools/call" {
			r.Header.Set("Mcp-Name", name)
		}
		w := httptest.NewRecorder()
		gateway.Handler().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s audit=%s", method, name, w.Code, w.Body.String(), audit)
		}
		return w
	}
	for _, method := range []string{"server/discover", "initialize", "notifications/initialized", "ping", "tools/list"} {
		result := invoke(method, "", `{}`, token, 200)
		if method == "tools/list" && (!strings.Contains(result.Body.String(), "read_document") || strings.Contains(result.Body.String(), "delete_document") || strings.Contains(result.Body.String(), "unpublished")) {
			t.Fatalf("REST list = %s", result.Body.String())
		}
	}
	invoke("tools/call", "read_document", `{"id":"a b","verbose":true}`, writeOnly, 403)
	invoke("tools/call", "delete_document", `{"id":"a b"}`, token, 403)
	for _, invalid := range []struct{ name, arguments string }{{"unpublished", `{}`}, {"read_document", `{}`}} {
		response := invoke("tools/call", invalid.name, invalid.arguments, token, 200)
		if !strings.Contains(response.Body.String(), `"code":-32602`) {
			t.Fatalf("invalid REST call = %s", response.Body.String())
		}
	}
	if calls != 0 || exchanges != 0 {
		t.Fatalf("rejected or local request caused effects: calls=%d exchanges=%d", calls, exchanges)
	}
	for _, status := range []int{200, 400, 302} {
		upstreamStatus = status
		response := invoke("tools/call", "read_document", `{"id":"a b","verbose":true}`, token, 200)
		if !strings.Contains(response.Body.String(), `\"title\":\"文書\"`) || !strings.Contains(response.Body.String(), fmt.Sprintf(`"isError":%t`, status != 200)) || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("REST result = %s", response.Body.String())
		}
		for _, header := range []string{"Location", "Set-Cookie", "Authorization"} {
			if response.Header().Get(header) != "" {
				t.Fatalf("exposed upstream header %s", header)
			}
		}
	}
	if calls != 3 || exchanges != 3 {
		t.Fatalf("REST calls or exchanges were retried: calls=%d exchanges=%d", calls, exchanges)
	}
	if strings.Contains(audit.String(), token) || strings.Contains(audit.String(), "a b") {
		t.Fatal("audit exposed credentials or arguments")
	}
}
