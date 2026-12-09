package usecases

// テナントのロールの定義の操作と、定義のないロールの割り当ての判定。
// 字句の正規化 (NormalizeRoles) と予約ロールの判定 (ValidateRoleAssignment) とは別の判定として置く。

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// undefinedRoleError は ErrInvalidRole としても判定できる、定義のないロールの拒否である。
// 管理 API は invalid_role、CSV は invalid_roles へ対応付ける。
type undefinedRoleError struct{}

func (undefinedRoleError) Error() string        { return "role is not defined in the tenant" }
func (undefinedRoleError) Is(target error) bool { return target == ErrInvalidRole }

var (
	// ErrUndefinedRole は、定義のないロールを新しく割り当てる書き込みで返る。
	ErrUndefinedRole               error = undefinedRoleError{}
	ErrRoleDefinitionConflict            = errors.New("role definition with the same name already exists")
	ErrRoleDefinitionLimitExceeded       = errors.New("role definition limit exceeded")
	ErrRoleDefinitionBuiltIn             = errors.New("built-in role definition cannot be changed")
	ErrRoleDefinitionInUse               = errors.New("role definition is assigned to users or groups")
)

// DefinedRoles は、組み込みの定義とテナントの定義の名前の集合である。
type DefinedRoles map[string]struct{}

// LoadDefinedRoles は tenantID で割り当てられるロールの名前を返す。repo が nil なら組み込みの定義だけを返し、
// 配線の漏れがあっても未定義のロールを通さない。
func LoadDefinedRoles(ctx context.Context, repo idmports.RoleDefinitionRepository, tenantID string) (DefinedRoles, error) {
	defined := DefinedRoles{}
	for _, def := range idmdomain.BuiltInRoleDefinitions(tenantID) {
		defined[def.Name] = struct{}{}
	}
	if repo == nil {
		return defined, nil
	}
	defs, err := repo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, def := range defs {
		defined[def.Name] = struct{}{}
	}
	return defined, nil
}

// ValidateAssignment は、current から next への書き込みが新しく加えるロールに定義があるかを返す。
// 対象がすでに持つロールは、定義がなくても拒否しない（REQ-IDMANAGEMENT-116）。
func (d DefinedRoles) ValidateAssignment(current, next []string) error {
	for _, role := range next {
		if slices.Contains(current, role) {
			continue
		}
		if _, ok := d[role]; !ok {
			return fmt.Errorf("%w: %q", ErrUndefinedRole, role)
		}
	}
	return nil
}

// RoleDefinitionDeps は定義の操作の依存である。
type RoleDefinitionDeps struct {
	Repo idmports.RoleDefinitionRepository
	// AssignedRoleNames は、削除されていない User と Group が持つロールの名前を返す。削除の使用中の判定が使う。
	AssignedRoleNames func(ctx context.Context, tenantID string) ([]string, error)
	NewID             func() (string, error)
	Emit              func(spec.DomainEvent) error
}

// ListRoleDefinitions は組み込みの定義とテナントの定義を名前の昇順で返す。
func ListRoleDefinitions(ctx context.Context, deps RoleDefinitionDeps, tenantID string) ([]idmdomain.RoleDefinition, error) {
	stored, err := deps.Repo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	defs := append(idmdomain.BuiltInRoleDefinitions(tenantID), stored...)
	slices.SortStableFunc(defs, func(a, b idmdomain.RoleDefinition) int { return strings.Compare(a.Name, b.Name) })
	return defs, nil
}

type CreateRoleDefinitionInput struct {
	TenantID, ActorUserID, Name, Description string
	Now                                      time.Time
}

