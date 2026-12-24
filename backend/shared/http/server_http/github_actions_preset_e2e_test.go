package server_http_test

// 管理画面の GitHub Actions のプリセットが送るのと同じ要求で連携先、クライアント、Agent、関連付けを作り、
// 登録後に示す例と同じ形の要求で、GitHub Actions の形の ID トークンから client_credentials の
// トークンを得られることを確かめる。GitHub の鍵は取得できないので、連携先は jwks_uri の代わりに
// テストの鍵をインラインで持つ。それ以外の値は画面が送る値と同じである。

import (
	"crypto/rand"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"
)

const (
	githubActionsIssuer  = "https://token.actions.githubusercontent.com"
	githubPresetSubject  = "repo:octo-org@123456/octo-repo@456789:ref:refs/heads/main"
	githubPresetProvider = "GitHub Actions (token.actions.githubusercontent.com)"
)

//spec:covers REQ-IDMANAGEMENT-119, REQ-OAUTH2-108, REQ-WORKLOADIDENTITY-019: GitHub Actions のテンプレートの連携先と、GitHub Actions の形式の関連付けに対し、aud をテナントの発行者識別子にした GitHub Actions の形のトークンを例の要求で送ると client_credentials のトークンを得て、条件の違うリポジトリ ID とブランチのトークンは no_binding_match で拒否する。
func TestGitHubActionsPresetIssuesTokenForTheExampleRequest(t *testing.T) {
	t.Parallel()
	f := &federatedClientAuthFixture{publicSetupPath: newPublicSetupPath(t)}
	key, jwk, _ := tpDPoPKey(t)
	// setupJWT は kid を setup-key にして署名する。
	jwk["kid"], jwk["use"] = "setup-key", "sig"
	f.tokenKey = key

	agent := f.request(t, http.MethodPost, "/api/admin/v1/agents", map[string]any{
		"name": "ci-bot", "kind": "autonomous",
	}, f.admin, http.StatusCreated)
	agentID := setupString(t, agent, "id")
	bundle := f.request(t, http.MethodPost, "/api/admin/v1/workload-identity/trust-bundles", map[string]any{
		"name": githubPresetProvider, "profile": "oidc", "trust_domain": "token.actions.githubusercontent.com",
		"issuer": githubActionsIssuer, "accepted_audiences": []string{spiffeRealmIssuer},
		"max_subject_token_ttl_seconds": 3600, "jwks": map[string]any{"keys": []any{jwk}},
	}, f.admin, http.StatusCreated)
	registered := f.request(t, http.MethodPost, "/api/admin/v1/clients", map[string]any{
		"client_name": "ci-bot", "client_type": "confidential", "redirect_uris": []string{},
		"grant_types": []string{"client_credentials", "urn:openid:params:grant-type:ciba"},
		"scope":       "openid profile", "token_endpoint_auth_method": "federated_jwt", "fapi_profile": "none",
	}, f.admin, http.StatusCreated)
	client, ok := registered["client"].(map[string]any)
	if !ok {
		t.Fatalf("registration has no client: %v", registered)
	}
	f.clientID = setupString(t, client, "client_id")
	f.request(t, http.MethodPost, "/api/admin/v1/agents/"+agentID+"/credentials",
		map[string]any{"client_id": f.clientID}, f.admin, http.StatusNoContent)
	f.request(t, http.MethodPost, "/api/admin/v1/workload-identity/trust-bundles/"+setupString(t, bundle, "id")+"/bindings",
		map[string]any{"subject_pattern": githubPresetSubject, "agent_id": agentID}, f.admin, http.StatusCreated)

	// 例の要求は grant_type、client_id、client_assertion_type、client_assertion だけを送る。
	exampleRequest := func(subject string, want int) map[string]any {
		now := time.Now().UTC()
		assertion := setupJWT(t, f.tokenKey, map[string]any{
			"iss": githubActionsIssuer, "sub": subject, "aud": spiffeRealmIssuer,
			"repository": "octo-org/octo-repo", "repository_id": "456789", "repository_owner_id": "123456",
			"ref": "refs/heads/main", "iat": now.Unix(), "nbf": now.Unix(),
			"exp": now.Add(5 * time.Minute).Unix(), "jti": rand.Text(),
		})
		return (&spiffeClientAuthFixture{publicSetupPath: f.publicSetupPath}).post(t, "/token", url.Values{
			"grant_type": {"client_credentials"}, "client_id": {f.clientID},
			"client_assertion_type": {jwtBearerAssertionType}, "client_assertion": {assertion},
		}, want)
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("rejection reasons = %v", f.rejectionReasons())
		}
	})
	issued := exampleRequest(githubPresetSubject, http.StatusOK)
	if claims := unverifiedClaims(t, setupString(t, issued, "access_token")); claims["sub"] != f.clientID {
		t.Fatalf("access token subject=%v, want %s", claims["sub"], f.clientID)
	}
	for _, subject := range []string{
		"repo:octo-org@123456/octo-repo@999999:ref:refs/heads/main",
		"repo:octo-org@123456/octo-repo@456789:ref:refs/heads/dev",
		"repo:octo-org@123456/octo-repo@456789:environment:production",
	} {
		assertInvalidClient(t, subject, exampleRequest(subject, http.StatusUnauthorized))
	}
	if got := f.rejectionReasons(); !slices.Equal(got, []string{"no_binding_match", "no_binding_match", "no_binding_match"}) {
		t.Fatalf("rejection reasons = %v, want three no_binding_match", got)
	}
}
