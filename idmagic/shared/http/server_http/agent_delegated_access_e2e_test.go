package server_http_test

import (
	"crypto/rsa"
	"maps"
	"net/http"
	"net/url"
	"testing"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

// delegatedAgentPath は、ユーザーの代理で動く Agent と、その Agent が使う MCP サーバーを組み立てる。
type delegatedAgentPath struct {
	*publicSetupPath
	agentID, clientID string
	key               *rsa.PrivateKey
}

func newDelegatedAgentPath(t *testing.T) *delegatedAgentPath {
	t.Helper()
	f := &delegatedAgentPath{publicSetupPath: newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl(), stack.WithDeviceAuthorization())}
	owner := f.user(t, "agent-owner")
	f.clientID, f.key = f.keyClient(t, "read offline_access", "authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code")
	f.agentID = f.agent(t, owner, f.clientID, "autonomous")
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	f.resource(t, gatewayClient)
	return f
}

// authorizeAs は、サインインと同意を通した認可の応答の redirect を返す。拒否なら同意の前か後に error を返す。
func (f *delegatedAgentPath) authorizeAs(t *testing.T, username string, extra map[string]string) url.Values {
	t.Helper()
	overrides := map[string]string{"client_id": f.clientID, "redirect_uri": setupRedirect, "scope": "read offline_access"}
	maps.Copy(overrides, extra)
	return authorizeWithConsent(t, f.publicSetupPath, username, overrides)
}

// authorizeWithConsent は、サインインと同意を通した認可の応答の引数を返す。
func authorizeWithConsent(t *testing.T, f *publicSetupPath, username string, overrides map[string]string) url.Values {
	t.Helper()
	browser := f.s.Browser(t, "default")
	_ = browser.Authorize(t, stack.AuthorizationQuery(setupVerifier, overrides)).Body.Close()
	redirect, ok := browser.SignIn(t, username, setupPassword)["redirect_to"].(string)
	if !ok {
		redirect = browser.Consent(t, "allow")
	}
	parsed, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query()
}

func (f *delegatedAgentPath) exchangeCode(t *testing.T, code string) map[string]any {
	t.Helper()
	return f.signedForm(t, f.key, f.clientID, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect},
		"code_verifier": {setupVerifier}, "resource": {setupResource},
	}, http.StatusOK)
}

