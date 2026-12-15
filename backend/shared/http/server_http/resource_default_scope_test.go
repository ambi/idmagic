package server_http_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// MCP のクライアントは、保護リソースのメタデータが scopes_supported を示さなければ scope を
// 省き、resource だけを送る。認可サーバーはそのリソースからデフォルトのスコープを決めるので、
// クライアントは登録だけで認可を受けられる。
//
// デフォルトのスコープは、トークンの scope と aud、リフレッシュトークンの有無まで読んで確かめる。
// 認可コードが出ただけでは、デフォルトを openid のままにする実装や、リソースのスコープを
// クライアントの登録と突き合わせない実装を見分けられないためである。

func tiCodeQuery(clientID string, params map[string]string) url.Values {
	sum := sha256.Sum256([]byte(tiVerifier))
	query := url.Values{
		"client_id": {clientID}, "redirect_uri": {tiRedirectURI}, "response_type": {"code"},
		"state": {"state"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	for key, value := range params {
		query.Set(key, value)
	}
	return query
}

func (f *tiFixture) publicCodeExchange(t *testing.T, code string) tiTokenResponse {
	t.Helper()
	form := f.codeExchangeForm(code, url.Values{"client_id": {tiPublicClientID}})
	status, body := f.postToken(t, form, func(*http.Request) {})
	if status != http.StatusOK {
		t.Fatalf("/token status=%d body=%s", status, body)
	}
	var out tiTokenResponse
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, body)
	}
	return out
}

//spec:covers REQ-OAUTH2-054, REQ-OAUTH2-005: scope を省いて resource を指定した認可の要求が、リソースとクライアントに共通するスコープと、リフレッシュを許したクライアントの offline_access のトークンになり、resource もない要求は openid のままである
func TestAuthorizationWithoutScopeDefaultsToTheScopesOfTheResource(t *testing.T) {
	f := newTokenIssuanceFixture(t)

	t.Run("リフレッシュを許したクライアント", func(t *testing.T) {
		redirect := f.authorizationRedirect(t, tiCodeQuery(tiClientID, map[string]string{"resource": tiMcpResource}))
		code := redirect.Query().Get("code")
		if code == "" {
			t.Fatalf("認可コードが返らなかった: %s", redirect)
		}
		out := f.mustToken(t, f.codeExchangeForm(code, nil))
		assertRefreshClaims(t, out, "read offline_access", tiMcpResource)
	})

	t.Run("リフレッシュを許していないクライアント", func(t *testing.T) {
		redirect := f.authorizationRedirect(t, tiCodeQuery(tiPublicClientID, map[string]string{"resource": tiMcpResource}))
		code := redirect.Query().Get("code")
		if code == "" {
			t.Fatalf("認可コードが返らなかった: %s", redirect)
		}
		out := f.publicCodeExchange(t, code)
		if out.Scope != "read" || out.RefreshToken != "" || out.IDToken != "" {
			t.Fatalf("scope=%q refresh=%t id_token=%t, want read だけ", out.Scope, out.RefreshToken != "", out.IDToken != "")
		}
	})

	t.Run("resource もない要求", func(t *testing.T) {
		redirect := f.authorizationRedirect(t, tiCodeQuery(tiClientID, nil))
		code := redirect.Query().Get("code")
		if code == "" {
			t.Fatalf("認可コードが返らなかった: %s", redirect)
		}
		out := f.mustToken(t, f.codeExchangeForm(code, nil))
		if out.Scope != "openid" || out.IDToken == "" || out.RefreshToken != "" {
			t.Fatalf("scope=%q id_token=%t refresh=%t, want openid の ID トークンだけ", out.Scope, out.IDToken != "", out.RefreshToken != "")
		}
	})
}

//spec:covers REQ-OAUTH2-054: scope を省いた認可の要求で、リソースとクライアントに共通するスコープがなければ invalid_scope を、resource が使えなければ invalid_target を、ログインの前に redirect_uri へ返す
func TestAuthorizationWithoutScopeRefusesAResourceItCannotDefaultFrom(t *testing.T) {
	f := newTokenIssuanceFixture(t)
	for name, tc := range map[string]struct {
		resource  string
		wantError string
	}{
		"共通するスコープがない": {resource: tiUnsharedResource, wantError: "invalid_scope"},
		"無効なリソース":     {resource: tiOtherResource, wantError: "invalid_target"},
		"登録のないリソース":   {resource: "https://mcp.example/unknown", wantError: "invalid_target"},
	} {
		t.Run(name, func(t *testing.T) {
			response, err := browserClient(t).Get(f.base + "/authorize?" +
				tiCodeQuery(tiClientID, map[string]string{"resource": tc.resource}).Encode())
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			location, err := url.Parse(response.Header.Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(location.String(), tiRedirectURI) || location.Query().Get("error") != tc.wantError {
				t.Fatalf("status=%d Location=%s, want %s の %s", response.StatusCode, location, tiRedirectURI, tc.wantError)
			}
			if location.Query().Get("state") != "state" || location.Query().Get("code") != "" {
				t.Fatalf("state か code が誤っている: %s", location)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-054, REQ-OAUTH2-021: offline_access を登録していないリソースサーバーを指定しても、offline_access を明示した要求でリフレッシュトークンを得られる
func TestOfflineAccessIsNotCheckedAgainstTheScopesOfTheResource(t *testing.T) {
	f := newTokenIssuanceFixture(t)
	code := f.authorizationCode(t, url.Values{"resource": {tiMcpResource}, "scope": {"read offline_access"}})
	out := f.mustToken(t, f.codeExchangeForm(code, nil))
	assertRefreshClaims(t, out, "read offline_access", tiMcpResource)
}
