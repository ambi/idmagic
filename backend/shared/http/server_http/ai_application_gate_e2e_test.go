package server_http_test

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

// aiApplicationPath は、接続先が AI アプリとして許可したアプリケーションと、その接続先の割当を組み立てる。
type aiApplicationPath struct {
	*publicSetupPath
	appID, clientID, secret, serverID string
}

func newAIApplicationPath(t *testing.T) *aiApplicationPath {
	t.Helper()
	f := &aiApplicationPath{publicSetupPath: newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl(), stack.WithDeviceAuthorization())}
	created := f.request(t, http.MethodPost, "/api/admin/v1/applications", map[string]any{
		"name": "AI app", "type": "oidc", "redirect_uris": []string{setupRedirect}, "scope": "read offline_access",
	}, f.admin, http.StatusCreated)
	f.appID = setupString(t, created["application"].(map[string]any), "id")
	f.clientID, f.secret = setupString(t, created, "client_id"), setupString(t, created, "client_secret")
	f.request(t, http.MethodPatch, "/api/admin/v1/applications/"+f.appID+"/oidc", map[string]any{
		"grant_types": []string{"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code"},
	}, f.admin, http.StatusNoContent)
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	f.resource(t, gatewayClient)
	listed := f.request(t, http.MethodGet, "/api/admin/v1/mcp-resource-servers", nil, f.admin, http.StatusOK)
	servers, _ := listed["resource_servers"].([]any)
	if len(servers) != 1 {
		t.Fatalf("resource servers=%v", listed)
	}
	f.serverID = setupString(t, servers[0].(map[string]any), "id")
	return f
}

func (f *aiApplicationPath) allow(t *testing.T, ids []string, want int) map[string]any {
	t.Helper()
	return f.request(t, http.MethodPatch, "/api/admin/v1/mcp-resource-servers/"+f.serverID,
		map[string]any{"ai_application_ids": ids}, f.admin, want)
}

func (f *aiApplicationPath) assign(t *testing.T, operation, userID string) {
	t.Helper()
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{operation: []any{map[string]any{
		"resource_type": "idmagic_mcp_operation", "resource_id": f.serverID, "relation": "use_read", "subject_type": "user", "subject_id": userID,
	}}}, f.admin, http.StatusOK)
}

