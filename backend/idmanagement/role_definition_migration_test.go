package idmanagement_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// 導入前の値を、規則によらず説明のない定義として取り込み、組み込みと削除済みの User の値は取り込まない。
// 再実行しても定義を増やさず、管理者が書いた説明も変えない。
//
//spec:covers REQ-IDMANAGEMENT-116: 導入前から保存されていたロールを定義として取り込み、既存の割り当てを有効なまま保つ。
func TestRegisterUsedRoleDefinitionsMigration(t *testing.T) {
	pool := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, pool)
	other := pgfixtures.SeedTenant(t, pool)
	ctx := tenantports.WithTenant(t.Context(), tenant, "", "")
	identity := idmanagement.NewPostgresModule(pool)

	user := pgfixtures.SeedUser(t, identity.UserRepo, tenant.ID)
	user.Roles = []string{"Admin", "admin", "has space"}
	if err := identity.UserRepo.Save(ctx, user); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	group := &groupdomain.Group{ID: pgfixtures.NewUUID(t), TenantID: tenant.ID, Name: "g", Roles: []string{"catalog:read", "system_admin"}, CreatedAt: now, UpdatedAt: now}
	if err := identity.GroupRepo.Save(ctx, group); err != nil {
		t.Fatal(err)
	}
	// 削除済みの User は匿名化でロールを空にするが、移行は状態でも除くことを確かめる。
	deleted := pgfixtures.SeedUser(t, identity.UserRepo, tenant.ID)
	deleted.Roles = []string{"ghost"}
	deleted.Lifecycle = userdomain.UserLifecycle{Status: idmdomain.UserStatusDeleted}
	if err := identity.UserRepo.Save(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	otherUser := pgfixtures.SeedUser(t, identity.UserRepo, other.ID)
	otherUser.Roles = []string{"auditor"}
	if err := identity.UserRepo.Save(tenantports.WithTenant(t.Context(), other, "", ""), otherUser); err != nil {
		t.Fatal(err)
	}

	_, file, _, _ := runtime.Caller(0)
	migration, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "infra", "schema", "data-migrations", "2026-12-09-register-used-role-definitions.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for run := range 2 {
		//sql:raw データ移行 SQL のファイルを実際の既存行へ適用する。
		if _, err := pool.Exec(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
		defs, err := identity.RoleDefinitions.List(ctx, tenant.ID)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, def := range defs {
			names = append(names, def.Name)
		}
		if want := []string{"Admin", "catalog:read", "has space"}; !slices.Equal(names, want) {
			t.Fatalf("run %d: definitions = %v; want %v", run, names, want)
		}
		if run == 0 {
			if _, err := identity.RoleDefinitions.UpdateDescription(ctx, tenant.ID, defs[1].ID, "読む", now); err != nil {
				t.Fatal(err)
			}
		} else if defs[1].Description != "読む" {
			t.Fatalf("rerun changed a description: %+v", defs[1])
		}
		otherDefs, err := identity.RoleDefinitions.List(ctx, other.ID)
		if err != nil || len(otherDefs) != 1 || otherDefs[0].Name != "auditor" {
			t.Fatalf("other tenant definitions = %+v, %v", otherDefs, err)
		}
	}
}
