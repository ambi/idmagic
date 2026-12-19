package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/backend/oauth2/internal/approval/domain"
	oauthmemory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
	"github.com/labstack/echo/v5"
)

func impactAdmin(t *testing.T, module oauth2.Module) (*echo.Echo, *[]map[string]any) {
	t.Helper()
	users := idmanagement.NewMemoryModule().UserRepo
	now := time.Now().UTC()
	if err := users.Save(t.Context(), &userdomain.User{ID: "admin", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin", PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	events := []map[string]any{}
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{Issuer: "http://idp.test", UserRepo: users, OAuth2: module, AuthnResolver: authentication.DemoHeaderResolver{}, Emit: func(event spec.DomainEvent) {
		if event.EventType() != "PermissionImpactChanged" {
			return
		}
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatal(err)
		}
		events = append(events, body)
	}})
	return e, &events
}

func impactBody(t *testing.T, response *httptest.ResponseRecorder, status int) map[string]any {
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

func impactGet(t *testing.T, e *echo.Echo, path string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/realms/default"+path, http.NoBody)
	req.Header.Set("X-Demo-Sub", "admin")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, req)
	return impactBody(t, response, 200)
}

//spec:covers REQ-OAUTH2-097: 管理 API で明示した false を保存して読み戻し、省略と解除を区別し、不正値の拒否後は値と監査を変えない。
func TestPermissionImpactRegistration(t *testing.T) {
	module := oauth2.NewMemoryModule()
	e, events := impactAdmin(t, module)
	csrf, cookie := adminCSRF(t, e)
	path := "/api/admin/v1/mcp-resource-servers"
	payload := validMcpResourceServerPayload()
	hint := map[string]any{"changes": "reversible", "personal_data": false}
	payload["scope_hints"] = map[string]any{"docs.read": hint}
	created := impactBody(t, adminJSONRequest(t, e, "POST", path, csrf, cookie, payload), 201)
	id := created["id"].(string)
	target := path + "/" + id
	previous := created["scope_hints"]
	if got := impactGet(t, e, target)["scope_hints"]; !reflect.DeepEqual(got, payload["scope_hints"]) {
		t.Fatalf("影響度=%v want=%v", got, payload["scope_hints"])
	}
	if len(*events) != 1 || (*events)[0]["actorUserId"] != "admin" || (*events)[0]["tenantId"] != tenancydomain.DefaultTenantID || !reflect.DeepEqual((*events)[0]["before"], map[string]any{}) {
		t.Fatalf("作成の監査=%v", *events)
	}
	delete(payload, "scope_hints")
	updated := impactBody(t, adminJSONRequest(t, e, "PATCH", target, csrf, cookie, payload), 200)
	if !reflect.DeepEqual(updated["scope_hints"], previous) || len(*events) != 1 {
		t.Fatalf("省略で値か監査が変化: %v %v", updated, *events)
	}
	for _, invalid := range []map[string]any{
		{"docs.read": map[string]any{"changes": "none"}},
		{"docs.read": map[string]any{"changes": "unknown", "personal_data": true}},
		{"docs.read": map[string]any{"personal_data": false}},
		{"docs.read": map[string]any{"changes": "none", "personal_data": nil}},
		{"unregistered": hint},
	} {
		payload["scope_hints"] = invalid
		impactBody(t, adminJSONRequest(t, e, "PATCH", target, csrf, cookie, payload), 400)
		if !reflect.DeepEqual(impactGet(t, e, target)["scope_hints"], previous) || len(*events) != 1 {
			t.Fatal("拒否後に値か監査が変化")
		}
	}
	payload["scope_hints"] = map[string]any{}
	cleared := impactBody(t, adminJSONRequest(t, e, "PATCH", target, csrf, cookie, payload), 200)
	if value, ok := cleared["scope_hints"]; ok && value != nil {
		t.Fatalf("解除後=%v", value)
	}
	if len(*events) != 2 || reflect.DeepEqual((*events)[1]["before"], (*events)[1]["after"]) {
		t.Fatalf("解除の監査=%v", *events)
	}
	payload["scope_hints"] = previous
	impactBody(t, adminJSONRequest(t, e, "PATCH", target, csrf, cookie, payload), 200)
	deleted := adminJSONRequest(t, e, "DELETE", target, csrf, cookie, nil)
	if deleted.Code != 204 || len(*events) != 4 || !reflect.DeepEqual((*events)[3]["after"], map[string]any{}) || (*events)[3]["targetId"] != id {
		t.Fatalf("削除の監査=%v response=%s", *events, deleted.Body)
	}
}

