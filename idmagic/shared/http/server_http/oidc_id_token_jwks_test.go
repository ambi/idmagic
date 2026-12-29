package server_http_test

// OpenID Foundation の適合試験スイートの oidcc-server が確かめる ID トークンの検証を、OP の側から確かめる。
//
// 発行者と署名方式は OAuth2 の Discovery の文書から、署名の鍵は SigningKeys が公開する jwks_uri から
// 読み、署名した側の鍵を直接使わない。二つのモジュールの公開をそろえる結線は組み立て地点にあるので、
// ここに置く。OIDC basic の計画のほかの振る舞いは OAuth2 の HTTP のテストが確かめる。

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const oidcCodeVerifier = "oidc-id-token-jwks-pkce-verifier-0123456789"

// 試験モジュール oidcc-server。Core §3.1.3.7 が RP に求める ID トークンの検証を、OP の側から確かめる。
// nonce を送らない認可コードの流れも成立することを同じ流れで読む（oidcc-ensure-request-without-nonce-succeeds-for-code-flow、
// Core §3.1.2.1 は nonce を認可コードの流れでは任意とする）。
//
//spec:covers OIDC-CORE-ID-TOKEN, OIDC-CORE-ID-TOKEN-SIGNING: 公開の JWKS と Discovery が示す方式で ID トークンの署名を検証でき、iss、aud、sub、exp、iat が Core §2 の意味を持つ。
func TestOIDCIDTokenVerifiesWithThePublishedJWKSAndCarriesTheCoreClaims(t *testing.T) {
	s := stack.NewPostgres(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	discovery := discoveryDocument(t, browser)

	before := time.Now().Add(-time.Minute).Unix()
	query := stack.AuthorizationQuery(oidcCodeVerifier, map[string]string{"scope": "openid"})
	query.Del("nonce")
	code, _ := browser.AuthorizationCode(t, query)
	_, tokens := exchangeOrFail(t, browser, code)
	idToken, _ := tokens["id_token"].(string)

	claims := verifyIDToken(t, browser, discovery, idToken)
	if claims["iss"] != discovery["issuer"] {
		t.Fatalf("iss=%v, want the Discovery issuer %v (Core §3.1.3.7 step 2)", claims["iss"], discovery["issuer"])
	}
	if !audienceContains(claims["aud"], stack.BrowserClientID) {
		t.Fatalf("aud=%v does not contain the client_id %q (Core §3.1.3.7 step 3)", claims["aud"], stack.BrowserClientID)
	}
	if sub, _ := claims["sub"].(string); sub == "" {
		t.Fatalf("sub is missing: %v", claims)
	}
	iat, _ := claims["iat"].(float64)
	exp, _ := claims["exp"].(float64)
	if int64(iat) < before || int64(exp) <= time.Now().Unix() || exp <= iat {
		t.Fatalf("iat=%v exp=%v are not a current validity window", iat, exp)
	}
	if _, present := claims["nonce"]; present {
		t.Fatalf("the request sent no nonce, but the ID Token carries one: %v", claims["nonce"])
	}
}

func exchangeOrFail(t *testing.T, browser *stack.Browser, code string) (int, map[string]any) {
	t.Helper()
	status, body := browser.ExchangeCode(t, code, oidcCodeVerifier)
	if status != http.StatusOK {
		t.Fatalf("認可コードの交換 status=%d body=%v", status, body)
	}
	return status, body
}

func discoveryDocument(t *testing.T, browser *stack.Browser) map[string]any {
	t.Helper()
	status, document := browser.Get(t, "/.well-known/openid-configuration")
	if status != http.StatusOK {
		t.Fatalf("GET /.well-known/openid-configuration status=%d", status)
	}
	return document
}

// verifyIDToken は Discovery の jwks_uri から鍵を読み、id_token_signing_alg_values_supported の方式で
// 署名を検証して、payload を返す。
func verifyIDToken(t *testing.T, browser *stack.Browser, discovery map[string]any, idToken string) map[string]any {
	t.Helper()
	issuer, _ := discovery["issuer"].(string)
	jwksURI, _ := discovery["jwks_uri"].(string)
	if !strings.HasPrefix(jwksURI, issuer) {
		t.Fatalf("jwks_uri=%q is not under the issuer %q", jwksURI, issuer)
	}
	status, rawSet := browser.Get(t, strings.TrimPrefix(jwksURI, issuer))
	if status != http.StatusOK {
		t.Fatalf("GET jwks_uri status=%d", status)
	}
	encoded, err := json.Marshal(rawSet)
	if err != nil {
		t.Fatal(err)
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(encoded, &keys); err != nil {
		t.Fatalf("jwks_uri is not a JWK Set: %v", err)
	}
	var algorithms []jose.SignatureAlgorithm
	for _, alg := range stringList(t, discovery["id_token_signing_alg_values_supported"]) {
		algorithms = append(algorithms, jose.SignatureAlgorithm(alg))
	}
	// Core §2 は ID トークンを JWS Compact Serialization で表す。
	signed, err := jose.ParseSignedCompact(idToken, algorithms)
	if err != nil {
		t.Fatalf("the ID Token is not signed with an advertised algorithm %v: %v", algorithms, err)
	}
	kid := signed.Signatures[0].Header.KeyID
	matching := keys.Key(kid)
	if len(matching) == 0 {
		t.Fatalf("no key with kid %q in jwks_uri", kid)
	}
	payload, err := signed.Verify(matching[0])
	if err != nil {
		t.Fatalf("the ID Token signature does not verify with the published key: %v", err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func stringList(t *testing.T, value any) []string {
	t.Helper()
	raw, ok := value.([]any)
	if !ok {
		t.Fatalf("not a JSON array of strings: %#v", value)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		text, ok := item.(string)
		if !ok {
			t.Fatalf("not a string: %#v", item)
		}
		out = append(out, text)
	}
	return out
}

func audienceContains(aud any, want string) bool {
	switch v := aud.(type) {
	case string:
		return v == want
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}
