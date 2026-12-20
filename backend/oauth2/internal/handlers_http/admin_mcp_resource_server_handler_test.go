package handlers_http_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"

	"github.com/ambi/idmagic/backend/idmanagement"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"

	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

func newAdminMcpResourceServerHandler() *echo.Echo {
	return newAdminMcpResourceServerHandlerWith(oauth2.NewMemoryModule().ClientRepo)
}

func newAdminMcpResourceServerHandlerWith(clients oauthports.OAuth2ClientRepository, supplied ...oauthports.McpResourceServerRepository) *echo.Echo {
	users := idmanagement.NewMemoryModule().UserRepo
	var servers oauthports.McpResourceServerRepository = oauth2memory.NewMcpResourceServerRepository()
	if len(supplied) > 0 {
		servers = supplied[0]
	}
	now := time.Now().UTC()
	_ = users.Save(context.Background(), &userdomain.User{
		ID: "admin", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin",
		PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	_ = users.Save(context.Background(), &userdomain.User{
		ID: "regular", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "regular",
		PasswordHash: "unused", CreatedAt: now, UpdatedAt: now,
	})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://idp.test",
		Emit:   func(spec.DomainEvent) {}, UserRepo: users, OAuth2: oauth2.Module{McpResourceServerRepo: servers, McpGatewayRepo: oauth2memory.NewMcpGatewayRepository(), ClientRepo: clients},
		AuthnResolver: authentication.DemoHeaderResolver{},
	})
	return e
}

func validMcpResourceServerPayload() map[string]any {
	return map[string]any{
		"resource": "https://mcp.example.com/tools/github",
		"name":     "GitHub MCP Tools",
		"scopes":   []string{"docs.read", "docs.write"},
	}
}

func TestAdminCreatesAndListsMcpResourceServer(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)

	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var createdBody map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatal(err)
	}
	if createdBody["id"] == "" || createdBody["id"] == nil {
		t.Fatalf("expected id to be generated: %+v", createdBody)
	}
	if createdBody["state"] != "active" {
		t.Fatalf("expected default state Active, got %v", createdBody["state"])
	}

	listReq := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/mcp-resource-servers", http.NoBody)
	listReq.Header.Set("X-Demo-Sub", "admin")
	listRes := httptest.NewRecorder()
	e.ServeHTTP(listRes, listReq)
	if listRes.Code != http.StatusOK {
		t.Fatalf("list status=%d", listRes.Code)
	}
	var list struct {
		ResourceServers []map[string]any `json:"resource_servers"`
	}
	if err := json.Unmarshal(listRes.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.ResourceServers) != 1 || list.ResourceServers[0]["resource"] != "https://mcp.example.com/tools/github" {
		t.Fatalf("unexpected list: %+v", list.ResourceServers)
	}
}

//spec:covers REQ-OAUTH2-133: 作成と更新で受け付ける有効期間の範囲と省略時の値を確かめる。
func TestAdminMcpResourceServerAccessTokenTTL(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)
	path := "/api/admin/v1/mcp-resource-servers"
	for _, ttl := range []int{-1, 0, 59, 601} {
		body := validMcpResourceServerPayload()
		body["access_token_ttl_seconds"] = ttl
		if got := adminJSONRequest(t, e, http.MethodPost, path, csrf, cookie, body); got.Code != http.StatusBadRequest {
			t.Fatalf("ttl=%d: status=%d body=%s", ttl, got.Code, got.Body.String())
		}
	}
	created := adminJSONRequest(t, e, http.MethodPost, path, csrf, cookie, validMcpResourceServerPayload())
	var body map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if created.Code != http.StatusCreated || body["access_token_ttl_seconds"] != float64(600) {
		t.Fatalf("default: status=%d body=%v", created.Code, body)
	}
	short := validMcpResourceServerPayload()
	short["resource"] = "https://mcp.example.com/short"
	short["access_token_ttl_seconds"] = 60
	shortResponse := adminJSONRequest(t, e, http.MethodPost, path, csrf, cookie, short)
	var shortBody map[string]any
	if err := json.Unmarshal(shortResponse.Body.Bytes(), &shortBody); err != nil {
		t.Fatal(err)
	}
	if shortResponse.Code != http.StatusCreated || shortBody["access_token_ttl_seconds"] != float64(60) {
		t.Fatalf("short registration: status=%d body=%v", shortResponse.Code, shortBody)
	}
	path += "/" + body["id"].(string)
	for _, update := range []map[string]any{{"name": "Short", "access_token_ttl_seconds": 60}, {"name": "Renamed"}} {
		got := adminJSONRequest(t, e, http.MethodPatch, path, csrf, cookie, update)
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if got.Code != http.StatusOK || body["access_token_ttl_seconds"] != float64(60) {
			t.Fatalf("update: status=%d body=%v", got.Code, body)
		}
	}
	for _, ttl := range []int{-1, 0, 59, 601} {
		got := adminJSONRequest(t, e, http.MethodPatch, path, csrf, cookie, map[string]any{"name": "Renamed", "access_token_ttl_seconds": ttl})
		if got.Code != http.StatusBadRequest {
			t.Fatalf("update ttl=%d: status=%d body=%s", ttl, got.Code, got.Body.String())
		}
	}
	got := adminJSONRequest(t, e, http.MethodPatch, path, csrf, cookie, map[string]any{"name": "Renamed"})
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if got.Code != http.StatusOK || body["access_token_ttl_seconds"] != float64(60) {
		t.Fatalf("after rejected updates: status=%d body=%v", got.Code, body)
	}
}

