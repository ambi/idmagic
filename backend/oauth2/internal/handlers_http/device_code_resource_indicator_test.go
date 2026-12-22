package handlers_http_test

// RFC 8707 resource indicator を device_code グラントの /token エンドポイントへ
// 配線したことを確認する。usecases 層の詳細な振る舞いは
// device_flow_resource_indicator_test.go で検証済みのため、ここでは HTTP 層の
// 配線 (resource フォームパラメータ → usecase → レスポンス) のみを確認する。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/application"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	"github.com/ambi/idmagic/backend/idmanagement"

	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"

	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	deviceusecases "github.com/ambi/idmagic/backend/oauth2/internal/device/usecases"

	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"

	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

// newApprovedDeviceCodeServer は device_code grant で /token を叩ける状態
// (user_code 承認済み) までセットアップした完全な HTTP サーバーを返す。
func newApprovedDeviceCodeServer(t *testing.T, mcpResourceServerRepo *oauth2memory.McpResourceServerRepository) (*echo.Echo, string) {
	t.Helper()
	clientRepo := oauth2memory.NewClientRepository()
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "device-client-2",
		ClientType:              spec.ClientPublic,
		GrantTypes:              []spec.GrantType{spec.GrantDeviceCode},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
		Scope:                   "openid",
		FapiProfile:             oauthdomain.FapiNone,
		CreatedAt:               time.Now().UTC(),
	})
	userRepo := idmanagement.NewMemoryModule().UserRepo
	_ = userRepo.Save(context.Background(), &userdomain.User{
		ID: "user-1", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "alice",
		PasswordHash: "hash", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	deviceStore := oauth2memory.NewDeviceCodeStore()
	refreshStore := oauth2memory.NewRefreshTokenStore()

	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)

	e := echo.New()
	tenantRepo := tenancy.NewMemoryModule().TenantRepo
	deps := httpadapter.Deps{
		Issuer: "http://test", TenantRepo: tenantRepo,
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, DeviceCodeStore: deviceStore, RefreshStore: refreshStore,
			McpResourceServerRepo: mcpResourceServerRepo,
			McpGatewayRepo:        oauth2memory.NewMcpGatewayRepository(),
		},
		UserRepo: userRepo, KeyStore: keyStore, TokenIssuer: tokenIssuer, TokenIntrospector: tokenIssuer,
	}
	if err := tenantRepo.Save(testing_tenant.Default(t.Context()), &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	httpadapter.Register(e, deps)

	// device_authorization + 承認 (usecase を直接呼び出し、HTTP フォームは token 交換だけに絞る)。
	authOut, err := deviceusecases.RequestDeviceAuthorization(testing_tenant.Default(t.Context()), deviceusecases.DeviceAuthorizationDeps{
		ClientRepo: clientRepo, DeviceCodeStore: deviceStore, BaseVerification: "http://test/device",
	}, deviceusecases.DeviceAuthorizationInput{ClientID: "device-client-2", Scope: "openid"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("RequestDeviceAuthorization: %v", err)
	}
	if _, err := deviceusecases.ApproveUserCode(testing_tenant.Default(t.Context()), deviceusecases.VerifyUserCodeDeps{DeviceCodeStore: deviceStore}, application.NewMemoryModule().Gate(nil, nil, nil), deviceusecases.ApproveUserCodeInput{UserCode: authOut.UserCode, Authn: &authdomain.AuthenticationContext{UserID: "user-1"}}, time.Now().UTC()); err != nil {
		t.Fatalf("ApproveUserCode: %v", err)
	}
	return e, authOut.DeviceCode
}

//spec:covers RFC8707-ALL-PATHS: device_code の経路で、未登録の resource を invalid_target で拒否する。
func TestTokenDeviceCode_unregisteredResource_rejectedAsInvalidTarget(t *testing.T) {
	e, deviceCode := newApprovedDeviceCodeServer(t, oauth2memory.NewMcpResourceServerRepository())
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
	repo := oauth2memory.NewMcpResourceServerRepository()
	repo.Seed(&oauthdomain.McpResourceServer{
		DPoPRequired: new(false), ID: "rs-1", Resource: "https://mcp.example.com/tools",
		Name: "Tools", Scopes: []string{"openid"}, State: oauthdomain.McpResourceServerActive,
	})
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
