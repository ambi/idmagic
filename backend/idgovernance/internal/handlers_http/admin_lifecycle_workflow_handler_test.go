package handlers_http_test

// 主要ユースケース追跡: REQ-IDGOVERNANCE-001。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idgovernance"
	igmemory "github.com/ambi/idmagic/backend/idgovernance/internal/db_memory"
	"github.com/ambi/idmagic/backend/idmanagement"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	"github.com/labstack/echo/v5"
)

// engineeringGroupID は、alice を手動のメンバーに持つ Group である。Group と所属は IdManagement が
// 所有するので、その保存先へ直接置く。
const engineeringGroupID = "engineering"

func newAdminLifecycleWorkflowHandler(t *testing.T) (*echo.Echo, groupports.GroupRepository) {
	t.Helper()
	userRepo := idmanagement.NewMemoryModule().UserRepo
	workflowRepo := igmemory.NewLifecycleWorkflowRepository()
	groupRepo := idmanagement.NewMemoryModule().GroupRepo
	now := time.Now().UTC()
	tenants := tenancy.NewMemoryModule().TenantRepo
	if err := tenants.Save(context.Background(), &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := groupRepo.Save(context.Background(), &groupdomain.Group{
		ID: engineeringGroupID, TenantID: tenancydomain.DefaultTenantID, Name: "engineering",
		MembershipType: groupdomain.GroupMembershipManual, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := groupRepo.AddMember(context.Background(), &groupdomain.GroupMember{
		GroupID: engineeringGroupID, UserID: "alice", Source: groupdomain.MembershipSourceManual, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	_ = userRepo.Save(context.Background(), &userdomain.User{
		ID: "admin", PreferredUsername: "admin", PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	_ = userRepo.Save(context.Background(), &userdomain.User{
		ID: "alice", PreferredUsername: "alice", PasswordHash: "unused",
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
	})
	e := newGovernanceServer(governanceServer{
		Module:     idgovernance.Module{LifecycleWorkflowRepo: workflowRepo},
		TenantRepo: tenants,
		Routes:     idgovernance.RouteDeps{UserRepo: userRepo, GroupRepo: groupRepo},
	})
	return e, groupRepo
}

func adminJSONRequest(t *testing.T, e *echo.Echo, path, csrf string, cookie *http.Cookie, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, defaultRealmPath(path), bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("X-Demo-Sub", "admin")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	return response
}

// the dry-run endpoint must report the target User's actual current
// state, not the hard-coded "would_change" the handler used to return for
// every action regardless of whether the User already satisfied it.
//
//verify:operation DryRunLifecycleWorkflow: 200 JSON は対象、定義のリビジョン、評価時刻と no_op の試算を返し、不明な対象は 400 の Problem Details で拒否する。
func TestAdminLifecycleWorkflowDryRunReflectsActualUserState(t *testing.T) {
	e, groups := newAdminLifecycleWorkflowHandler(t)
	csrf, cookie := browserCSRF()

	create := adminJSONRequest(t, e, "/api/admin/v1/lifecycle-workflows", csrf, cookie, map[string]any{
		"name":    "Joiner",
		"trigger": map[string]any{"kind": "user_created"},
		"actions": []map[string]any{{"kind": "add_group_member", "group_id": engineeringGroupID}},
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create workflow status=%d body=%s", create.Code, create.Body.String())
	}
	var createdWorkflow struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &createdWorkflow); err != nil {
		t.Fatal(err)
	}

	dryRun := adminJSONRequest(t, e, "/api/admin/v1/lifecycle-workflows/"+createdWorkflow.ID+"/dry-run", csrf, cookie, map[string]any{"target_user_id": "alice"})
	if dryRun.Code != http.StatusOK {
		t.Fatalf("dry_run status=%d body=%s", dryRun.Code, dryRun.Body.String())
	}
	var metadata struct {
		WorkflowID   string    `json:"workflow_id"`
		Revision     int       `json:"revision"`
		TargetUserID string    `json:"target_user_id"`
		EvaluatedAt  time.Time `json:"evaluated_at"`
	}
	if err := json.Unmarshal(dryRun.Body.Bytes(), &metadata); err != nil || metadata.WorkflowID != createdWorkflow.ID || metadata.Revision != 1 || metadata.TargetUserID != "alice" || metadata.EvaluatedAt.IsZero() {
		t.Fatalf("dry run metadata=%+v, error=%v", metadata, err)
	}
	var result struct {
		Steps []struct {
			ActionKind  string `json:"action_kind"`
			WouldChange string `json:"would_change"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(dryRun.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Steps) != 1 || result.Steps[0].ActionKind != "add_group_member" || result.Steps[0].WouldChange != "no_op" {
		t.Fatalf("dry_run steps = %#v, want a single no_op step (alice is already a member)", result.Steps)
	}

	// alice's membership must be untouched by the dry-run.
	members, err := groups.ListMembersByGroup(context.Background(), tenancydomain.DefaultTenantID, engineeringGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || members[0].UserID != "alice" {
		t.Fatalf("dry-run must not mutate membership: members=%#v", members)
	}

	missingUser := adminJSONRequest(t, e, "/api/admin/v1/lifecycle-workflows/"+createdWorkflow.ID+"/dry-run", csrf, cookie, map[string]any{"target_user_id": "no-such-user"})
	if missingUser.Code != http.StatusBadRequest {
		t.Fatalf("dry_run for missing user status=%d body=%s", missingUser.Code, missingUser.Body.String())
	}
	if contentType := missingUser.Header().Get("Content-Type"); contentType != support.ProblemContentType {
		t.Fatalf("dry_run for missing user Content-Type=%q, want %q", contentType, support.ProblemContentType)
	}
	var problem support.Problem
	if err := json.Unmarshal(missingUser.Body.Bytes(), &problem); err != nil {
		t.Fatalf("unmarshal dry_run error body: %v (body=%s)", err, missingUser.Body.String())
	}
	if problem.Type != "urn:idmagic:error:invalid_request" {
		t.Errorf("dry_run for missing user type=%q, want urn:idmagic:error:invalid_request", problem.Type)
	}
}

// 拒否は 403 だけでは足りない。妥当な本文をそのまま送って拒否させ、管理者として
// 一覧を読み直してワークフローが 1 つも増えていないことまで確かめる。
//
//spec:covers REQ-IDGOVERNANCE-014: ライフサイクルワークフローの管理は管理者に限られる。
func TestAdminLifecycleWorkflowRejectsNonAdmin(t *testing.T) {
	e, _ := newAdminLifecycleWorkflowHandler(t)
	csrf, cookie := browserCSRF()

	// 管理者なら通る本文をそのまま使う。拒否以外の理由で作成が失敗しては、拒否が
	// 効いていることの証拠にならない。
	created := jsonRequestAs(t, e, "alice", "/api/admin/v1/lifecycle-workflows", csrf, cookie, map[string]any{
		"name":    "Joiner",
		"trigger": map[string]any{"kind": "user_created"},
		"actions": []map[string]any{{"kind": "add_group_member", "group_id": engineeringGroupID}},
	})
	if created.Code != http.StatusForbidden {
		t.Fatalf("create workflow as a non-admin status=%d body=%s, want 403", created.Code, created.Body.String())
	}

	workflows := listWorkflowsAsAdmin(t, e)
	if len(workflows) != 0 {
		t.Fatalf("workflows = %#v, want the refused create to have left none behind", workflows)
	}

	// 有効化は作成と違い、この経路だけが認可を判定する。管理者が作った draft を
	// "alice" が有効化できないこと、拒否のあとも draft のままであることを確かめる。
	create := adminJSONRequest(t, e, "/api/admin/v1/lifecycle-workflows", csrf, cookie, map[string]any{
		"name":    "Joiner",
		"trigger": map[string]any{"kind": "user_created"},
		"actions": []map[string]any{{"kind": "add_group_member", "group_id": engineeringGroupID}},
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create workflow status=%d body=%s", create.Code, create.Body.String())
	}
	var draft struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &draft); err != nil {
		t.Fatal(err)
	}
	enabled := jsonRequestAs(t, e, "alice", "/api/admin/v1/lifecycle-workflows/"+draft.ID+"/enable", csrf, cookie, map[string]any{
		"expected_revision": 1,
	})
	if enabled.Code != http.StatusForbidden {
		t.Fatalf("enable workflow as a non-admin status=%d body=%s, want 403", enabled.Code, enabled.Body.String())
	}
	workflows = listWorkflowsAsAdmin(t, e)
	if len(workflows) != 1 || workflows[0].Status != draft.Status {
		t.Fatalf("workflows = %#v, want the refused enable to have left the %q workflow alone", workflows, draft.Status)
	}

	// 参照も同じ判定に載る。拒否した後もハンドラーが動き続けると、状態コードは 403 の
	// まま本文に一覧が続く。応答の中身までワークフローに触れていないことを確かめる。
	listedByAlice := httptest.NewRequest(http.MethodGet, defaultRealmPath("/api/admin/v1/lifecycle-workflows"), http.NoBody)
	listedByAlice.Header.Set("X-Demo-Sub", "alice")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, listedByAlice)
	if response.Code != http.StatusForbidden {
		t.Fatalf("list as a non-admin status=%d body=%s, want 403", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "Joiner") {
		t.Fatalf("body = %s, want the refusal to carry no workflow", response.Body.String())
	}
}

func listWorkflowsAsAdmin(t *testing.T, e *echo.Echo) []struct {
	ID     string `json:"id"`
	Status string `json:"status"`
} {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, defaultRealmPath("/api/admin/v1/lifecycle-workflows"), http.NoBody)
	request.Header.Set("X-Demo-Sub", "admin")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body.String())
	}
	var view struct {
		Workflows []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"workflows"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	return view.Workflows
}

// jsonRequestAs は任意の主体として管理 API を呼ぶ。拒否を確かめるには、管理者以外の
// 主体でも同じ経路を通せる必要がある。
func jsonRequestAs(t *testing.T, e *echo.Echo, sub, path, csrf string, cookie *http.Cookie, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, defaultRealmPath(path), bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("X-Demo-Sub", sub)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	return response
}

// defaultRealmPath は bare path を default テナントの正規ロケーション配下へ移す。
// bare path はどのテナントの正規ロケーションでもなくなったため、
// テストのリクエスト先も /realms/default 配下でなければ 404 になる。
func defaultRealmPath(path string) string {
	if strings.HasPrefix(path, "/realms/") {
		return path
	}
	return "/realms/default" + path
}
