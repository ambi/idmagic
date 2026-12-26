package server_http_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

//spec:covers REQ-OAUTH2-005, REQ-OAUTH2-035, REQ-OAUTH2-014, RFC9700-PKCE-CONFIDENTIAL: 公開登録した confidential の非 PKCE フローと、管理 API による必須化をトークン取得まで確認する。
func TestRegisteredConfidentialClientUsesPKCEPolicy(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t)
	f.user(t, "pkce-policy-user")
	clientID, key := f.keyClient(t, "openid profile", "authorization_code")
	withoutPKCE := map[string]string{"code_challenge": "", "code_challenge_method": "", "nonce": "pkce-policy-nonce", "prompt": "login consent"}
	code, _ := f.login(t, "pkce-policy-user", clientID, "openid profile", withoutPKCE)
	tokens := f.signedForm(t, key, clientID, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect},
	}, http.StatusOK)
	setupString(t, tokens, "access_token")
	setupString(t, tokens, "id_token")
	metadata := f.request(t, http.MethodGet, "/.well-known/openid-configuration", nil, nil, http.StatusOK)
	if metadata["require_pkce"] != false {
		t.Fatalf("discovery require_pkce=%v, want false", metadata["require_pkce"])
	}
	client := f.request(t, http.MethodGet, "/api/admin/v1/clients/"+clientID, nil, f.admin, http.StatusOK)
	if client["require_pkce"] != false {
		t.Fatalf("registered require_pkce=%v, want false", client["require_pkce"])
	}
	updated := f.request(t, http.MethodPatch, "/api/admin/v1/clients/"+clientID, map[string]any{"require_pkce": true}, f.admin, http.StatusOK)
	if updated["require_pkce"] != true {
		t.Fatalf("updated require_pkce=%v, want true", updated["require_pkce"])
	}
	unchanged := f.request(t, http.MethodPatch, "/api/admin/v1/clients/"+clientID, map[string]any{"client_name": "PKCE policy"}, f.admin, http.StatusOK)
	if unchanged["require_pkce"] != true {
		t.Fatalf("omitted update cleared PKCE requirement: %v", unchanged)
	}
	query := stack.AuthorizationQuery(setupVerifier, map[string]string{
		"client_id": clientID, "redirect_uri": setupRedirect, "code_challenge": "", "code_challenge_method": "",
	})
	refused := f.s.Browser(t, "default").Authorize(t, query)
	defer refused.Body.Close()
	assertRefusedAtSetupRedirect(t, refused, "invalid_request")
	code, _ = f.login(t, "pkce-policy-user", clientID, "openid profile", map[string]string{"prompt": "login consent"})
	tokens = f.signedForm(t, key, clientID, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect}, "code_verifier": {setupVerifier},
	}, http.StatusOK)
	setupString(t, tokens, "access_token")
	f.request(t, http.MethodPatch, "/api/admin/v1/clients/"+clientID, map[string]any{"require_pkce": false}, f.admin, http.StatusOK)
	code, _ = f.login(t, "pkce-policy-user", clientID, "openid profile", withoutPKCE)
	tokens = f.signedForm(t, key, clientID, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect},
	}, http.StatusOK)
	setupString(t, tokens, "access_token")
}

