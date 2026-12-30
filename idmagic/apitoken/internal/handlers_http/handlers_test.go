package handlers_http_test

// 主要ユースケース追跡: REQ-APITOKENS-003。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/apitoken"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/labstack/echo/v5"

	apitokenhttp "github.com/ambi/idmagic/idmagic/apitoken/internal/handlers_http"
	apitokenusecases "github.com/ambi/idmagic/idmagic/apitoken/internal/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

type fakeIssuer struct{}

func (fakeIssuer) SignAccessToken(context.Context, oauthports.AccessTokenInput) (string, string, error) {
	return "header.payload.signature", "jti-test", nil
}

func (fakeIssuer) SignIDToken(context.Context, oauthports.IDTokenInput) (string, error) {
	return "", nil
}
func (fakeIssuer) AccessTokenTTLSeconds() int { return 600 }
func (fakeIssuer) IDTokenTTLSeconds() int     { return 3600 }

func newHandler(t *testing.T) *echo.Echo {
	t.Helper()
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	now := time.Now().UTC()
	_ = testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("admin"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin",
		PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	service := apitokenusecases.New(apitoken.NewPostgresModule(rows.Isolated(t)).Repo, apitokenusecases.WithTokenIssuer(fakeIssuer{}))
	deps := support.Deps{Issuer: "http://idp.test"}
	authenticator := &support.Authenticator{Principals: idmanagement.Module{UserRepo: users}.Principals(), Sessions: authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}.SessionAuthentications()}
	e := echo.New()
	apitokenhttp.RegisterRoutes(e.Group("", testing_tenant.ResolveDefaultAt(deps.Issuer)), apitokenhttp.Deps{
		Deps: deps, Authenticator: authenticator, Service: service,
	})
	return e
}

func request(t *testing.T, e *echo.Echo, method, path string, body any, admin bool) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if admin {
		asBrowserAdmin(req)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// asBrowserAdmin は管理画面と同じく、Origin と CSRF の二重送信を揃えた管理者の要求にする。
func asBrowserAdmin(req *http.Request) {
	req.Header.Set("X-Demo-Sub", rows.ID("admin"))
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set(support.CSRFHeader, "csrf")
	req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "csrf"})
}

// SCL scenario: 管理者はAPIアクセストークンを発行・失効できる。
func TestAdminApiTokenLifecycle(t *testing.T) {
	e := newHandler(t)
	if rec := request(t, e, http.MethodGet, "/api/admin/v1/api-tokens", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d body=%s", rec.Code, rec.Body.String())
	}

	issued := request(t, e, http.MethodPost, "/api/admin/v1/api-tokens", map[string]any{
		"description": "SCIM", "scopes": []string{"scim:users:read"}, "expiry_days": 7,
	}, true)
	if issued.Code != http.StatusCreated || issued.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("issue status=%d cache=%q body=%s", issued.Code, issued.Header().Get("Cache-Control"), issued.Body.String())
	}
	var issueBody struct {
		Token string `json:"token"`
		Meta  struct {
			ID     string   `json:"id"`
			Scopes []string `json:"scopes"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(issued.Body.Bytes(), &issueBody); err != nil {
		t.Fatal(err)
	}
	if issueBody.Token != "header.payload.signature" || issueBody.Meta.ID == "" || len(issueBody.Meta.Scopes) != 1 {
		t.Fatalf("issue response = %+v", issueBody)
	}

	listed := request(t, e, http.MethodGet, "/api/admin/v1/api-tokens", nil, true)
	if listed.Code != http.StatusOK || bytes.Contains(listed.Body.Bytes(), []byte("token_hash")) || bytes.Contains(listed.Body.Bytes(), []byte(issueBody.Token)) {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}

	revoked := request(t, e, http.MethodDelete, "/api/admin/v1/api-tokens/"+issueBody.Meta.ID, nil, true)
	if revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d body=%s", revoked.Code, revoked.Body.String())
	}
	// 204 だけでは、失効が bearer authenticator の参照する記録へ届いたか分からない。
	// 失効後の記録に revoked_at が立っていることを同じ管理 API から確かめる。
	afterRevoke := request(t, e, http.MethodGet, "/api/admin/v1/api-tokens", nil, true)
	if afterRevoke.Code != http.StatusOK {
		t.Fatalf("list after revoke status=%d body=%s", afterRevoke.Code, afterRevoke.Body.String())
	}
	var afterBody struct {
		Tokens []struct {
			ID        string  `json:"id"`
			RevokedAt *string `json:"revoked_at"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(afterRevoke.Body.Bytes(), &afterBody); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, token := range afterBody.Tokens {
		if token.ID != issueBody.Meta.ID {
			continue
		}
		found = true
		if token.RevokedAt == nil {
			t.Fatalf("revoked token still has no revoked_at: %s", afterRevoke.Body.String())
		}
	}
	if !found {
		t.Fatalf("revoked token is missing from the listing: %s", afterRevoke.Body.String())
	}
}

func TestIssueApiTokenRejectsInvalidRequest(t *testing.T) {
	e := newHandler(t)
	for _, body := range []map[string]any{
		{"description": "bad expiry", "scopes": []string{"scim:users:read"}, "expiry_days": 0},
		{"description": "bad scope", "scopes": []string{"scim:unknown"}, "expiry_days": 7},
	} {
		rec := request(t, e, http.MethodPost, "/api/admin/v1/api-tokens", body, true)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	}
	listed := request(t, e, http.MethodGet, "/api/admin/v1/api-tokens", nil, true)
	if listed.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	var after struct {
		Tokens []json.RawMessage `json:"tokens"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Tokens) != 0 {
		t.Fatalf("invalid requests issued tokens: %s", listed.Body.String())
	}
}

// Both invalid_request paths (malformed JSON body and
// usecases.ErrInvalidRequest) must return application/problem+json.
func TestIssueApiToken_InvalidRequestIsProblemDetails(t *testing.T) {
	e := newHandler(t)
	for name, send := range map[string]func() *httptest.ResponseRecorder{
		"malformed json": func() *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, "/api/admin/v1/api-tokens", bytes.NewBufferString(`{"description":`))
			req.Header.Set("Content-Type", "application/json")
			asBrowserAdmin(req)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			return rec
		},
		"business rule (bad expiry)": func() *httptest.ResponseRecorder {
			return request(t, e, http.MethodPost, "/api/admin/v1/api-tokens", map[string]any{
				"description": "x", "scopes": []string{"scim:users:read"}, "expiry_days": 0,
			}, true)
		},
	} {
		t.Run(name, func(t *testing.T) {
			rec := send()
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != support.ProblemContentType {
				t.Fatalf("Content-Type = %q, want %q", ct, support.ProblemContentType)
			}
			var problem support.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
			}
			if problem.Type != "urn:idmagic:error:invalid_request" {
				t.Errorf("type = %q, want %q", problem.Type, "urn:idmagic:error:invalid_request")
			}
			if problem.Status != http.StatusBadRequest {
				t.Errorf("status field = %d, want %d", problem.Status, http.StatusBadRequest)
			}
		})
	}
}
