package handlers_http_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/idmagic/oauth2/internal/db_memory"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"

	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

func newAdminMcpResourceServerHandler() *echo.Echo {
	return newAdminMcpResourceServerHandlerWith(oauth2.NewMemoryModule().ClientRepo)
}

func newAdminMcpResourceServerHandlerWith(clients oauthports.OAuth2ClientRepository, supplied ...oauthports.McpResourceServerRepository) *echo.Echo {
	return newAdminMcpResourceServerHandlerReading(unreachableMcpServers(), clients, supplied...)
}

// newAdminMcpResourceServerHandlerReading は、登録する MCP サーバーのメタデータを mcpServers から読む。
func newAdminMcpResourceServerHandlerReading(mcpServers *http.Client, clients oauthports.OAuth2ClientRepository, supplied ...oauthports.McpResourceServerRepository) *echo.Echo {
	return newAdminMcpResourceServerHandlerAt("http://idp.test", mcpServers, clients, supplied...)
}

func newAdminMcpResourceServerHandlerAt(issuer string, mcpServers *http.Client, clients oauthports.OAuth2ClientRepository, supplied ...oauthports.McpResourceServerRepository) *echo.Echo {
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
	registerOAuth2Server(e, serverDeps{
		Issuer: issuer,
		Emit:   func(spec.DomainEvent) {}, UserRepo: users, OAuth2: oauth2.Module{McpResourceServerRepo: servers, ClientRepo: clients}.WithMcpMetadataHTTPClient(mcpServers),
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

//spec:covers REQ-OAUTH2-137: 作成で省略したときは MCP サーバーのメタデータの宣言に従い、宣言がないか読めなければ不要として保存する。
//verify:operation CreateAdminMcpResourceServer: dpop_bound_access_tokens_required を省略した作成の応答
func TestAdminMcpResourceServerFollowsTheDeclaredDPoPRequirement(t *testing.T) {
	const resource = "https://mcp.example.com/tools/github"
	const pathMetadata = "https://mcp.example.com/.well-known/oauth-protected-resource/tools/github"
	const rootMetadata = "https://mcp.example.com/.well-known/oauth-protected-resource"
	declaring := `{"resource":"` + resource + `","dpop_bound_access_tokens_required":true}`
	for name, tc := range map[string]struct {
		documents map[string]string
		status    int
		want      bool
	}{
		"declared at the path":       {map[string]string{pathMetadata: declaring}, http.StatusOK, true},
		"declared at the root":       {map[string]string{rootMetadata: declaring}, http.StatusOK, true},
		"declared as not required":   {map[string]string{pathMetadata: `{"resource":"` + resource + `","dpop_bound_access_tokens_required":false}`}, http.StatusOK, false},
		"no declaration":             {map[string]string{pathMetadata: `{"resource":"` + resource + `","authorization_servers":["https://idp.test"]}`}, http.StatusOK, false},
		"declared for another":       {map[string]string{pathMetadata: `{"resource":"https://other.example/","dpop_bound_access_tokens_required":true}`}, http.StatusOK, false},
		"declaration of wrong type":  {map[string]string{pathMetadata: `{"resource":"` + resource + `","dpop_bound_access_tokens_required":"true"}`}, http.StatusOK, false},
		"not a JSON document":        {map[string]string{pathMetadata: "<html>"}, http.StatusOK, false},
		"no metadata":                {nil, http.StatusOK, false},
		"error with a declared body": {map[string]string{pathMetadata: declaring}, http.StatusInternalServerError, false},
	} {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: mcpServerTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Errorf("unexpected request %s %s %v", r.Method, r.URL, r.Header)
				}
				recorder := httptest.NewRecorder()
				if document, found := tc.documents[r.URL.String()]; found {
					recorder.WriteHeader(tc.status)
					_, _ = recorder.WriteString(document)
				} else {
					recorder.WriteHeader(http.StatusNotFound)
				}
				return recorder.Result(), nil
			})}
			e := newAdminMcpResourceServerHandlerReading(client, oauth2.NewMemoryModule().ClientRepo)
			csrf, cookie := adminCSRF(t, e)
			created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, map[string]any{"resource": resource, "name": "GitHub"})
			var body map[string]any
			if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if created.Code != http.StatusCreated || body["dpop_bound_access_tokens_required"] != tc.want {
				t.Fatalf("status=%d body=%v, want required=%v", created.Code, body, tc.want)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-144, REQ-OAUTH2-137: 発行者がループバックの HTTP のときだけ、同じ端末の MCP サーバーのスコープを HTTP で読む。
func TestAdminDiscoversLoopbackMcpServerScopesOnlyInDevelopment(t *testing.T) {
	var origin string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"resource":"` + origin + `/mcp","scopes_supported":["docs.read"]}`))
	}))
	defer server.Close()
	origin = server.URL
	for issuer, want := range map[string]int{
		"http://localhost:5173": http.StatusOK,
		"https://idp.example":   http.StatusBadRequest,
	} {
		e := newAdminMcpResourceServerHandlerAt(issuer, nil, oauth2.NewMemoryModule().ClientRepo)
		csrf, cookie := adminCSRF(t, e)
		request := httptest.NewRequest(http.MethodPost, "/realms/default/api/admin/v1/mcp-resource-servers/metadata", strings.NewReader(`{"resource":"`+origin+`/mcp"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", issuer)
		request.Header.Set("X-Csrf-Token", csrf)
		request.Header.Set("X-Demo-Sub", "admin")
		request.AddCookie(cookie)
		answer := httptest.NewRecorder()
		e.ServeHTTP(answer, request)
		if answer.Code != want || want != http.StatusOK && !strings.Contains(answer.Body.String(), "mcp_server_metadata_invalid") {
			t.Fatalf("issuer=%s status=%d body=%s, want %d", issuer, answer.Code, answer.Body, want)
		}
	}
}

