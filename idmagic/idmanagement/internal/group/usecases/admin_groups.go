package usecases

// 管理者向け Group ライフサイクル操作と user-group membership。
// SCL IdManagement モジュールが所有する admin インターフェース群:
// ListGroups / GetGroup / CreateGroup / UpdateGroup / DeleteGroup /
// AddGroupMember / RemoveGroupMember / ListUserGroups。
//
// すべての操作は tenantports.TenantID(ctx) のテナント境界に閉じ、cross-tenant な
// 参照・所属は reject する。effective_roles = union(user.roles, group.roles)。

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	ErrGroupNotFound            = errors.New("group not found")
	ErrGroupNameConflict        = errors.New("group name already exists")
	ErrGroupNameEmpty           = errors.New("group name is required")
	ErrDynamicMembershipManaged = errors.New("dynamic membership is managed by rule")
	// ErrInvalidEmail is returned when Group.Email does not parse as a mail address.
	ErrInvalidEmail = errors.New("email is not a valid address")
	// ErrInvalidAttribute is returned when Group.Attributes does not conform to the
	// tenant's effective TenantGroupAttributeSchema.
	ErrInvalidAttribute = errors.New("attribute does not conform to schema")
	// ErrGroupMemberTypeMismatch は成員の種類と合わない所属、設定、操作を表す (REQ-IDMANAGEMENT-117)。
	ErrGroupMemberTypeMismatch = groupdomain.ErrGroupMemberTypeMismatch
	// ErrAgentNotFound は、存在しない、別テナントの、または killed の Agent の追加を表す。
	ErrAgentNotFound = errors.New("agent not found")
)

type AdminGroupDeps struct {
	GroupRepo groupports.GroupRepository
	UserRepo  userports.UserRepository
	Emit      func(spec.DomainEvent) error
	// QuotaRepo enforces the tenant's Hard Quota on groups.
	// nil skips enforcement (e.g. wiring gaps in tests/tools not yet updated);
	// production bootstrap always sets it.
	QuotaRepo tenantports.QuotaRepository
	// GroupAttrSchemaRepo validates Group.Attributes against the tenant's
	// TenantGroupAttributeSchema. nil rejects any non-empty Attributes (there is no
	// builtin catalog to fall back to, unlike User's AttrSchemaRepo).
	GroupAttrSchemaRepo groupports.TenantGroupAttributeSchemaRepository
	// ProvisioningNotifier reports a committed Group mutation to outbound
	// Provisioning, mirroring the User side. nil means outbound provisioning is
	// not wired. Whether a delivery results is the connection's decision
	// (push_groups and its GroupPushConfig), not this call's.
	ProvisioningNotifier groupports.ProvisioningNotifier
	// RoleDefinitions はロールの書き込みが新しく加えるロールを照らす定義の保存先である。nil なら組み込みの
	// 定義だけを割り当てられる。
	RoleDefinitions idmports.RoleDefinitionRepository
	// AgentRepo はエージェントの Group へ加える Agent を確かめる先である。nil なら Agent を加えられない。
	AgentRepo agentports.AgentRepository
}

// notifyProvisioning は Group の確定後に通知し、失敗を呼び出し元へ返す。
// Provisioning は別のトランザクションでタスクを作るため、通知の失敗で Group の変更は取り消されない。
// エージェントの Group は下流へ通知しない。SCIM は Agent を表せないためである (REQ-IDMANAGEMENT-117)。
func notifyProvisioning(
	ctx context.Context,
	deps AdminGroupDeps,
	memberType groupdomain.GroupMemberType,
	tenantID, groupID string,
	trigger groupports.ProvisioningTrigger,
	now time.Time,
) error {
	if deps.ProvisioningNotifier == nil || memberType.Effective() == groupdomain.GroupMemberAgent {
		return nil
	}
	return deps.ProvisioningNotifier.NotifyGroupMutation(ctx, tenantID, groupID, trigger, now)
}