func (f *delegatedAgentPath) refresh(t *testing.T, token string, want int) map[string]any {
	t.Helper()
	return f.signedForm(t, f.key, f.clientID, "/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}}, want)
}

// requireRefused は、認可の応答が want のエラーで、認可コードを含まないことを確かめる。
func requireRefused(t *testing.T, got url.Values, want string) {
	t.Helper()
	if got.Get("error") != want || got.Get("code") != "" || got.Get("state") != "opaque-state" {
		t.Fatalf("authorization=%v, want error %s", got, want)
	}
}

// ユーザーと Agent の両方に割当のある MCP サーバーにだけトークンを出す。一方だけの割当と、resource のない要求では
// 出さない。アプリケーションの割り当ては要らない。
//
//spec:covers REQ-OAUTH2-122, REQ-OAUTH2-116: Agent がユーザーの代理で得るトークンは、両方の割当がある間だけ発行し、使用できる
func TestDelegatedAgentTokensNeedBothAssignments(t *testing.T) {
	t.Parallel()
	f := newDelegatedAgentPath(t)
	userID := f.user(t, "delegating-user")
	toServer := map[string]string{"resource": setupResource}

	f.relation(t, "writes", "user", userID)
	requireRefused(t, f.authorizeAs(t, "delegating-user", toServer), "access_denied")
	f.relation(t, "deletes", "user", userID)
	f.relation(t, "writes", "agent", f.agentID)
	requireRefused(t, f.authorizeAs(t, "delegating-user", toServer), "access_denied")
	f.relation(t, "writes", "user", userID)
	requireRefused(t, f.authorizeAs(t, "delegating-user", nil), "invalid_target")

	got := f.authorizeAs(t, "delegating-user", toServer)
	if got.Get("code") == "" {
		t.Fatalf("both assigned=%v", got)
	}
	issued := f.exchangeCode(t, got.Get("code"))
	access, refresh := setupString(t, issued, "access_token"), setupString(t, issued, "refresh_token")
	usable := func(t *testing.T, want bool) {
		t.Helper()
		for _, token := range []string{access, refresh} {
			if active := f.s.Introspect(t, "default", token)["active"]; active != want {
				t.Fatalf("introspection active=%v, want %v", active, want)
			}
		}
	}
	usable(t, true)
	// どちらの割当を外しても使用時に止まり、戻すと同じトークンが通る。
	for subject, id := range map[string]string{"user": userID, "agent": f.agentID} {
		f.relation(t, "deletes", subject, id)
		usable(t, false)
		if refused := f.refresh(t, refresh, http.StatusBadRequest); refused["error"] != "invalid_grant" {
			t.Fatalf("refresh without %s assignment=%v", subject, refused)
		}
		f.relation(t, "writes", subject, id)
		usable(t, true)
	}
}

// 無効化した Agent では、割当が残っていても、どのユーザーも認可と更新を受けられない。
//
//spec:covers REQ-OAUTH2-122, REQ-OAUTH2-046: 無効化した Agent を使うユーザーの新しい認可とトークンの更新を拒否する
func TestDisabledAgentStopsEveryDelegatingUser(t *testing.T) {
	t.Parallel()
	f := newDelegatedAgentPath(t)
	f.relation(t, "writes", "agent", f.agentID)
	refreshes := map[string]string{}
	for _, username := range []string{"first-user", "second-user"} {
		f.relation(t, "writes", "user", f.user(t, username))
		got := f.authorizeAs(t, username, map[string]string{"resource": setupResource})
		refreshes[username] = setupString(t, f.exchangeCode(t, got.Get("code")), "refresh_token")
	}
	f.request(t, http.MethodPost, "/api/admin/v1/agents/"+f.agentID+"/disable", nil, f.admin, http.StatusNoContent)
	for username, refresh := range refreshes {
		requireRefused(t, f.authorizeAs(t, username, map[string]string{"resource": setupResource}), "access_denied")
		if refused := f.refresh(t, refresh, http.StatusUnauthorized); refused["error"] != "invalid_client" {
			t.Fatalf("refresh by %s=%v", username, refused)
		}
	}
}

// デバイスフローでは、承認で割当を求めず、トークン要求の resource で両方の割当を確かめる。
//
//spec:covers REQ-OAUTH2-122: Agent のデバイスコードは、トークン要求の resource の MCP サーバーに両方の割当があるときだけ交換できる
func TestDelegatedAgentDeviceFlowChecksResourceAtTokenRequest(t *testing.T) {
	t.Parallel()
	f := newDelegatedAgentPath(t)
	f.relation(t, "writes", "agent", f.agentID)
	f.relation(t, "writes", "user", f.user(t, "device-assigned"))
	f.user(t, "device-unassigned")
	loginClient, _ := f.keyClient(t, "openid profile", "authorization_code")
	exchange := func(t *testing.T, username string, form url.Values, want int) map[string]any {
		t.Helper()
		_, cookie := f.login(t, username, loginClient, "openid profile")
		issued := f.signedForm(t, f.key, f.clientID, "/device_authorization", url.Values{"scope": {"read"}}, http.StatusOK)
		f.request(t, http.MethodPost, "/api/auth/device", map[string]any{"user_code": issued["user_code"], "action": "allow"}, cookie, http.StatusOK)
		form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
		form.Set("device_code", setupString(t, issued, "device_code"))
		return f.signedForm(t, f.key, f.clientID, "/token", form, want)
	}
	if got := exchange(t, "device-unassigned", url.Values{"resource": {setupResource}}, http.StatusBadRequest); got["error"] != "access_denied" {
		t.Fatalf("unassigned user=%v", got)
	}
	if got := exchange(t, "device-assigned", url.Values{}, http.StatusBadRequest); got["error"] != "invalid_target" {
		t.Fatalf("missing resource=%v", got)
	}
	setupString(t, exchange(t, "device-assigned", url.Values{"resource": {setupResource}}, http.StatusOK), "access_token")
}

// Agent の規則は、その Agent を使うサインインにだけ効き、規則のない Agent にはテナントのデフォルトが効く。
//
//spec:covers REQ-OAUTH2-142: Agent のサインインポリシーはテナントのデフォルトを置き換え、ほかの Agent に効かない
func TestAgentSignInPolicyOverridesTenantDefault(t *testing.T) {
	t.Parallel()
	f := newDelegatedAgentPath(t)
	f.relation(t, "writes", "agent", f.agentID)
	f.relation(t, "writes", "user", f.user(t, "policy-user"))
	blocked := []map[string]any{{
		"rule_id": "network", "name": "office", "enabled": true, "required_authn": map[string]any{"strength": "password"},
		"condition": map[string]any{"network_allow_cidrs": []string{"203.0.113.0/24"}},
	}}
	open := []map[string]any{{"rule_id": "password", "name": "password", "enabled": true, "required_authn": map[string]any{"strength": "password"}}}
	policyPath := "/api/admin/v1/agents/" + f.agentID + "/sign-in-policy"
	toServer := map[string]string{"resource": setupResource}

	f.request(t, http.MethodPut, policyPath, map[string]any{"rules": blocked}, f.admin, http.StatusOK)
	requireRefused(t, f.authorizeAs(t, "policy-user", toServer), "access_denied")

	// デフォルトを締めても、緩い規則を持つ Agent にはその規則だけが効く。
	f.request(t, http.MethodPut, policyPath, map[string]any{"rules": open}, f.admin, http.StatusOK)
	f.request(t, http.MethodPut, "/api/admin/v1/default-sign-in-policy", map[string]any{"rules": blocked}, f.admin, http.StatusOK)
	if got := f.authorizeAs(t, "policy-user", toServer); got.Get("code") == "" {
		t.Fatalf("agent override=%v", got)
	}
	saved := f.request(t, http.MethodGet, policyPath, nil, f.admin, http.StatusOK)
	effective, _ := saved["effective_rules"].([]any)
	if len(effective) != 1 || effective[0].(map[string]any)["rule_id"] != "password" {
		t.Fatalf("policy=%v", saved)
	}

	// 利用者のリスクも、アプリケーションの規則と同じく現在の水準で評価する。
	userRisk := []map[string]any{{
		"rule_id": "user-risk", "name": "risky user", "enabled": true, "required_authn": map[string]any{"strength": "password"},
		"condition": map[string]any{"min_user_risk": "low"}, "block_access": true,
	}}
	f.request(t, http.MethodPut, policyPath, map[string]any{"rules": userRisk}, f.admin, http.StatusOK)
	if got := f.authorizeAs(t, "policy-user", toServer); got.Get("code") == "" {
		t.Fatalf("user without a risk=%v", got)
	}

	// 規則を消すとテナントのデフォルトへ戻る。
	f.request(t, http.MethodPut, policyPath, map[string]any{"rules": []any{}}, f.admin, http.StatusOK)
	requireRefused(t, f.authorizeAs(t, "policy-user", toServer), "access_denied")

	missing := "/api/admin/v1/agents/00000000-0000-4000-8000-000000000000/sign-in-policy"
	f.request(t, http.MethodPut, missing, map[string]any{"rules": open}, f.admin, http.StatusNotFound)
}