//spec:covers REQ-OAUTH2-016, REQ-OAUTH2-035, REQ-OAUTH2-005: 登録と管理 API の設定を保存し、public の明示 false でも PKCE の省略を拒否する。
func TestClientPKCESettingsAreReturnedByRegistration(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t)
	for _, tt := range []struct {
		name, path, clientType string
		required               *bool
	}{
		{name: "dynamic default", path: "/register", clientType: "confidential"},
		{name: "dynamic required", path: "/register", clientType: "confidential", required: new(true)},
		{name: "admin required", path: "/api/admin/v1/clients", clientType: "confidential", required: new(true)},
		{name: "public false", path: "/register", clientType: "public", required: new(false)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := map[string]any{"client_type": tt.clientType, "redirect_uris": []string{setupRedirect}, "grant_types": []string{"authorization_code"}, "scope": "openid profile"}
			if tt.required != nil {
				body["require_pkce"] = *tt.required
			}
			response := f.request(t, http.MethodPost, tt.path, body, f.admin, http.StatusCreated)
			client := response
			if tt.path != "/register" {
				client = response["client"].(map[string]any)
			}
			wantRequired := tt.required != nil && *tt.required
			if client["require_pkce"] != wantRequired {
				t.Fatalf("registered require_pkce=%v, want %v", client["require_pkce"], wantRequired)
			}
			clientID := setupString(t, client, "client_id")
			stored := f.request(t, http.MethodGet, "/api/admin/v1/clients/"+clientID, nil, f.admin, http.StatusOK)
			if stored["require_pkce"] != wantRequired {
				t.Fatalf("stored require_pkce=%v, want %v", stored["require_pkce"], wantRequired)
			}
			if wantRequired || tt.clientType == "public" {
				query := stack.AuthorizationQuery(setupVerifier, map[string]string{"client_id": clientID, "redirect_uri": setupRedirect, "code_challenge": "", "code_challenge_method": ""})
				response := f.s.Browser(t, "default").Authorize(t, query)
				defer response.Body.Close()
				assertRefusedAtSetupRedirect(t, response, "invalid_request")
			}
		})
	}
}

// assertRefusedAtSetupRedirect は、redirect_uri を確定した後の拒否が、認可コードを運ばずに error を
// 登録済みの redirect_uri へ返したことを確かめる（REQ-OAUTH2-005）。
func assertRefusedAtSetupRedirect(t *testing.T, response *http.Response, want string) {
	t.Helper()
	location, err := url.Parse(response.Header.Get("Location"))
	if response.StatusCode != http.StatusSeeOther || err != nil || !strings.HasPrefix(location.String(), setupRedirect) {
		t.Fatalf("status=%d Location=%q、期待は redirect_uri への %s", response.StatusCode, response.Header.Get("Location"), want)
	}
	if location.Query().Get("error") != want || location.Query().Has("code") {
		t.Fatalf("Location=%q、期待は error=%s で code なし", location, want)
	}
}

//spec:covers REQ-OAUTH2-016, REQ-OAUTH2-035: scope を省いて動的登録か管理 API で作成したクライアントは、discovery が広告する標準の利用者情報のスコープと、refresh_token のグラントがあれば offline_access を、登録し直さずに要求できる。IdMagic 固有のスコープは既定に入らない。
func TestDynamicClientWithoutScopeMayRequestTheStandardScopes(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t)
	f.user(t, "default-scope-user")
	registered := f.request(t, http.MethodPost, "/register", map[string]any{
		"client_type": "public", "redirect_uris": []string{setupRedirect},
		"grant_types": []string{"authorization_code", "refresh_token"},
	}, nil, http.StatusCreated)
	if got := registered["scope"]; got != "openid profile email address phone offline_access" {
		t.Fatalf("registered scope=%v", got)
	}
	clientID := setupString(t, registered, "client_id")

	code, _ := f.login(t, "default-scope-user", clientID, "openid address phone offline_access", map[string]string{"prompt": "consent"})
	if code == "" {
		t.Fatal("既定のスコープで認可コードが返らない")
	}
	refused := f.s.Browser(t, "default").Authorize(t, stack.AuthorizationQuery(setupVerifier, map[string]string{
		"client_id": clientID, "redirect_uri": setupRedirect, "scope": "openid idmagic.admin",
	}))
	defer refused.Body.Close()
	assertRefusedAtSetupRedirect(t, refused, "invalid_scope")

	// refresh_token のグラントがなければ offline_access は既定に入らない。
	withoutRefresh := f.request(t, http.MethodPost, "/register", map[string]any{
		"client_type": "public", "redirect_uris": []string{setupRedirect},
	}, nil, http.StatusCreated)
	if got := withoutRefresh["scope"]; got != "openid profile email address phone" {
		t.Fatalf("registered scope without refresh_token=%v", got)
	}

	// 管理 API の作成も同じ既定を使う。
	created := f.request(t, http.MethodPost, "/api/admin/v1/clients", map[string]any{
		"client_type": "public", "redirect_uris": []string{setupRedirect},
		"grant_types": []string{"authorization_code", "refresh_token"},
	}, f.admin, http.StatusCreated)
	if client, _ := created["client"].(map[string]any); client["scope"] != "openid profile email address phone offline_access" {
		t.Fatalf("admin-created scope=%v", client["scope"])
	}
}
