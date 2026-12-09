package idmanagement

import (
	"context"
	"errors"
	"time"

	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupusecases "github.com/ambi/idmagic/backend/idmanagement/internal/group/usecases"
	idmusecases "github.com/ambi/idmagic/backend/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/backend/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// SeedCommands は固定 ID の初期データにも管理操作の検証と作用を適用する。
type SeedCommands struct {
	users  userusecases.AdminUserDeps
	groups groupusecases.AdminGroupDeps
	roles  idmusecases.RoleDefinitionDeps
}

func (m Module) SeedCommands(d LifecycleDeps, emit func(spec.DomainEvent) error) SeedCommands {
	users := m.adminUserDeps(d, emit)
	users.UserMutationCommitter = m.UserMutationCommitter
	groups := groupusecases.AdminGroupDeps{
		GroupRepo: m.GroupRepo, UserRepo: m.UserRepo, GroupAttrSchemaRepo: m.GroupAttrSchemaRepo,
		QuotaRepo: d.QuotaRepo, Emit: emit, ProvisioningNotifier: m.GroupProvisioningNotifier,
		RoleDefinitions: m.RoleDefinitions,
	}
	return SeedCommands{users: users, groups: groups, roles: m.roleDefinitionDeps(groups, emit)}
}

// CreateUser は manifest が指定したロールのうち定義のないものを定義してから、User を作る。
func (c SeedCommands) CreateUser(ctx context.Context, user *userdomain.User, password string) error {
	ctx = tenantports.WithTenantID(ctx, user.TenantID)
	if err := c.ensureRoleDefinitions(ctx, user.TenantID, user.Roles, user.CreatedAt); err != nil {
		return err
	}
	return userusecases.CreateSeedUser(ctx, c.users, user, password)
}

// CreateGroup は manifest が指定したロールのうち定義のないものを定義してから、Group を作る。
func (c SeedCommands) CreateGroup(ctx context.Context, group *groupdomain.Group) error {
	ctx = tenantports.WithTenantID(ctx, group.TenantID)
	if err := c.ensureRoleDefinitions(ctx, group.TenantID, group.Roles, group.CreatedAt); err != nil {
		return err
	}
	return groupusecases.CreateSeedGroup(ctx, c.groups, group)
}

// ensureRoleDefinitions は manifest のロールを説明のない定義にする。manifest は製品が持つ設定なので、
// 管理 API の書き込みと違い、未定義を拒否せずに定義を作る。再実行では既存の定義を変えない。
func (c SeedCommands) ensureRoleDefinitions(ctx context.Context, tenantID string, roles []string, now time.Time) error {
	defined, err := idmusecases.LoadDefinedRoles(ctx, c.roles.Repo, tenantID)
	if err != nil {
		return err
	}
	for _, role := range roles {
		if _, ok := defined[role]; ok {
			continue
		}
		_, err := idmusecases.CreateRoleDefinition(ctx, c.roles, idmusecases.CreateRoleDefinitionInput{
			TenantID: tenantID, ActorUserID: "seed", Name: role, Now: now,
		})
		if err != nil && !errors.Is(err, idmusecases.ErrRoleDefinitionConflict) {
			return err
		}
	}
	return nil
}

func (c SeedCommands) AddGroupMember(ctx context.Context, tenantID, groupID, userID string, now time.Time) error {
	_, err := (groupusecases.GroupMembershipCommands{Deps: c.groups, Actor: "seed"}).SetGroupMembership(ctx, tenantID, groupID, userID, true, now)
	return err
}
