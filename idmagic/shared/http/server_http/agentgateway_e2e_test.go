//go:build agentgateway

package server_http_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//spec:covers REQ-OAUTH2-010, REQ-OAUTH2-124, REQ-OAUTH2-137: 実物の agentgateway は IdMagic の JWT と CEL だけで一覧と呼び出しを絞り、別の audience を拒否する。
func TestAgentgatewayEnforcesIdMagicAssignments(t *testing.T) {
	t.Parallel()
	image := os.Getenv("AGENTGATEWAY_IMAGE")
	if image == "" {
		t.Fatal("AGENTGATEWAY_IMAGE is required; run mise run test-agentgateway")
	}
	f := newPublicSetupPath(t, stack.WithAccessControl())
	owner := f.user(t, "external-gateway-owner")
	client, key := f.keyClient(t, "read write", "client_credentials")
	agent := f.agent(t, owner, client, "autonomous")
	const resource = "https://agentgateway.example/mcp"
	const otherResource = "https://other-agentgateway.example/mcp"
	register := func(resource string) map[string]any {
		return f.request(t, "POST", "/api/admin/v1/mcp-resource-servers", map[string]any{
			"name": resource, "resource": resource, "scopes": []string{"read", "write"}, "dpop_bound_access_tokens_required": false,
		}, f.admin, http.StatusCreated)
	}
	server := register(resource)
	other := register(otherResource)
	assign := func(server map[string]any, scopes ...string) {
		f.request(t, "POST", "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{map[string]any{
			"resource_type": "idmagic_mcp_operation", "resource_id": server["id"], "relation": "use", "scopes": scopes, "subject_type": "agent", "subject_id": agent,
		}}}, f.admin, http.StatusOK)
	}
	assign(server, "read")
	assign(other, "read")
	proofKey, proofJWK, _ := tpDPoPKey(t)
	issue := func(target string) string {
		proof := tpDPoPProof(t, proofKey, proofJWK, tpDPoPProofInput{
			htm: "POST", htu: stack.Issuer + "/realms/default/token", jti: rand.Text(), iat: time.Now().UTC(),
		})
		now := time.Now().UTC()
		endpoint := stack.Issuer + "/realms/default/token"
		form := url.Values{
			"grant_type": {"client_credentials"}, "resource": {target}, "client_id": {client},
			"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
			"client_assertion":      {setupJWT(t, key, map[string]any{"iss": client, "sub": client, "aud": endpoint, "jti": rand.Text(), "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()})},
		}
		req := httptest.NewRequest("POST", endpoint, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("DPoP", proof)
		rec := httptest.NewRecorder()
		f.s.Echo.ServeHTTP(rec, req)
		var issued map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("token status=%d error=%v", rec.Code, issued["error"])
		}
		token := setupString(t, issued, "access_token")
		if issued["token_type"] != "Bearer" || unverifiedClaims(t, token)["cnf"] != nil {
			t.Fatalf("unexpected binding: token_type=%v", issued["token_type"])
		}
		return token
	}
	reader := issue(resource)
	var reads, writes, unexpected atomic.Int32
	upstream := mcp.NewServer(&mcp.Implementation{Name: "ordinary-documents", Version: "1"}, nil)
	mcp.AddTool(upstream, &mcp.Tool{Name: "read_document"}, func(context.Context, *mcp.CallToolRequest, readDocumentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		reads.Add(1)
		return nil, readDocumentOutput{Title: "d1"}, nil
	})
	mcp.AddTool(upstream, &mcp.Tool{Name: "write_document"}, func(context.Context, *mcp.CallToolRequest, readDocumentInput) (*mcp.CallToolResult, readDocumentOutput, error) {
		writes.Add(1)
		return nil, readDocumentOutput{Title: "updated"}, nil
	})
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return upstream }, &mcp.StreamableHTTPOptions{Stateless: true})
	localUpstream := httptest.NewServer(sdk)
	t.Cleanup(localUpstream.Close)
	localURL, err := url.Parse(localUpstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(localURL) }}
	bridge := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jwks":
			f.s.Echo.ServeHTTP(w, httptest.NewRequest("GET", stack.Issuer+"/realms/default/jwks", http.NoBody))
		case "/mcp":
			proxy.ServeHTTP(w, r)
		default:
			unexpected.Add(1)
			http.NotFound(w, r)
		}
	}))
	if err := bridge.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	bridge.Listener = listener
	bridge.Start()
	t.Cleanup(bridge.Close)
	host := fmt.Sprintf("http://host.docker.internal:%d", listener.Addr().(*net.TCPAddr).Port)
	config := fmt.Sprintf(`binds:
- port: 3000
  listeners:
  - routes:
    - policies:
        mcpAuthentication:
          mode: strict
          issuer: %s/realms/default
          audiences: [%s]
          jwks:
            url: %s/jwks
          resourceMetadata:
            resource: %s
            scopesSupported: [read, write]
            bearerMethodsSupported: [header]
        mcpAuthorization:
          rules:
          - 'mcp.tool.name == "read_document" && has(jwt.scope) && "read" in jwt.scope.split(" ")'
          - 'mcp.tool.name == "write_document" && has(jwt.scope) && "write" in jwt.scope.split(" ")'
      backends:
      - mcp:
          targets:
          - name: documents
            mcp:
              host: %s/mcp
`, stack.Issuer, resource, host, resource, host)
	docker := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %s: %v: %s", args[0], err, out)
		}
		return strings.TrimSpace(string(out))
	}
	container := docker("run", "--detach", "--rm", "--publish", "127.0.0.1::3000", "--add-host", "host.docker.internal:host-gateway", image, "-c", config)
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", container).CombinedOutput()
			t.Logf("agentgateway: %s", out)
		}
		if out, err := exec.Command("docker", "stop", "--time", "1", container).CombinedOutput(); err != nil {
			t.Errorf("stop agentgateway: %v: %s", err, out)
		}
	})
	endpoint := "http://" + docker("port", container, "3000/tcp") + "/mcp"
	httpClient := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := httpClient.Get(endpoint)
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("agentgateway did not start: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	connect := func(token string) (*mcp.ClientSession, error) {
		return mcp.NewClient(&mcp.Implementation{Name: "agentgateway-acceptance", Version: "1"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint: endpoint, HTTPClient: &http.Client{Timeout: 10 * time.Second, Transport: presentToken{token}},
		}, nil)
	}
	session, err := connect(reader)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 1 || !strings.HasSuffix(tools.Tools[0].Name, "read_document") {
		t.Fatalf("read-only list=%+v err=%v", tools, err)
	}
	readName := tools.Tools[0].Name
	writeName := strings.TrimSuffix(readName, "read_document") + "write_document"
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: readName, Arguments: readDocumentInput{DocumentID: "d1"}})
	if err != nil || result.IsError || reads.Load() != 1 {
		t.Fatalf("read=%+v err=%v effects=%d", result, err, reads.Load())
	}
	result, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: writeName, Arguments: readDocumentInput{DocumentID: "d1"}})
	if (err == nil && !result.IsError) || writes.Load() != 0 {
		t.Fatalf("unauthorized write=%+v err=%v effects=%d", result, err, writes.Load())
	}
	if other, err := connect(issue(otherResource)); err == nil {
		_ = other.Close()
		t.Fatal("another audience was accepted")
	}
	assign(server, "read", "write")
	writer, err := connect(issue(resource))
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	tools, err = writer.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 2 {
		t.Fatalf("write list=%+v err=%v", tools, err)
	}
	result, err = writer.CallTool(t.Context(), &mcp.CallToolParams{Name: writeName, Arguments: readDocumentInput{DocumentID: "d1"}})
	if err != nil || result.IsError || writes.Load() != 1 || unexpected.Load() != 0 {
		t.Fatalf("write=%+v err=%v effects=%d unexpected=%d", result, err, writes.Load(), unexpected.Load())
	}
}
