package server_http_test

import (
	"net/http"
	"net/url"
	"testing"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

// 管理者がアプリケーションを止めるか割り当てを外すと、発行済みのトークンが使用の時点で止まり、
// 戻すと同じトークンがまた通ることを、製品と同じ組み立てを通して確かめる。リソースサーバーの
// 評価は、ゲートウェイが呼び出しごとに通る判定と同じ入口である。
//
//spec:covers REQ-OAUTH2-116, REQ-APPLICATION-022: 割り当ての解除とアプリケーションの無効化で、発行済みのトークンのイントロスペクション、評価、リフレッシュが止まり、戻すと同じトークンが通る
func TestApplicationUseStopsIssuedTokens(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl())
	userID := f.user(t, "app-user")
	const scope = "read offline_access"
	created := f.request(t, http.MethodPost, "/api/admin/v1/applications", map[string]any{
		"name": "MCP client", "type": "oidc", "redirect_uris": []string{setupRedirect}, "scope": scope,
	}, f.admin, http.StatusCreated)
	appID := setupString(t, created["application"].(map[string]any), "id")
	clientID, secret := setupString(t, created, "client_id"), setupString(t, created, "client_secret")
	f.request(t, http.MethodPatch, "/api/admin/v1/applications/"+appID+"/oidc", map[string]any{
		"grant_types": []string{"authorization_code", "refresh_token"},
	}, f.admin, http.StatusNoContent)
	assign := func(t *testing.T) {
		t.Helper()
		f.request(t, http.MethodPost, "/api/admin/v1/applications/"+appID+"/assignments", map[string]any{
			"subject_type": "user", "subject_id": userID,
		}, f.admin, http.StatusCreated)
	}
	assign(t)
	gatewayClient, evaluatorKey := f.keyClient(t, "read", "client_credentials")
	f.resource(t, gatewayClient)
	f.relation(t, "writes", "user", userID)

	code, _ := f.login(t, "app-user", clientID, scope, map[string]string{"resource": setupResource})
	issued := deviceForm(t, f, clientID, secret, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {setupRedirect},
		"code_verifier": {setupVerifier}, "resource": {setupResource},
	}, http.StatusOK)
	access, refresh := setupString(t, issued, "access_token"), setupString(t, issued, "refresh_token")

	usable := func(t *testing.T, want bool) {
		t.Helper()
		for _, token := range []string{access, refresh} {
			if got := f.s.Introspect(t, "default", token)["active"]; got != want {
				t.Fatalf("introspection active=%v, want %v", got, want)
			}
		}
		approval := f.signedForm(t, evaluatorKey, gatewayClient, "/resource-access/approval", url.Values{
			"token": {access}, "resource": {setupResource}, "resource_type": {"idmagic_mcp_operation"}, "relation": {"invoke"},
			"resource_id": {"read_document"}, "required_scopes": {"read"}, "operation_key": {"application-use"}, "approval_start": {"true"},
		}, http.StatusOK)
		if want {
			requireReason(t, approval, "approval_pending")
		} else {
			requireReason(t, approval, "token_rejected")
		}
	}
	refreshFails := func(t *testing.T) {
		t.Helper()
		refused := deviceForm(t, f, clientID, secret, "/token", url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {refresh},
		}, http.StatusBadRequest)
		if refused["error"] != "invalid_grant" || refused["access_token"] != nil {
			t.Fatalf("refresh of a withdrawn user=%v, want invalid_grant", refused)
		}
	}

	usable(t, true)

	f.request(t, http.MethodDelete, "/api/admin/v1/applications/"+appID+"/assignments/user/"+userID, nil, f.admin, http.StatusNoContent)
	usable(t, false)
	refreshFails(t)
	assign(t)
	usable(t, true)

	ctx := f.s.RealmContext(t, "default")
	app, err := f.s.Applications.FindByID(ctx, f.s.TenantID(t, "default"), appID)
	if err != nil || app == nil {
		t.Fatalf("application=%v err=%v", app, err)
	}
	testapps.SetStatus(t, f.s.Applications, app.TenantID, app.ID, appdomain.ApplicationDisabled)
	usable(t, false)
	refreshFails(t)
	testapps.SetStatus(t, f.s.Applications, app.TenantID, app.ID, appdomain.ApplicationActive)
	usable(t, true)

	// 拒否したリフレッシュはトークンを失効させていないので、戻した後に同じトークンでローテーションできる。
	rotated := deviceForm(t, f, clientID, secret, "/token", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refresh},
	}, http.StatusOK)
	setupString(t, rotated, "access_token")
}
