package server_http_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

//spec:covers REQ-SIGNINGKEYS-016, EX-SIGNINGKEYS-016-01: 起動時の確認だけを終えた default テナントで、最初の署名の前に取得した JWKS だけを使い、その後に発行された RS256 の ID トークンと PS256 のアクセストークンを検証できること。
func TestJWKSFetchedBeforeFirstSignatureVerifiesIssuedTokens(t *testing.T) {
	t.Parallel()
	fixture := newClientProfileFixture(t)
	jwksBeforeSigning := getJSON[map[string]any](t, http.DefaultClient, fixture.base+"/jwks")

	clientID, secret := registerDefaultOIDCClient(t, fixture.base)
	tokens := fixture.signIn(t, clientID, secret)
	idToken, _ := tokens["id_token"].(string)
	accessToken, _ := tokens["access_token"].(string)

	verifyRegisteredIDToken(t, jwksBeforeSigning, idToken, "RS256")
	verifyRegisteredIDToken(t, jwksBeforeSigning, accessToken, "PS256")
}

// registerDefaultOIDCClient は署名方式を指定せずに動的登録し、既定の RS256 の ID トークンを受け取るクライアントを作る。
func registerDefaultOIDCClient(t *testing.T, base string) (clientID, secret string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"redirect_uris": []string{cpRedirectURI}, "scope": cpScope,
		"token_endpoint_auth_method": "client_secret_basic",
	})
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(base+"/register", "application/json", strings.NewReader(string(raw)))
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
	clientID, _ = registered["client_id"].(string)
	secret, _ = registered["client_secret"].(string)
	return clientID, secret
}