// normalizeGroupEmail は Group の連絡先を正規化し、解析の失敗を管理 API のエラーに変換する。
func normalizeGroupEmail(email *string) (*string, error) {
	if email == nil {
		return nil, nil
	}
	normalized, err := groupdomain.NormalizeContactEmail(*email)
	if err != nil {
		return nil, ErrInvalidEmail
	}
	var contact *string
	if normalized != "" {
		contact = &normalized
	}
	return contact, nil
}

// effectiveGroupAttributeDefs returns the tenant's Group attribute definitions. Unlike
// User, Group has no builtin catalog, so an unwired repo or an undefined tenant schema
// resolves to an empty definition set rather than falling back to defaults.
func effectiveGroupAttributeDefs(ctx context.Context, repo groupports.TenantGroupAttributeSchemaRepository, tenantID string) ([]groupdomain.GroupAttributeDef, error) {
	if repo == nil {
		return nil, nil
	}
	schema, err := repo.FindByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if schema == nil {
		return nil, nil
	}
	return schema.EffectiveDefs(), nil
}

// validateGroupAttributesInput validates attributes against the tenant's effective
// GroupAttributeDef set, including required-attribute enforcement. It is called
// unconditionally on create (so a tenant-defined required attribute is enforced even
// when the caller omits attributes) and only when the caller supplies a replacement
// map on update.
func validateGroupAttributesInput(ctx context.Context, deps AdminGroupDeps, tenantID string, attributes map[string]userdomain.AttributeValue) error {
	defs, err := effectiveGroupAttributeDefs(ctx, deps.GroupAttrSchemaRepo, tenantID)
	if err != nil {
		return err
	}
	if len(defs) == 0 && len(attributes) == 0 {
		return nil
	}
	if err := groupdomain.ValidateGroupAttributes(attributes, defs); err != nil {
		return errors.Join(ErrInvalidAttribute, err)
	}
	return nil
}

// GroupView は一覧・詳細でグループとメンバー数をまとめて返す。
type GroupView struct {
	Group       *groupdomain.Group
	MemberCount int
}

// ListGroups returns up to limit+1 groups after the given keyset
// — callers pass limit+1 to detect whether a next page exists, then
// trim to limit before responding. A non-empty query keeps only the groups
// whose name, email or id contains it (REQ-IDMANAGEMENT-111).
func ListGroups(ctx context.Context, deps AdminGroupDeps, query, afterName, afterID string, limit int) ([]GroupView, error) {
	tenantID := tenantports.TenantID(ctx)
	groups, err := deps.GroupRepo.ListPageFiltered(ctx, tenantID, query, afterName, afterID, limit)
	return groupViews(ctx, deps, tenantID, groups, err)
}

func ListGroupsBefore(ctx context.Context, deps AdminGroupDeps, query, beforeName, beforeID string, limit int) ([]GroupView, error) {
	tenantID := tenantports.TenantID(ctx)
	groups, err := deps.GroupRepo.ListPageBeforeFiltered(ctx, tenantID, query, beforeName, beforeID, limit)
	return groupViews(ctx, deps, tenantID, groups, err)
}

func groupViews(ctx context.Context, deps AdminGroupDeps, tenantID string, groups []*groupdomain.Group, err error) ([]GroupView, error) {
	if err != nil {
		return nil, err
	}
	views := make([]GroupView, 0, len(groups))
	for _, group := range groups {
		count, err := deps.GroupRepo.CountMembers(ctx, tenantID, group.ID)
		if err != nil {
			return nil, err
		}
		views = append(views, GroupView{Group: group, MemberCount: count})
	}
	return views, nil
}

// GetGroup はグループ本体と所属メンバー一覧を返す。別テナントのグループは
// 未存在として扱う。
func GetGroup(ctx context.Context, deps AdminGroupDeps, id string) (*groupdomain.Group, []*groupdomain.GroupMember, error) {
	tenantID := tenantports.TenantID(ctx)
	group, err := deps.GroupRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, nil, err
	}
	if group == nil {
		return nil, nil, ErrGroupNotFound
	}
	members, err := deps.GroupRepo.ListMembersByGroup(ctx, tenantID, id)
	if err != nil {
		return nil, nil, err
	}
	return group, members, nil
}