// authorize は、サインインと同意を通した認可の応答の redirect を返す。拒否なら同意の前か後に error を返す。
func (f *aiApplicationPath) authorize(t *testing.T, username string, extra map[string]string) url.Values {
	t.Helper()
	overrides := map[string]string{"client_id": f.clientID, "redirect_uri": setupRedirect, "scope": "read offline_access"}
	maps.Copy(overrides, extra)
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

// AI アプリとして許可したアプリケーションは、アプリケーションの割り当てを持たない利用者にも、
// 許可した接続先に割当があれば、その接続先へのトークンを出す。割当がない、resource がない、
// 許可していない接続先のどれでも出さない。
//
//spec:covers REQ-OAUTH2-121, REQ-OAUTH2-122, REQ-APPLICATION-011: 接続先が許可した AI アプリは、割当のある利用者にだけ、resource の接続先へのトークンを得る
func TestAIApplicationTokensFollowConnectionAssignment(t *testing.T) {
	t.Parallel()
	f := newAIApplicationPath(t)
	assigned := f.user(t, "ai-assigned")
	f.user(t, "ai-unassigned")

	refused := f.allow(t, []string{"00000000-0000-4000-8000-000000000000"}, http.StatusBadRequest)
	if refused["type"] != "urn:idmagic:error:invalid_resource_server" {
		t.Fatalf("unknown application=%v", refused)
	}
	allowed := f.allow(t, []string{f.appID}, http.StatusOK)
	if ids, _ := allowed["ai_application_ids"].([]any); !slices.Equal(ids, []any{f.appID}) {
		t.Fatalf("allowed=%v", allowed)
	}
	f.assign(t, "writes", assigned)

	if got := f.authorize(t, "ai-unassigned", map[string]string{"resource": setupResource}); got.Get("error") != "access_denied" || got.Get("code") != "" {
		t.Fatalf("unassigned user=%v", got)
	}
	if got := f.authorize(t, "ai-assigned", nil); got.Get("error") != "invalid_target" || got.Get("state") != "opaque-state" {
		t.Fatalf("missing resource=%v", got)
	}
	got := f.authorize(t, "ai-assigned", map[string]string{"resource": setupResource})
	if got.Get("code") == "" {
		t.Fatalf("assigned user=%v", got)
	}
	issued := deviceForm(t, f.publicSetupPath, f.clientID, f.secret, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {got.Get("code")}, "redirect_uri": {setupRedirect},
		"code_verifier": {setupVerifier}, "resource": {setupResource},
	}, http.StatusOK)
	access, refresh := setupString(t, issued, "access_token"), setupString(t, issued, "refresh_token")

	// 割当を外すと使用時に止まり、戻すと同じトークンが通る (REQ-OAUTH2-116)。
	usable := func(t *testing.T, want bool) {
		t.Helper()
		for _, token := range []string{access, refresh} {
			if active := f.s.Introspect(t, "default", token)["active"]; active != want {
				t.Fatalf("introspection active=%v, want %v", active, want)
			}
		}
	}
	usable(t, true)
	f.assign(t, "deletes", assigned)
	usable(t, false)
	refusedRefresh := deviceForm(t, f.publicSetupPath, f.clientID, f.secret, "/token", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refresh},
	}, http.StatusBadRequest)
	if refusedRefresh["error"] != "invalid_grant" {
		t.Fatalf("refresh without assignment=%v", refusedRefresh)
	}
	f.assign(t, "writes", assigned)
	usable(t, true)

	// 接続先が許可を外すと、アプリケーションは割り当ての関門へ戻り、割り当てのない利用者は使えない。
	f.allow(t, []string{}, http.StatusOK)
	usable(t, false)
}

// デバイスフローでは、承認でアプリケーションの割り当てを求めず、トークン要求の resource で接続先の割当を確かめる。
//
//spec:covers REQ-OAUTH2-122: AI アプリのデバイスコードは、トークン要求の resource の接続先に割当のある利用者にだけ交換できる
func TestAIApplicationDeviceFlowChecksResourceAtTokenRequest(t *testing.T) {
	t.Parallel()
	f := newAIApplicationPath(t)
	assigned := f.user(t, "ai-device-assigned")
	f.user(t, "ai-device-unassigned")
	f.allow(t, []string{f.appID}, http.StatusOK)
	f.assign(t, "writes", assigned)

	loginClient, _ := f.keyClient(t, "openid profile", "authorization_code")
	exchange := func(t *testing.T, username string, form url.Values, want int) map[string]any {
		t.Helper()
		_, cookie := f.login(t, username, loginClient, "openid profile")
		issued := deviceForm(t, f.publicSetupPath, f.clientID, f.secret, "/device_authorization", url.Values{"scope": {"read"}}, http.StatusOK)
		f.request(t, http.MethodPost, "/api/auth/device", map[string]any{"user_code": issued["user_code"], "action": "allow"}, cookie, http.StatusOK)
		form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
		form.Set("device_code", setupString(t, issued, "device_code"))
		return deviceForm(t, f.publicSetupPath, f.clientID, f.secret, "/token", form, want)
	}
	if got := exchange(t, "ai-device-unassigned", url.Values{"resource": {setupResource}}, http.StatusBadRequest); got["error"] != "access_denied" {
		t.Fatalf("unassigned user=%v", got)
	}
	if got := exchange(t, "ai-device-assigned", url.Values{}, http.StatusBadRequest); got["error"] != "invalid_target" {
		t.Fatalf("missing resource=%v", got)
	}
	setupString(t, exchange(t, "ai-device-assigned", url.Values{"resource": {setupResource}}, http.StatusOK), "access_token")
}
