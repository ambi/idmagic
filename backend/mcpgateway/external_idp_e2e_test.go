package mcpgateway_test

// IdMagic を動かさずに、別の OIDC の IdP のトークンだけで Gateway が判定することを確かめる。

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/ambi/idmagic/backend/mcpgateway"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
)

// externalIdP は Discovery と JWKS だけを公開し、テストがトークンに署名する IdP である。
type externalIdP struct {
	key    *rsa.PrivateKey
	server *httptest.Server
}

// issuer は末尾に / を持ち、Discovery と設定の値がそのまま比べられることも確かめる。
func (p *externalIdP) issuer() string { return p.server.URL + "/tenant/" }

func newExternalIdP(t *testing.T) *externalIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &externalIdP{key: key}
	p.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var document any
		switch r.URL.Path {
		case "/tenant/.well-known/openid-configuration":
			document = map[string]any{"issuer": p.issuer(), "jwks_uri": p.server.URL + "/keys"}
		case "/keys":
			document = jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "idp-key", Use: "sig", Algorithm: "RS256"}}}
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(document); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(p.server.Close)
	return p
}

// sign は header の typ と claims のトークンに署名する。値が nil のクレームは除く。
func (p *externalIdP) sign(t *testing.T, typ string, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"kid": "idp-key"}
	if typ != "" {
		header["typ"] = typ
	}
	all := map[string]any{"iss": p.issuer(), "sub": "external-user", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
	maps.Copy(all, claims)
	maps.DeleteFunc(all, func(_ string, value any) bool { return value == nil })
	token, err := tokens_jose.SignJWT(p.key, "RS256", header, all)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// newExternalFixture は IdMagic を止め、同じ上流を identity_provider の構成で起動し直す。
func newExternalFixture(t *testing.T, idp *externalIdP, audience, conditions string) *localDecisionFixture {
	t.Helper()
	f := newLocalDecisionFixture(t)
	f.gateway.Close()
	f.idmagic.Close()
	raw, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	upstreams, _, found := strings.Cut(string(raw), "idmagic:\n")
	if !found {
		t.Fatal("fixture has no idmagic block")
	}
	// 別の IdP には Agent を表すクレームがないので、上限は利用者で数える。
	upstreams = strings.ReplaceAll(upstreams, "by: [agent]", "by: [user]")
	upstreams = strings.Replace(upstreams, "    scopes: [docs.read, payments.send]\n", "    audience: "+audience+"\n    scopes: [docs.read, payments.send]\n", 1)
	dir := t.TempDir()
	ca := filepath.Join(dir, "idp-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: idp.server.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	f.config = filepath.Join(dir, "config.yaml")
	content := fmt.Sprintf("%sidentity_provider:\n  issuer: %s\n  ca_file: %s\n%s", upstreams, idp.issuer(), ca, conditions)
	if err := os.WriteFile(f.config, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := mcpgateway.Load(f.config, f.audit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(loaded.Close)
	f.gateway = httptest.NewServer(loaded.Handler())
	t.Cleanup(f.gateway.Close)
	return f
}

func (f *localDecisionFixture) listTools(t *testing.T, token string) (*http.Response, string) {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":8,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":%q,"io.modelcontextprotocol/clientCapabilities":{}}}}`, mcpProtocolVersion)
	return f.send(t, f.gateway, http.MethodPost, body, func(request *http.Request) {
		request.Header.Set("Mcp-Protocol-Version", mcpProtocolVersion)
		request.Header.Set("Mcp-Method", "tools/list")
		request.Header.Set("Authorization", "Bearer "+token)
	})
}

//spec:covers REQ-MCPGATEWAY-025, EX-MCPGATEWAY-025-01: IdMagic なしで、Entra ID と Okta の形のトークンで一覧と呼び出しが通り、スコープの足りない呼び出しと ID トークンを上流へ送らない
func TestMcpGatewayDecidesWithAnotherIdentityProvider(t *testing.T) {
	t.Parallel()
	for _, shape := range []struct {
		name, typ, conditions string
		readScope, allScopes  any
	}{
		{"typ が JWT で scp が文字列", "JWT", "  token_types: [JWT]\n  scope_claim: scp\n", "docs.read", "docs.read payments.send"},
		{"typ がなく scp が配列", "", "  token_types: [none]\n  scope_claim: scp\n", []string{"docs.read"}, []string{"docs.read", "payments.send"}},
	} {
		t.Run(shape.name, func(t *testing.T) {
			t.Parallel()
			idp := newExternalIdP(t)
			f := newExternalFixture(t, idp, "api-client-id", shape.conditions)
			reader := idp.sign(t, shape.typ, map[string]any{"aud": "api-client-id", "scp": shape.readScope})

			if response, body := f.listTools(t, reader); response.StatusCode != http.StatusOK || !strings.Contains(body, "read_document") || strings.Contains(body, "send_payment") {
				t.Fatalf("一覧: status=%d body=%s", response.StatusCode, body)
			}
			if response, body := f.readDocument(t, "d1", bearer(reader)); response.StatusCode != http.StatusOK || f.read.Load() != 1 {
				t.Fatalf("呼び出し: status=%d body=%s read=%d", response.StatusCode, body, f.read.Load())
			}
			response, _ := f.pay(t, f.gateway, reader, 10)
			challenge := response.Header.Get("WWW-Authenticate")
			if response.StatusCode != http.StatusForbidden || f.paid.Load() != 0 ||
				!strings.Contains(challenge, `error="insufficient_scope"`) || !strings.Contains(challenge, `scope="payments.send"`) {
				t.Fatalf("スコープの不足: status=%d challenge=%q paid=%d", response.StatusCode, challenge, f.paid.Load())
			}
			payer := idp.sign(t, shape.typ, map[string]any{"aud": "api-client-id", "scp": shape.allScopes})
			if response, body := f.pay(t, f.gateway, payer, 10); response.StatusCode != http.StatusOK || f.paid.Load() != 1 {
				t.Fatalf("許可の対照: status=%d body=%s paid=%d", response.StatusCode, body, f.paid.Load())
			}

			for name, claims := range map[string]map[string]any{
				"ID トークン":          {"aud": "api-client-id"},
				"宛先が resource のまま": {"aud": localDecisionResource, "scp": shape.readScope},
				"別の発行者":            {"aud": "api-client-id", "scp": shape.readScope, "iss": "https://other.example/"},
				"期限切れ":             {"aud": "api-client-id", "scp": shape.readScope, "exp": time.Now().Add(-time.Minute).Unix()},
			} {
				if response, _ := f.readDocument(t, "d1", bearer(idp.sign(t, shape.typ, claims))); response.StatusCode != http.StatusUnauthorized || f.read.Load() != 1 {
					t.Fatalf("%s: status=%d read=%d", name, response.StatusCode, f.read.Load())
				}
			}

			metadata, body := f.metadata(t)
			if metadata.StatusCode != http.StatusOK || !strings.Contains(body, `"authorization_servers":["`+idp.issuer()+`"]`) {
				t.Fatalf("メタデータ: status=%d body=%s", metadata.StatusCode, body)
			}
		})
	}
}

func (f *localDecisionFixture) metadata(t *testing.T) (*http.Response, string) {
	t.Helper()
	return f.send(t, &httptest.Server{URL: f.gateway.URL + "/.well-known/oauth-protected-resource"}, http.MethodGet, "", nil)
}
