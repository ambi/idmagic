package handlers_http_test

// 主要ユースケース追跡: REQ-OAUTH2-005、REQ-OAUTH2-006。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"

	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	"github.com/ambi/idmagic/backend/tenancy"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	"github.com/ambi/idmagic/backend/idmanagement"
	"github.com/ambi/idmagic/backend/oauth2"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"

	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type tokenFixture struct {
	e                     *echo.Echo
	clientRepo            *oauth2memory.OAuth2ClientRepository
	mcpResourceServerRepo *oauth2memory.McpResourceServerRepository
	// agentRepo / userRepo は Agent 主体のトークン発行経路 (Agent の状態と所有者の
	// オフボード判定) を持つ。空のままなら束縛された Agent が居ないだけなので、
	// Agent を持ち出さない既存のテストはこれまでどおり通る。
	agentRepo agentports.AgentRepository
	userRepo  userports.UserRepository
}

func newTokenServer(t *testing.T, options ...func(*serverDeps)) tokenFixture {
	t.Helper()
	clientRepo := oauth2memory.NewClientRepository()

	// confidential client
	secretHash := oauthdomain.HashClientSecret("secret-conf")
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID:                tenancydomain.DefaultTenantID,
		ClientID:                "client-conf",
		ClientSecretHash:        &secretHash,
		ClientType:              spec.ClientConfidential,
		RedirectURIs:            []string{"https://app.example/cb"},
		GrantTypes:              []spec.GrantType{spec.GrantClientCredentials, spec.GrantRefreshToken},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretPost,
		Scope:                   "openid profile",
		FapiProfile:             oauthdomain.FapiNone,
		CreatedAt:               time.Now().UTC(),
	})

	// public client
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID:                tenancydomain.DefaultTenantID,
		ClientID:                "client-pub",
		ClientType:              spec.ClientPublic,
		RedirectURIs:            []string{"https://app.example/cb"},
		GrantTypes:              []spec.GrantType{spec.GrantClientCredentials},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
		Scope:                   "openid profile",
		FapiProfile:             oauthdomain.FapiNone,
		CreatedAt:               time.Now().UTC(),
	})

	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)

	mcpResourceServerRepo := oauth2memory.NewMcpResourceServerRepository()
	agentRepo := idmanagement.NewMemoryModule().AgentRepo
	userRepo := idmanagement.NewMemoryModule().UserRepo

	e := echo.New()
	deps := serverDeps{
		Issuer:     "http://test",
		TenantRepo: tenancy.NewMemoryModule().TenantRepo,
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, RefreshStore: oauth2memory.NewRefreshTokenStore(), AccessTokenDenylist: oauth2memory.NewAccessTokenDenylist(),
			McpResourceServerRepo:      mcpResourceServerRepo,
			McpGatewayRepo:             oauth2memory.NewMcpGatewayRepository(),
			ClientAssertionReplayStore: oauth2memory.NewClientAssertionReplayStore(),
		},
		IdManagement:      idmanagement.Module{AgentRepo: agentRepo, UserRepo: userRepo},
		KeyStore:          keyStore,
		TokenIssuer:       tokenIssuer,
		TokenIntrospector: tokenIssuer,
		RelationChecker:   permittedRelations{},
	}
	_ = deps.TenantRepo.Save(context.Background(), &tenancydomain.Tenant{
		ID:     tenancydomain.DefaultTenantID,
		Realm:  tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	})
	for _, option := range options {
		option(&deps)
	}

	registerOAuth2Server(e, deps)

	return tokenFixture{
		e:                     e,
		clientRepo:            clientRepo,
		mcpResourceServerRepo: mcpResourceServerRepo,
		agentRepo:             agentRepo,
		userRepo:              userRepo,
	}
}

func assertNoAccessToken(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if strings.Contains(response.Body.String(), `"access_token"`) {
		t.Fatalf("refused token request returned an access token: %s", response.Body.String())
	}
}

