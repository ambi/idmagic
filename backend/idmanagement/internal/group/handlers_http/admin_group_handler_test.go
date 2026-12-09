package handlers_http_test

// 主要ユースケース追跡: REQ-IDMANAGEMENT-015。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"
	idmtestcontract "github.com/ambi/idmagic/backend/idmanagement/internal/testing_contract"

	"github.com/ambi/idmagic/backend/authentication"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupmemory "github.com/ambi/idmagic/backend/idmanagement/internal/group/db_memory"
	usermemory "github.com/ambi/idmagic/backend/idmanagement/internal/user/db_memory"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func newAdminGroupHandler(t *testing.T) (*echo.Echo, *groupmemory.GroupRepository) {
	t.Helper()
	userRepo := usermemory.NewUserRepository()
	groupRepo := groupmemory.NewGroupRepository()
	now := time.Now().UTC()
	userRepo.Seed(&userdomain.User{
		ID: "admin", PreferredUsername: "admin", PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	userRepo.Seed(&userdomain.User{
		ID: "alice", PreferredUsername: "alice", PasswordHash: "unused",
		Roles: []string{}, CreatedAt: now, UpdatedAt: now,
	})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:          "http://idp.test",
		PaginationCodec: support.NewCursorCodec([]byte("test-pagination-secret")), UserRepo: userRepo, GroupRepo: groupRepo,
		AuthnResolver: authentication.DemoHeaderResolver{},
		IdManagement:  idmanagement.Module{RoleDefinitions: idmtestcontract.CommonDefinedRoles()},
	})
	return e, groupRepo
}

func adminGroupCount(t *testing.T, e *echo.Echo) int {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups", http.NoBody)
	request.Header.Set("X-Demo-Sub", "admin")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("group list status=%d body=%s", response.Code, response.Body.String())
	}
	var view struct {
		Groups []json.RawMessage `json:"groups"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	return len(view.Groups)
}

func TestAdminGroupAPIRequiresAdminRole(t *testing.T) {
	e, _ := newAdminGroupHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups", http.NoBody)
	request.Header.Set("X-Demo-Sub", "alice")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestAdminGroupAPICreateAddMemberAndEffectiveRoles(t *testing.T) {
	e, _ := newAdminGroupHandler(t)
	csrf, cookie := adminCSRF(t, e)

	create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{
		"name": "engineering", "roles": []string{"catalog:read"},
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// 名前一意性: 409
	conflict := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{"name": "engineering"})
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}
	if count := adminGroupCount(t, e); count != 1 {
		t.Fatalf("conflicting create left %d groups, want the original one", count)
	}

	add := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/members/alice", csrf, cookie, nil)
	if add.Code != http.StatusNoContent {
		t.Fatalf("add member status=%d body=%s", add.Code, add.Body.String())
	}
	// 冪等な再追加も 204
	if again := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/members/alice", csrf, cookie, nil); again.Code != http.StatusNoContent {
		t.Fatalf("idempotent add status=%d", again.Code)
	}

	groupsResp := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/users/alice/groups", http.NoBody)
	groupsResp.Header.Set("X-Demo-Sub", "admin")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, groupsResp)
	if rec.Code != http.StatusOK {
		t.Fatalf("user groups status=%d body=%s", rec.Code, rec.Body.String())
	}
	var view struct {
		EffectiveRoles []string `json:"effective_roles"`
		GroupRoles     []string `json:"group_roles"`
		DirectRoles    []string `json:"direct_roles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.EffectiveRoles) != 1 || view.EffectiveRoles[0] != "catalog:read" {
		t.Fatalf("effective roles=%v", view.EffectiveRoles)
	}
	if len(view.DirectRoles) != 0 {
		t.Fatalf("direct roles=%v", view.DirectRoles)
	}
}

// alice をグループ経由で admin にすると admin API を通過できる (effective roles)。
func TestGroupDerivedAdminRolePassesRBAC(t *testing.T) {
	e, groupRepo := newAdminGroupHandler(t)
	ctx := httptest.NewRequest(http.MethodGet, "/realms/default/", http.NoBody).Context()
	group := &groupdomain.Group{ID: "group_admins", TenantID: tenancydomain.DefaultTenantID, Name: "admins", Roles: []string{"admin"}, CreatedAt: time.Now().UTC()}
	if err := groupRepo.Save(ctx, group); err != nil {
		t.Fatal(err)
	}
	if _, err := groupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: group.ID, UserID: "alice", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups", http.NoBody)
	request.Header.Set("X-Demo-Sub", "alice")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("group-derived admin denied: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDynamicGroupRulePreviewEnableAndManualMembershipRejection(t *testing.T) {
	e, _ := newAdminGroupHandler(t)
	csrf, cookie := adminCSRF(t, e)
	create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{
		"name": "alice-only", "membership_type": "dynamic",
		"dynamic_rule": map[string]any{"expression": `user.preferred_username == "alice"`},
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	preview := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/dynamic-rule/preview", csrf, cookie, map[string]any{
		"expression": `user.preferred_username == "alice"`, "user_ids": []string{"alice"},
	})
	if preview.Code != http.StatusOK || !containsJSON(preview.Body.Bytes(), `"matched":true`) {
		t.Fatalf("preview status=%d body=%s", preview.Code, preview.Body.String())
	}
	enable := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/dynamic-rule/enable", csrf, cookie, nil)
	if enable.Code != http.StatusOK {
		t.Fatalf("enable status=%d body=%s", enable.Code, enable.Body.String())
	}
	detailRequest := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups/"+created.ID, http.NoBody)
	detailRequest.Header.Set("X-Demo-Sub", "admin")
	detail := httptest.NewRecorder()
	e.ServeHTTP(detail, detailRequest)
	if detail.Code != http.StatusOK || !containsJSON(detail.Body.Bytes(), `"preferred_username":"alice"`) {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}
	manual := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/members/admin", csrf, cookie, nil)
	if manual.Code != http.StatusConflict {
		t.Fatalf("manual membership status=%d body=%s", manual.Code, manual.Body.String())
	}
	afterRequest := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups/"+created.ID, http.NoBody)
	afterRequest.Header.Set("X-Demo-Sub", "admin")
	after := httptest.NewRecorder()
	e.ServeHTTP(after, afterRequest)
	if after.Code != http.StatusOK {
		t.Fatalf("detail after refusal status=%d body=%s", after.Code, after.Body.String())
	}
	if strings.Contains(after.Body.String(), `"preferred_username":"admin"`) {
		t.Fatalf("manual membership was saved despite the refusal: %s", after.Body.String())
	}
}

func containsJSON(body []byte, fragment string) bool {
	return strings.Contains(string(body), fragment)
}
