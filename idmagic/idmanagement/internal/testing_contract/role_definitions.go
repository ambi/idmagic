package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

// RoleDefinitionFixture は二つのテナントと、空のロールの定義の保存先を持つ。
type RoleDefinitionFixture struct {
	Repo    idmports.RoleDefinitionRepository
	TenantA string
	TenantB string
	NewID   func() string
}

// RunRoleDefinitions は保存、テナントの分離、check による拒否、説明の更新、削除を確かめる。
func RunRoleDefinitions(t *testing.T, f RoleDefinitionFixture) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 1, 2, 3, 0, time.UTC)
	accept := func([]idmdomain.RoleDefinition) error { return nil }

	reader := idmdomain.RoleDefinition{ID: f.NewID(), TenantID: f.TenantA, Name: "reader", Description: "読む", CreatedAt: now, UpdatedAt: now}
	auditor := idmdomain.RoleDefinition{ID: f.NewID(), TenantID: f.TenantA, Name: "auditor", CreatedAt: now, UpdatedAt: now}
	for _, def := range []idmdomain.RoleDefinition{reader, auditor} {
		if err := f.Repo.Create(ctx, def, accept); err != nil {
			t.Fatalf("Create(%s): %v", def.Name, err)
		}
	}
	var seen []idmdomain.RoleDefinition
	refused := errors.New("refused")
	err := f.Repo.Create(ctx, idmdomain.RoleDefinition{ID: f.NewID(), TenantID: f.TenantA, Name: "writer", CreatedAt: now, UpdatedAt: now},
		func(existing []idmdomain.RoleDefinition) error { seen = existing; return refused })
	if !errors.Is(err, refused) || len(seen) != 2 {
		t.Fatalf("Create with refusing check = %v, check saw %d definitions; want refused after seeing 2", err, len(seen))
	}

	listA, err := f.Repo.List(ctx, f.TenantA)
	if err != nil || len(listA) != 2 || listA[0].Name != "auditor" || listA[1].Name != "reader" {
		t.Fatalf("List(A) = %+v, %v; want auditor and reader in name order", listA, err)
	}
	if listA[1] != reader {
		t.Fatalf("List(A)[1] = %+v; want %+v", listA[1], reader)
	}
	recreated := reader
	recreated.Name, recreated.Description = "recreated", "作り直した"
	testing_invariants.RequireCreateKeepsExisting(t, &recreated,
		func(def *idmdomain.RoleDefinition) error { return f.Repo.Create(ctx, *def, accept) },
		func() (*idmdomain.RoleDefinition, error) {
			defs, err := f.Repo.List(ctx, f.TenantA)
			i := slices.IndexFunc(defs, func(def idmdomain.RoleDefinition) bool { return def.ID == reader.ID })
			if err != nil || i < 0 {
				return nil, err
			}
			return &defs[i], nil
		})
	if listB, err := f.Repo.List(ctx, f.TenantB); err != nil || len(listB) != 0 {
		t.Fatalf("List(B) = %+v, %v; want empty", listB, err)
	}

	later := now.Add(time.Hour)
	updated, err := f.Repo.UpdateDescription(ctx, f.TenantA, reader.ID, "閲覧だけ", later)
	if err != nil || updated.Description != "閲覧だけ" || !updated.UpdatedAt.Equal(later) || !updated.CreatedAt.Equal(now) || updated.Name != "reader" {
		t.Fatalf("UpdateDescription = %+v, %v", updated, err)
	}
	if _, err := f.Repo.UpdateDescription(ctx, f.TenantB, reader.ID, "x", later); !errors.Is(err, idmports.ErrRoleDefinitionNotFound) {
		t.Fatalf("UpdateDescription from another tenant = %v; want ErrRoleDefinitionNotFound", err)
	}

	if err := f.Repo.Delete(ctx, f.TenantB, reader.ID); !errors.Is(err, idmports.ErrRoleDefinitionNotFound) {
		t.Fatalf("Delete from another tenant = %v; want ErrRoleDefinitionNotFound", err)
	}
	if err := f.Repo.Delete(ctx, f.TenantA, reader.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := f.Repo.Delete(ctx, f.TenantA, reader.ID); !errors.Is(err, idmports.ErrRoleDefinitionNotFound) {
		t.Fatalf("second Delete = %v; want ErrRoleDefinitionNotFound", err)
	}
	if listA, _ := f.Repo.List(ctx, f.TenantA); len(listA) != 1 || listA[0].Name != "auditor" {
		t.Fatalf("List(A) after delete = %+v; want auditor only", listA)
	}
}
