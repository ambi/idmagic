package handlers_http_test

// RFC 8707 resource indicator を device_code グラントの /token エンドポイントへ
// 配線したことを確認する。usecases 層の詳細な振る舞いは
// device_flow_resource_indicator_test.go で検証済みのため、ここでは HTTP 層の
// 配線 (resource フォームパラメータ → usecase → レスポンス) のみを確認する。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/application"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	deviceusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/device/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

// newApprovedDeviceCodeServer は device_code grant で /token を叩ける状態
// (user_code 承認済み) までセットアップした完全な HTTP サーバーを返す。
func newApprovedDeviceCodeServer(t *testing.T, mcpResourceServerRepo oauthports.McpResourceServerRepository) (*echo.Echo, string) {
	t.Helper()
	deps := newServerDeps(t, "http://test")
	deps.RelationChecker = permittedRelations{}
	deps.OAuth2.McpResourceServerRepo = mcpResourceServerRepo
	seedUsers(t, deps.UserRepo, activeUser(pgstore.ID("user-1"), "alice"))
	seedClients(t, deps.OAuth2.ClientRepo, testing_client.Public(
		"device-client-2", testing_client.Grants(spec.GrantDeviceCode), testing_client.Scope("openid"),
	))
	clientRepo, deviceStore := deps.OAuth2.ClientRepo, deps.OAuth2.DeviceCodeStore

	// device_authorization + 承認 (usecase を直接呼び出し、HTTP フォームは token 交換だけに絞る)。
	authOut, err := deviceusecases.RequestDeviceAuthorization(testing_tenant.Default(t.Context()), deviceusecases.DeviceAuthorizationDeps{
		ClientRepo: clientRepo, DeviceCodeStore: deviceStore, BaseVerification: "http://test/device",
	}, deviceusecases.DeviceAuthorizationInput{ClientID: "device-client-2", Scope: "openid"}, clock.Now())
	if err != nil {
		t.Fatalf("RequestDeviceAuthorization: %v", err)
	}
	if _, err := deviceusecases.ApproveUserCode(testing_tenant.Default(t.Context()), deviceusecases.VerifyUserCodeDeps{DeviceCodeStore: deviceStore}, application.NewPostgresModule(pgstore.DB(t), application.ProtocolLinkers{
		OIDC: pgstore.LinkApplicationInTx, SAML: pgstore.LinkApplicationInTx, WsFed: pgstore.LinkApplicationInTx,
	}).Gate(nil, nil, nil, nil), deviceusecases.ApproveUserCodeInput{UserCode: authOut.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user-1")}}, clock.Now()); err != nil {
		t.Fatalf("ApproveUserCode: %v", err)
	}
	return newOAuth2Echo(deps), authOut.DeviceCode
}

//spec:covers RFC8707-ALL-PATHS: device_code の経路で、未登録の resource を invalid_target で拒否する。
func TestTokenDeviceCode_unregisteredResource_rejectedAsInvalidTarget(t *testing.T) {
	e, deviceCode := newApprovedDeviceCodeServer(t, pgstore.NewMcpResourceServerRepository(t))
	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {"device-client-2"},
		"device_code": {deviceCode},
		"resource":    {"https://mcp.example.com/unknown"},
	}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["error"] != "invalid_target" {
		t.Fatalf("expected invalid_target, got %v", resp["error"])
	}
	assertNoAccessToken(t, rec)
}

func TestTokenDeviceCode_registeredResource_boundAudience(t *testing.T) {
	repo := pgstore.NewMcpResourceServerRepository(t)
	seedMcpServers(t, repo, activeMcpServer("rs-1", "https://mcp.example.com/tools", "openid"))
	e, deviceCode := newApprovedDeviceCodeServer(t, repo)
	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {"device-client-2"},
		"device_code": {deviceCode},
		"resource":    {"https://mcp.example.com/tools"},
	}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	accessToken, _ := resp["access_token"].(string)
	if accessToken == "" {
		t.Fatal("expected access_token in response")
	}

	introForm := url.Values{"token": {accessToken}, "client_id": {"device-client-2"}}
	introReq := httptest.NewRequest(http.MethodPost, "/realms/default/introspect", strings.NewReader(introForm.Encode()))
	introReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	introRec := httptest.NewRecorder()
	e.ServeHTTP(introRec, introReq)
	var introResp map[string]any
	_ = json.Unmarshal(introRec.Body.Bytes(), &introResp)
	if !audienceContains(introResp["aud"], "https://mcp.example.com/tools") {
		t.Fatalf("expected aud bound to resource, got %v", introResp["aud"])
	}
}
