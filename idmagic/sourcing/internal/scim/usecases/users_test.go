package usecases_test

// 主要ユースケース追跡: REQ-SOURCING-002。

import (
	"context"
	"errors"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	scimdomain "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/domain"
	scimusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/usecases"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func newScimUsecases(t *testing.T) (*scimusecases.Usecases, userports.UserRepository) {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo
	return scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {})), userRepo
}

const scimTenant = tenancydomain.DefaultTenantID

func TestCreateUserRejectsDuplicateUsername(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	if _, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "dup@example.com"}); err != nil {
		t.Fatal(err)
	}
	_, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "dup@example.com"})
	if !errors.Is(err, scimusecases.ErrDuplicate) {
		t.Fatalf("err=%v, want ErrDuplicate", err)
	}
}

func TestGetUserNotFound(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	if _, err := u.GetUser(ctx, scimTenant, "no-such-id"); !errors.Is(err, scimusecases.ErrNotFound) {
		t.Fatalf("err=%v, want ErrNotFound", err)
	}
}

func TestCreateUserWithEnterpriseExtensionAndManager(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	manager, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "manager@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	managerScimID := manager["id"].(string)

	created, err := u.CreateUser(ctx, scimTenant, map[string]any{
		"userName": "report@example.com",
		scimdomain.EnterpriseUserSchemaURN: map[string]any{
			"employeeNumber": "E-1", "department": "R&D",
			"manager": map[string]any{"value": managerScimID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := created[scimdomain.EnterpriseUserSchemaURN].(map[string]any)
	if !ok {
		t.Fatalf("expected enterprise extension in response, got %#v", created)
	}
	if ext["employeeNumber"] != "E-1" || ext["department"] != "R&D" {
		t.Fatalf("ext=%#v", ext)
	}
	managerRef, ok := ext["manager"].(map[string]any)
	if !ok || managerRef["value"] != managerScimID {
		t.Fatalf("manager=%#v, want value=%s", ext["manager"], managerScimID)
	}
}

func TestCreateUserRejectsUnresolvableManager(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	_, err := u.CreateUser(ctx, scimTenant, map[string]any{
		"userName": "report@example.com",
		scimdomain.EnterpriseUserSchemaURN: map[string]any{
			"manager": map[string]any{"value": "no-such-manager"},
		},
	})
	if _, ok := errors.AsType[*scimdomain.MutationError](err); !ok {
		t.Fatalf("err=%v, want *scimdomain.MutationError", err)
	}
}

func TestUpdateUserFullReplace(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "alice@example.com", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	scimID := created["id"].(string)

	updated, err := u.UpdateUser(ctx, scimTenant, scimID, map[string]any{
		"userName": "alice2@example.com", "active": false,
		"name": map[string]any{"givenName": "Alice", "familyName": "Two", "formatted": "Alice Two"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated["userName"] != "alice2@example.com" || updated["active"] != false {
		t.Fatalf("updated=%#v", updated)
	}
}

// 失敗する書き込みは、保存先が返した User を途中まで書き換えてはいけない。in-memory の
// リポジトリは保存済みの値そのものを返すので、Save を呼ばなくても書き換えが残る。
//
//spec:covers EX-SOURCING-007-03: UpdateUser と PatchUser は、テナントに存在しない manager で失敗したとき、先に適用しうる userName・email・active・employeeNumber の変更も保存先へ残さない。
func TestWriteUserRefusedByAnUnresolvableManagerLeavesTheStoredUserUnchanged(t *testing.T) {
	unknownManager := map[string]any{"manager": map[string]any{"value": "no-such-manager"}}
	writes := map[string]func(*scimusecases.Usecases, string) error{
		"UpdateUser": func(u *scimusecases.Usecases, scimID string) error {
			_, err := u.UpdateUser(context.Background(), scimTenant, scimID, map[string]any{
				"userName": "renamed@example.com", "active": false,
				scimdomain.EnterpriseUserSchemaURN: unknownManager,
			})
			return err
		},
		"PatchUser": func(u *scimusecases.Usecases, scimID string) error {
			_, err := u.PatchUser(context.Background(), scimTenant, scimID, map[string]any{
				"Operations": []any{
					map[string]any{"op": "replace", "path": "userName", "value": "renamed@example.com"},
					map[string]any{"op": "replace", "path": "active", "value": false},
					map[string]any{"op": "remove", "path": "emails"},
					map[string]any{"op": "replace", "path": "employeeNumber", "value": "E-9"},
					map[string]any{"op": "replace", "path": "manager", "value": "no-such-manager"},
				},
			})
			return err
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			u, userRepo := newScimUsecases(t)
			created, err := u.CreateUser(ctx, scimTenant, map[string]any{
				"userName": "kept@example.com",
				"emails":   []any{map[string]any{"value": "kept@example.com", "primary": true}},
			})
			if err != nil {
				t.Fatal(err)
			}

			err = write(u, created["id"].(string))
			if _, ok := errors.AsType[*scimdomain.MutationError](err); !ok {
				t.Fatalf("err=%v, want *scimdomain.MutationError", err)
			}
			stored, err := userRepo.FindByUsername(ctx, scimTenant, "kept@example.com")
			if err != nil || stored == nil {
				t.Fatalf("expected the user to keep its userName, got %v (%v)", stored, err)
			}
			if stored.Email == nil {
				t.Error("email = nil, want kept@example.com")
			} else if *stored.Email != "kept@example.com" {
				t.Errorf("email = %q, want kept@example.com", *stored.Email)
			}
			if stored.Lifecycle.Status != idmdomain.UserStatusActive {
				t.Errorf("status = %s, want %s", stored.Lifecycle.Status, idmdomain.UserStatusActive)
			}
			if value, exists := stored.Attributes["employee_number"]; exists {
				t.Errorf("Attributes[employee_number] = %v, want it absent", value)
			}
		})
	}
}

func TestUpdateUserNotFound(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	if _, err := u.UpdateUser(ctx, scimTenant, "no-such-id", map[string]any{"userName": "x@example.com"}); !errors.Is(err, scimusecases.ErrNotFound) {
		t.Fatalf("err=%v, want ErrNotFound", err)
	}
	if _, err := u.GetUser(ctx, scimTenant, "no-such-id"); !errors.Is(err, scimusecases.ErrNotFound) {
		t.Fatalf("re-read err=%v, want the missing user to remain absent", err)
	}
}

func TestUpdateUserRejectsRenameToExistingUsername(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	if _, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "taken@example.com"}); err != nil {
		t.Fatal(err)
	}
	created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "movable@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = u.UpdateUser(ctx, scimTenant, created["id"].(string), map[string]any{"userName": "taken@example.com"})
	if !errors.Is(err, scimusecases.ErrDuplicate) {
		t.Fatalf("err=%v, want ErrDuplicate", err)
	}
}

func patchOp(op, path string, value any) map[string]any {
	m := map[string]any{"op": op, "path": path}
	if value != nil {
		m["value"] = value
	}
	return m
}

func patchBody(ops ...map[string]any) map[string]any {
	raw := make([]any, len(ops))
	for i, op := range ops {
		raw[i] = op
	}
	return map[string]any{"Operations": raw}
}

func TestPatchUserOperations(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "patchme@example.com", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	scimID := created["id"].(string)

	t.Run("replace userName", func(t *testing.T) {
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "userName", "patched@example.com")))
		if err != nil {
			t.Fatal(err)
		}
		if out["userName"] != "patched@example.com" {
			t.Fatalf("userName=%v", out["userName"])
		}
	})

	t.Run("replace and remove givenName", func(t *testing.T) {
		if _, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "name.givenName", "Pat"))); err != nil {
			t.Fatal(err)
		}
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("remove", "name.givenName", nil)))
		if err != nil {
			t.Fatal(err)
		}
		name := out["name"].(map[string]any)
		if name["givenName"] != "" {
			t.Fatalf("givenName=%v, want cleared", name["givenName"])
		}
	})

	t.Run("remove name clears the whole name object", func(t *testing.T) {
		if _, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "name", map[string]any{"givenName": "G", "familyName": "F", "formatted": "G F"}))); err != nil {
			t.Fatal(err)
		}
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("remove", "name", nil)))
		if err != nil {
			t.Fatal(err)
		}
		name := out["name"].(map[string]any)
		if name["givenName"] != "" || name["familyName"] != "" || name["formatted"] != "" {
			t.Fatalf("name=%#v, want fully cleared", name)
		}
	})

	t.Run("active toggles and remove reactivates", func(t *testing.T) {
		if _, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "active", false))); err != nil {
			t.Fatal(err)
		}
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("remove", "active", nil)))
		if err != nil {
			t.Fatal(err)
		}
		if out["active"] != true {
			t.Fatalf("active=%v, want true after remove", out["active"])
		}
	})

	t.Run("emails replace and remove", func(t *testing.T) {
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "emails", []any{
			map[string]any{"value": "new@example.com", "primary": true},
		})))
		if err != nil {
			t.Fatal(err)
		}
		emails := out["emails"].([]map[string]any)
		if len(emails) != 1 || emails[0]["value"] != "new@example.com" {
			t.Fatalf("emails=%#v", emails)
		}
		out, err = u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("remove", "emails", nil)))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := out["emails"]; ok {
			t.Fatalf("expected emails omitted after remove, got %#v", out["emails"])
		}
	})

	t.Run("employeeNumber and department set and remove", func(t *testing.T) {
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(
			patchOp("replace", "employeeNumber", "E-9"),
			patchOp("replace", "department", "Ops"),
		))
		if err != nil {
			t.Fatal(err)
		}
		ext := out[scimdomain.EnterpriseUserSchemaURN].(map[string]any)
		if ext["employeeNumber"] != "E-9" || ext["department"] != "Ops" {
			t.Fatalf("ext=%#v", ext)
		}
		out, err = u.PatchUser(ctx, scimTenant, scimID, patchBody(
			patchOp("remove", "employeeNumber", nil), patchOp("remove", "department", nil),
		))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := out[scimdomain.EnterpriseUserSchemaURN]; ok {
			t.Fatalf("expected extension omitted once empty, got %#v", out)
		}
	})

	t.Run("manager set and remove", func(t *testing.T) {
		manager, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "boss@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		out, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "manager", map[string]any{"value": manager["id"]})))
		if err != nil {
			t.Fatal(err)
		}
		ext := out[scimdomain.EnterpriseUserSchemaURN].(map[string]any)
		if ext["manager"].(map[string]any)["value"] != manager["id"] {
			t.Fatalf("manager=%#v", ext["manager"])
		}
		out, err = u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("remove", "manager", nil)))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := out[scimdomain.EnterpriseUserSchemaURN]; ok {
			t.Fatalf("expected extension omitted once manager cleared, got %#v", out)
		}
	})

	t.Run("unresolvable manager is rejected before any mutation", func(t *testing.T) {
		_, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "manager", map[string]any{"value": "ghost"})))
		if _, ok := errors.AsType[*scimdomain.MutationError](err); !ok {
			t.Fatalf("err=%v, want *scimdomain.MutationError", err)
		}
	})

	t.Run("rejects a rename to an existing userName", func(t *testing.T) {
		if _, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "taken2@example.com"}); err != nil {
			t.Fatal(err)
		}
		_, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "userName", "taken2@example.com")))
		if !errors.Is(err, scimusecases.ErrDuplicate) {
			t.Fatalf("err=%v, want ErrDuplicate", err)
		}
	})
}