//spec:covers REQ-OAUTH2-137: 接続先の作成で未指定は必須、明示した false は保存し、更新での省略は維持する。
func TestAdminMcpResourceServerDPoPRequirement(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)
	path := "/api/admin/v1/mcp-resource-servers"
	created := adminJSONRequest(t, e, http.MethodPost, path, csrf, cookie, validMcpResourceServerPayload())
	var body map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if created.Code != http.StatusCreated || body["dpop_bound_access_tokens_required"] != true {
		t.Fatalf("default: status=%d body=%v", created.Code, body)
	}
	path += "/" + body["id"].(string)
	for _, update := range []map[string]any{{"dpop_bound_access_tokens_required": false}, {"name": "Renamed"}} {
		got := adminJSONRequest(t, e, http.MethodPatch, path, csrf, cookie, update)
		clear(body)
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if got.Code != http.StatusOK || body["dpop_bound_access_tokens_required"] != false {
			t.Fatalf("update: status=%d body=%v", got.Code, body)
		}
	}
	payload := validMcpResourceServerPayload()
	payload["resource"] = "https://mcp.example.com/bearer"
	payload["dpop_bound_access_tokens_required"] = false
	got := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload)
	clear(body)
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if got.Code != http.StatusCreated || body["dpop_bound_access_tokens_required"] != false {
		t.Fatalf("explicit: status=%d body=%v", got.Code, body)
	}
}

func TestAdminRejectsDuplicateResource(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)

	first := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	if first.Code != http.StatusCreated {
		t.Fatalf("first create status=%d body=%s", first.Code, first.Body.String())
	}
	second := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	if second.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate resource, got %d body=%s", second.Code, second.Body.String())
	}
	listReq := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/mcp-resource-servers", http.NoBody)
	listReq.Header.Set("X-Demo-Sub", "admin")
	listRes := httptest.NewRecorder()
	e.ServeHTTP(listRes, listReq)
	var list struct {
		ResourceServers []map[string]any `json:"resource_servers"`
	}
	if listRes.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listRes.Code, listRes.Body.String())
	}
	if err := json.Unmarshal(listRes.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.ResourceServers) != 1 {
		t.Fatalf("duplicate refusal saved another resource server: %+v", list.ResourceServers)
	}
}

func TestAdminUpdatesMcpResourceServerNameScopesState(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)

	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	var createdBody map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatal(err)
	}
	id := createdBody["id"].(string)

	update := adminJSONRequest(t, e, http.MethodPatch, "/api/admin/v1/mcp-resource-servers/"+id, csrf, cookie, map[string]any{
		"name":   "GitHub Tools (renamed)",
		"scopes": []string{"docs.read"},
		"state":  "disabled",
	})
	if update.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", update.Code, update.Body.String())
	}
	var updatedBody map[string]any
	if err := json.Unmarshal(update.Body.Bytes(), &updatedBody); err != nil {
		t.Fatal(err)
	}
	if updatedBody["name"] != "GitHub Tools (renamed)" || updatedBody["state"] != "disabled" {
		t.Fatalf("update did not apply: %+v", updatedBody)
	}
	// resource (canonical URI) は不変。
	if updatedBody["resource"] != "https://mcp.example.com/tools/github" {
		t.Fatalf("resource must be immutable, got %v", updatedBody["resource"])
	}
}

func TestAdminDeletesMcpResourceServer(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)

	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	var createdBody map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatal(err)
	}
	id := createdBody["id"].(string)

	deleteRes := adminJSONRequest(t, e, http.MethodDelete, "/api/admin/v1/mcp-resource-servers/"+id, csrf, cookie, nil)
	if deleteRes.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", deleteRes.Code, deleteRes.Body.String())
	}

	assertMcpResourceServerAbsent(t, e, id)
}

func assertMcpResourceServerAbsent(t *testing.T, e *echo.Echo, id string) {
	t.Helper()
	getReq := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/mcp-resource-servers/"+id, http.NoBody)
	getReq.Header.Set("X-Demo-Sub", "admin")
	getRes := httptest.NewRecorder()
	e.ServeHTTP(getRes, getReq)
	if getRes.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", getRes.Code)
	}
}