type CreateGroupInput struct {
	ActorUserID     string
	Name            string
	Description     *string
	Email           *string
	Attributes      map[string]userdomain.AttributeValue
	Roles           []string
	MembershipType  groupdomain.GroupMembershipType
	MemberType      groupdomain.GroupMemberType
	UpstreamManaged bool
	Now             time.Time
}

func CreateGroup(ctx context.Context, deps AdminGroupDeps, in CreateGroupInput) (*groupdomain.Group, error) {
	return createGroup(ctx, deps, in, "", nil)
}

// CreateDynamicGroup は、動的グループと、その無効な最初の規則を一緒に作る。
func CreateDynamicGroup(ctx context.Context, deps AdminGroupDeps, rules DynamicGroupDeps, in CreateGroupInput, expression string) (*groupdomain.Group, error) {
	defs, err := effectiveRuleDefs(ctx, rules, tenantports.TenantID(ctx))
	if err != nil {
		return nil, err
	}
	compiled, err := groupdomain.CompileDynamicGroupRule(expression, defs)
	if err != nil {
		return nil, errors.Join(ErrInvalidDynamicGroupRule, err)
	}
	rule := &groupdomain.DynamicGroupRule{Expression: expression, ReferencedAttributes: compiled.References(), Version: 1}
	group, err := createGroup(ctx, deps, in, "", rule)
	if err != nil {
		return nil, err
	}
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.DynamicGroupRuleUpdated{
		At: rule.UpdatedAt, TenantID: group.TenantID, ActorUserID: in.ActorUserID, GroupID: group.ID, RuleVersion: rule.Version,
	}); err != nil {
		return nil, err
	}
	return group, nil
}

// CreateSeedGroup は HTTP の入力に固定 ID を公開せず、共通の作成操作へ渡す。
func CreateSeedGroup(ctx context.Context, deps AdminGroupDeps, group *groupdomain.Group) error {
	if group.ID == "" {
		return errors.New("seed group id is required")
	}
	existing, err := deps.GroupRepo.FindByID(ctx, group.TenantID, group.ID)
	if err != nil {
		return err
	}
	if existing != nil {
		return ErrGroupNameConflict
	}
	_, err = createGroup(ctx, deps, CreateGroupInput{
		ActorUserID: "seed", Name: group.Name, Description: group.Description, Email: group.Email,
		Attributes: group.Attributes, Roles: group.Roles, MembershipType: group.MembershipType, Now: group.CreatedAt,
	}, group.ID, nil)
	return err
}

