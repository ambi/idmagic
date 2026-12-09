package usecases

import (
	"slices"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmmemory "github.com/ambi/idmagic/backend/idmanagement/internal/db_memory"
	usermemory "github.com/ambi/idmagic/backend/idmanagement/internal/user/db_memory"
)

// 行の判定は新しく加えるロールだけを定義と照らすので、導入前の値を保つ行は通り、定義のない値を加える行だけが
// roles 列で拒否される。
//
//spec:covers REQ-IDMANAGEMENT-116: CSV の行が定義のないロールを新しく加えるとき、その行を roles 列の invalid_roles で拒否する。
func TestUserImportRejectsUndefinedRole(t *testing.T) {
	ctx := importPlannerContext()
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	definitions := idmmemory.NewRoleDefinitionRepository()
	if err := definitions.Create(ctx, idmdomain.RoleDefinition{
		ID: "role-billing", TenantID: "acme", Name: "billing", CreatedAt: now, UpdatedAt: now,
	}, func([]idmdomain.RoleDefinition) error { return nil }); err != nil {
		t.Fatal(err)
	}
	users := usermemory.NewUserRepository()
	legacy := importPlannerUser("user-legacy", "legacy")
	legacy.Roles = []string{"old-undefined"}
	users.Seed(legacy)
	deps := importPlannerDeps(users, perUserImportOwnershipGuard{})
	deps.RoleDefinitions = definitions

	plan, err := planUserImportForTest(ctx, deps, "preferred_username,roles\n"+
		"new-defined,billing\n"+
		"new-undefined,payroll\n"+
		"legacy,old-undefined|billing\n"+
		"legacy2,admin\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rowCodes(plan), []string{"created", "rejected:invalid_roles", "updated", "created"}; !slices.Equal(got, want) {
		t.Fatalf("rows=%v; want %v", got, want)
	}
	if column := plan.Rows[1].Error.Column; column != "roles" {
		t.Fatalf("rejected column=%q; want roles", column)
	}
}
