package usecases

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmmemory "github.com/ambi/idmagic/backend/idmanagement/internal/db_memory"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// 判定は書き込みが新しく加えるロールだけを、組み込みとテナントの定義に照らして見る。
//
//spec:covers REQ-IDMANAGEMENT-116
func TestValidateDefinedRolesJudgesWhatTheWriteAdds(t *testing.T) {
	defined := DefinedRoles{"admin": {}, "system_admin": {}, "catalog:read": {}}
	for _, tt := range []struct {
		name          string
		current, next []string
		refused       bool
	}{
		{"定義済みを加える", nil, []string{"admin", "catalog:read"}, false},
		{"未定義を加える", nil, []string{"catalog:write"}, true},
		{"大文字と小文字だけ違う", nil, []string{"Catalog:read"}, true},
		{"未定義の既存の値を保つ", []string{"legacy"}, []string{"catalog:read", "legacy"}, false},
		{"未定義の既存の値を外す", []string{"legacy"}, []string{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := defined.ValidateAssignment(tt.current, tt.next)
			if tt.refused != (err != nil) {
				t.Fatalf("err=%v, refused=%v", err, tt.refused)
			}
			if tt.refused && (!errors.Is(err, ErrUndefinedRole) || !errors.Is(err, ErrInvalidRole)) {
				t.Fatalf("err=%v; want ErrUndefinedRole wrapping ErrInvalidRole", err)
			}
		})
	}
}

//spec:covers REQ-IDMANAGEMENT-116
func TestLoadDefinedRolesWithoutRepositoryKnowsOnlyBuiltIns(t *testing.T) {
	defined, err := LoadDefinedRoles(context.Background(), nil, "t1")
	if err != nil || len(defined) != 2 {
		t.Fatalf("LoadDefinedRoles(nil) = %v, %v; want the two built-in roles", defined, err)
	}
	if err := defined.ValidateAssignment(nil, []string{"reader"}); !errors.Is(err, ErrUndefinedRole) {
		t.Fatalf("ValidateAssignment(reader) = %v; want ErrUndefinedRole", err)
	}
}

type roleDefinitionHarness struct {
	deps   RoleDefinitionDeps
	repo   *idmmemory.RoleDefinitionRepository
	events []spec.DomainEvent
	inUse  []string
}

func newRoleDefinitionHarness() *roleDefinitionHarness {
	h := &roleDefinitionHarness{repo: idmmemory.NewRoleDefinitionRepository()}
	ids := 0
	h.deps = RoleDefinitionDeps{
		Repo:              h.repo,
		AssignedRoleNames: func(context.Context, string) ([]string, error) { return h.inUse, nil },
		NewID:             func() (string, error) { ids++; return fmt.Sprintf("id-%d", ids), nil },
		Emit:              func(e spec.DomainEvent) error { h.events = append(h.events, e); return nil },
	}
	return h
}

var roleNow = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

//spec:covers REQ-IDMANAGEMENT-112, REQ-IDMANAGEMENT-113
func TestCreateRoleDefinition(t *testing.T) {
	h := newRoleDefinitionHarness()
	ctx := context.Background()
	def, err := CreateRoleDefinition(ctx, h.deps, CreateRoleDefinitionInput{TenantID: "t1", ActorUserID: "u1", Name: " catalog:read ", Description: " 読む ", Now: roleNow})
	if err != nil || def.Name != "catalog:read" || def.Description != "読む" || def.ID != "id-1" || def.BuiltIn {
		t.Fatalf("CreateRoleDefinition = %+v, %v", def, err)
	}
	created, ok := h.events[0].(*idmdomain.RoleDefinitionCreated)
	if len(h.events) != 1 || !ok || created.RoleDefinitionID != "id-1" || created.Name != "catalog:read" || created.ActorUserID != "u1" || created.TenantID != "t1" {
		t.Fatalf("events = %+v", h.events)
	}
	for _, tt := range []struct {
		name string
		want error
	}{
		{"Catalog:Read", ErrRoleDefinitionConflict},
		{"ADMIN", ErrRoleDefinitionConflict},
		{"has space", idmdomain.ErrInvalidRoleDefinition},
	} {
		if _, err := CreateRoleDefinition(ctx, h.deps, CreateRoleDefinitionInput{TenantID: "t1", Name: tt.name, Now: roleNow}); !errors.Is(err, tt.want) {
			t.Errorf("CreateRoleDefinition(%q) = %v; want %v", tt.name, err, tt.want)
		}
	}
	if len(h.events) != 1 {
		t.Fatalf("refused creations emitted events: %+v", h.events)
	}
	list, err := ListRoleDefinitions(ctx, h.deps, "t1")
	if err != nil || len(list) != 3 || list[0].Name != "admin" || list[1].Name != "catalog:read" || list[2].Name != "system_admin" {
		t.Fatalf("ListRoleDefinitions = %+v, %v; want admin, catalog:read, system_admin", list, err)
	}
	if other, _ := ListRoleDefinitions(ctx, h.deps, "t2"); len(other) != 2 {
		t.Fatalf("ListRoleDefinitions(t2) = %+v; want built-ins only", other)
	}
}

