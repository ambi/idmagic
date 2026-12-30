package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/oauth2"
	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
)

func mcpAdmin(t *testing.T, module oauth2.Module) *echo.Echo {
	t.Helper()
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	seedUsers(t, users, activeUser(pgstore.ID("admin"), "admin", withRoles("admin")))
	e := echo.New()
	registerOAuth2Server(e, serverDeps{Issuer: "http://idp.test", UserRepo: users, OAuth2: module, AuthnResolver: authentication.DemoHeaderResolver{}})
	return e
}

func jsonBody(t *testing.T, response *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status=%d want=%d body=%s", response.Code, status, response.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func adminGet(t *testing.T, e *echo.Echo, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/realms/default"+path, http.NoBody)
	req.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
	response := httptest.NewRecorder()
	e.ServeHTTP(response, req)
	return jsonBody(t, response, 200)
}

//spec:covers REQ-OAUTH2-145: スコープの説明を保存し、スコープを減らした更新では残りだけを保ち、不正な説明では登録を変えない。
func TestScopeDescriptionRegistration(t *testing.T) {
	e := mcpAdmin(t, oauth2.NewPostgresModule(pgstore.DB(t)))
	csrf, cookie := adminCSRF(t, e)
	path := "/api/admin/v1/mcp-resource-servers"
	payload := validMcpResourceServerPayload()
	payload["scopes"] = []string{"docs.read", "docs.write"}
	read := map[string]any{"ja": "文書を読む", "en": "Read documents"}
	payload["scope_descriptions"] = map[string]any{"docs.read": read, "docs.write": map[string]any{"en": "Change documents"}}
	created := jsonBody(t, adminJSONRequest(t, e, "POST", path, csrf, cookie, payload), 201)
	target := path + "/" + created["id"].(string)
	if got := adminGet(t, e, target)["scope_descriptions"]; !reflect.DeepEqual(got, payload["scope_descriptions"]) {
		t.Fatalf("説明=%v", got)
	}
	kept := map[string]any{"docs.read": read}
	updated := jsonBody(t, adminJSONRequest(t, e, "PATCH", target, csrf, cookie, map[string]any{"scopes": []string{"docs.read"}}), 200)
	if !reflect.DeepEqual(updated["scope_descriptions"], kept) {
		t.Fatalf("残したスコープの説明=%v", updated["scope_descriptions"])
	}
	for name, invalid := range map[string]any{
		"未登録のスコープ": map[string]any{"docs.write": read},
		"空の説明":     map[string]any{"docs.read": map[string]any{"ja": " "}},
		"長い説明":     map[string]any{"docs.read": map[string]any{"ja": strings.Repeat("あ", 201)}},
		"制御文字":     map[string]any{"docs.read": map[string]any{"en": "a\nb"}},
	} {
		response := adminJSONRequest(t, e, "PATCH", target, csrf, cookie, map[string]any{"scope_descriptions": invalid})
		if response.Code != 400 || !strings.Contains(response.Body.String(), "invalid_resource_server") {
			t.Fatalf("%s: %d %s", name, response.Code, response.Body)
		}
		if got := adminGet(t, e, target)["scope_descriptions"]; !reflect.DeepEqual(got, kept) {
			t.Fatalf("%s の拒否後=%v", name, got)
		}
	}
	cleared := jsonBody(t, adminJSONRequest(t, e, "PATCH", target, csrf, cookie, map[string]any{"scope_descriptions": map[string]any{}}), 200)
	if value, ok := cleared["scope_descriptions"]; ok {
		t.Fatalf("解除後=%v", value)
	}
}

//spec:covers REQ-OAUTH2-008: resource を指定した同意へだけ、その接続先が持つスコープの説明が届く。
func TestConsentScopeDescriptions(t *testing.T) {
	module := oauth2.NewPostgresModule(pgstore.DB(t))
	admin := mcpAdmin(t, module)
	csrf, cookie := adminCSRF(t, admin)
	payload := validMcpResourceServerPayload()
	payload["scopes"] = []string{"openid"}
	payload["scope_descriptions"] = map[string]any{"openid": map[string]any{"ja": "本人の確認"}}
	jsonBody(t, adminJSONRequest(t, admin, "POST", "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload), 201)
	requests := &consentStateStore{AuthorizationRequestStore: pgstore.NewAuthorizationRequestStore(t)}
	e, _ := newAuthorizeTestServer(t, &authdomain.AuthenticationContext{UserID: pgstore.ID("alice"), AuthTime: clock.Now().Unix(), AMR: []string{"pwd"}}, nil, func(d *serverDeps) {
		d.OAuth2.RequestStore = requests
		d.OAuth2.McpResourceServerRepo = module.McpResourceServerRepo
		d.OAuth2.AuthzDetailTypeRepo = module.AuthzDetailTypeRepo
	})
	auth := runAuthorize(t, e, authorizeQuery(nil))
	req, err := requests.Find(testing_tenant.Default(t.Context()), requests.id)
	if err != nil || req == nil {
		t.Fatalf("同意待ち=%v %v", req, err)
	}
	get := httptest.NewRequest("GET", "/realms/default/api/auth/transaction", http.NoBody)
	for _, cookie := range auth.Result().Cookies() {
		get.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	e.ServeHTTP(response, get)
	body := jsonBody(t, response, 200)
	if value, ok := body["scope_descriptions"]; ok {
		t.Fatalf("resource のない同意に別の接続先の説明を示した: %v", value)
	}
	resource := payload["resource"].(string)
	req.Resource = &resource
	if err := testing_oauth2.ReplaceRequest(testing_tenant.Default(t.Context()), pgstore.DB(t), requests, req); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	e.ServeHTTP(response, get)
	body = jsonBody(t, response, 200)
	if !reflect.DeepEqual(body["scope_descriptions"], map[string]any{"openid": map[string]any{"ja": "本人の確認"}}) {
		t.Fatalf("同意の説明=%v", body["scope_descriptions"])
	}
}

//spec:covers REQ-OAUTH2-043: 本人の承認一覧へ、対象のツールの名前を運ぶ。
func TestApprovalToolName(t *testing.T) {
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm}, "", "")
	module := oauth2.NewPostgresModule(pgstore.DB(t))
	e := mcpAdmin(t, module)
	csrf, cookie := adminCSRF(t, e)
	payload := validMcpResourceServerPayload()
	server := jsonBody(t, adminJSONRequest(t, e, "POST", "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload), 201)
	serverID := server["id"].(string)
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	now := clock.Now().Truncate(time.Microsecond)
	digest := "digest"
	request := &approvaldomain.ApprovalRequest{Initiator: approvaldomain.InitiatedByResourceServer, OperationDigest: &digest, ID: id, UserID: pgstore.ID("admin"), ClientID: "client", TenantID: tenancydomain.DefaultTenantID, State: spec.ApprovalPending, AuthorizationDetails: []spec.AuthorizationDetail{{Type: spec.ApprovedOperationDetailType}}, RequestedAt: now, ExpiresAt: now.Add(time.Minute), ResourceServerID: &serverID, ToolName: "pay"}
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, request.ClientID)
	if err := module.ApprovalRequestStore.Create(ctx, request); err != nil {
		t.Fatal(err)
	}
	body := adminGet(t, e, "/api/account/v1/approval-requests")["approval_requests"].([]any)[0].(map[string]any)
	if body["tool_name"] != "pay" {
		t.Fatalf("承認の対象=%v", body)
	}
}
