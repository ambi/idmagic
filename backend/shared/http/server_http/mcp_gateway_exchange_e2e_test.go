package server_http_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/mcpgateway"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

// exchangeGatewayFixture は、自身で提示トークンを評価する下流の手前に置いたゲートウェイである。
type exchangeGatewayFixture struct {
	*grantFixture
	gateway      *httptest.Server
	decisions    atomic.Int32
	permitted    atomic.Int32
	lastUpstream atomic.Value
}

func newExchangeGatewayFixture(t *testing.T) *exchangeGatewayFixture {
	t.Helper()
	f := &exchangeGatewayFixture{grantFixture: newGrantFixture(t)}
	server, err := f.s.McpResourceServers.FindByResource(t.Context(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	f.assignEverything(t, server.ID, "agent", "A1")
	// スコープは発行時の割当に絞られるので、割り当ててからトークンを取り直す。
	f.token = f.resourceToken(t, agentClientID("A1"), func(request *http.Request) {
		request.Header.Set("DPoP", tpDPoPProof(t, f.agentKey, f.agentJWK, tpDPoPProofInput{htm: http.MethodPost, htu: tokenEndpoint, jti: "issue-with-everything", iat: time.Now().UTC()}))
	})
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	gatewayJKT := ecThumbprint(t, &key.PublicKey)

	// 上流は IdMagic に登録していないストレージであり、宛先、スコープ、ゲートウェイの鍵への束縛を自身で確かめる。
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		f.lastUpstream.Store(r.Header.Clone())
		f.decisions.Add(1)
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		claims := unverifiedClaims(t, token)
		cnf, _ := claims["cnf"].(map[string]any)
		if scheme != "DPoP" || r.Header.Get("DPoP") == "" || claims["aud"] != exchangeDownstream ||
			claims["scope"] != exchangeDownstreamScope || cnf["jkt"] != gatewayJKT {
			t.Errorf("downstream token scheme=%q claims=%v", scheme, claims)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.permitted.Add(1)
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":7,"result":{}}`)
	}))
	t.Cleanup(upstream.Close)

	dir := t.TempDir()
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	idmagic := httptest.NewTLSServer(issuerFront(t, f.s.Echo, key))
	t.Cleanup(idmagic.Close)
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := write("config.yaml", fmt.Appendf(nil, `listen: 127.0.0.1:0
idmagic:
  realm_url: %s/realms/default
  ca_file: %s
  client_id: %s
  client_secret_file: %s
upstreams:
  - resource: %s
    upstream: %s/
    scopes: [tools:read, tools:write]
    downstream:
      resource: %s
      dpop_key_file: %s
    rules:
      tools:
        read_document:
          scopes: [tools:read]
`, idmagic.URL,
		write("ca.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: idmagic.Certificate().Raw})),
		evalResourceServerClient, write("secret", []byte(evalResourceServerSecret+"\n")),
		agentRevocationResource, upstream.URL,
		exchangeDownstream, write("key.pem", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))))
	audit := &bytes.Buffer{}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("gateway audit:\n%s", audit)
		}
	})
	gateway, err := mcpgateway.Load(config, audit, localIdMagic(idmagic))
	if err != nil {
		t.Fatal(err)
	}
	f.gateway = httptest.NewServer(gateway.Handler())
	t.Cleanup(f.gateway.Close)
	return f
}

func (f *exchangeGatewayFixture) call(t *testing.T) *http.Response {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"read_document","arguments":{"document_id":"d1"},` +
		`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.gateway.URL+"/", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "DPoP "+f.token)
	request.Header.Set("DPoP", f.agentProof(t))
	request.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "tools/call")
	request.Header.Set("Mcp-Name", "read_document")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// 下流は自身宛のゲートウェイの鍵のトークンを通常の評価で受け、元のトークンを受け取らない。呼び出しごとに別のトークンになる。
