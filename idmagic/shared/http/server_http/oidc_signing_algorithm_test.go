package server_http_test

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

//spec:covers REQ-OAUTH2-104, RFC7518-ID-TOKEN-ALGORITHMS, OIDC-CORE-ID-TOKEN-SIGNING, RFC7591-REGISTER: 登録の省略と明示指定を保存し、認可コードで得た ID トークンが登録結果と公開鍵の方式で検証できること。
func TestOIDCRegistrationSelectsIDTokenSigningAlgorithm(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, requested, want string
	}{
		{"default", "", "RS256"},
		{"explicit-rs256", "RS256", "RS256"},
		{"explicit-ps256", "PS256", "PS256"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newClientProfileFixture(t)
			metadata := map[string]any{
				"redirect_uris": []string{cpRedirectURI}, "scope": cpScope,
				"token_endpoint_auth_method": "client_secret_basic",
			}
			if tc.requested != "" {
				metadata["id_token_signed_response_alg"] = tc.requested
			}
			raw, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.Post(fixture.base+"/register", "application/json", strings.NewReader(string(raw)))
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil || response.StatusCode != http.StatusCreated {
				t.Fatalf("register: status=%d body=%s err=%v", response.StatusCode, body, err)
			}
			var registered map[string]any
			if err := json.Unmarshal(body, &registered); err != nil {
				t.Fatal(err)
			}
			if registered["id_token_signed_response_alg"] != tc.want {
				t.Fatalf("registered algorithm = %v, want %s", registered["id_token_signed_response_alg"], tc.want)
			}
			clientID, _ := registered["client_id"].(string)
			secret, _ := registered["client_secret"].(string)
			tokens := fixture.signIn(t, clientID, secret)
			idToken, _ := tokens["id_token"].(string)
			accessToken, _ := tokens["access_token"].(string)
			if jwtHeader(t, idToken)["alg"] != tc.want || jwtHeader(t, accessToken)["alg"] != "PS256" {
				t.Fatalf("token algorithms: id=%v access=%v", jwtHeader(t, idToken), jwtHeader(t, accessToken))
			}
			jwks := getJSON[map[string]any](t, http.DefaultClient, fixture.base+"/jwks")
			verifyRegisteredIDToken(t, jwks, idToken, tc.want)
			if jwtHeader(t, idToken)["kid"] == jwtHeader(t, accessToken)["kid"] && tc.want == "RS256" {
				t.Fatal("RS256 ID token reused the PS256 access token key")
			}
		})
	}
}

//spec:covers OIDC-DISCOVERY-SIGNING-ALGORITHMS: Discovery は実際に発行できる RS256 と PS256 を広告し、未対応方式を含めないこと。
func TestDiscoveryAdvertisesImplementedIDTokenAlgorithms(t *testing.T) {
	t.Parallel()
	fixture := newClientProfileFixture(t)
	doc := getJSON[map[string]any](t, http.DefaultClient, fixture.base+"/.well-known/openid-configuration")
	got := stringsOf(t, doc, "id_token_signing_alg_values_supported")
	slices.Sort(got)
	if !slices.Equal(got, []string{"PS256", "RS256"}) {
		t.Fatalf("id_token_signing_alg_values_supported = %v", got)
	}
}

// verifyRegisteredIDToken は製品の署名検証器を使わず、公開 JWK と標準暗号ライブラリで検証する。
func verifyRegisteredIDToken(t *testing.T, jwks map[string]any, token, alg string) {
	t.Helper()
	header := jwtHeader(t, token)
	parts := strings.Split(token, ".")
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	keys, ok := jwks["keys"].([]any)
	if !ok {
		t.Fatalf("JWKS has no keys: %v", jwks)
	}
	for _, item := range keys {
		key, ok := item.(map[string]any)
		if !ok || key["kid"] != header["kid"] {
			continue
		}
		if key["alg"] != alg || key["use"] != "sig" {
			t.Fatalf("published key disagrees with token: %v", key)
		}
		public := rsaPublicKeyFromJWK(t, key)
		switch alg {
		case "RS256":
			err = rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], signature)
		case "PS256":
			err = rsa.VerifyPSS(public, crypto.SHA256, digest[:], signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		default:
			t.Fatalf("unexpected algorithm: %s", alg)
		}
		if err != nil {
			t.Fatalf("ID token signature: %v", err)
		}
		return
	}
	t.Fatalf("no published key for %v", header)
}
