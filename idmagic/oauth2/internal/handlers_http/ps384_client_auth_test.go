package handlers_http_test

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
)

//spec:covers REQ-OAUTH2-028, REQ-OAUTH2-014, REQ-OAUTH2-030, RFC7523-CLIENT-ASSERTION: 事前登録した通常のクライアントは CIMD も Poppy 設定も使わず PS384 で認証できる。
//verify:operation Token: 登録済みクライアントは PS384 で認証してトークンを取得する。
func TestRegisteredClientAuthenticatesWithPS384(t *testing.T) {
	s := newOAuthStack(t, withApiTokens(), withAuthorizationCodeFlow(), withTokenIssuance())
	clientID, key := registerPS384Client(t, s)
	now := clock.Now()
	header, err := json.Marshal(map[string]any{"alg": "PS384", "kid": "setup-key"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"iss": clientID, "sub": clientID, "aud": stackIssuer + "/realms/default",
		"jti": rand.Text(), "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha512.Sum384([]byte(input))
	signature, err := rsa.SignPSS(rand.Reader, key, crypto.SHA384, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"grant_type": {"client_credentials"}, "client_id": {clientID}, "scope": {"read"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {input + "." + base64.RawURLEncoding.EncodeToString(signature)},
	}
	req := httptest.NewRequest(http.MethodPost, stackIssuer+"/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PS384 認証: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var tokens map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &tokens); err != nil {
		t.Fatal(err)
	}
	if token, _ := tokens["access_token"].(string); token == "" {
		t.Fatalf("access_token がない: %v", tokens)
	}
	for _, path := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server"} {
		rec := httptest.NewRecorder()
		s.Echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, stackIssuer+"/realms/default"+path, http.NoBody))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d", path, rec.Code)
		}
		doc := map[string]any{}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"token_endpoint_auth_signing_alg_values_supported", "id_token_signing_alg_values_supported", "dpop_signing_alg_values_supported"} {
			raw, ok := doc[field].([]any)
			if !ok {
				t.Fatalf("%s の %s がない", path, field)
			}
			if got, want := slices.Contains(raw, any("PS384")), field == "token_endpoint_auth_signing_alg_values_supported"; got != want {
				t.Fatalf("%s の %s=%v", path, field, raw)
			}
		}
	}
}

// registerPS384Client は private_key_jwt の confidential クライアントを管理 API で登録し、その識別子と署名鍵を返す。
func registerPS384Client(t *testing.T, s *oauthStack) (string, *rsa.PrivateKey) {
	t.Helper()
	key, jwk, _ := tpDPoPKey(t)
	jwk["kid"] = "setup-key"
	body, err := json.Marshal(map[string]any{
		"client_type": "confidential", "redirect_uris": []string{"https://ps384.example/cb"},
		"response_types": []string{"code"}, "grant_types": []string{"client_credentials"}, "scope": "read",
		"token_endpoint_auth_method": "private_key_jwt", "jwks": map[string]any{"keys": []any{jwk}},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, stackIssuer+"/realms/default/api/admin/v1/clients", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.IssueApiToken(t, apitokendomain.ScopeOAuthClientsWrite))
	rec := httptest.NewRecorder()
	s.Echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("クライアントの登録: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var registered struct {
		Client struct {
			ClientID string `json:"client_id"`
		} `json:"client"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &registered); err != nil {
		t.Fatal(err)
	}
	if registered.Client.ClientID == "" {
		t.Fatalf("登録の応答に client_id がない: %s", rec.Body.String())
	}
	return registered.Client.ClientID, key
}
