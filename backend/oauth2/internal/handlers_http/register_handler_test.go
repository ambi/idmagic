package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/tenancy"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type registerFixture struct {
	e          *echo.Echo
	clientRepo *oauth2memory.OAuth2ClientRepository
	quotaRepo  tenantports.QuotaRepository
	events     *[]spec.DomainEvent
}

//spec:covers REQ-OAUTH2-105, RFC6749-REDIRECT-URI-FRAGMENT, RFC6749-REDIRECT-URI-QUERY: フラグメント付きの登録を保存、計上、イベントの発行前に拒否し、クエリと %23 を保持する。
//verify:operation RegisterClient: フラグメント付き URI の 400 invalid_client_metadata と正しい URI の 201
func TestRegisterClientRedirectURIFragments(t *testing.T) {
	for _, tc := range []struct {
		name       string
		redirect   string
		wantStatus int
	}{
		{name: "fragment", redirect: "https://app.example/cb?x=1#section", wantStatus: http.StatusBadRequest},
		{name: "empty_fragment", redirect: "https://app.example/cb#", wantStatus: http.StatusBadRequest},
		{name: "encoded_number_sign", redirect: "https://app.example/cb%23path?x=%23query&y=1", wantStatus: http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fix := newRegisterServer()
			tenantID := tenancydomain.DefaultTenantID
			redirectURIs := []string{"https://app.example/another", tc.redirect}
			payload, err := json.Marshal(map[string][]string{"redirect_uris": redirectURIs})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(string(payload)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			fix.e.ServeHTTP(rec, req)

			body := oauthContractJSON(t, rec, tc.wantStatus)
			clients, err := fix.clientRepo.FindAll(t.Context(), tenantID)
			if err != nil {
				t.Fatal(err)
			}
			usage, err := fix.quotaRepo.GetUsage(t.Context(), tenantID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantStatus == http.StatusBadRequest {
				if body["error"] != "invalid_client_metadata" || len(clients) != 0 || usage.OAuth2Clients != 0 || len(*fix.events) != 0 {
					t.Fatalf("rejected registration: body=%v clients=%v usage=%d events=%v", body, clients, usage.OAuth2Clients, *fix.events)
				}
				return
			}
			var response struct {
				RedirectURIs []string `json:"redirect_uris"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(response.RedirectURIs, redirectURIs) || len(clients) != 1 ||
				!slices.Equal(clients[0].RedirectURIs, redirectURIs) || usage.OAuth2Clients != 1 {
				t.Fatalf("accepted registration: body=%v clients=%v usage=%d", body, clients, usage.OAuth2Clients)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-104: 不適合な方式の登録を 400 invalid_client_metadata で拒否し、保存と登録イベントを残さず、FAPI の PS256 は受け入れること。
//verify:operation RegisterClient: 未対応方式と FAPI の不適合な方式の 400 JSON エラー、PS256 の 201 と保存した方式
func TestRegisterClientRejectsIncompatibleIDTokenAlgorithms(t *testing.T) {
	for _, tc := range []struct {
		name, alg, profile string
		omit, accept       bool
	}{
		{name: "empty"},
		{name: "unsigned", alg: "none"},
		{name: "symmetric", alg: "HS256"},
		{name: "unsupported-ec", alg: "ES256"},
		{name: "case-sensitive", alg: "rs256"},
		{name: "fapi-default", profile: "fapi_2_security_profile", omit: true},
		{name: "fapi-rs256", alg: "RS256", profile: "fapi_2_security_profile"},
		{name: "fapi-ps256", alg: "PS256", profile: "fapi_2_security_profile", accept: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fix := newRegisterServer()
			metadata := map[string]any{
				"redirect_uris":              []string{"https://app.example/cb"},
				"token_endpoint_auth_method": "tls_client_auth", "tls_client_auth_subject_dn": "CN=rp",
			}
			if !tc.omit {
				metadata["id_token_signed_response_alg"] = tc.alg
			}
			if tc.profile != "" {
				metadata["fapi_profile"] = tc.profile
			}
			raw, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(string(raw)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			fix.e.ServeHTTP(rec, req)
			clients, err := fix.clientRepo.ListPage(t.Context(), tenancydomain.DefaultTenantID, "", 10)
			if err != nil {
				t.Fatal(err)
			}
			if tc.accept {
				body := oauthContractJSON(t, rec, http.StatusCreated)
				if body["id_token_signed_response_alg"] != "PS256" || len(clients) != 1 || clients[0].IDTokenSignedResponseAlg != "PS256" {
					t.Fatalf("accepted FAPI metadata: body=%v clients=%v", body, clients)
				}
				return
			}
			body := oauthContractJSON(t, rec, http.StatusBadRequest)
			if body["error"] != "invalid_client_metadata" || len(clients) != 0 || len(*fix.events) != 0 {
				t.Fatalf("rejected registration: body=%v clients=%v events=%v", body, clients, *fix.events)
			}
		})
	}
}

func newRegisterServer() registerFixture {
	clientRepo := oauth2memory.NewClientRepository()
	tenantModule := tenancy.NewMemoryModule()
	events := &[]spec.DomainEvent{}
	e := echo.New()
	deps := serverDeps{
		Issuer:     "http://test",
		TenantRepo: tenantModule.TenantRepo,
		Tenancy:    tenantModule,
		Emit:       func(event spec.DomainEvent) { *events = append(*events, event) },
		OAuth2:     oauth2.Module{ClientRepo: clientRepo},
	}
	_ = deps.TenantRepo.Save(context.Background(), &tenancydomain.Tenant{
		ID:     tenancydomain.DefaultTenantID,
		Realm:  tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	})

	registerOAuth2Server(e, deps)

	return registerFixture{
		e:          e,
		clientRepo: clientRepo,
		quotaRepo:  tenantModule.QuotaRepo,
		events:     events,
	}
}

//spec:covers EX-OAUTH2-016-01: 動的クライアント登録は client_id を採番して client_secret と一緒に一度だけ返し、ClientRegistered を発行する。
//verify:operation RegisterClient: 201 の client ID、secret、認証方式の JSON 応答と不正な要求の 400
func TestRegisterClientAPI(t *testing.T) {
	fix := newRegisterServer()

	t.Run("Register_Succeeds", func(t *testing.T) {
		payload := `{
			"client_name": "Dynamic Client",
			"client_type": "confidential",
			"redirect_uris": ["https://app.example/cb"],
			"token_endpoint_auth_method": "client_secret_post",
			"grant_types": ["authorization_code"],
			"response_types": ["code"],
			"scope": "openid email"
		}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201, got %d. body: %s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)

		if resp["client_id"] == nil || resp["client_secret"] == nil {
			t.Errorf("expected client_id and client_secret, got %+v", resp)
		}
		if resp["client_type"] != "confidential" {
			t.Errorf("expected client_type confidential, got %v", resp["client_type"])
		}
		body := oauthContractJSON(t, rec, http.StatusCreated)
		if body["token_endpoint_auth_method"] != "client_secret_post" || body["scope"] != "openid email" {
			t.Fatalf("registered metadata=%v", body)
		}
		for _, key := range []string{"client_id", "client_secret"} {
			if value, ok := body[key].(string); !ok || value == "" {
				t.Fatalf("%s=%v", key, body)
			}
		}
		// 採番した client_id は保存層にも存在する。応答だけを読むと、値を作って
		// 返しただけで登録していない実装を通してしまう。
		clientID, _ := resp["client_id"].(string)
		stored, err := fix.clientRepo.FindByID(
			context.Background(), tenancydomain.DefaultTenantID, clientID)
		if err != nil || stored == nil {
			t.Fatalf("採番した client_id が保存されていない: stored=%v err=%v", stored, err)
		}
		assertRegisteredEvent(t, *fix.events, clientID)
	})

	t.Run("Register_InvalidJSON", func(t *testing.T) {
		payload := `{invalid-json}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", rec.Code)
		}
		oauthContractError(t, rec, http.StatusBadRequest, "invalid_request")
	})

	//spec:covers EX-OAUTH2-016-02: redirect_uri を持たない登録要求は拒否され、
	// クライアントは作成されない。
	//
	// 400 を書いてから保存も続ける実装はステータスだけを読むテストを通すので、
	// テナントのクライアント数が変わっていないことまで読み直す。
	t.Run("Register_ValidationError_NoRedirectURIs", func(t *testing.T) {
		before, err := fix.clientRepo.FindAll(context.Background(), tenancydomain.DefaultTenantID)
		if err != nil {
			t.Fatal(err)
		}
		// redirect_uris が無い場合
		payload := `{
			"client_name": "Dynamic Client No Redirect",
			"client_type": "confidential",
			"token_endpoint_auth_method": "client_secret_post",
			"grant_types": ["authorization_code"],
			"response_types": ["code"]
		}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d. body: %s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "invalid_redirect_uri" {
			t.Errorf("expected error invalid_redirect_uri, got %v", resp["error"])
		}
		if resp["client_id"] != nil {
			t.Fatalf("拒否された登録が client_id を返した: %+v", resp)
		}
		after, err := fix.clientRepo.FindAll(context.Background(), tenancydomain.DefaultTenantID)
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) {
			t.Fatalf("拒否された登録がクライアントを作った: before=%d after=%d", len(before), len(after))
		}
	})

	t.Run("Register_ValidationError_BadJwksURI", func(t *testing.T) {
		// jwks_uri が https でない場合
		payload := `{
			"client_name": "Dynamic Client Bad JWKS URI",
			"client_type": "confidential",
			"redirect_uris": ["https://app.example/cb"],
			"token_endpoint_auth_method": "client_secret_post",
			"grant_types": ["authorization_code"],
			"response_types": ["code"],
			"jwks_uri": "http://insecure-jwks.example"
		}`
		req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		fix.e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d. body: %s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != "invalid_client_metadata" {
			t.Errorf("expected error invalid_client_metadata, got %v", resp["error"])
		}
	})
}

// assertRegisteredEvent は、登録が採番した client_id を名指す ClientRegistered が
// 発行されたことを確かめる。型だけを読むと、別のクライアントの登録と区別できない。
func assertRegisteredEvent(t *testing.T, events []spec.DomainEvent, clientID string) {
	t.Helper()
	for _, event := range events {
		registered, ok := event.(*oauthdomain.ClientRegistered)
		if ok && registered.ClientID == clientID {
			return
		}
	}
	t.Fatalf("client_id=%q の ClientRegistered が発行されていない: %v", clientID, events)
}

//spec:covers REQ-OAUTH2-016: post_logout_redirect_uris を省いた登録の応答は、null でなく空の配列を返す。
func TestRegisterClientReturnsEmptyPostLogoutRedirectURIs(t *testing.T) {
	fix := newRegisterServer()
	req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(`{
		"client_type": "public",
		"redirect_uris": ["https://app.example/cb"]
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	fix.e.ServeHTTP(rec, req)

	var resp map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusCreated || string(resp["post_logout_redirect_uris"]) != "[]" {
		t.Fatalf("status=%d post_logout_redirect_uris=%s body=%s", rec.Code, resp["post_logout_redirect_uris"], rec.Body.String())
	}
}

// 失効を外部へ渡す許可は、管理者がクライアントに与える。登録のアクセス制御の有無によらず、要求側には与えない。
//
//spec:covers REQ-OAUTH2-141: 動的登録は `ssf.` で始まるスコープを 400 invalid_client_metadata で拒否し、クライアントも使用量も残さない。
//verify:operation RegisterClient: SSF のスコープの 400 invalid_client_metadata
func TestRegisterClientRejectsSsfScopes(t *testing.T) {
	for _, scope := range []string{"ssf.read", "openid ssf.manage", "ssf.unknown"} {
		t.Run(scope, func(t *testing.T) {
			fix := newRegisterServer()
			raw, err := json.Marshal(map[string]any{"redirect_uris": []string{"https://app.example/cb"}, "scope": scope})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/realms/default/register", strings.NewReader(string(raw)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			fix.e.ServeHTTP(rec, req)
			body := oauthContractJSON(t, rec, http.StatusBadRequest)
			clients, err := fix.clientRepo.FindAll(t.Context(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			usage, err := fix.quotaRepo.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			if body["error"] != "invalid_client_metadata" || len(clients) != 0 || usage.OAuth2Clients != 0 || len(*fix.events) != 0 {
				t.Fatalf("body=%v clients=%v usage=%d events=%v", body, clients, usage.OAuth2Clients, *fix.events)
			}
		})
	}
}