func TestAdminMcpResourceServerRequiresAdmin(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	req := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/mcp-resource-servers", http.NoBody)
	req.Header.Set("X-Demo-Sub", "regular")
	res := httptest.NewRecorder()
	e.ServeHTTP(res, req)
	if res.Code == http.StatusOK {
		t.Fatalf("non-admin must not list resource servers, got %d", res.Code)
	}
}

//spec:covers REQ-OAUTH2-064: 規則の往復、省略した更新、Gateway の項目と不正な規則の拒否
//verify:operation CreateAdminMcpResourceServer: access_rules の本文、Gateway の項目と拒否の状態コード
//verify:operation UpdateAdminMcpResourceServer: access_rules の本文、Gateway の項目と拒否の状態コード
func TestAdminMcpResourceServerAccessRules(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)
	rules := []map[string]any{{"resource_type": "document", "relation": "viewer", "scopes": []string{"docs.read"}}}
	payload := validMcpResourceServerPayload()
	payload["access_rules"] = rules

	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var body struct {
		ID          string           `json:"id"`
		AccessRules []map[string]any `json:"access_rules"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.AccessRules) != 1 || strings.Contains(created.Body.String(), `"client_id"`) || strings.Contains(created.Body.String(), `"hosting"`) {
		t.Fatalf("created=%s", created.Body.String())
	}

	path := "/api/admin/v1/mcp-resource-servers/" + body.ID
	updated := adminJSONRequest(t, e, http.MethodPatch, path, csrf, cookie, map[string]any{"name": "renamed", "scopes": []string{"docs.read"}})
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"relation":"viewer"`) {
		t.Fatalf("省略した更新: status=%d body=%s", updated.Code, updated.Body.String())
	}

	other := validMcpResourceServerPayload()
	other["resource"] = "https://mcp.example.com/tools/other"
	for field, value := range map[string]any{
		"client_id":  "gateway",
		"hosting":    "managed",
		"downstream": map[string]any{"resource": "https://storage.example/mcp", "scopes": []string{"files.read"}},
	} {
		withField := maps.Clone(other)
		withField[field] = value
		if rec := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, withField); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
			t.Fatalf("作成の %s: status=%d body=%s", field, rec.Code, rec.Body.String())
		}
		if rec := adminJSONRequest(t, e, http.MethodPatch, path, csrf, cookie, map[string]any{field: value}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
			t.Fatalf("更新の %s: status=%d body=%s", field, rec.Code, rec.Body.String())
		}
	}
	other["access_rules"] = []map[string]any{{"resource_type": "document", "relation": "viewer", "scopes": []string{"not-allowed"}}}
	if rec := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, other); rec.Code != http.StatusBadRequest {
		t.Fatalf("範囲外のスコープ: status=%d", rec.Code)
	}
	for _, builtIn := range []string{"idmagic_mcp_operation", "idmagic_mcp_method"} {
		other["access_rules"] = []map[string]any{{"resource_type": builtIn, "relation": "invoke", "scopes": []string{"docs.read"}}}
		if rec := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, other); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_resource_server") {
			t.Fatalf("組み込みの型 %s: status=%d body=%s", builtIn, rec.Code, rec.Body.String())
		}
	}
	listed := listMcpResourceServers(t, e)
	if len(listed) != 1 {
		t.Fatalf("拒否した要求が保存された: %v", listed)
	}
}

//spec:covers REQ-OAUTH2-064: スコープを省いた登録は空のスコープを持ち、明示したスコープはそのまま保ち、段階のスコープの名前は拒否する。
func TestAdminCreatesMcpResourceServerWithTheDefaultScope(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)
	for _, tc := range []struct {
		name   string
		scopes any
		want   []any
	}{{"omitted", nil, []any{}}, {"empty", []string{}, []any{}}, {"explicit", []string{"tools:read"}, []any{"tools:read"}}} {
		payload := validMcpResourceServerPayload()
		payload["resource"] = "https://default-scope-" + tc.name + ".example/mcp"
		delete(payload, "scopes")
		if tc.scopes != nil {
			payload["scopes"] = tc.scopes
		}
		created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload)
		var body map[string]any
		if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil || created.Code != http.StatusCreated {
			t.Fatalf("%s: status=%d body=%s", tc.name, created.Code, created.Body.String())
		}
		if got := body["scopes"].([]any); !slices.Equal(got, tc.want) {
			t.Fatalf("%s: scopes=%v, want %v", tc.name, got, tc.want)
		}
	}
	payload := validMcpResourceServerPayload()
	payload["resource"] = "https://tier-scope.example/mcp"
	payload["scopes"] = []string{"mcp.read"}
	if rec := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload); rec.Code != http.StatusBadRequest {
		t.Fatalf("tier scope: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
