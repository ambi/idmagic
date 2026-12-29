package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

type deviceFixture struct {
	e           *echo.Echo
	clientRepo  oauthports.OAuth2ClientRepository
	deviceStore oauthports.DeviceCodeStore
	authn       *fakeAuthnResolver
	userCode    string
	deviceCode  string
}

func tenantContext(id string) context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{
		ID: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: clock.Now(),
	}, "https://idp.example/realms/"+id, "/realms/"+id)
}

func newDeviceServer(t *testing.T, options ...func(*serverDeps)) deviceFixture {
	t.Helper()
	deps := newServerDeps(t, "http://test")
	seedUsers(t, deps.UserRepo, activeUser(pgstore.ID("user-1"), "alice"))
	seedClients(t, deps.OAuth2.ClientRepo, testing_client.Public(
		"device-client", testing_client.Grants(spec.GrantDeviceCode), testing_client.Scope("openid profile"),
	))
	authn := &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{UserID: pgstore.ID("user-1")}}
	deps.AuthnResolver = authn
	for _, option := range options {
		option(&deps)
	}
	return deviceFixture{e: newOAuth2Echo(deps), clientRepo: deps.OAuth2.ClientRepo, deviceStore: deps.OAuth2.DeviceCodeStore, authn: authn}
}

//verify:operation DeviceAuthorization: device code、期限、verification URI の JSON 応答と承認および client 認証、CSRF の拒否
//verify:operation SubmitBrowserDevice: device code、期限、verification URI の JSON 応答と承認および client 認証、CSRF の拒否
func TestDeviceAuthorizationAPI(t *testing.T) {
	fix := newDeviceServer(t)
	ctx := tenantContext(tenancydomain.DefaultTenantID)

	// 1. handleDeviceAuthorization (POST /device_authorization)
	t.Run("DeviceAuthorization_Succeeds", func(t *testing.T) {
		form := url.Values{
			"client_id": {"device-client"},
			"scope":     {"openid"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/device_authorization", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d. body: %s", rec.Code, rec.Body.String())
		}

		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		userCode, _ := body["user_code"].(string)
		deviceCode, _ := body["device_code"].(string)

		if userCode == "" || deviceCode == "" {
			t.Fatalf("expected non-empty codes, got user_code=%q device_code=%q", userCode, deviceCode)
		}

		fix.userCode = userCode
		fix.deviceCode = deviceCode
		response := oauthContractJSON(t, rec, http.StatusOK)
		if response["verification_uri"] != "http://test/realms/default/device" || response["interval"] != float64(5) {
			t.Fatalf("device authorization=%v", response)
		}
		complete, ok := response["verification_uri_complete"].(string)
		uri, err := url.Parse(complete)
		if !ok || err != nil || uri.Query().Get("user_code") != userCode {
			t.Fatalf("verification_uri_complete=%v err=%v", response, err)
		}
		if expiry, ok := response["expires_in"].(float64); !ok || expiry <= 0 {
			t.Fatalf("expires_in=%v", response)
		}
	})

	t.Run("DeviceAuthorization_InvalidClient", func(t *testing.T) {
		form := url.Values{
			"client_id": {"client-none"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/device_authorization", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rec.Code)
		}
		oauthContractError(t, rec, http.StatusUnauthorized, "invalid_client")
	})

	// 2. handleDeviceContext (GET /api/auth/device)
	t.Run("DeviceContext_Succeeds", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/realms/default/api/auth/device?user_code="+fix.userCode, http.NoBody)
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}

		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["user_code"] != fix.userCode {
			t.Errorf("expected user_code %q, got %v", fix.userCode, body["user_code"])
		}
		if body["csrf_token"] == "" {
			t.Error("expected CSRF token")
		}
	})

	// 3. handleDeviceAPI (POST /api/auth/device)
	t.Run("DeviceAPI_Approve", func(t *testing.T) {
		payload := `{"user_code":"` + fix.userCode + `","action":"approve"}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/device", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://test")
		req.Header.Set("X-Csrf-Token", "csrf-val")
		req.Header.Set("Cookie", "idmagic_csrf=csrf-val")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d. body: %s", rec.Code, rec.Body.String())
		}

		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["next"] != "/status?state=approved" {
			t.Errorf("expected next redirect, got %v", body["next"])
		}
		oauthContractJSON(t, rec, http.StatusOK)

		// 承認されていることを保存先で確認
		stored, _ := fix.deviceStore.FindByUserCode(ctx, oauthdomain.NormalizeUserCode(fix.userCode))
		if stored.State != spec.DeviceFlowApproved {
			t.Errorf("expected state DeviceFlowApproved, got %v", stored.State)
		}

		//spec:covers REQ-OAUTH2-027: 承認後の device_code を正式な token endpoint で交換し、最終成果の資格情報を得る。
		tokenForm := url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {fix.deviceCode},
			"client_id":   {"device-client"},
		}
		tokenReq := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(tokenForm.Encode()))
		tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokenRec := httptest.NewRecorder()
		fix.e.ServeHTTP(tokenRec, tokenReq)
		if tokenRec.Code != http.StatusOK {
			t.Fatalf("approved device_code exchange status=%d body=%s", tokenRec.Code, tokenRec.Body.String())
		}
		var tokenBody map[string]any
		if err := json.Unmarshal(tokenRec.Body.Bytes(), &tokenBody); err != nil {
			t.Fatal(err)
		}
		if tokenBody["access_token"] == "" {
			t.Fatalf("approved device_code exchange returned no access token: %s", tokenRec.Body.String())
		}
	})

	t.Run("DeviceAPI_Deny", func(t *testing.T) {
		// 新しいコードをリクエスト
		form := url.Values{
			"client_id": {"device-client"},
			"scope":     {"openid"},
		}
		reqGen := httptest.NewRequest(http.MethodPost, "/realms/default/device_authorization", strings.NewReader(form.Encode()))
		reqGen.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recGen := httptest.NewRecorder()
		fix.e.ServeHTTP(recGen, reqGen)
		var bodyGen map[string]any
		_ = json.Unmarshal(recGen.Body.Bytes(), &bodyGen)
		newUserCode := bodyGen["user_code"].(string)

		payload := `{"user_code":"` + newUserCode + `","action":"deny"}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/device", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://test")
		req.Header.Set("X-Csrf-Token", "csrf-val")
		req.Header.Set("Cookie", "idmagic_csrf=csrf-val")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d. body: %s", rec.Code, rec.Body.String())
		}

		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["next"] != "/status?state=denied" {
			t.Errorf("expected next redirect, got %v", body["next"])
		}

		// 拒否された device_code を /token で交換すると access_denied が返る。
		// RFC 6749 §5.2 はトークンエンドポイントのエラー応答を 400 と定め、
		// invalid_client だけに 401 を許す。RFC 8628 §3.5 の access_denied も
		// これに従うので、403 で返る経路は存在しない。契約の Token が 403 を
		// 宣言していないことは、この実測に対応している。
		deniedDeviceCode := bodyGen["device_code"].(string)
		tokenForm := url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {deniedDeviceCode},
			"client_id":   {"device-client"},
		}
		tokenReq := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(tokenForm.Encode()))
		tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokenRec := httptest.NewRecorder()
		fix.e.ServeHTTP(tokenRec, tokenReq)

		if tokenRec.Code != http.StatusBadRequest {
			t.Fatalf("denied device_code exchange status=%d body=%s, want 400", tokenRec.Code, tokenRec.Body.String())
		}
		var tokenBody map[string]any
		if err := json.Unmarshal(tokenRec.Body.Bytes(), &tokenBody); err != nil {
			t.Fatalf("decode token error body: %v (body=%s)", err, tokenRec.Body.String())
		}
		if tokenBody["error"] != "access_denied" {
			t.Fatalf("token error=%v, want access_denied (body=%s)", tokenBody["error"], tokenRec.Body.String())
		}
		// 拒否が何も通していないこと。アクセストークンは 1 つも返っていない。
		if _, issued := tokenBody["access_token"]; issued {
			t.Fatalf("denied device_code exchange returned a token: %s", tokenRec.Body.String())
		}
	})

	t.Run("DeviceAPI_CSRFFail", func(t *testing.T) {
		payload := `{"user_code":"` + fix.userCode + `","action":"approve"}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/device", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://test")
		// X-Csrf-Token 不一致
		req.Header.Set("X-Csrf-Token", "csrf-val-wrong")
		req.Header.Set("Cookie", "idmagic_csrf=csrf-val")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("expected status 403, got %d", rec.Code)
		}
		oauthContractProblem(t, rec, http.StatusForbidden, "csrf_failed")
	})

	t.Run("DeviceAPI_Unauthorized", func(t *testing.T) {
		// authnResolverをnilを返すように設定
		fix.authn.ctx = nil

		payload := `{"user_code":"` + fix.userCode + `","action":"approve"}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/device", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://test")
		req.Header.Set("X-Csrf-Token", "csrf-val")
		req.Header.Set("Cookie", "idmagic_csrf=csrf-val")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rec.Code)
		}
	})
}
