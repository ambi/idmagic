package handlers_http_test

// 主要ユースケース追跡: REQ-IDMANAGEMENT-015。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmtestcontract "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_contract"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/authentication"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func newAdminGroupHandler(t *testing.T) (*echo.Echo, *pgstore.GroupRepository) {
	t.Helper()
	userRepo := pgstore.NewUserRepository(t)
	groupRepo := pgstore.NewGroupRepository(t)
	now := time.Now().UTC()
	userRepo.Seed(&userdomain.User{
		ID: pgstore.ID("admin"), PreferredUsername: "admin", PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	userRepo.Seed(&userdomain.User{
		ID: pgstore.ID("alice"), PreferredUsername: "alice", PasswordHash: "unused",
		Roles: []string{}, CreatedAt: now, UpdatedAt: now,
	})
	e := newModuleServer(moduleServer{
		PaginationCodec: support.NewCursorCodec([]byte("test-pagination-secret")),
		Module: idmanagement.Module{
			UserRepo: userRepo, GroupRepo: groupRepo, RoleDefinitions: idmtestcontract.CommonDefinedRoles(),
		},
		AuthnResolver: authentication.DemoHeaderResolver{},
	})
	return e, groupRepo
}

func adminGroupCount(t *testing.T, e *echo.Echo) int {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups", http.NoBody)
	request.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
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
	request.Header.Set("X-Demo-Sub", pgstore.ID("alice"))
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

	add := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/members/"+pgstore.ID("alice"), csrf, cookie, nil)
	if add.Code != http.StatusNoContent {
		t.Fatalf("add member status=%d body=%s", add.Code, add.Body.String())
	}
	// 冪等な再追加も 204
	if again := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/members/"+pgstore.ID("alice"), csrf, cookie, nil); again.Code != http.StatusNoContent {
		t.Fatalf("idempotent add status=%d", again.Code)
	}

	groupsResp := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/users/"+pgstore.ID("alice")+"/groups", http.NoBody)
	groupsResp.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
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

// ロール集計はページではなく全所属から算出される。
// effective_roles を照合する。
//
//spec:covers REQ-IDMANAGEMENT-108: 所属グループは (name, id) のキーセットでページングし、
//verify:operation ListUserGroups: limit=1 の各ページの本文と Link の rel、全ページでの
func TestListUserGroupsPaginatesThroughLinkCursors(t *testing.T) {
	e, _ := newAdminGroupHandler(t)
	csrf, cookie := adminCSRF(t, e)
	for _, seed := range []struct{ name, role string }{
		{"a-first", "dev"}, {"b-second", "helpdesk"}, {"c-third", "support"},
	} {
		create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie,
			map[string]any{"name": seed.name, "roles": []string{seed.role}})
		if create.Code != http.StatusCreated {
			t.Fatalf("create %s status=%d body=%s", seed.name, create.Code, create.Body.String())
		}
		var created struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		add := adminJSONRequest(t, e, http.MethodPost,
			"/api/admin/v1/groups/"+created.ID+"/members/"+pgstore.ID("alice"), csrf, cookie, nil)
		if add.Code != http.StatusNoContent {
			t.Fatalf("add member status=%d body=%s", add.Code, add.Body.String())
		}
	}

	list := func(query string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet,
			"/realms/default/api/admin/v1/users/"+pgstore.ID("alice")+"/groups"+query, http.NoBody)
		request.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, request)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		return rec
	}
	pageNames := func(rec *httptest.ResponseRecorder) ([]string, []string) {
		t.Helper()
		var view struct {
			Groups []struct {
				Name string `json:"name"`
			} `json:"groups"`
			EffectiveRoles []string `json:"effective_roles"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(view.Groups))
		for _, group := range view.Groups {
			names = append(names, group.Name)
		}
		return names, view.EffectiveRoles
	}

	first := list("?limit=1")
	names, roles := pageNames(first)
	if !slices.Equal(names, []string{"a-first"}) {
		t.Fatalf("first page=%v", names)
	}
	// ロール集計は最初のページだけでなく全所属から算出される。
	if !slices.Equal(roles, []string{"dev", "helpdesk", "support"}) {
		t.Fatalf("effective_roles=%v, want all three roles", roles)
	}
	next := linkCursor(t, first.Header(), "next")
	if next == "" {
		t.Fatal("first page must offer next")
	}

	second := list("?limit=1&cursor=" + url.QueryEscape(next))
	names, _ = pageNames(second)
	if !slices.Equal(names, []string{"b-second"}) {
		t.Fatalf("second page=%v", names)
	}
	next = linkCursor(t, second.Header(), "next")

	third := list("?limit=1&cursor=" + url.QueryEscape(next))
	names, _ = pageNames(third)
	if !slices.Equal(names, []string{"c-third"}) {
		t.Fatalf("third page=%v", names)
	}
	if linkCursor(t, third.Header(), "next") != "" {
		t.Fatal("last page must not offer next")
	}
	prev := linkCursor(t, third.Header(), "prev")
	if prev == "" {
		t.Fatal("last page must offer prev")
	}
	back := list("?limit=1&cursor=" + url.QueryEscape(prev))
	if names, _ = pageNames(back); !slices.Equal(names, []string{"b-second"}) {
		t.Fatalf("prev page=%v, want [b-second]", names)
	}

	// 別の User に発行したカーソルを持ち出しても拒否される。
	foreign := httptest.NewRequest(http.MethodGet,
		"/realms/default/api/admin/v1/users/admin/groups?limit=1&cursor="+url.QueryEscape(prev), http.NoBody)
	foreign.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, foreign)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cursor under a different user: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// linkCursor は Link ヘッダーから rel のカーソル値を取る。rel がなければ空を返す。
func linkCursor(t *testing.T, header http.Header, rel string) string {
	t.Helper()
	for link := range strings.SplitSeq(header.Get("Link"), ",") {
		if !strings.Contains(link, `rel="`+rel+`"`) {
			continue
		}
		_, cursor, found := strings.Cut(link, "cursor=")
		if !found {
			t.Fatalf("%s link has no cursor: %s", rel, link)
		}
		if end := strings.IndexAny(cursor, "&>"); end >= 0 {
			cursor = cursor[:end]
		}
		return cursor
	}
	return ""
}

// alice をグループ経由で admin にすると admin API を通過できる (effective roles)。
func TestGroupDerivedAdminRolePassesRBAC(t *testing.T) {
	e, groupRepo := newAdminGroupHandler(t)
	ctx := httptest.NewRequest(http.MethodGet, "/realms/default/", http.NoBody).Context()
	group := &groupdomain.Group{ID: pgstore.ID("group_admins"), TenantID: tenancydomain.DefaultTenantID, Name: "admins", Roles: []string{"admin"}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := groupRepo.Create(ctx, group); err != nil {
		t.Fatal(err)
	}
	if _, err := groupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: group.ID, UserID: pgstore.ID("alice"), CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups", http.NoBody)
	request.Header.Set("X-Demo-Sub", pgstore.ID("alice"))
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
		"expression": `user.preferred_username == "alice"`, "user_ids": []string{pgstore.ID("alice")},
	})
	if preview.Code != http.StatusOK || !containsJSON(preview.Body.Bytes(), `"matched":true`) {
		t.Fatalf("preview status=%d body=%s", preview.Code, preview.Body.String())
	}
	enable := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+created.ID+"/dynamic-rule/enable", csrf, cookie, nil)
	if enable.Code != http.StatusOK {
		t.Fatalf("enable status=%d body=%s", enable.Code, enable.Body.String())
	}
	detailRequest := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/groups/"+created.ID, http.NoBody)
	detailRequest.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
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
	afterRequest.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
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