func TestPatchUserNotFound(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	_, err := u.PatchUser(ctx, scimTenant, "no-such-id", patchBody(patchOp("replace", "active", true)))
	if !errors.Is(err, scimusecases.ErrNotFound) {
		t.Fatalf("err=%v, want ErrNotFound", err)
	}
}

func TestDeleteUserSoftDeletes(t *testing.T) {
	ctx := context.Background()
	u, userRepo := newScimUsecases(t)
	created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "gone@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := u.DeleteUser(ctx, scimTenant, created["id"].(string)); err != nil {
		t.Fatal(err)
	}
	users, err := userRepo.FindAll(ctx, scimTenant)
	if err != nil {
		t.Fatal(err)
	}
	var found *userdomain.User
	for _, usr := range users {
		if usr.PreferredUsername == "gone@example.com" {
			found = usr
		}
	}
	if found == nil || found.Lifecycle.Status != idmdomain.UserStatusPendingDeletion {
		t.Fatalf("user=%+v, want status PendingDeletion", found)
	}
}

func TestDeleteUserNotFound(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	if err := u.DeleteUser(ctx, scimTenant, "no-such-id"); err == nil {
		t.Fatal("expected an error for a missing user")
	}
}

func TestListUsersFiltersByUsername(t *testing.T) {
	ctx := context.Background()
	u, _ := newScimUsecases(t)
	if _, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "findme@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "other@example.com"}); err != nil {
		t.Fatal(err)
	}
	result, err := u.ListUsers(ctx, scimTenant, scimusecases.ListQuery{Filter: `userName eq "findme@example.com"`})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || result.Items[0]["userName"] != "findme@example.com" {
		t.Fatalf("result=%+v", result)
	}
}