// CreateRoleDefinition は名前の規則、大文字と小文字を区別しない一意性、件数の上限を満たす定義を保存する。
func CreateRoleDefinition(ctx context.Context, deps RoleDefinitionDeps, in CreateRoleDefinitionInput) (*idmdomain.RoleDefinition, error) {
	name, description, err := idmdomain.ValidateNewRoleDefinition(in.Name, in.Description)
	if err != nil {
		return nil, err
	}
	id, err := deps.NewID()
	if err != nil {
		return nil, err
	}
	def := idmdomain.RoleDefinition{
		ID: id, TenantID: in.TenantID, Name: name, Description: description, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	builtIns := idmdomain.BuiltInRoleDefinitions(in.TenantID)
	err = deps.Repo.Create(ctx, def, func(existing []idmdomain.RoleDefinition) error {
		if idmdomain.RoleNameConflicts(builtIns, name) || idmdomain.RoleNameConflicts(existing, name) {
			return ErrRoleDefinitionConflict
		}
		if len(builtIns)+len(existing) >= idmdomain.MaxRoleDefinitions {
			return ErrRoleDefinitionLimitExceeded
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := AdminEmit(deps.Emit, &idmdomain.RoleDefinitionCreated{
		At: in.Now, TenantID: in.TenantID, ActorUserID: in.ActorUserID, RoleDefinitionID: id, Name: name,
	}); err != nil {
		return nil, err
	}
	return &def, nil
}

type UpdateRoleDefinitionInput struct {
	TenantID, ActorUserID, ID, Description string
	Now                                    time.Time
}

// UpdateRoleDefinition はテナントの定義の説明を変える。名前と組み込みの定義は変えない。
func UpdateRoleDefinition(ctx context.Context, deps RoleDefinitionDeps, in UpdateRoleDefinitionInput) (*idmdomain.RoleDefinition, error) {
	if idmdomain.IsBuiltInRoleDefinitionID(in.ID) {
		return nil, ErrRoleDefinitionBuiltIn
	}
	description := strings.TrimSpace(in.Description)
	if err := idmdomain.ValidateRoleDescription(description); err != nil {
		return nil, err
	}
	def, err := deps.Repo.UpdateDescription(ctx, in.TenantID, in.ID, description, in.Now)
	if err != nil {
		return nil, err
	}
	if err := AdminEmit(deps.Emit, &idmdomain.RoleDefinitionUpdated{
		At: in.Now, TenantID: in.TenantID, ActorUserID: in.ActorUserID, RoleDefinitionID: def.ID, Name: def.Name,
		ChangedFields: []string{"description"},
	}); err != nil {
		return nil, err
	}
	return def, nil
}

type DeleteRoleDefinitionInput struct {
	TenantID, ActorUserID, ID string
	Now                       time.Time
}

// DeleteRoleDefinition は、削除されていない User と Group のどれも持たないテナントの定義を消す。
// 使用中の判定と User と Group の保存は別のトランザクションなので、並行した割り当ては残り得る
// （roles.md の実現方式）。
func DeleteRoleDefinition(ctx context.Context, deps RoleDefinitionDeps, in DeleteRoleDefinitionInput) error {
	if idmdomain.IsBuiltInRoleDefinitionID(in.ID) {
		return ErrRoleDefinitionBuiltIn
	}
	defs, err := deps.Repo.List(ctx, in.TenantID)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(defs, func(def idmdomain.RoleDefinition) bool { return def.ID == in.ID })
	if index < 0 {
		return idmports.ErrRoleDefinitionNotFound
	}
	def := defs[index]
	assigned, err := deps.AssignedRoleNames(ctx, in.TenantID)
	if err != nil {
		return err
	}
	if slices.Contains(assigned, def.Name) {
		return ErrRoleDefinitionInUse
	}
	if err := deps.Repo.Delete(ctx, in.TenantID, in.ID); err != nil {
		return err
	}
	return AdminEmit(deps.Emit, &idmdomain.RoleDefinitionDeleted{
		At: in.Now, TenantID: in.TenantID, ActorUserID: in.ActorUserID, RoleDefinitionID: def.ID, Name: def.Name,
	})
}
