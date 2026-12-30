package server_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	unboundRedirect = "http://localhost/callback"
	unboundResource = "https://wiki.example/mcp"
	unboundScope    = "read offline_access"
)

// bindClientToApplication は、クライアントを有効なアプリケーションに関連付け、利用者に割り当てる。
func bindClientToApplication(t *testing.T, s *stack.Stack, tenantID, clientID, userID string) *appdomain.Application {
	t.Helper()
	now := pgtest.Now()
	app := &appdomain.Application{
		TenantID: tenantID, ID: rows.ID("app-" + clientID), Name: "Reviewed client",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: clientID},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.Applications.Create(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplicationAssignments.Replace(t.Context(), &appdomain.ApplicationAssignment{
		TenantID: tenantID, ApplicationID: app.ID,
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: userID, Visibility: appdomain.AssignmentVisible, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return app
}

// unboundClientPath は、認証のない動的登録で作った公開クライアントと、割当を持つユーザーを組み立てる。
type unboundClientPath struct {
	*publicAgentPath
	member string
}

func newUnboundClientPath(t *testing.T) *unboundClientPath {
	t.Helper()
	f := &unboundClientPath{publicAgentPath: &publicAgentPath{
		publicSetupPath: newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl(), stack.WithDeviceAuthorization()),
		resource:        unboundResource,
	}}
	f.clientID = setupString(t, f.request(t, http.MethodPost, "/register", map[string]any{
		"client_name": "Unreviewed client", "client_type": "public", "redirect_uris": []string{unboundRedirect},
		"grant_types":    []string{"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": "none", "scope": "openid offline_access",
	}, nil, http.StatusCreated), "client_id")
	f.mcpServerID = setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Wiki", "resource": unboundResource, "scopes": []string{"read"}, "dpop_bound_access_tokens_required": false,
	}, f.admin, http.StatusCreated), "id")
	f.member = f.user(t, "member")
	f.relation(t, "writes", "user", f.member)
	return f
}

func (f *unboundClientPath) authorizeResource(t *testing.T) url.Values {
	t.Helper()
	return authorizeWithConsent(t, f.publicSetupPath, "member", map[string]string{
		"client_id": f.clientID, "redirect_uri": unboundRedirect, "scope": unboundScope, "resource": unboundResource,
	})
}

func (f *unboundClientPath) authorizedCode(t *testing.T) string {
	t.Helper()
	got := f.authorizeResource(t)
	if got.Get("code") == "" {
		t.Fatalf("authorization=%v", got)
	}
	return got.Get("code")
}

// form は、クライアント認証のない公開クライアントとして path へ要求を送る。
func (f *unboundClientPath) form(t *testing.T, path string, form url.Values, want int) map[string]any {
	t.Helper()
	form.Set("client_id", f.clientID)
	request := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default"+path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	result := map[string]any{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || recorder.Code != want {
		t.Fatalf("%s status=%d body=%s, want %d", path, recorder.Code, recorder.Body, want)
	}
	return result
}

func (f *unboundClientPath) codeForm(code string) url.Values {
	return url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {unboundRedirect},
		"code_verifier": {setupVerifier}, "resource": {unboundResource},
	}
}

// rejections は、結び付きがないことを理由に残した監査の件数を返す。
func (f *unboundClientPath) rejections() int {
	count := 0
	for _, event := range f.s.Events.All() {
		if rejected, ok := event.(*oauthdomain.ResourceAudienceRejected); ok && rejected.ClientID == f.clientID && rejected.Reason == "client_not_bound" {
			count++
		}
	}
	return count
}

func (f *unboundClientPath) requireError(t *testing.T, form url.Values, want string) {
	t.Helper()
	if body := f.token(t, form, http.StatusBadRequest); body["error"] != want {
		t.Fatalf("%s=%v, want %s", form.Get("grant_type"), body, want)
	}
}

