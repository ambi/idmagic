package verification_http

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
)

const externalAudience = "api-client-id"

type externalIssuer struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	// announced と jwksURI は Discovery が返す値で、空なら正しい値を返す。
	announced, jwksURI string
}

func newExternalIssuer(t *testing.T) *externalIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	i := &externalIssuer{key: key}
	i.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		document := map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "k1", "use": "sig", "n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}}
		if r.URL.Path == "/.well-known/openid-configuration" {
			document = map[string]any{"issuer": i.server.URL, "jwks_uri": i.server.URL + "/keys"}
			if i.announced != "" {
				document["issuer"] = i.announced
			}
			if i.jwksURI != "" {
				document["jwks_uri"] = i.jwksURI
			}
		}
		if err := json.NewEncoder(w).Encode(document); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(i.server.Close)
	return i
}

func (i *externalIssuer) verifier(conditions TokenConditions) *Verifier {
	return &Verifier{RealmURL: i.server.URL, Resource: resource, Client: i.server.Client(), External: &conditions}
}

func (i *externalIssuer) token(t *testing.T, alg string, typ any, changes map[string]any) string {
	t.Helper()
	header := map[string]any{"kid": "k1"}
	if typ != nil {
		header["typ"] = typ
	}
	claims := map[string]any{
		"iss": i.server.URL, "aud": externalAudience, "sub": "u1", "scope": "docs.read", "exp": time.Now().Add(time.Minute).Unix(),
	}
	maps.Copy(claims, changes)
	maps.DeleteFunc(claims, func(_ string, value any) bool { return value == nil })
	token, err := tokens_jose.SignJWT(i.key, alg, header, claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func strictConditions() TokenConditions {
	return TokenConditions{Audience: externalAudience, TokenTypes: []string{TokenTypeAccessToken}, Algorithms: []string{"RS256"}, ScopeClaim: "scope"}
}

//spec:covers REQ-MCPGATEWAY-025: typ、署名の方式、スコープのクレームの形、cnf、sub を設定した条件で受け付けるか拒否する
func TestVerifyAppliesExternalConditions(t *testing.T) {
	t.Parallel()
	issuer := newExternalIssuer(t)
	loose := strictConditions()
	loose.TokenTypes = []string{TokenTypeJWT, TokenTypeNone}
	scp := loose
	scp.ScopeClaim = "scp"
	pss := strictConditions()
	pss.Algorithms = []string{"PS256"}
	several := strictConditions()
	several.Algorithms = []string{"RS256", "PS256"}

	for _, test := range []struct {
		name       string
		conditions TokenConditions
		alg        string
		typ        any
		changes    map[string]any
		// scopes が nil なら 401 で拒否する。
		scopes []string
	}{
		{"at+jwt", strictConditions(), "RS256", "at+jwt", nil, []string{"docs.read"}},
		{"application/at+jwt", strictConditions(), "RS256", "application/AT+JWT", nil, []string{"docs.read"}},
		{"at+jwt はスコープを省ける", strictConditions(), "RS256", "at+jwt", map[string]any{"scope": nil}, []string{}},
		{"デフォルトは JWT を拒否する", strictConditions(), "RS256", "JWT", nil, nil},
		{"デフォルトは typ なしを拒否する", strictConditions(), "RS256", nil, nil, nil},
		{"JWT", loose, "RS256", "JWT", nil, []string{"docs.read"}},
		{"typ なし", loose, "RS256", nil, nil, []string{"docs.read"}},
		{"一覧にない at+jwt", loose, "RS256", "at+jwt", nil, nil},
		{"typ が文字列でない", loose, "RS256", 1, nil, nil},
		{"none という typ は typ なしではない", loose, "RS256", "none", nil, nil},
		{"JWT はスコープを省けない", loose, "RS256", "JWT", map[string]any{"scope": nil}, nil},
		{"scp の配列", scp, "RS256", "JWT", map[string]any{"scp": []string{"a", "b"}}, []string{"a", "b"}},
		{"scp を読むとき scope は使わない", scp, "RS256", "JWT", nil, nil},
		{"文字列でない要素", scp, "RS256", "JWT", map[string]any{"scp": []any{"a", 1}}, nil},
		{"一覧にない署名の方式", strictConditions(), "PS256", "at+jwt", nil, nil},
		{"設定した署名の方式", pss, "PS256", "at+jwt", nil, []string{"docs.read"}},
		{"複数の方式の先頭", several, "RS256", "at+jwt", nil, []string{"docs.read"}},
		{"複数の方式の末尾", several, "PS256", "at+jwt", nil, []string{"docs.read"}},
		{"別の宛先", strictConditions(), "RS256", "at+jwt", map[string]any{"aud": resource}, nil},
		{"宛先なし", strictConditions(), "RS256", "at+jwt", map[string]any{"aud": nil}, nil},
		{"別の発行者", strictConditions(), "RS256", "at+jwt", map[string]any{"iss": "https://other.example"}, nil},
		{"期限なし", strictConditions(), "RS256", "at+jwt", map[string]any{"exp": nil}, nil},
		{"主体なし", strictConditions(), "RS256", "at+jwt", map[string]any{"sub": nil}, nil},
		{"mTLS の束縛", strictConditions(), "RS256", "at+jwt", map[string]any{"cnf": map[string]any{"x5t#S256": "x"}}, nil},
		{"証明のない DPoP の束縛", strictConditions(), "RS256", "at+jwt", map[string]any{"cnf": map[string]any{"jkt": "x"}}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			verified, err := issuer.verifier(test.conditions).Verify(t.Context(), "Bearer", issuer.token(t, test.alg, test.typ, test.changes), "")
			if test.scopes == nil {
				if !errors.Is(err, ErrInvalidToken) {
					t.Fatalf("err = %v, verified = %+v", err, verified)
				}
				return
			}
			if err != nil || !slices.Equal(verified.Scopes, test.scopes) {
				t.Fatalf("err = %v, verified = %+v", err, verified)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-025: IdMagic と同じ名前のクレームを読まず、別の鍵の署名を拒否する
func TestVerifyDoesNotTrustForeignClaimsOrKeys(t *testing.T) {
	t.Parallel()
	issuer := newExternalIssuer(t)
	verifier := issuer.verifier(strictConditions())
	verified, err := verifier.Verify(t.Context(), "Bearer", issuer.token(t, "RS256", "at+jwt", map[string]any{
		"principal_type": "agent", "agent_id": "A1", "agent_chain": []string{"A2"},
	}), "")
	if err != nil || verified.Principal.Subject != "u1" || verified.Principal.Type != "" || verified.Principal.AgentID != "" || len(verified.Principal.AgentChain) != 0 {
		t.Fatalf("err = %v, principal = %+v", err, verified.Principal)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	forged := &externalIssuer{server: issuer.server, key: other}
	if _, err := verifier.Verify(t.Context(), "Bearer", forged.token(t, "RS256", "at+jwt", nil), ""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("別の鍵の署名: %v", err)
	}
}

//spec:covers REQ-MCPGATEWAY-025: Discovery の issuer が設定と違うか jwks_uri が平文なら、どのトークンも通さない
func TestVerifyRequiresTheConfiguredIssuer(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*externalIssuer){
		"別の issuer":      func(i *externalIssuer) { i.announced = "https://other.example" },
		"末尾の / の違い":      func(i *externalIssuer) { i.announced = i.server.URL + "/" },
		"平文の loopback 鍵": func(i *externalIssuer) { i.jwksURI = "http://127.0.0.1:1/keys" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			issuer := newExternalIssuer(t)
			change(issuer)
			_, err := issuer.verifier(strictConditions()).Verify(t.Context(), "Bearer", issuer.token(t, "RS256", "at+jwt", nil), "")
			// 接続の失敗も ErrUnavailable になるので、Discovery の検査で止まったことを文言で確かめる。
			if !errors.Is(err, ErrUnavailable) || !errors.Is(err, errDiscoveryRejected) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