// createGroup は Group を作る。rule があれば、作る Group と時刻を rule に埋めて、一緒に保存する。
func createGroup(ctx context.Context, deps AdminGroupDeps, in CreateGroupInput, id string, rule *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
	tenantID := tenantports.TenantID(ctx)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrGroupNameEmpty
	}
	// 成員の種類の不一致は、ロールの定義より先に答える。エージェントの Group はロールを持てないためである。
	memberTarget := groupdomain.Group{Roles: in.Roles, MembershipType: in.MembershipType, MemberType: in.MemberType, UpstreamManaged: in.UpstreamManaged}
	if err := memberTarget.ValidateMemberType(); err != nil {
		return nil, err
	}
	if err := ensureGroupNameAvailable(ctx, deps, tenantID, name, ""); err != nil {
		return nil, err
	}
	roles, err := idmusecases.NormalizeRoles(in.Roles)
	if err != nil {
		return nil, err
	}
	if err := idmusecases.ValidateRoleAssignment(tenantID, nil, roles); err != nil {
		return nil, err
	}
	defined, err := idmusecases.LoadDefinedRoles(ctx, deps.RoleDefinitions, tenantID)
	if err != nil {
		return nil, err
	}
	if err := defined.ValidateAssignment(nil, roles); err != nil {
		return nil, err
	}
	roleTarget := groupdomain.Group{Roles: roles, MembershipType: in.MembershipType, MemberType: in.MemberType, UpstreamManaged: in.UpstreamManaged}
	if err := roleTarget.ValidateAutomaticRoles(); err != nil {
		return nil, errors.Join(idmusecases.ErrInvalidRole, err)
	}
	email, err := normalizeGroupEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if err := validateGroupAttributesInput(ctx, deps, tenantID, in.Attributes); err != nil {
		return nil, err
	}
	if id == "" {
		id, err = groupdomain.NewGroupID()
		if err != nil {
			return nil, err
		}
	}
	now := idmusecases.NormalizedNow(in.Now)
	group := &groupdomain.Group{
		ID: id, TenantID: tenantID, Name: name, Description: idmusecases.NormalizeDescription(in.Description),
		Email: email, Attributes: in.Attributes,
		Roles: roles, MembershipType: in.MembershipType.Effective(), MemberType: in.MemberType.Effective(), UpstreamManaged: in.UpstreamManaged, CreatedAt: now, UpdatedAt: now,
	}
	if err := group.Validate(); err != nil {
		return nil, err
	}
	save := func() error { return deps.GroupRepo.Create(ctx, group) }
	if rule != nil {
		rule.TenantID, rule.GroupID, rule.CreatedAt, rule.UpdatedAt = tenantID, id, now, now
		if err := rule.Validate(); err != nil {
			return nil, errors.Join(ErrInvalidDynamicGroupRule, err)
		}
		save = func() error { return deps.GroupRepo.CreateDynamic(ctx, group, rule) }
	}
	reservation, err := idmusecases.ReserveQuotaAndAudit(ctx, deps.QuotaRepo, deps.Emit, tenantID, tenancydomain.ResourceGroups, now)
	if err != nil {
		return nil, err
	}
	defer reservation.Release(ctx)
	if err := save(); err != nil {
		return nil, err
	}
	reservation.Keep()
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.GroupCreated{At: now, TenantID: group.TenantID, ActorUserID: in.ActorUserID, GroupID: group.ID}); err != nil {
		return nil, err
	}
	if err := notifyProvisioning(ctx, deps, group.MemberType, group.TenantID, group.ID, groupports.ProvisioningGroupCreated, now); err != nil {
		return nil, err
	}
	return group, nil
}

type UpdateGroupInput struct {
	CheckCurrent func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) error
	ActorUserID  string
	ID           string
	Name         *string
	Description  *string
	Email        *string
	// Attributes は指定時に attributes 全体を置換する (実効スキーマで検証)。
	Attributes *map[string]userdomain.AttributeValue
	Roles      *[]string
	Now        time.Time
}