//
//spec:covers REQ-MCPGATEWAY-008, REQ-OAUTH2-079, REQ-OAUTH2-117: 管理 API で宛先だけを設定したゲートウェイが、登録していない上流へ、宛先のスコープとゲートウェイの鍵のトークンを呼び出しごとに差し替えて送り、元のトークンを届けない
func TestMcpGatewayForwardsADownstreamToken(t *testing.T) {
	t.Parallel()
	f := newExchangeGatewayFixture(t)
	if response := f.call(t); response.StatusCode != http.StatusOK {
		t.Fatalf("first call status = %d", response.StatusCode)
	}
	first := f.lastUpstream.Load().(http.Header).Get("Authorization")
	if strings.Contains(first, f.token) {
		t.Fatal("the agent token reached the upstream")
	}
	if response := f.call(t); response.StatusCode != http.StatusOK {
		t.Fatalf("second call status = %d", response.StatusCode)
	}
	if second := f.lastUpstream.Load().(http.Header).Get("Authorization"); second == first {
		t.Fatal("the downstream token was reused")
	}
	if f.permitted.Load() != 2 {
		t.Fatalf("downstream permits = %d", f.permitted.Load())
	}
}

// 上流の宛先を外した登録では、許可にならず下流は呼ばれない。
//
//spec:covers REQ-MCPGATEWAY-008, REQ-OAUTH2-117: 交換の許可を得られない呼び出しは上流へ送らない。null の宛先は登録から宛先を除く
func TestMcpGatewayDoesNotForwardWhenTheExchangeDestinationIsRemoved(t *testing.T) {
	t.Parallel()
	f := newExchangeGatewayFixture(t)
	ctx := context.Background()
	server, err := f.s.McpResourceServers.FindByResource(ctx, tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	f.setDownstream(t, server.ID, nil)
	if cleared, err := f.s.McpGateways.FindByID(ctx, tenancydomain.DefaultTenantID, evalGatewayID); err != nil || cleared.Upstreams[0].Downstream != nil {
		t.Fatalf("downstream after replacing the upstreams: %+v %v", cleared, err)
	}
	if response := f.call(t); response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if f.decisions.Load() != 0 {
		t.Fatal("the upstream was called")
	}
}

// ecThumbprint は P-256 の公開鍵の RFC 7638 のサムプリントである。上流が cnf.jkt を照合するのに使う。
func ecThumbprint(t *testing.T, key *ecdsa.PublicKey) string {
	t.Helper()
	point, err := key.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(map[string]string{
		"crv": "P-256", "kty": "EC",
		"x": base64.RawURLEncoding.EncodeToString(point[1:33]), "y": base64.RawURLEncoding.EncodeToString(point[33:]),
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canonical)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// issuerFront は、試験の TLS の URL 宛のゲートウェイの証明を、製品が照合する発行者の URL へ読み替える。
// 製品は htu を発行者から導くが、試験では発行者の名前を解決できない。同じ鍵で署名し直すので、鍵の束縛は本物のまま確かめる。
// 発行者の URL の違いだけはここで隠れるので、htu の値は exchange_http の単体テストが確かめる。
func issuerFront(t *testing.T, next http.Handler, key *ecdsa.PrivateKey) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if proof := r.Header.Get("DPoP"); proof != "" {
			segments := strings.Split(proof, ".")
			if len(segments) != 3 {
				t.Errorf("gateway proof has %d segments", len(segments))
				return
			}
			var header, claims map[string]any
			for i, out := range []*map[string]any{&header, &claims} {
				raw, err := base64.RawURLEncoding.DecodeString(segments[i])
				if err == nil {
					err = json.Unmarshal(raw, out)
				}
				if err != nil {
					t.Errorf("gateway proof: %v", err)
					return
				}
			}
			claims["htu"] = stack.Issuer + r.URL.Path
			signed, err := tokens_jose.SignJWT(key, "ES256", header, claims)
			if err != nil {
				t.Errorf("sign: %v", err)
				return
			}
			r.Header.Set("DPoP", signed)
		}
		next.ServeHTTP(w, r)
	})
}