func TestTokenAPI(t *testing.T) {
	fix := newTokenServer(t)

	t.Run("Token_GrantTypeEmpty", func(t *testing.T) {
		form := url.Values{
			"client_id":     {"client-conf"},
			"client_secret": {"secret-conf"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", rec.Code)
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "invalid_request" {
			t.Errorf("expected error invalid_request, got %v", resp["error"])
		}
		assertNoAccessToken(t, rec)
	})

	t.Run("Token_UnsupportedGrantType", func(t *testing.T) {
		form := url.Values{
			"client_id":     {"client-conf"},
			"client_secret": {"secret-conf"},
			"grant_type":    {"bad-grant"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", rec.Code)
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "unsupported_grant_type" {
			t.Errorf("expected error unsupported_grant_type, got %v", resp["error"])
		}
		assertNoAccessToken(t, rec)
	})

	t.Run("Token_UnauthorizedClient", func(t *testing.T) {
		form := url.Values{
			"client_id":     {"client-conf"},
			"client_secret": {"secret-conf"},
			"grant_type":    {"authorization_code"}, // 宣言されていない
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", rec.Code)
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "unauthorized_client" {
			t.Errorf("expected error unauthorized_client, got %v", resp["error"])
		}
		assertNoAccessToken(t, rec)
	})

	t.Run("Token_ClientCredentials_Succeeds", func(t *testing.T) {
		form := url.Values{
			"client_id":     {"client-conf"},
			"client_secret": {"secret-conf"},
			"grant_type":    {"client_credentials"},
			"scope":         {"openid"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d. body: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["access_token"] == nil {
			t.Error("expected access_token in response")
		}
		if resp["token_type"] != "Bearer" {
			t.Errorf("expected token_type Bearer, got %v", resp["token_type"])
		}
	})

	t.Run("Token_ClientCredentials_PublicClientForbidden", func(t *testing.T) {
		form := url.Values{
			"client_id":  {"client-pub"},
			"grant_type": {"client_credentials"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", rec.Code)
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "unauthorized_client" {
			t.Errorf("expected error unauthorized_client, got %v", resp["error"])
		}
		assertNoAccessToken(t, rec)
	})

	t.Run("Token_ClientCredentials_InvalidScope", func(t *testing.T) {
		form := url.Values{
			"client_id":     {"client-conf"},
			"client_secret": {"secret-conf"},
			"grant_type":    {"client_credentials"},
			"scope":         {"openid invalid-scope"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", rec.Code)
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "invalid_scope" {
			t.Errorf("expected error invalid_scope, got %v", resp["error"])
		}
		assertNoAccessToken(t, rec)
	})

	t.Run("Token_ClientCredentials_RejectsAccountScopeWithoutUser", func(t *testing.T) {
		form := url.Values{"client_id": {"client-conf"}, "client_secret": {"secret-conf"}, "grant_type": {"client_credentials"}, "scope": {"account:read"}}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		fix.e.ServeHTTP(rec, req)
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if rec.Code != http.StatusBadRequest || resp["error"] != "invalid_scope" {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		assertNoAccessToken(t, rec)
	})

	t.Run("Revoke_Succeeds", func(t *testing.T) {
		form := url.Values{
			"client_id":     {"client-conf"},
			"client_secret": {"secret-conf"},
			"token":         {"dummy-token"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/revoke", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rec.Code)
		}
	})

	t.Run("Revoke_BuiltinManagedPublicClientUnknownTokenIsNoop", func(t *testing.T) {
		form := url.Values{"client_id": {"idmagic-api-token"}, "token": {"unknown-token"}, "token_type_hint": {"access_token"}}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/revoke", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		fix.e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	// 組み込みの公開クライアントの例外は、資格情報を提示しない要求だけに当てる。
	// 資格情報を伴う要求と client_id を欠く要求は、一般のクライアント認証で拒否する。
	revokeWithoutAuthentication := []struct {
		name          string
		form          url.Values
		authorization string
	}{
		{name: "BuiltinClientIDWithSecret", form: url.Values{"client_id": {"idmagic-api-token"}, "client_secret": {"guess"}, "token": {"unknown-token"}}},
		{name: "BuiltinClientIDWithAuthorizationHeader", form: url.Values{"client_id": {"idmagic-api-token"}, "token": {"unknown-token"}}, authorization: "Basic aWRtYWdpYy1hcGktdG9rZW46Z3Vlc3M="},
		{name: "MissingClientID", form: url.Values{"token": {"unknown-token"}}},
	}
	for _, tc := range revokeWithoutAuthentication {
		t.Run("Revoke_"+tc.name+"_RequiresClientAuthentication", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/realms/default/revoke", strings.NewReader(tc.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tc.authorization != "" {
				req.Header.Set("Authorization", tc.authorization)
			}
			rec := httptest.NewRecorder()
			fix.e.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "invalid_client") {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