func UpdateGroup(ctx context.Context, deps AdminGroupDeps, in UpdateGroupInput) (*groupdomain.Group, error) {
	tenantID := tenantports.TenantID(ctx)
	current, err := deps.GroupRepo.FindByID(ctx, tenantID, in.ID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrGroupNotFound
	}
	if in.Name != nil {
		if err := ensureGroupNameAvailable(ctx, deps, tenantID, strings.TrimSpace(*in.Name), in.ID); err != nil {
			return nil, err
		}
	}
	if in.Attributes != nil {
		if err := validateGroupAttributesInput(ctx, deps, tenantID, *in.Attributes); err != nil {
			return nil, err
		}
	}
	var defined idmusecases.DefinedRoles
	if in.Roles != nil {
		if defined, err = idmusecases.LoadDefinedRoles(ctx, deps.RoleDefinitions, tenantID); err != nil {
			return nil, err
		}
	}
	var changed []string
	updated, err := deps.GroupRepo.Update(ctx, tenantID, in.ID, func(group *groupdomain.Group, members []*groupdomain.GroupMember, rule *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
		if group == nil {
			return nil, ErrGroupNotFound
		}
		if in.CheckCurrent != nil {
			if err := in.CheckCurrent(group, members, rule); err != nil {
				return nil, err
			}
		}
		updated := *group
		changed = []string{}
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if name == "" {
				return nil, ErrGroupNameEmpty
			}
			if name != group.Name {
				updated.Name = name
				changed = append(changed, "name")
			}
		}
		if in.Description != nil {
			desc := idmusecases.NormalizeDescription(in.Description)
			if !idmusecases.EqualOptionalString(group.Description, desc) {
				updated.Description = desc
				changed = append(changed, "description")
			}
		}
		if in.Email != nil {
			email, err := normalizeGroupEmail(in.Email)
			if err != nil {
				return nil, err
			}
			if !idmusecases.EqualOptionalString(group.Email, email) {
				updated.Email = email
				changed = append(changed, "email")
			}
		}
		if in.Attributes != nil {
			if !reflect.DeepEqual(group.Attributes, *in.Attributes) {
				updated.Attributes = *in.Attributes
				changed = append(changed, "attributes")
			}
		}
		if in.Roles != nil {
			if len(*in.Roles) > 0 && group.MemberType.Effective() == groupdomain.GroupMemberAgent {
				return nil, ErrGroupMemberTypeMismatch
			}
			roles, err := idmusecases.NormalizeRoles(*in.Roles)
			if err != nil {
				return nil, err
			}
			if err := idmusecases.ValidateRoleAssignment(group.TenantID, group.Roles, roles); err != nil {
				return nil, err
			}
			if err := defined.ValidateAssignment(group.Roles, roles); err != nil {
				return nil, err
			}
			if !slices.Equal(roles, group.Roles) {
				updated.Roles = roles
				if err := updated.ValidateAutomaticRoles(); err != nil {
					return nil, errors.Join(idmusecases.ErrInvalidRole, err)
				}
				changed = append(changed, "roles")
			}
		}
		if len(changed) == 0 {
			return &updated, nil
		}
		now := idmusecases.NormalizedNow(in.Now)
		updated.UpdatedAt = now
		if err := updated.Validate(); err != nil {
			return nil, err
		}
		return &updated, nil
	})
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return updated, nil
	}
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.GroupUpdated{
		At: updated.UpdatedAt, TenantID: updated.TenantID, ActorUserID: in.ActorUserID, GroupID: updated.ID, ChangedFields: changed,
	}); err != nil {
		return nil, err
	}
	if err := notifyProvisioning(ctx, deps, updated.MemberType, updated.TenantID, updated.ID, groupports.ProvisioningGroupChanged, updated.UpdatedAt); err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteGroup はグループを物理削除し、所属 membership を cascade で解除する。
// 解除メンバーごとに GroupMemberRemoved を emit し、最後に GroupDeleted を emit する。
func DeleteGroup(ctx context.Context, deps AdminGroupDeps, actorUserID, id string, now time.Time, checks ...func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) error) error {
	tenantID := tenantports.TenantID(ctx)
	// エージェントの所属は集約の排他の外で読む。削除と同時の追加は、削除の連鎖で消えるがイベントに現れない。
	agentMembers, err := deps.GroupRepo.ListAgentMembersByGroup(ctx, tenantID, id)
	if err != nil {
		return err
	}
	var members []*groupdomain.GroupMember
	var memberType groupdomain.GroupMemberType
	_, err = deps.GroupRepo.Update(ctx, tenantID, id, func(group *groupdomain.Group, currentMembers []*groupdomain.GroupMember, rule *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
		if group == nil {
			return nil, ErrGroupNotFound
		}
		for _, check := range checks {
			if err := check(group, currentMembers, rule); err != nil {
				return nil, err
			}
		}
		members = currentMembers
		memberType = group.MemberType
		return nil, nil
	})
	if err != nil {
		return err
	}
	now = idmusecases.NormalizedNow(now)
	for _, member := range members {
		if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.GroupMemberRemoved{
			At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: id, UserID: member.UserID,
		}); err != nil {
			return err
		}
	}
	for _, member := range agentMembers {
		if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.GroupAgentMemberRemoved{
			At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: id, AgentID: member.AgentID,
		}); err != nil {
			return err
		}
	}
	if deps.QuotaRepo != nil {
		if err := deps.QuotaRepo.Decrement(ctx, tenantID, tenancydomain.ResourceGroups, 1); err != nil {
			return err
		}
	}
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.GroupDeleted{At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: id}); err != nil {
		return err
	}
	return notifyProvisioning(ctx, deps, memberType, tenantID, id, groupports.ProvisioningGroupDeleted, now)
}

