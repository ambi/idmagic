package server_http_test

// docs/modules/oauth2/ の REQ-OAUTH2-005、021 が宣言する通常経路を、サインインから認可コードの発行と
// 交換までを 1 本通して観測する。
//
// 具体例の `Then` は、Authentication が発行する UserAuthenticated と、OAuth2 が発行する認可コードと
// トークンのイベントを並べている。サインインが認可を続ける結線は組み立て地点にあるので、ここに置く。
// サインインより後の認可と交換の具体例は OAuth2 の HTTP のテストが確かめる。

import (
	"net/http"
	"net/url"
	"testing"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const signInCodeVerifier = "authorization-code-examples-pkce-verifier-0123456789"

//spec:covers EX-OAUTH2-005-01, EX-OAUTH2-021-01: 同意済みの認可リクエストを正しい verifier で交換すると access_token・id_token・refresh_token を Bearer として返し、認証・発行・交換の 5 つのイベントが残る。
func TestAuthorizationCodeFlowIssuesTheDeclaredTokensAndRecords(t *testing.T) {
	s := stack.NewPostgres(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)

	// offline_access を要求するのは、refresh トークンを返す条件がそれだからである
	// (REQ-OAUTH2-021)。要求しない経路は EX-OAUTH2-021-02 が別に持つ。
	code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(signInCodeVerifier,
		map[string]string{"scope": "openid profile offline_access"}))

	status, body := browser.ExchangeCode(t, code, signInCodeVerifier)
	if status != http.StatusOK {
		t.Fatalf("認可コードの交換 status=%d body=%v", status, body)
	}
	for _, field := range []string{"access_token", "id_token", "refresh_token"} {
		if token, _ := body[field].(string); token == "" {
			t.Fatalf("応答が %s を運んでいない: %v", field, body)
		}
	}
	if body["token_type"] != "Bearer" {
		t.Fatalf("token_type=%v, want Bearer", body["token_type"])
	}
	s.Events.AssertEmitted(t,
		"UserAuthenticated", "AuthorizationCodeIssued", "AuthorizationCodeRedeemed",
		"AccessTokenIssued", "RefreshTokenIssued")

	original, _ := body["refresh_token"].(string)
	status, refreshed := browser.PostToken(t, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {original},
	})
	if status != http.StatusOK {
		t.Fatalf("リフレッシュトークンの更新 status=%d body=%v", status, refreshed)
	}
	if rotated, _ := refreshed["refresh_token"].(string); rotated == "" || rotated == original {
		t.Fatal("更新後のリフレッシュトークンが返っていない")
	}
	s.Events.AssertEmitted(t, "RefreshTokenRotated")
}
