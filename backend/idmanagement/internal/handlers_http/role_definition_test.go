package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	agentmemory "github.com/ambi/idmagic/backend/idmanagement/internal/agent/db_memory"
	idmmemory "github.com/ambi/idmagic/backend/idmanagement/internal/db_memory"
	groupmemory "github.com/ambi/idmagic/backend/idmanagement/internal/group/db_memory"
	"github.com/ambi/idmagic/backend/idmanagement/internal/testing_server"
	usermemory "github.com/ambi/idmagic/backend/idmanagement/internal/user/db_memory"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/security/testing_passwords"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/labstack/echo/v5"
)

// roleDefinitionServer は、ロールの定義を製品と同じメモリの保存先に置く管理 API である。
type roleDefinitionServer struct {
	echo   *echo.Echo
	users  *usermemory.UserRepository
	groups *groupmemory.GroupRepository
	events *[]spec.DomainEvent
	csrf   string
	cookie *http.Cookie
}

// newRoleDefinitionServer は admin の管理者、ロールを持たない User の bob、Group の engineering を置く。
func newRoleDefinitionServer(t *testing.T) roleDefinitionServer {
	t.Helper()
	users := usermemory.NewUserRepository()
	groups := groupmemory.NewGroupRepository()
	now := time.Now().UTC()
	users.Seed(&userdomain.User{
		ID: "admin", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin", PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	users.Seed(&userdomain.User{
		ID: "bob", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "bob", PasswordHash: "unused",
		Roles: []string{}, CreatedAt: now, UpdatedAt: now,
	})
	if err := groups.Save(t.Context(), &groupdomain.Group{
		ID: "engineering", TenantID: tenancydomain.DefaultTenantID, Name: "engineering", Roles: []string{},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	events := &[]spec.DomainEvent{}
	e := testing_server.New(testing_server.Server{
		Deps: support.Deps{
			PaginationCodec: support.NewCursorCodec([]byte("role-definition-pagination-secret")),
			Emit:            func(event spec.DomainEvent) { *events = append(*events, event) },
		},
		Module: idmanagement.Module{
			UserRepo: users, GroupRepo: groups, AgentRepo: agentmemory.NewAgentRepository(),
			EmailChangeTokenStore: usermemory.NewEmailChangeTokenStore(users),
			RoleDefinitions:       idmmemory.NewRoleDefinitionRepository(),
		},
		Routes: idmanagement.RouteDeps{
			LifecycleDeps: idmanagement.LifecycleDeps{
				ConsentRepo:    oauth2.NewMemoryModule().ConsentRepo,
				PasswordHasher: testing_passwords.NewHasher(), PasswordHistoryRepo: authentication.NewMemoryModule(nil).PasswordHistoryRepo,
			},
			ClientRepo:  oauth2.NewMemoryModule().ClientRepo,
			EmailSender: mockEmailSender{},
		},
		AuthnResolver: authentication.DemoHeaderResolver{},
	})
	csrf, cookie := adminCSRF(t, e)
	return roleDefinitionServer{echo: e, users: users, groups: groups, events: events, csrf: csrf, cookie: cookie}
}

func (s roleDefinitionServer) send(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	rec := adminJSONRequest(t, s.echo, method, path, s.csrf, s.cookie, body)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: body=%s: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

func (s roleDefinitionServer) createDefinition(t *testing.T, name string) string {
	t.Helper()
	status, body := s.send(t, http.MethodPost, "/api/admin/v1/roles", map[string]any{"name": name, "description": "テスト"})
	if status != http.StatusCreated {
		t.Fatalf("create %q status=%d body=%v", name, status, body)
	}
	return body["id"].(string)
}

func (s roleDefinitionServer) definitionNames(t *testing.T) []string {
	t.Helper()
	status, body := s.send(t, http.MethodGet, "/api/admin/v1/roles", nil)
	if status != http.StatusOK {
		t.Fatalf("list status=%d body=%v", status, body)
	}
	var names []string
	for _, item := range body["roles"].([]any) {
		names = append(names, item.(map[string]any)["name"].(string))
	}
	return names
}

func (s roleDefinitionServer) roles(t *testing.T, userID, groupID string) ([]string, []string) {
	t.Helper()
	user, err := s.users.FindBySub(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	group, err := s.groups.FindByID(t.Context(), tenancydomain.DefaultTenantID, groupID)
	if err != nil {
		t.Fatal(err)
	}
	return user.Roles, group.Roles
}

// 書き込みの拒否が対象を変えないことを保存層の読み直しで確かめ、定義の後の同じ書き込みの成功と対で見る。
//
//spec:covers REQ-IDMANAGEMENT-116: 定義のないロールを新しく加える User と Group の書き込みを invalid_role で拒否し、定義の後は受け付ける。
func TestUndefinedRoleWriteIsRejectedUntilDefined(t *testing.T) {
	s := newRoleDefinitionServer(t)
	write := func() (int, map[string]any, int, map[string]any) {
		userStatus, userBody := s.send(t, http.MethodPatch, "/api/admin/v1/users/bob", map[string]any{"roles": []string{"billing"}})
		groupStatus, groupBody := s.send(t, http.MethodPatch, "/api/admin/v1/groups/engineering", map[string]any{"roles": []string{"billing"}})
		return userStatus, userBody, groupStatus, groupBody
	}

	userStatus, userBody, groupStatus, groupBody := write()
	for _, refused := range []struct {
		status int
		body   map[string]any
	}{{userStatus, userBody}, {groupStatus, groupBody}} {
		if refused.status != http.StatusUnprocessableEntity || refused.body["type"] != "urn:idmagic:error:invalid_role" {
			t.Fatalf("undefined role write status=%d body=%v; want 422 invalid_role", refused.status, refused.body)
		}
	}
	if userRoles, groupRoles := s.roles(t, "bob", "engineering"); len(userRoles) != 0 || len(groupRoles) != 0 {
		t.Fatalf("refused writes changed roles: user=%v group=%v", userRoles, groupRoles)
	}

	s.createDefinition(t, "billing")
	userStatus, userBody, groupStatus, groupBody = write()
	if userStatus != http.StatusOK || groupStatus != http.StatusOK {
		t.Fatalf("defined role write user=%d %v group=%d %v", userStatus, userBody, groupStatus, groupBody)
	}
	if userRoles, groupRoles := s.roles(t, "bob", "engineering"); !slices.Equal(userRoles, []string{"billing"}) || !slices.Equal(groupRoles, []string{"billing"}) {
		t.Fatalf("roles after definition: user=%v group=%v", userRoles, groupRoles)
	}
}

// 判定は新しく加える分だけを見るので、導入前の値を持つ User は無編集でも、別の定義済みロールを足しても保存できる。
//
//spec:covers REQ-IDMANAGEMENT-116: 対象がすでに持つ定義のないロールは、保存し直しても拒否しない。
func TestUndefinedRoleWriteKeepsExistingRole(t *testing.T) {
	s := newRoleDefinitionServer(t)
	now := time.Now().UTC()
	s.users.Seed(&userdomain.User{
		ID: "legacy", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "legacy", PasswordHash: "unused",
		Roles: []string{"legacy-role"}, CreatedAt: now, UpdatedAt: now,
	})

	status, body := s.send(t, http.MethodPatch, "/api/admin/v1/users/legacy", map[string]any{"roles": []string{"legacy-role"}})
	if status != http.StatusOK {
		t.Fatalf("resave status=%d body=%v", status, body)
	}
	s.createDefinition(t, "reader")
	status, body = s.send(t, http.MethodPatch, "/api/admin/v1/users/legacy", map[string]any{"roles": []string{"legacy-role", "reader"}})
	if status != http.StatusOK {
		t.Fatalf("add defined role status=%d body=%v", status, body)
	}
	user, err := s.users.FindBySub(t.Context(), "legacy")
	if err != nil || !slices.Equal(user.Roles, []string{"legacy-role", "reader"}) {
		t.Fatalf("legacy roles=%v err=%v", user.Roles, err)
	}
}

// 一覧と発行されたイベントで作成を観測し、衝突と規則違反の拒否が一覧を変えないことを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-113: 名前の規則と大文字と小文字を区別しない一意性を満たす定義だけを作り、RoleDefinitionCreated を発行する。
//spec:covers REQ-IDMANAGEMENT-112: 組み込みの定義とテナントの定義を名前の順に一覧する。
func TestCreateRoleDefinition(t *testing.T) {
	s := newRoleDefinitionServer(t)
	id := s.createDefinition(t, "Catalog.Read")

	if names := s.definitionNames(t); !slices.Equal(names, []string{"Catalog.Read", "admin", "system_admin"}) {
		t.Fatalf("definitions=%v", names)
	}
	var created []string
	for _, event := range *s.events {
		if event.EventType() == "RoleDefinitionCreated" {
			created = append(created, event.EventType())
		}
	}
	if len(created) != 1 || id == "" {
		t.Fatalf("RoleDefinitionCreated events=%d id=%q", len(created), id)
	}

	for _, tc := range []struct {
		name, want string
		status     int
	}{
		{"catalog.read", "urn:idmagic:error:role_definition_conflict", http.StatusConflict},
		{"ADMIN", "urn:idmagic:error:role_definition_conflict", http.StatusConflict},
		{"has space", "urn:idmagic:error:invalid_role_definition", http.StatusUnprocessableEntity},
		{".hidden", "urn:idmagic:error:invalid_role_definition", http.StatusUnprocessableEntity},
	} {
		status, body := s.send(t, http.MethodPost, "/api/admin/v1/roles", map[string]any{"name": tc.name})
		if status != tc.status || body["type"] != tc.want {
			t.Errorf("create %q status=%d body=%v; want %d %s", tc.name, status, body, tc.status, tc.want)
		}
	}
	if names := s.definitionNames(t); len(names) != 3 {
		t.Fatalf("refused creates changed definitions: %v", names)
	}
}

// User と Group のどちらの割り当ても削除を止め、両方を外した後だけ削除できることを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-115: User か Group が持つロールの定義の削除を role_definition_in_use で拒否し、組み込みの定義は消さない。
func TestDeleteRoleDefinitionInUse(t *testing.T) {
	s := newRoleDefinitionServer(t)
	id := s.createDefinition(t, "billing")
	path := "/api/admin/v1/roles/" + id
	assign := func(userRoles, groupRoles []string) {
		t.Helper()
		if status, body := s.send(t, http.MethodPatch, "/api/admin/v1/users/bob", map[string]any{"roles": userRoles}); status != http.StatusOK {
			t.Fatalf("assign user status=%d body=%v", status, body)
		}
		if status, body := s.send(t, http.MethodPatch, "/api/admin/v1/groups/engineering", map[string]any{"roles": groupRoles}); status != http.StatusOK {
			t.Fatalf("assign group status=%d body=%v", status, body)
		}
	}
	refuse := func(stage string) {
		t.Helper()
		status, body := s.send(t, http.MethodDelete, path, nil)
		if status != http.StatusConflict || body["type"] != "urn:idmagic:error:role_definition_in_use" {
			t.Fatalf("%s: delete status=%d body=%v; want 409 role_definition_in_use", stage, status, body)
		}
	}

	assign([]string{"billing"}, []string{})
	refuse("user holds the role")
	assign([]string{}, []string{"billing"})
	refuse("group holds the role")
	assign([]string{}, []string{})

	if status, body := s.send(t, http.MethodDelete, path, nil); status != http.StatusNoContent {
		t.Fatalf("delete unused status=%d body=%v", status, body)
	}
	if names := s.definitionNames(t); slices.Contains(names, "billing") {
		t.Fatalf("definitions after delete=%v", names)
	}
	status, body := s.send(t, http.MethodDelete, "/api/admin/v1/roles/builtin:admin", nil)
	if status != http.StatusConflict || body["type"] != "urn:idmagic:error:role_definition_built_in" {
		t.Fatalf("delete built-in status=%d body=%v", status, body)
	}
}