// AddMember は同一テナントの User をグループに所属させる。既所属なら no-op で
// イベントも emit しない (冪等)。
func AddMember(ctx context.Context, deps AdminGroupDeps, actorUserID, groupID, userID string, now time.Time) error {
	_, err := setGroupMembership(ctx, deps, actorUserID, groupID, userID, true, now)
	return err
}

func setGroupMembership(ctx context.Context, deps AdminGroupDeps, actorUserID, groupID, userID string, present bool, now time.Time) (bool, error) {
	tenantID := tenantports.TenantID(ctx)
	group, err := deps.GroupRepo.FindByID(ctx, tenantID, groupID)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, ErrGroupNotFound
	}
	if group.MembershipType.Effective() == groupdomain.GroupMembershipDynamic {
		return false, ErrDynamicMembershipManaged
	}
	if present && group.MemberType.Effective() != groupdomain.GroupMemberUser {
		return false, ErrGroupMemberTypeMismatch
	}
	if present {
		user, err := deps.UserRepo.FindBySub(ctx, userID)
		if err != nil {
			return false, err
		}
		if user == nil || user.TenantID != tenantID {
			return false, idmusecases.ErrUserNotFound
		}
	}
	now = idmusecases.NormalizedNow(now)
	var changed bool
	var event spec.DomainEvent
	if present {
		changed, err = deps.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: groupID, UserID: userID, Source: groupdomain.MembershipSourceManual, CreatedAt: now})
		event = &idmdomain.GroupMemberAdded{At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, UserID: userID}
	} else {
		changed, err = deps.GroupRepo.RemoveMember(ctx, tenantID, groupID, userID)
		event = &idmdomain.GroupMemberRemoved{At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, UserID: userID}
	}
	if err != nil || !changed {
		return changed, err
	}
	if err := idmusecases.AdminEmit(deps.Emit, event); err != nil {
		return true, err
	}
	return true, notifyProvisioning(ctx, deps, group.MemberType, tenantID, groupID, groupports.ProvisioningGroupMembershipChanged, now)
}

// RemoveMember はグループから User を外す。非所属なら no-op で event も emit しない。
func RemoveMember(ctx context.Context, deps AdminGroupDeps, actorUserID, groupID, userID string, now time.Time) error {
	_, err := setGroupMembership(ctx, deps, actorUserID, groupID, userID, false, now)
	return err
}

// GroupAgentMemberView はエージェントの Group の成員を、Agent の名前と状態とともに表す。
type GroupAgentMemberView struct {
	AgentID   string
	Name      string
	Status    idmdomain.AgentStatus
	CreatedAt time.Time
}

// GroupAgentMembers はエージェントの Group の成員を返す。人の Group では空を返す。
// 読む間に削除された Agent は、所属も削除の連鎖で消えるので返さない。
func GroupAgentMembers(ctx context.Context, deps AdminGroupDeps, group *groupdomain.Group) ([]GroupAgentMemberView, error) {
	views := []GroupAgentMemberView{}
	if group.MemberType.Effective() != groupdomain.GroupMemberAgent {
		return views, nil
	}
	members, err := deps.GroupRepo.ListAgentMembersByGroup(ctx, group.TenantID, group.ID)
	if err != nil || deps.AgentRepo == nil {
		return views, err
	}
	for _, member := range members {
		agent, err := deps.AgentRepo.FindByID(ctx, group.TenantID, member.AgentID)
		if err != nil {
			return nil, err
		}
		if agent != nil {
			views = append(views, GroupAgentMemberView{AgentID: agent.ID, Name: agent.Name, Status: agent.Status, CreatedAt: member.CreatedAt})
		}
	}
	return views, nil
}