// 登録しただけのクライアントは、割当を持つユーザーがサインインしても、MCP サーバー宛てのトークンを得られない。
//
//spec:covers REQ-OAUTH2-147: 結び付かないクライアントの認可とデバイスコードの交換を拒否し、理由を監査に残し、MCP サーバーを指さない要求は通す
func TestUnboundClientGetsNoTokenForAnMCPServer(t *testing.T) {
	t.Parallel()
	f := newUnboundClientPath(t)

	requireRefused(t, f.authorizeResource(t), "access_denied")
	if f.rejections() != 1 {
		t.Fatalf("rejections=%d, want 1", f.rejections())
	}

	plain := authorizeWithConsent(t, f.publicSetupPath, "member", map[string]string{
		"client_id": f.clientID, "redirect_uri": unboundRedirect, "scope": "openid",
	})
	if plain.Get("code") == "" {
		t.Fatalf("authorization without a resource=%v", plain)
	}
	f.requireError(t, f.codeForm(plain.Get("code")), "invalid_target")

	loginClient, _ := f.keyClient(t, "openid profile", "authorization_code")
	_, cookie := f.login(t, "member", loginClient, "openid profile")
	device := f.form(t, "/device_authorization", url.Values{"scope": {"read"}}, http.StatusOK)
	f.request(t, http.MethodPost, "/api/auth/device", map[string]any{"user_code": device["user_code"], "action": "allow"},
		cookie, http.StatusOK)
	exchange := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {setupString(t, device, "device_code")}, "resource": {unboundResource},
	}
	f.requireError(t, exchange, "invalid_target")
	if f.rejections() != 2 {
		t.Fatalf("rejections=%d, want 2", f.rejections())
	}
}

// 結び付きを外すと、その前に得た認可コード、アクセストークン、リフレッシュトークンも使えない。結び付け直すと、
// 拒否で消費しなかったものが使える。
//
//spec:covers REQ-OAUTH2-147, REQ-OAUTH2-116: 結び付きを発行、更新、使用のたびに確かめ、拒否では認可コードとリフレッシュトークンを消費しない
func TestUnbindingAClientStopsItsMCPTokens(t *testing.T) {
	t.Parallel()
	f := newUnboundClientPath(t)
	app := bindClientToApplication(t, f.s, tenancydomain.DefaultTenantID, f.clientID, f.member)
	setBound := func(bound bool) {
		t.Helper()
		var applicationID any
		if bound {
			applicationID = app.ID
		}
		// クライアントと発行済みの状態を残し、関連付けだけを付け外しする。
		result, err := f.s.DB.Exec(t.Context(),
			"UPDATE oauth2_clients SET application_id = $1 WHERE tenant_id = $2 AND client_id = $3",
			applicationID, app.TenantID, f.clientID,
		)
		if err != nil || result.RowsAffected() != 1 {
			t.Fatalf("set application binding: rows=%d error=%v", result.RowsAffected(), err)
		}
	}
	issued := f.token(t, f.codeForm(f.authorizedCode(t)), http.StatusOK)
	access := setupString(t, issued, "access_token")
	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {setupString(t, issued, "refresh_token")}}
	requireActive := func(want bool) {
		t.Helper()
		for _, token := range []string{access, refresh.Get("refresh_token")} {
			if got, _ := f.s.Introspect(t, "default", token)["active"].(bool); got != want {
				t.Fatalf("active=%v, want %v", got, want)
			}
		}
	}
	requireActive(true)
	pending := f.codeForm(f.authorizedCode(t))

	setBound(false)
	requireActive(false)
	f.requireError(t, refresh, "invalid_grant")
	f.requireError(t, pending, "invalid_target")
	if f.rejections() != 1 {
		t.Fatalf("rejections=%d, want 1", f.rejections())
	}

	setBound(true)
	requireActive(true)
	f.token(t, pending, http.StatusOK)
	f.token(t, refresh, http.StatusOK)
}