//spec:covers REQ-IDMANAGEMENT-113: 組み込みを含めて 1000 件の定義があれば拒否する。
func TestCreateRoleDefinitionRefusesAtLimit(t *testing.T) {
	h := newRoleDefinitionHarness()
	ctx := context.Background()
	for i := range idmdomain.MaxRoleDefinitions - len(idmdomain.BuiltInRoleDefinitions("t1")) {
		if _, err := CreateRoleDefinition(ctx, h.deps, CreateRoleDefinitionInput{TenantID: "t1", Name: fmt.Sprintf("r%d", i), Now: roleNow}); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if _, err := CreateRoleDefinition(ctx, h.deps, CreateRoleDefinitionInput{TenantID: "t1", Name: "one-more", Now: roleNow}); !errors.Is(err, ErrRoleDefinitionLimitExceeded) {
		t.Fatalf("create past limit = %v; want ErrRoleDefinitionLimitExceeded", err)
	}
}

//spec:covers REQ-IDMANAGEMENT-114
func TestUpdateRoleDefinition(t *testing.T) {
	h := newRoleDefinitionHarness()
	ctx := context.Background()
	def, _ := CreateRoleDefinition(ctx, h.deps, CreateRoleDefinitionInput{TenantID: "t1", Name: "reader", Now: roleNow})
	later := roleNow.Add(time.Hour)
	updated, err := UpdateRoleDefinition(ctx, h.deps, UpdateRoleDefinitionInput{TenantID: "t1", ActorUserID: "u1", ID: def.ID, Description: "閲覧", Now: later})
	if err != nil || updated.Description != "閲覧" || !updated.UpdatedAt.Equal(later) {
		t.Fatalf("UpdateRoleDefinition = %+v, %v", updated, err)
	}
	event, ok := h.events[len(h.events)-1].(*idmdomain.RoleDefinitionUpdated)
	if !ok || event.Name != "reader" || len(event.ChangedFields) != 1 || event.ChangedFields[0] != "description" {
		t.Fatalf("last event = %+v", h.events[len(h.events)-1])
	}
	emitted := len(h.events)
	for _, tt := range []struct {
		in   UpdateRoleDefinitionInput
		want error
	}{
		{UpdateRoleDefinitionInput{TenantID: "t1", ID: idmdomain.BuiltInRoleDefinitionIDPrefix + "admin"}, ErrRoleDefinitionBuiltIn},
		{UpdateRoleDefinitionInput{TenantID: "t2", ID: def.ID}, idmports.ErrRoleDefinitionNotFound},
		{UpdateRoleDefinitionInput{TenantID: "t1", ID: def.ID, Description: string(make([]rune, 501))}, idmdomain.ErrInvalidRoleDefinition},
	} {
		if _, err := UpdateRoleDefinition(ctx, h.deps, tt.in); !errors.Is(err, tt.want) {
			t.Errorf("UpdateRoleDefinition(%+v) = %v; want %v", tt.in.ID, err, tt.want)
		}
	}
	if len(h.events) != emitted {
		t.Fatalf("refused updates emitted events")
	}
}

//spec:covers REQ-IDMANAGEMENT-115
func TestDeleteRoleDefinition(t *testing.T) {
	h := newRoleDefinitionHarness()
	ctx := context.Background()
	def, _ := CreateRoleDefinition(ctx, h.deps, CreateRoleDefinitionInput{TenantID: "t1", Name: "reader", Now: roleNow})
	h.inUse = []string{"admin", "reader"}
	emitted := len(h.events)
	for _, tt := range []struct {
		in   DeleteRoleDefinitionInput
		want error
	}{
		{DeleteRoleDefinitionInput{TenantID: "t1", ID: def.ID}, ErrRoleDefinitionInUse},
		{DeleteRoleDefinitionInput{TenantID: "t1", ID: idmdomain.BuiltInRoleDefinitionIDPrefix + "system_admin"}, ErrRoleDefinitionBuiltIn},
		{DeleteRoleDefinitionInput{TenantID: "t2", ID: def.ID}, idmports.ErrRoleDefinitionNotFound},
	} {
		if err := DeleteRoleDefinition(ctx, h.deps, tt.in); !errors.Is(err, tt.want) {
			t.Errorf("DeleteRoleDefinition(%s, %s) = %v; want %v", tt.in.TenantID, tt.in.ID, err, tt.want)
		}
	}
	if len(h.events) != emitted {
		t.Fatalf("refused deletions emitted events")
	}
	h.inUse = []string{"admin"}
	if err := DeleteRoleDefinition(ctx, h.deps, DeleteRoleDefinitionInput{TenantID: "t1", ActorUserID: "u1", ID: def.ID, Now: roleNow}); err != nil {
		t.Fatalf("DeleteRoleDefinition: %v", err)
	}
	deleted, ok := h.events[len(h.events)-1].(*idmdomain.RoleDefinitionDeleted)
	if !ok || deleted.Name != "reader" || deleted.RoleDefinitionID != def.ID {
		t.Fatalf("last event = %+v", h.events[len(h.events)-1])
	}
}