// AddAgentMember は同じテナントの killed でない Agent をエージェントの Group に所属させる。
// 所属済みなら変えず、イベントも発行しない (REQ-IDMANAGEMENT-117)。
func AddAgentMember(ctx context.Context, deps AdminGroupDeps, actorUserID, groupID, agentID string, now time.Time) error {
	return setAgentMembership(ctx, deps, actorUserID, groupID, agentID, true, now)
}

// RemoveAgentMember はエージェントの Group から Agent を外す。非所属なら変えず、イベントも発行しない。
func RemoveAgentMember(ctx context.Context, deps AdminGroupDeps, actorUserID, groupID, agentID string, now time.Time) error {
	return setAgentMembership(ctx, deps, actorUserID, groupID, agentID, false, now)
}

func setAgentMembership(ctx context.Context, deps AdminGroupDeps, actorUserID, groupID, agentID string, present bool, now time.Time) error {
	tenantID := tenantports.TenantID(ctx)
	group, err := deps.GroupRepo.FindByID(ctx, tenantID, groupID)
	if err != nil {
		return err
	}
	if group == nil {
		return ErrGroupNotFound
	}
	if group.MemberType.Effective() != groupdomain.GroupMemberAgent {
		return ErrGroupMemberTypeMismatch
	}
	now = idmusecases.NormalizedNow(now)
	var changed bool
	var event spec.DomainEvent
	if present {
		if deps.AgentRepo == nil {
			return ErrAgentNotFound
		}
		agent, err := deps.AgentRepo.FindByID(ctx, tenantID, agentID)
		if err != nil {
			return err
		}
		if agent == nil || agent.TenantID != tenantID || agent.Status == idmdomain.AgentStatusKilled {
			return ErrAgentNotFound
		}
		changed, err = deps.GroupRepo.AddAgentMember(ctx, tenantID, &groupdomain.GroupAgentMember{GroupID: groupID, AgentID: agentID, CreatedAt: now})
		if err != nil {
			return err
		}
		event = &idmdomain.GroupAgentMemberAdded{At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, AgentID: agentID}
	} else {
		changed, err = deps.GroupRepo.RemoveAgentMember(ctx, tenantID, groupID, agentID)
		if err != nil {
			return err
		}
		event = &idmdomain.GroupAgentMemberRemoved{At: now, TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, AgentID: agentID}
	}
	if !changed {
		return nil
	}
	return idmusecases.AdminEmit(deps.Emit, event)
}

// UserGroupView は所属するグループと、各ロールの付与元を持つ。
type UserGroupView struct {
	Groups         []*groupdomain.Group
	DirectRoles    []string
	GroupRoles     []string
	EffectiveRoles []string
	RoleSources    []RoleAssignmentSource
}

type RoleAssignmentSource struct {
	Role       string
	Direct     bool
	Groups     []*groupdomain.Group
	Additional int
}

const maxRoleSourceGroups = 3