//spec:covers REQ-OAUTH2-144: 宣言されたスコープのうち割当に使えるものを宣言の順に返し、読めないか別の resource のメタデータを拒否し、登録を作らない。
func TestAdminDiscoversMcpServerScopes(t *testing.T) {
	const resource = "https://mcp.example.com/tools/github"
	const metadata = "https://mcp.example.com/.well-known/oauth-protected-resource/tools/github"
	document := func(scopes string) string {
		return `{"resource":"` + resource + `","scopes_supported":` + scopes + `}`
	}
	for name, tc := range map[string]struct {
		body     string
		response int
		request  map[string]any
		status   int
		want     []any
		code     string
	}{
		"usable scopes only": {
			body: document(`["docs.write","openid","docs.read","docs.write","offline_access","a b",""]`), response: http.StatusOK,
			request: map[string]any{"resource": resource}, status: http.StatusOK, want: []any{"docs.write", "docs.read"},
		},
		"no declaration": {
			body: `{"resource":"` + resource + `"}`, response: http.StatusOK,
			request: map[string]any{"resource": resource}, status: http.StatusOK, want: []any{},
		},
		"another resource": {
			body: `{"resource":"https://other.example/","scopes_supported":["docs.read"]}`, response: http.StatusOK,
			request: map[string]any{"resource": resource}, status: http.StatusBadRequest, code: "mcp_server_metadata_invalid",
		},
		"failing server": {
			body: document(`["docs.read"]`), response: http.StatusInternalServerError,
			request: map[string]any{"resource": resource}, status: http.StatusBadRequest, code: "mcp_server_metadata_invalid",
		},
		"plain HTTP is not contacted": {
			body: document(`["docs.read"]`), response: http.StatusOK,
			request: map[string]any{"resource": "http://mcp.example.com/tools/github"}, status: http.StatusBadRequest, code: "mcp_server_metadata_invalid",
		},
		"missing resource": {request: map[string]any{}, status: http.StatusBadRequest, code: "invalid_request"},
	} {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: mcpServerTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != metadata || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Errorf("unexpected request %s %v", r.URL, r.Header)
				}
				recorder := httptest.NewRecorder()
				recorder.WriteHeader(tc.response)
				_, _ = recorder.WriteString(tc.body)
				return recorder.Result(), nil
			})}
			e := newAdminMcpResourceServerHandlerReading(client, oauth2.NewMemoryModule().ClientRepo)
			csrf, cookie := adminCSRF(t, e)
			answer := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers/metadata", csrf, cookie, tc.request)
			var body map[string]any
			if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if answer.Code != tc.status {
				t.Fatalf("status=%d body=%v, want %d", answer.Code, body, tc.status)
			}
			if tc.code != "" {
				if problem, _ := body["type"].(string); !strings.HasSuffix(problem, ":"+tc.code) {
					t.Fatalf("body=%v, want %s", body, tc.code)
				}
			} else if !reflect.DeepEqual(body["scopes"], tc.want) {
				t.Fatalf("scopes=%v, want %v", body["scopes"], tc.want)
			}
			if servers := listMcpResourceServers(t, e); len(servers) != 0 {
				t.Fatalf("discovery saved %v", servers)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-137: 明示した値はメタデータを読まずに保存し、更新での省略は維持し、属性のない既存の登録は必須として扱う。
func TestAdminMcpResourceServerKeepsTheDPoPRequirement(t *testing.T) {
	reads := 0
	client := &http.Client{Transport: mcpServerTransport(func(*http.Request) (*http.Response, error) {
		reads++
		return nil, errors.New("unreachable")
	})}
	servers := oauth2memory.NewMcpResourceServerRepository()
	servers.Seed(&oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "legacy", Resource: "https://legacy.example/mcp", Name: "Legacy",
		Scopes: []string{}, State: oauthdomain.McpResourceServerActive,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	e := newAdminMcpResourceServerHandlerReading(client, oauth2.NewMemoryModule().ClientRepo, servers)
	csrf, cookie := adminCSRF(t, e)
	path := "/api/admin/v1/mcp-resource-servers"
	send := func(method, path string, payload map[string]any, status int) map[string]any {
		t.Helper()
		got := adminJSONRequest(t, e, method, path, csrf, cookie, payload)
		var body map[string]any
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || got.Code != status {
			t.Fatalf("%s %s: status=%d body=%s err=%v", method, path, got.Code, got.Body, err)
		}
		return body
	}
	for _, required := range []bool{true, false} {
		payload := validMcpResourceServerPayload()
		payload["resource"] = fmt.Sprintf("https://mcp.example.com/%v", required)
		payload["dpop_bound_access_tokens_required"] = required
		created := send(http.MethodPost, path, payload, http.StatusCreated)
		renamed := send(http.MethodPatch, path+"/"+created["id"].(string), map[string]any{"name": "Renamed"}, http.StatusOK)
		if created["dpop_bound_access_tokens_required"] != required || renamed["dpop_bound_access_tokens_required"] != required {
			t.Fatalf("explicit %v: created=%v renamed=%v", required, created, renamed)
		}
	}
	if legacy := send(http.MethodPatch, path+"/legacy", map[string]any{"name": "Renamed"}, http.StatusOK); legacy["dpop_bound_access_tokens_required"] != true {
		t.Fatalf("legacy=%v", legacy)
	}
	if reads != 0 {
		t.Fatalf("read the metadata %d times", reads)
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

//spec:covers REQ-OAUTH2-064: 操作の規則と廃止した項目を応答に含めず、作成と更新で拒否し、設定しない client_id と downstream を応答から省くこと
//verify:operation CreateAdminMcpResourceServer: 操作の規則と廃止した項目の拒否の状態コード
//verify:operation UpdateAdminMcpResourceServer: 操作の規則と廃止した項目の拒否の状態コード
func TestAdminMcpResourceServerRefusesRulesAndRemovedFields(t *testing.T) {
	e := newAdminMcpResourceServerHandler()
	csrf, cookie := adminCSRF(t, e)
	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"access_rules", "client_id", "hosting", "downstream"} {
		if _, present := body[field]; present {
			t.Fatalf("the response has %s: %s", field, created.Body.String())
		}
	}
	path := "/api/admin/v1/mcp-resource-servers/" + body["id"].(string)

	other := validMcpResourceServerPayload()
	other["resource"] = "https://mcp.example.com/tools/other"
	for field, value := range map[string]any{
		"hosting":      "managed",
		"relay":        map[string]any{"upstream_url": "https://storage.example/mcp"},
		"access_rules": []map[string]any{{"resource_type": "document", "relation": "viewer", "scopes": []string{"docs.read"}}},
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
	listed := listMcpResourceServers(t, e)
	if len(listed) != 1 {
		t.Fatalf("拒否した要求が保存された: %v", listed)
	}
}

//spec:covers REQ-OAUTH2-143: 承認と交換のクライアントと交換先を任意で受け付け、省略で保ち、空の値と null で外し、一つのクライアントを複数の登録で使え、使えない値では保存済みの登録を変えない。
//verify:operation CreateAdminMcpResourceServer: client_id と downstream の受理と拒否の状態コードと本文
//verify:operation UpdateAdminMcpResourceServer: client_id と downstream の維持、解除、拒否の状態コードと本文
func TestAdminMcpResourceServerExchangeSettings(t *testing.T) {
	clients := oauth2.NewMemoryModule().ClientRepo
	for _, client := range []*oauthdomain.OAuth2Client{
		{TenantID: tenancydomain.DefaultTenantID, ClientID: "gateway", ClientType: spec.ClientConfidential},
		{TenantID: tenancydomain.DefaultTenantID, ClientID: "public", ClientType: spec.ClientPublic},
		{TenantID: "acme", ClientID: "acme-gateway", ClientType: spec.ClientConfidential},
	} {
		if err := clients.Save(t.Context(), client); err != nil {
			t.Fatal(err)
		}
	}
	e := newAdminMcpResourceServerHandlerWith(clients)
	csrf, cookie := adminCSRF(t, e)
	const path = "/api/admin/v1/mcp-resource-servers"
	send := func(method, path string, payload map[string]any, want int) map[string]any {
		t.Helper()
		response := adminJSONRequest(t, e, method, path, csrf, cookie, payload)
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != want {
			t.Fatalf("%s %v: status=%d body=%s err=%v, want %d", method, payload, response.Code, response.Body, err, want)
		}
		return body
	}
	downstream := map[string]any{"resource": "https://storage.example/mcp", "scopes": []any{"files.read"}}
	requireSettings := func(body map[string]any, clientID, destination any) {
		t.Helper()
		if body["client_id"] != clientID || !reflect.DeepEqual(body["downstream"], destination) {
			t.Fatalf("client_id=%v downstream=%v, want %v and %v", body["client_id"], body["downstream"], clientID, destination)
		}
	}
	payload := validMcpResourceServerPayload()
	payload["client_id"], payload["downstream"] = "gateway", downstream
	created := send(http.MethodPost, path, payload, http.StatusCreated)
	requireSettings(created, "gateway", downstream)
	item := path + "/" + created["id"].(string)
	requireSettings(send(http.MethodPatch, item, map[string]any{"name": "Renamed"}, http.StatusOK), "gateway", downstream)

	for name, change := range map[string]map[string]any{
		"unknown client":             {"client_id": "missing"},
		"public client":              {"client_id": "public"},
		"client of another tenant":   {"client_id": "acme-gateway"},
		"destination without client": {"client_id": ""},
		"own resource":               {"downstream": map[string]any{"resource": payload["resource"], "scopes": []string{"files.read"}}},
		"no scopes":                  {"downstream": map[string]any{"resource": "https://storage.example/mcp", "scopes": []string{}}},
		"unknown member":             {"downstream": map[string]any{"resource": "https://storage.example/mcp", "scopes": []string{"files.read"}, "secret": "x"}},
		"not an object":              {"downstream": "https://storage.example/mcp"},
	} {
		if body := send(http.MethodPatch, item, change, http.StatusBadRequest); body["type"] == nil {
			t.Fatalf("%s: %v", name, body)
		}
		refused := validMcpResourceServerPayload()
		refused["resource"] = "https://refused.example/mcp"
		if name == "own resource" {
			refused["resource"], refused["client_id"] = "https://storage.example/mcp", "gateway"
			change = map[string]any{"downstream": downstream}
		}
		maps.Copy(refused, change)
		if name == "destination without client" {
			refused["downstream"] = downstream
		}
		send(http.MethodPost, path, refused, http.StatusBadRequest)
	}
	if listed := listMcpResourceServers(t, e); len(listed) != 1 {
		t.Fatalf("a refused request was saved: %v", listed)
	}
	requireSettings(send(http.MethodPatch, item, map[string]any{"name": "Renamed"}, http.StatusOK), "gateway", downstream)

	shared := validMcpResourceServerPayload()
	shared["resource"], shared["client_id"] = "https://second.example/mcp", "gateway"
	requireSettings(send(http.MethodPost, path, shared, http.StatusCreated), "gateway", nil)

	requireSettings(send(http.MethodPatch, item, map[string]any{"downstream": nil}, http.StatusOK), "gateway", nil)
	requireSettings(send(http.MethodPatch, item, map[string]any{"client_id": ""}, http.StatusOK), nil, nil)
}

//spec:covers REQ-OAUTH2-143: 登録に結んだクライアントが消えた後も、クライアントを変えない更新は成り立つ。
func TestAdminMcpResourceServerOutlivesItsClient(t *testing.T) {
	servers := oauth2memory.NewMcpResourceServerRepository()
	servers.Seed(&oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "orphan", Resource: "https://orphan.example/mcp", Name: "Orphan", Scopes: []string{},
		ClientID: "deleted-client", State: oauthdomain.McpResourceServerActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	e := newAdminMcpResourceServerHandlerWith(oauth2.NewMemoryModule().ClientRepo, servers)
	csrf, cookie := adminCSRF(t, e)
	for _, payload := range []map[string]any{{"name": "Renamed"}, {"client_id": "deleted-client"}, {"client_id": ""}} {
		if got := adminJSONRequest(t, e, http.MethodPatch, "/api/admin/v1/mcp-resource-servers/orphan", csrf, cookie, payload); got.Code != http.StatusOK {
			t.Fatalf("%v: status=%d body=%s", payload, got.Code, got.Body)
		}
	}
}

//spec:covers REQ-OAUTH2-064: スコープを省いた登録は空のスコープを持ち、明示したスコープはそのまま保つ。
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
}

func listMcpResourceServers(t *testing.T, e *echo.Echo) []map[string]any {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/mcp-resource-servers", http.NoBody)
	request.Header.Set("X-Demo-Sub", "admin")
	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, request)
	var list struct {
		ResourceServers []map[string]any `json:"resource_servers"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("list status=%d err=%v", recorder.Code, err)
	}
	return list.ResourceServers
}