// scimDeletedFixture は User を 1 件作って SCIM の DELETE で削除し、その SCIM id を返す。
func scimDeletedFixture(ctx context.Context, t *testing.T, u *scimusecases.Usecases, userName string) string {
	t.Helper()
	created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": userName})
	if err != nil {
		t.Fatal(err)
	}
	scimID := created["id"].(string)
	if err := u.DeleteUser(ctx, scimTenant, scimID); err != nil {
		t.Fatal(err)
	}
	return scimID
}

// RFC7644-DELETE-SEMANTICS: 削除済みの User は、SCIM の usecase から見て消えている。
// 判定は述語 1 つに集めてあるが、それを通るかどうかは経路ごとに別の分岐なので、
// 参照、変更、一覧、member 解決、member 射影、manager 解決、manager 射影の
// それぞれを個別に観測する。どれか 1 つで判定を忘れると、その経路だけ削除済みの
// User が見え続ける。
func TestScimDeletedUserIsGoneFromEveryUsecasePath(t *testing.T) {
	ctx := context.Background()

	t.Run("the reading and writing paths report not found", func(t *testing.T) {
		u, _ := newScimUsecases(t)
		scimID := scimDeletedFixture(ctx, t, u, "leaver@example.com")

		if _, err := u.GetUser(ctx, scimTenant, scimID); !errors.Is(err, scimusecases.ErrNotFound) {
			t.Errorf("GetUser err=%v, want ErrNotFound", err)
		}
		if _, err := u.UpdateUser(ctx, scimTenant, scimID, map[string]any{"userName": "leaver@example.com"}); !errors.Is(err, scimusecases.ErrNotFound) {
			t.Errorf("UpdateUser err=%v, want ErrNotFound", err)
		}
		if _, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "active", true))); !errors.Is(err, scimusecases.ErrNotFound) {
			t.Errorf("PatchUser err=%v, want ErrNotFound", err)
		}
		// 二重の削除も 404 にする。DeleteUser は削除前から ErrNotFound ではなく
		// 素の error を返していたので、ここは判定の追加と同時に揃える。
		if err := u.DeleteUser(ctx, scimTenant, scimID); !errors.Is(err, scimusecases.ErrNotFound) {
			t.Errorf("DeleteUser err=%v, want ErrNotFound", err)
		}
	})

	t.Run("the collection skips it without counting it", func(t *testing.T) {
		u, _ := newScimUsecases(t)
		kept, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "kept@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		scimDeletedFixture(ctx, t, u, "removed@example.com")

		result, err := u.ListUsers(ctx, scimTenant, scimusecases.ListQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if result.Total != 1 || len(result.Items) != 1 {
			t.Fatalf("Total=%d len(Items)=%d, want 1 and 1", result.Total, len(result.Items))
		}
		if result.Items[0]["id"] != kept["id"] {
			t.Errorf("Items[0].id=%v, want %v", result.Items[0]["id"], kept["id"])
		}
	})

	t.Run("member resolution refuses it and the group projection hides it", func(t *testing.T) {
		u, _ := newScimUsecases(t)
		staying, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "staying@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		stayingID := staying["id"].(string)
		leavingID := ""
		if created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "leaving@example.com"}); err != nil {
			t.Fatal(err)
		} else {
			leavingID = created["id"].(string)
		}

		group, err := u.CreateGroup(ctx, scimTenant, map[string]any{
			"displayName": "Team",
			"members":     memberOp(stayingID, leavingID),
		})
		if err != nil {
			t.Fatal(err)
		}
		groupID := group["id"].(string)

		if err := u.DeleteUser(ctx, scimTenant, leavingID); err != nil {
			t.Fatal(err)
		}

		read, err := u.GetGroup(ctx, scimTenant, groupID)
		if err != nil {
			t.Fatal(err)
		}
		if members := groupMembers(t, read); len(members) != 1 || members[0] != stayingID {
			t.Errorf("members=%v, want only %q", members, stayingID)
		}

		_, err = u.CreateGroup(ctx, scimTenant, map[string]any{
			"displayName": "Other",
			"members":     memberOp(leavingID),
		})
		if _, ok := errors.AsType[*scimdomain.MutationError](err); !ok {
			t.Errorf("CreateGroup err=%v, want *scimdomain.MutationError", err)
		}
	})

	t.Run("manager resolution refuses it and the user projection hides it", func(t *testing.T) {
		u, _ := newScimUsecases(t)
		managerID := ""
		if created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "manager@example.com"}); err != nil {
			t.Fatal(err)
		} else {
			managerID = created["id"].(string)
		}
		report, err := u.CreateUser(ctx, scimTenant, map[string]any{
			"userName": "report@example.com",
			scimdomain.EnterpriseUserSchemaURN: map[string]any{
				"manager": map[string]any{"value": managerID},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		reportID := report["id"].(string)

		if err := u.DeleteUser(ctx, scimTenant, managerID); err != nil {
			t.Fatal(err)
		}

		read, err := u.GetUser(ctx, scimTenant, reportID)
		if err != nil {
			t.Fatal(err)
		}
		if ext, ok := read[scimdomain.EnterpriseUserSchemaURN].(map[string]any); ok {
			if _, present := ext["manager"]; present {
				t.Errorf("manager=%v, want the reference to a deleted user to be gone", ext["manager"])
			}
		}

		_, err = u.PatchUser(ctx, scimTenant, reportID, patchBody(patchOp("replace", "manager", managerID)))
		if _, ok := errors.AsType[*scimdomain.MutationError](err); !ok {
			t.Errorf("PatchUser err=%v, want *scimdomain.MutationError", err)
		}
	})

	t.Run("a disabled user is not deleted", func(t *testing.T) {
		// 判定を Active でないことと書くと、ここが落ちる。無効化は active: false
		// として表現する状態であり、削除と区別できなくなってはいけない。
		u, _ := newScimUsecases(t)
		created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": "onleave@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		scimID := created["id"].(string)
		if _, err := u.PatchUser(ctx, scimTenant, scimID, patchBody(patchOp("replace", "active", false))); err != nil {
			t.Fatal(err)
		}

		read, err := u.GetUser(ctx, scimTenant, scimID)
		if err != nil {
			t.Fatalf("GetUser err=%v, want a disabled user to stay readable", err)
		}
		if read["active"] != false {
			t.Errorf("active=%v, want false", read["active"])
		}
		result, err := u.ListUsers(ctx, scimTenant, scimusecases.ListQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if result.Total != 1 {
			t.Errorf("Total=%d, want the disabled user to remain listed", result.Total)
		}
	})
}