func TenantRoleNames(ctx context.Context, deps AdminGroupDeps) ([]string, error) {
	tenantID := tenantports.TenantID(ctx)
	userRoles, err := deps.UserRepo.ListRoleNames(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	groupRoles, err := deps.GroupRepo.ListRoleNames(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return groupdomain.EffectiveRoles(append(userRoles, groupRoles...), nil), nil
}

// UserGroupPage は所属グループ一覧の (name, id) キーセットの切り出し条件。
// ロール集計は全所属から算出するため、ページは Groups だけに掛かる。
type UserGroupPage struct {
	AfterName string
	AfterID   string
	Backward  bool
	// Limit は読み飛ばし判定の先読みを含む件数 (要求 limit + 1)。0 以下は
	// ページングしない呼び出し側 (認可経路など) のため上限を掛けない。
	Limit int
}

func UserGroups(ctx context.Context, deps AdminGroupDeps, sub string, page UserGroupPage) (*UserGroupView, error) {
	tenantID := tenantports.TenantID(ctx)
	user, err := deps.UserRepo.FindBySub(ctx, sub)
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantID {
		return nil, idmusecases.ErrUserNotFound
	}
	groups, err := deps.GroupRepo.ListGroupsByUser(ctx, tenantID, sub)
	if err != nil {
		return nil, err
	}
	directRoles := groupdomain.EffectiveRoles(user.Roles, nil)
	groupRoles := groupdomain.EffectiveRoles(nil, groups)
	effectiveRoles := groupdomain.EffectiveRoles(directRoles, groups)
	return &UserGroupView{
		Groups:         pageUserGroups(groups, page),
		DirectRoles:    directRoles,
		GroupRoles:     groupRoles,
		EffectiveRoles: effectiveRoles,
		RoleSources:    roleAssignmentSources(directRoles, effectiveRoles, groups),
	}, nil
}

// pageUserGroups は (name, id) 昇順の所属一覧からキーセットの窓を切る。Backward の
// 窓は基準点より手前のうち最後の Limit 件で、昇順のまま返す（先頭が先読み行）。
func pageUserGroups(groups []*groupdomain.Group, page UserGroupPage) []*groupdomain.Group {
	sorted := slices.Clone(groups)
	slices.SortFunc(sorted, func(a, b *groupdomain.Group) int {
		if order := strings.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	after := page.AfterName != "" || page.AfterID != ""
	var window []*groupdomain.Group
	if page.Backward {
		for _, group := range sorted {
			if !after || group.Name < page.AfterName ||
				(group.Name == page.AfterName && group.ID < page.AfterID) {
				window = append(window, group)
			}
		}
		if page.Limit > 0 && len(window) > page.Limit {
			window = window[len(window)-page.Limit:]
		}
		return window
	}
	for _, group := range sorted {
		if !after || group.Name > page.AfterName ||
			(group.Name == page.AfterName && group.ID > page.AfterID) {
			window = append(window, group)
		}
	}
	if page.Limit > 0 && len(window) > page.Limit {
		window = window[:page.Limit]
	}
	return window
}

func roleAssignmentSources(directRoles, effectiveRoles []string, groups []*groupdomain.Group) []RoleAssignmentSource {
	sortedGroups := slices.Clone(groups)
	slices.SortFunc(sortedGroups, func(a, b *groupdomain.Group) int {
		if order := strings.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	sources := make([]RoleAssignmentSource, len(effectiveRoles))
	byRole := make(map[string]*RoleAssignmentSource, len(effectiveRoles))
	for i, role := range effectiveRoles {
		_, direct := slices.BinarySearch(directRoles, role)
		sources[i] = RoleAssignmentSource{Role: role, Direct: direct}
		byRole[role] = &sources[i]
	}
	for _, group := range sortedGroups {
		for _, role := range groupdomain.EffectiveRoles(group.Roles, nil) {
			source := byRole[role]
			if len(source.Groups) == maxRoleSourceGroups {
				source.Additional++
				continue
			}
			source.Groups = append(source.Groups, group)
		}
	}
	return sources
}

func ensureGroupNameAvailable(ctx context.Context, deps AdminGroupDeps, tenantID, name, excludeID string) error {
	groups, err := deps.GroupRepo.ListAll(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, group := range groups {
		if group.ID != excludeID && idmdomain.NameKey(group.Name) == idmdomain.NameKey(name) {
			return ErrGroupNameConflict
		}
	}
	return nil
}
