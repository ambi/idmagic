package handlers_http_test

// PAR (RFC 9126) のシナリオテスト。
// SCL invariant `ParRequestUriSingleUse` と
// scenario "PAR 経由の request_uri は一度だけ参照できる" を Go テストで担保する。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

const (
	parClientID     = "par-client"
	parClientSecret = "par-client-secret"
	parRedirectURI  = "https://app.example.com/cb"
)

func newPARTestServer(t *testing.T) *echo.Echo {
	t.Helper()
	clientRepo := oauth2memory.NewClientRepository()
	secretHash := oauthdomain.HashClientSecret(parClientSecret)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: parClientID, ClientSecretHash: &secretHash,
		ClientType:              spec.ClientConfidential,
		RedirectURIs:            []string{parRedirectURI},
		GrantTypes:              []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		Scope:                   "openid profile",
		FapiProfile:             oauthdomain.FapiNone,
		CreatedAt:               time.Now().UTC(),
	})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://test", OAuth2: oauth2.Module{
			ClientRepo: clientRepo,
			PARStore:   oauth2memory.NewPARStore(), RequestStore: oauth2memory.NewAuthorizationRequestStore(), CodeStore: oauth2memory.NewAuthorizationCodeStore(),
		},
	})
	return e
}

func postPAR(t *testing.T, e *echo.Echo, form url.Values) (status int, requestURI string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/realms/default/par", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(parClientID, parClientSecret)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		return rec.Code, ""
	}
	var body struct {
		RequestURI string `json:"request_uri"`
		ExpiresIn  int    `json:"expires_in"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode PAR body: %v", err)
	}
	return rec.Code, body.RequestURI
}

func getAuthorize(e *echo.Echo, query url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize?"+query.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestPushAuthorizationRequestRoundTripsToAuthorize(t *testing.T) {
	e := newPARTestServer(t)
	// 仕様: code_challenge は S256 必須、redirect_uri は登録済みと完全一致。
	parForm := url.Values{
		"client_id":             {parClientID},
		"redirect_uri":          {parRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid"},
		"code_challenge":        {"abcdef0123456789abcdef0123456789abcdef0123ab"},
		"code_challenge_method": {"S256"},
	}
	status, requestURI := postPAR(t, e, parForm)
	if status != http.StatusCreated {
		t.Fatalf("/par status=%d, want 201", status)
	}
	if !strings.HasPrefix(requestURI, "urn:ietf:params:oauth:request_uri:") {
		t.Fatalf("unexpected request_uri: %q", requestURI)
	}

	// 1 回目の /authorize は受理されて /login へリダイレクト。
	rec := getAuthorize(e, url.Values{"request_uri": {requestURI}, "client_id": {parClientID}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("first /authorize status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2 回目の /authorize は invalid_request_uri (`ParRequestUriSingleUse`).
	rec = getAuthorize(e, url.Values{"request_uri": {requestURI}, "client_id": {parClientID}})
	if rec.Code == http.StatusSeeOther ||
		!bytes.Contains(rec.Body.Bytes(), []byte(`"error":"invalid_request_uri"`)) {
		t.Fatalf("second /authorize: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPushAuthorizationRequestRejectsCrossTenantConsumption(t *testing.T) {
	// PAR record を tenant=acme で保存して、/authorize は default tenant (bare 経路) に
	// 投げる。handleAuthorize は consumed.TenantID != support.RequestTenantID(c) を理由に拒否する。
	store := oauth2memory.NewPARStore()
	// 別テナントの PAR レコードを直接 store に保存。
	rec := &oauthdomain.PARRecord{
		TenantID:   "acme",
		RequestURI: "urn:ietf:params:oauth:request_uri:cross-tenant",
		ClientID:   parClientID,
		Parameters: map[string]string{
			"client_id":             parClientID,
			"redirect_uri":          parRedirectURI,
			"response_type":         "code",
			"scope":                 "openid",
			"code_challenge":        "abcdef0123456789abcdef0123456789abcdef0123ab",
			"code_challenge_method": "S256",
		},
		IssuedAt:  time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(time.Minute),
	}
	if err := store.Save(context.Background(), rec); err != nil {
		t.Fatalf("seed PAR: %v", err)
	}
	// PARStore を差し替えた Deps で再 Register。
	e := echo.New()
	clientRepo := oauth2memory.NewClientRepository()
	secretHash := oauthdomain.HashClientSecret(parClientSecret)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: parClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{parRedirectURI},
		GrantTypes:    []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, FapiProfile: oauthdomain.FapiNone,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, Scope: "openid",
		CreatedAt: time.Now().UTC(),
	})
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://test", OAuth2: oauth2.Module{
			ClientRepo: clientRepo,
			PARStore:   store, RequestStore: oauth2memory.NewAuthorizationRequestStore(), CodeStore: oauth2memory.NewAuthorizationCodeStore(),
		},
	})
	out := getAuthorize(e, url.Values{"request_uri": {rec.RequestURI}, "client_id": {parClientID}})
	if out.Code == http.StatusSeeOther ||
		!bytes.Contains(out.Body.Bytes(), []byte(`"error":"invalid_request_uri"`)) {
		t.Fatalf("cross-tenant /authorize: status=%d body=%s", out.Code, out.Body.String())
	}
}

func TestPushAuthorizationRequestUsesOperationContextAfterClientAbort(t *testing.T) {
	clientRepo := oauth2memory.NewClientRepository()
	secretHash := oauthdomain.HashClientSecret(parClientSecret)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: parClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{parRedirectURI},
		GrantTypes:    []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, FapiProfile: oauthdomain.FapiNone,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, Scope: "openid",
		CreatedAt: time.Now().UTC(),
	})
	store := &ctxCheckingPARStore{PARStore: oauth2memory.NewPARStore()}
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://test", OAuth2: oauth2.Module{
			ClientRepo: clientRepo,
			PARStore:   store, RequestStore: oauth2memory.NewAuthorizationRequestStore(), CodeStore: oauth2memory.NewAuthorizationCodeStore(),
		},
	})

	form := url.Values{
		"client_id":             {parClientID},
		"redirect_uri":          {parRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid"},
		"code_challenge":        {"abcdef0123456789abcdef0123456789abcdef0123ab"},
		"code_challenge_method": {"S256"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/realms/default/par", strings.NewReader(form.Encode())).WithContext(ctx)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(parClientID, parClientSecret)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("/par with canceled request status=%d body=%s", rec.Code, rec.Body.String())
	}
	if store.saveCtxErr != nil {
		t.Fatalf("PAR Save received canceled request context: %v", store.saveCtxErr)
	}
}

type ctxCheckingPARStore struct {
	*oauth2memory.PARStore
	saveCtxErr error
}

func (s *ctxCheckingPARStore) Save(ctx context.Context, rec *oauthdomain.PARRecord) error {
	s.saveCtxErr = ctx.Err()
	return s.PARStore.Save(ctx, rec)
}

//spec:covers REQ-OAUTH2-009: RFC 9126 §2.1 は PAR の要求に request_uri を含めることを禁じる。含めた要求は保存せずに 400 と invalid_request で拒否する。
func TestPARRefusesRequestURI(t *testing.T) {
	e := newPARTestServer(t)
	form := url.Values{
		"response_type": {"code"}, "redirect_uri": {parRedirectURI}, "scope": {"openid"},
		"code_challenge": {"abcdef0123456789abcdef0123456789abcdef0123ab"}, "code_challenge_method": {"S256"},
		"request_uri": {"urn:ietf:params:oauth:request_uri:nested"},
	}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/par", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(parClientID, parClientSecret)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	var body struct {
		Error      string `json:"error"`
		RequestURI string `json:"request_uri"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode PAR body: %v (status=%d body=%s)", err, rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusBadRequest || body.Error != "invalid_request" || body.RequestURI != "" {
		t.Fatalf("PAR with request_uri: status=%d body=%s, want 400 invalid_request without request_uri", rec.Code, rec.Body.String())
	}
}
