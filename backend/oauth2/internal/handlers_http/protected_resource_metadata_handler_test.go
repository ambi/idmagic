package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"

	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	"github.com/labstack/echo/v5"
)

func newProtectedResourceMetadataHandler(required ...bool) *echo.Echo {
	servers := oauth2memory.NewMcpResourceServerRepository()
	server := &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "rs-1",
		Resource: "https://mcp.example.com/tools/github", Name: "GitHub MCP Tools",
		Scopes: []string{"docs.read", "docs.write"}, State: oauthdomain.McpResourceServerActive,
	}
	if len(required) > 0 {
		server.DPoPRequired = &required[0]
	}
	servers.Seed(server)
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "https://idp.example",
		Emit:   func(spec.DomainEvent) {},
		OAuth2: oauth2.Module{McpResourceServerRepo: servers, McpGatewayRepo: oauth2memory.NewMcpGatewayRepository()},
	})
	return e
}

//verify:operation GetProtectedResourceMetadata: resource クエリと 200 本文の resource、authorization_servers、scopes_supported を照合する。
func TestProtectedResourceMetadata_registeredResource_returnsMetadata(t *testing.T) {
	e := newProtectedResourceMetadataHandler()
	req := httptest.NewRequest(http.MethodGet, "/realms/default/.well-known/oauth-protected-resource?resource=https://mcp.example.com/tools/github", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
		ScopesSupported      []string `json:"scopes_supported"`
		DPoPRequired         *bool    `json:"dpop_bound_access_tokens_required"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.DPoPRequired == nil || !*body.DPoPRequired {
		t.Fatalf("DPoP requirement = %v", body.DPoPRequired)
	}
	if body.Resource != "https://mcp.example.com/tools/github" {
		t.Fatalf("unexpected resource: %q", body.Resource)
	}
	// support.RequestIssuer はテナント別 issuer (/realms/{tenant}) を解決する (discovery と同方針)。
	if len(body.AuthorizationServers) != 1 || body.AuthorizationServers[0] != "https://idp.example/realms/default" {
		t.Fatalf("unexpected authorization_servers: %v", body.AuthorizationServers)
	}
	if !slices.Equal(body.ScopesSupported, []string{"mcp.read", "mcp.write", "mcp.destructive", "docs.read", "docs.write"}) {
		t.Fatalf("unexpected scopes_supported: %v", body.ScopesSupported)
	}
}

//spec:covers REQ-OAUTH2-137: 不要の設定をメタデータから省略せず false として返す。
func TestProtectedResourceMetadataBearer(t *testing.T) {
	e := newProtectedResourceMetadataHandler(false)
	req := httptest.NewRequest(http.MethodGet, "/realms/default/.well-known/oauth-protected-resource?resource=https://mcp.example.com/tools/github", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var body struct {
		Required *bool `json:"dpop_bound_access_tokens_required"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || body.Required == nil || *body.Required {
		t.Fatalf("metadata=%s", rec.Body.String())
	}
}

func TestProtectedResourceMetadata_missingResourceParam_returnsRealmAPI(t *testing.T) {
	e := newProtectedResourceMetadataHandler()
	req := httptest.NewRequest(http.MethodGet, "/realms/default/.well-known/oauth-protected-resource", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Resource string   `json:"resource"`
		Scopes   []string `json:"scopes_supported"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Resource != "https://idp.example/realms/default" || !slices.Contains(body.Scopes, "account:read") {
		t.Fatalf("metadata=%+v", body)
	}
}

//verify:operation GetProtectedResourceMetadata: 未登録 resource の拒否状態コードと OAuth のエラー本文を照合する。
func TestProtectedResourceMetadata_unregisteredResource_rejected(t *testing.T) {
	e := newProtectedResourceMetadataHandler()
	req := httptest.NewRequest(http.MethodGet, "/realms/default/.well-known/oauth-protected-resource?resource=https://mcp.example.com/unknown", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unregistered resource, got %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "invalid_target" {
		t.Fatalf("error=%q, want invalid_target", body.Error)
	}
}