//spec:covers REQ-OAUTH2-098: 管理 API で登録したスコープの影響度が本人の同意と付与前の応答へ届き、別テナントの申告が混ざらない。
func TestConsentPermissionImpact(t *testing.T) {
	module := oauth2.NewMemoryModule()
	admin, _ := impactAdmin(t, module)
	csrf, cookie := adminCSRF(t, admin)
	hint := map[string]any{"changes": "irreversible", "personal_data": true}
	payload := validMcpResourceServerPayload()
	payload["scopes"] = []string{"openid"}
	payload["scope_hints"] = map[string]any{"openid": hint}
	impactBody(t, adminJSONRequest(t, admin, "POST", "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload), 201)
	requests := &consentStateStore{AuthorizationRequestStore: oauthmemory.NewAuthorizationRequestStore()}
	e, _ := newAuthorizeTestServer(t, &authdomain.AuthenticationContext{UserID: "alice", AuthTime: time.Now().Unix(), AMR: []string{"pwd"}}, nil, func(d *httpadapter.Deps) {
		d.OAuth2.RequestStore = requests
		d.OAuth2.McpResourceServerRepo = module.McpResourceServerRepo
		d.OAuth2.AuthzDetailTypeRepo = module.AuthzDetailTypeRepo
	})
	auth := runAuthorize(t, e, authorizeQuery(nil))
	req, err := requests.Find(t.Context(), requests.id)
	if err != nil || req == nil {
		t.Fatalf("同意待ち=%v %v", req, err)
	}
	req.AuthorizationDetails = []spec.AuthorizationDetail{{Type: spec.TokenVaultConnectionDetailType, Actions: []string{"GET"}}}
	if err := requests.Save(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	get := httptest.NewRequest("GET", "/realms/default/api/auth/transaction", http.NoBody)
	for _, cookie := range auth.Result().Cookies() {
		get.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	e.ServeHTTP(response, get)
	body := impactBody(t, response, 200)
	if !reflect.DeepEqual(body["scope_hints"], map[string]any{"openid": hint}) {
		t.Fatalf("同意のヒント=%v", body)
	}
	views := body["authorization_details"].([]any)
	if len(views) != 1 || views[0].(map[string]any)["impact"] != nil {
		t.Fatalf("種類のヒント=%v", views)
	}
	delegation := impactGet(t, admin, "/api/account/v1/agent-delegations")
	if !reflect.DeepEqual(delegation["scope_hints"], map[string]any{"openid": hint}) {
		t.Fatalf("付与前のヒント=%v", delegation)
	}
	foreign := &oauthdomain.McpResourceServer{TenantID: "other", ID: "other", Resource: "https://other.example", State: oauthdomain.McpResourceServerActive, Scopes: []string{"openid"}}
	if err := module.McpResourceServerRepo.Save(t.Context(), foreign); err != nil {
		t.Fatal(err)
	}
	delegation = impactGet(t, admin, "/api/account/v1/agent-delegations")
	if !reflect.DeepEqual(delegation["scope_hints"], map[string]any{"openid": hint}) {
		t.Fatalf("別テナントの申告が混在=%v", delegation)
	}
}

//spec:covers REQ-OAUTH2-098: 本人の承認一覧へスコープと実際の対象ツールの影響度を運び、同名でも再登録した別のツールの申告は使わない。
func TestApprovalPermissionImpact(t *testing.T) {
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm}, "", "")
	module := oauth2.NewMemoryModule()
	e, _ := impactAdmin(t, module)
	csrf, cookie := adminCSRF(t, e)
	hint := map[string]any{"changes": "irreversible", "personal_data": true}
	payload := validMcpResourceServerPayload()
	payload["scope_hints"] = map[string]any{"docs.read": hint}
	payload["access_rules"] = []any{map[string]any{"resource_type": "idmagic_mcp_operation", "relation": "invoke", "scopes": []string{"docs.read"}, "tool": map[string]any{"name": "pay", "display_name": "Pay", "impact": hint}}}
	server := impactBody(t, adminJSONRequest(t, e, "POST", "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload), 201)
	serverID := server["id"].(string)
	tool := server["access_rules"].([]any)[0].(map[string]any)["tool"].(map[string]any)
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	request := &approvaldomain.ApprovalRequest{ID: id, UserID: "admin", ClientID: "client", TenantID: tenancydomain.DefaultTenantID, State: spec.ApprovalPending, Scopes: []string{"docs.read", "unknown"}, AuthorizationDetails: []spec.AuthorizationDetail{{Type: spec.ApprovedOperationDetailType}}, RequestedAt: now, ExpiresAt: now.Add(time.Minute), ResourceServerID: &serverID, ToolName: "pay", ToolID: tool["id"].(string)}
	if err := module.ApprovalRequestStore.Save(ctx, request); err != nil {
		t.Fatal(err)
	}
	list := func() map[string]any {
		t.Helper()
		return impactGet(t, e, "/api/account/v1/approval-requests")["approval_requests"].([]any)[0].(map[string]any)
	}
	body := list()
	if !reflect.DeepEqual(body["tool_impact"], hint) || !reflect.DeepEqual(body["scope_hints"], map[string]any{"docs.read": hint}) || body["detail_impacts"] != nil {
		t.Fatalf("承認の影響度=%v", body)
	}
	request.ToolID = "deleted-tool"
	if err := module.ApprovalRequestStore.Save(ctx, request); err != nil {
		t.Fatal(err)
	}
	if body = list(); body["tool_impact"] != nil {
		t.Fatalf("別のツールの申告を使用=%v", body)
	}
}

// Agent が拒否の明細のまま CIBA で依頼した承認は、起票した登録もツールの識別子も持たない。
// 明細の接続先とツール名から公開ツールの影響度を引かなければ、削除のような取り消せない操作が
// 「未登録」と表示される。登録にないツール名と、無効にした接続先は解決しない。
//
//spec:covers REQ-OAUTH2-098: 承認の明細 idmagic_approved_operation の接続先と同名の公開ツールの影響度を、その種類の影響度として示す。
func TestApprovalDetailImpactFromPublishedTool(t *testing.T) {
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm}, "", "")
	module := oauth2.NewMemoryModule()
	e, _ := impactAdmin(t, module)
	csrf, cookie := adminCSRF(t, e)
	hint := map[string]any{"changes": "irreversible", "personal_data": false}
	payload := validMcpResourceServerPayload()
	payload["access_rules"] = []any{map[string]any{"resource_type": "idmagic_mcp_operation", "relation": "invoke", "scopes": []string{"docs.read"}, "tool": map[string]any{"name": "delete_document", "display_name": "Delete", "impact": hint}}}
	server := impactBody(t, adminJSONRequest(t, e, "POST", "/api/admin/v1/mcp-resource-servers", csrf, cookie, payload), 201)
	resource := server["resource"].(string)
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	request := &approvaldomain.ApprovalRequest{ID: id, UserID: "admin", ClientID: "client", TenantID: tenancydomain.DefaultTenantID, State: spec.ApprovalPending, Scopes: []string{"mcp"}, RequestedAt: now, ExpiresAt: now.Add(time.Minute)}
	impactOf := func(detail spec.AuthorizationDetail) any {
		t.Helper()
		request.AuthorizationDetails = []spec.AuthorizationDetail{detail}
		if err := module.ApprovalRequestStore.Save(ctx, request); err != nil {
			t.Fatal(err)
		}
		body := impactGet(t, e, "/api/account/v1/approval-requests")["approval_requests"].([]any)[0].(map[string]any)
		impacts, _ := body["detail_impacts"].(map[string]any)
		return impacts[spec.ApprovedOperationDetailType]
	}
	operation := spec.AuthorizationDetail{Type: spec.ApprovedOperationDetailType, Locations: []string{resource}, Actions: []string{"invoke"}, Identifier: "delete_document"}
	if got := impactOf(operation); !reflect.DeepEqual(got, hint) {
		t.Fatalf("公開ツールの影響度=%v", got)
	}
	unknown := operation
	unknown.Identifier = "missing_tool"
	if got := impactOf(unknown); got != nil {
		t.Fatalf("登録にないツールを解決=%v", got)
	}
	elsewhere := operation
	elsewhere.Locations = []string{resource, "https://unregistered.example/mcp"}
	if got := impactOf(elsewhere); got != nil {
		t.Fatalf("解決できない接続先を含むのに解決=%v", got)
	}
	stored, err := module.McpResourceServerRepo.FindByResource(ctx, tenancydomain.DefaultTenantID, resource)
	if err != nil || stored == nil {
		t.Fatalf("接続先=%v %v", stored, err)
	}
	stored.State = oauthdomain.McpResourceServerDisabled
	if err := module.McpResourceServerRepo.Save(ctx, stored); err != nil {
		t.Fatal(err)
	}
	if got := impactOf(operation); got != nil {
		t.Fatalf("無効な接続先を解決=%v", got)
	}
}
