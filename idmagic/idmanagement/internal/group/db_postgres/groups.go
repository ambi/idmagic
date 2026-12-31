package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// GroupRepository は Group 集約とメンバーシップを PostgreSQL に永続化する。
// すべての参照はテナント境界に閉じる。group_members は groups への ON DELETE CASCADE
// FK を持つため、DeleteGroup の cascade は DB 側でも保証される。クエリは sqlc 生成;
// Pool は DBTX を構造的に満たす。
type GroupRepository struct{ Pool sharedpg.DB }

func groupFromRow(row *Group) (*groupdomain.Group, error) {
	g := &groupdomain.Group{
		ID:              row.ID,
		TenantID:        row.TenantID,
		Name:            row.Name,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		MembershipType:  groupdomain.GroupMembershipType(row.MembershipType),
		MemberType:      groupdomain.GroupMemberType(row.MemberType),
		UpstreamManaged: row.UpstreamManaged,
	}
	if row.Description.Valid {
		g.Description = &row.Description.String
	}
	if row.Email.Valid {
		g.Email = &row.Email.String
	}
	if len(row.Attributes) > 0 {
		if err := json.Unmarshal(row.Attributes, &g.Attributes); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(row.Roles, &g.Roles); err != nil {
		return nil, err
	}
	if len(row.RoleDelegation) > 0 {
		if err := json.Unmarshal(row.RoleDelegation, &g.RoleDelegation); err != nil {
			return nil, err
		}
	}
	if g.Roles == nil {
		g.Roles = []string{}
	}
	return g, g.Validate()
}

func textOrNil(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (r *GroupRepository) ListAll(ctx context.Context, tenantID string) ([]*groupdomain.Group, error) {
	rows, err := New(r.Pool).ListGroupsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*groupdomain.Group, 0, len(rows))
	for _, row := range rows {
		group, err := groupFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, group)
	}
	return out, nil
}

// ListPage implements ports.GroupRepository.ListPage: keyset
// pagination ordered by (name, id) ascending, strictly after the given
// keyset ("", "" for the first page).
func (r *GroupRepository) ListPage(ctx context.Context, tenantID, afterName, afterID string, limit int) ([]*groupdomain.Group, error) {
	return r.ListPageFiltered(ctx, tenantID, "", afterName, afterID, limit)
}

func (r *GroupRepository) ListPageBefore(ctx context.Context, tenantID, beforeName, beforeID string, limit int) ([]*groupdomain.Group, error) {
	return r.ListPageBeforeFiltered(ctx, tenantID, "", beforeName, beforeID, limit)
}

func (r *GroupRepository) Count(ctx context.Context, tenantID string) (int64, error) {
	return r.CountFiltered(ctx, tenantID, "")
}

func (r *GroupRepository) ListPageFiltered(ctx context.Context, tenantID, query, afterName, afterID string, limit int) ([]*groupdomain.Group, error) {
	q := New(r.Pool)
	filter := escapeLikePattern(query)
	var rows []*Group
	var err error
	if afterName == "" && afterID == "" {
		rows, err = q.ListGroupsByTenantPage(ctx, ListGroupsByTenantPageParams{
			TenantID:    tenantID,
			FilterQuery: filter,
			PageLimit:   int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListGroupsByTenantPageAfter(ctx, ListGroupsByTenantPageAfterParams{
			TenantID:    tenantID,
			FilterQuery: filter,
			AfterName:   afterName,
			AfterID:     afterID,
			PageLimit:   int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	return groupsFromRows(rows)
}

func (r *GroupRepository) ListPageBeforeFiltered(ctx context.Context, tenantID, query, beforeName, beforeID string, limit int) ([]*groupdomain.Group, error) {
	q := New(r.Pool)
	filter := escapeLikePattern(query)
	var rows []*Group
	var err error
	if beforeName == "" && beforeID == "" {
		rows, err = q.ListGroupsByTenantPageEnd(ctx, ListGroupsByTenantPageEndParams{
			TenantID: tenantID, FilterQuery: filter,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListGroupsByTenantPageBefore(ctx, ListGroupsByTenantPageBeforeParams{
			TenantID: tenantID, FilterQuery: filter, BeforeName: beforeName, BeforeID: beforeID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	return groupsFromRows(rows)
}

func (r *GroupRepository) CountFiltered(ctx context.Context, tenantID, query string) (int64, error) {
	return New(r.Pool).CountGroupsByTenant(ctx, CountGroupsByTenantParams{TenantID: tenantID, FilterQuery: escapeLikePattern(query)})
}

func groupsFromRows(rows []*Group) ([]*groupdomain.Group, error) {
	out := make([]*groupdomain.Group, 0, len(rows))
	for _, row := range rows {
		group, err := groupFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, group)
	}
	return out, nil
}

// escapeLikePattern は、query の LIKE の記号を文字そのものとして照合させる。
func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func (r *GroupRepository) FindByID(ctx context.Context, tenantID, id string) (*groupdomain.Group, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindGroupByID(ctx, FindGroupByIDParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return groupFromRow(row)
}

func (r *GroupRepository) Create(ctx context.Context, group *groupdomain.Group) error {
	row, err := groupRow(group)
	if err != nil {
		return err
	}
	return New(r.Pool).CreateGroup(ctx, row)
}

func (r *GroupRepository) CreateDynamic(ctx context.Context, group *groupdomain.Group, rule *groupdomain.DynamicGroupRule) error {
	row, err := groupRow(group)
	if err != nil {
		return err
	}
	if err := rule.Validate(); err != nil {
		return err
	}
	_, err = sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		q := New(tx)
		if err := q.CreateGroup(ctx, row); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, insertDynamicRule(ctx, q, rule)
	})
	return err
}

func insertDynamicRule(ctx context.Context, q *Queries, rule *groupdomain.DynamicGroupRule) error {
	refs, err := json.Marshal(rule.ReferencedAttributes)
	if err != nil {
		return err
	}
	return q.CreateDynamicGroupRule(ctx, CreateDynamicGroupRuleParams{
		TenantID: rule.TenantID, GroupID: rule.GroupID, Expression: rule.Expression, Enabled: rule.Enabled, Version: rule.Version,
		ReferencedAttributes: refs, CreatedAt: rule.CreatedAt, UpdatedAt: rule.UpdatedAt,
	})
}

// groupRow は、検査した Group を保存の形にする。
func groupRow(group *groupdomain.Group) (CreateGroupParams, error) {
	if err := group.Validate(); err != nil {
		return CreateGroupParams{}, err
	}
	roles := group.Roles
	if roles == nil {
		roles = []string{}
	}
	rolesJSON, err := json.Marshal(roles)
	if err != nil {
		return CreateGroupParams{}, err
	}
	attributes := group.Attributes
	if attributes == nil {
		attributes = map[string]userdomain.AttributeValue{}
	}
	attributesJSON, err := json.Marshal(attributes)
	if err != nil {
		return CreateGroupParams{}, err
	}
	delegationJSON, err := json.Marshal(group.RoleDelegation)
	if err != nil {
		return CreateGroupParams{}, err
	}
	return CreateGroupParams{
		ID:              group.ID,
		TenantID:        group.TenantID,
		Name:            group.Name,
		NameKey:         idmdomain.NameKey(group.Name),
		Description:     textOrNil(group.Description),
		Email:           textOrNil(group.Email),
		Attributes:      attributesJSON,
		Roles:           rolesJSON,
		MembershipType:  string(group.MembershipType.Effective()),
		MemberType:      string(group.MemberType.Effective()),
		UpstreamManaged: group.UpstreamManaged,
		RoleDelegation:  delegationJSON,
		CreatedAt:       group.CreatedAt,
		UpdatedAt:       group.UpdatedAt,
	}, nil
}

func (r *GroupRepository) Delete(ctx context.Context, tenantID, id string) error {
	if !sharedpg.IsUUIDText(id) {
		return nil
	}
	return New(r.Pool).DeleteGroup(ctx, DeleteGroupParams{TenantID: tenantID, ID: id})
}

// errGroupAbsent は、存在しない Group を Update で作ろうとしたことを表す。作成は Create だけが行う。
var errGroupAbsent = errors.New("cannot update an absent group")

func (r *GroupRepository) Update(ctx context.Context, tenantID, id string, change groupports.GroupChange) (*groupdomain.Group, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*groupdomain.Group, error) {
		// UUID でない ID の行はないので、ロックせずに不在として change へ渡す。
		if sharedpg.IsUUIDText(id) {
			_, err := New(tx).LockGroupForUpdate(ctx, LockGroupForUpdateParams{TenantID: tenantID, ID: id})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
		bound := &GroupRepository{Pool: sharedpg.BindTransaction(tx)}
		current, err := bound.FindByID(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		members, err := bound.ListMembersByGroup(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		rule, err := bound.FindDynamicRule(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		updated, err := change(current, members, rule)
		if err != nil {
			return nil, err
		}
		if updated == nil {
			return nil, bound.Delete(ctx, tenantID, id)
		}
		if current == nil {
			return nil, errGroupAbsent
		}
		row, err := groupRow(updated)
		if err != nil {
			return nil, err
		}
		if err := New(tx).UpdateGroup(ctx, UpdateGroupParams{
			TenantID: tenantID, ID: id, Name: row.Name, NameKey: row.NameKey, Description: row.Description, Email: row.Email,
			Attributes: row.Attributes, Roles: row.Roles, UpstreamManaged: row.UpstreamManaged, UpdatedAt: row.UpdatedAt,
		}); err != nil {
			return nil, err
		}
		return bound.FindByID(ctx, tenantID, id)
	})
}

func (r *GroupRepository) ListMembersByGroup(ctx context.Context, tenantID, groupID string) ([]*groupdomain.GroupMember, error) {
	if !sharedpg.IsUUIDText(groupID) {
		return []*groupdomain.GroupMember{}, nil
	}
	rows, err := New(r.Pool).ListGroupMembersByGroup(ctx, ListGroupMembersByGroupParams{
		TenantID: tenantID, GroupID: groupID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*groupdomain.GroupMember, 0, len(rows))
	for _, row := range rows {
		member := &groupdomain.GroupMember{GroupID: row.GroupID, UserID: row.UserID, Source: groupdomain.GroupMembershipSource(row.Source), CreatedAt: row.CreatedAt}
		if row.RuleVersion.Valid {
			version := row.RuleVersion.Int64
			member.RuleVersion = &version
		}
		if err := member.Validate(); err != nil {
			return nil, err
		}
		out = append(out, member)
	}
	return out, nil
}

func (r *GroupRepository) ListRoleNames(ctx context.Context, tenantID string) ([]string, error) {
	return New(r.Pool).ListRoleNames(ctx, tenantID)
}

func (r *GroupRepository) ListGroupsByUser(ctx context.Context, tenantID, userID string) ([]*groupdomain.Group, error) {
	groups, err := r.ListGroupsByUsers(ctx, tenantID, []string{userID})
	return groups[userID], err
}

func (r *GroupRepository) ListGroupsByUsers(ctx context.Context, tenantID string, userIDs []string) (map[string][]*groupdomain.Group, error) {
	out := make(map[string][]*groupdomain.Group, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := New(r.Pool).ListGroupsByUsers(ctx, ListGroupsByUsersParams{TenantID: tenantID, UserIds: userIDs})
	if err != nil {
		return nil, err
	}
	for _, userID := range userIDs {
		out[userID] = []*groupdomain.Group{}
	}
	for _, row := range rows {
		group, err := groupFromRow(&row.Group)
		if err != nil {
			return nil, err
		}
		group.Roles = group.RolesForMembership(row.DynamicExpression)
		out[row.UserID] = append(out[row.UserID], group)
	}
	return out, nil
}

func (r *GroupRepository) CountMembers(ctx context.Context, tenantID, groupID string) (int, error) {
	count, err := New(r.Pool).CountGroupMembers(ctx, CountGroupMembersParams{TenantID: tenantID, GroupID: groupID})
	return int(count), err
}

func (r *GroupRepository) SetRoleDelegation(ctx context.Context, tenantID, groupID string, delegation *groupdomain.GroupRoleDelegation, now time.Time) error {
	encoded, err := json.Marshal(delegation)
	if err != nil {
		return err
	}
	count, err := New(r.Pool).SetGroupRoleDelegation(ctx, SetGroupRoleDelegationParams{
		TenantID: tenantID, ID: groupID, RoleDelegation: encoded, UpdatedAt: now,
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return groupdomain.ErrDelegationGroupNotFound
	}
	return nil
}

func (r *GroupRepository) AddMember(ctx context.Context, member *groupdomain.GroupMember) (bool, error) {
	if err := member.Validate(); err != nil {
		return false, err
	}
	if member.Source.Effective() == groupdomain.MembershipSourceDynamicRule {
		return r.addDynamicMember(ctx, member)
	}
	n, err := New(r.Pool).AddGroupMember(ctx, AddGroupMemberParams{
		GroupID: member.GroupID, UserID: member.UserID, Source: string(member.Source.Effective()), RuleVersion: int8OrNil(member.RuleVersion), CreatedAt: member.CreatedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func int8OrNil(value *int64) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *value, Valid: true}
}

func (r *GroupRepository) FindDynamicRule(ctx context.Context, tenantID, groupID string) (*groupdomain.DynamicGroupRule, error) {
	if !sharedpg.IsUUIDText(groupID) {
		return nil, nil
	}
	row, err := New(r.Pool).FindDynamicGroupRule(ctx, FindDynamicGroupRuleParams{TenantID: tenantID, GroupID: groupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var rule groupdomain.DynamicGroupRule
	rule.GroupID = row.GroupID
	rule.TenantID = row.TenantID
	rule.Expression = row.Expression
	rule.Enabled = row.Enabled
	rule.Version = row.Version
	rule.CreatedAt = row.CreatedAt
	rule.UpdatedAt = row.UpdatedAt
	if err := json.Unmarshal(row.ReferencedAttributes, &rule.ReferencedAttributes); err != nil {
		return nil, err
	}
	return &rule, rule.Validate()
}

func (r *GroupRepository) ListDynamicRules(ctx context.Context, tenantID string) ([]*groupdomain.DynamicGroupRule, error) {
	ids, err := New(r.Pool).ListDynamicGroupRules(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*groupdomain.DynamicGroupRule, 0, len(ids))
	for _, id := range ids {
		rule, err := r.FindDynamicRule(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if rule != nil {
			out = append(out, rule)
		}
	}
	return out, nil
}

func (r *GroupRepository) UpdateDynamicRule(ctx context.Context, tenantID, groupID string, change groupports.DynamicRuleChange) (*groupdomain.DynamicGroupRule, error) {
	if !sharedpg.IsUUIDText(groupID) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*groupdomain.DynamicGroupRule, error) {
		q := New(tx)
		// 規則がまだない Group への登録も順に並べるため、必ず存在する Group の行を固定する。
		if _, err := q.LockGroupForUpdate(ctx, LockGroupForUpdateParams{TenantID: tenantID, ID: groupID}); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		current, err := (&GroupRepository{Pool: sharedpg.BindTransaction(tx)}).FindDynamicRule(ctx, tenantID, groupID)
		if err != nil {
			return nil, err
		}
		exists := current != nil
		rule, err := change(current)
		if err != nil || rule == nil {
			return nil, err
		}
		if err := rule.Validate(); err != nil {
			return nil, err
		}
		if exists {
			refs, err := json.Marshal(rule.ReferencedAttributes)
			if err != nil {
				return nil, err
			}
			if err := q.UpdateDynamicGroupRule(ctx, UpdateDynamicGroupRuleParams{
				TenantID: tenantID, GroupID: groupID, Expression: rule.Expression, Enabled: rule.Enabled, Version: rule.Version,
				ReferencedAttributes: refs, UpdatedAt: rule.UpdatedAt,
			}); err != nil || rule.Enabled {
				return rule, err
			}
			return rule, q.RemoveAllGroupMembers(ctx, RemoveAllGroupMembersParams{TenantID: tenantID, GroupID: groupID})
		}
		return rule, insertDynamicRule(ctx, q, rule)
	})
}

// addDynamicMember は、有効な規則の現在のバージョンによる所属だけを足す。
// 規則を読んだ後に規則が変わった再評価は、無効になった規則の所属を足せない。
func (r *GroupRepository) addDynamicMember(ctx context.Context, member *groupdomain.GroupMember) (bool, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (bool, error) {
		q := New(tx)
		// 規則は、行を固定した後の別の文で読む。同じ文で読むと、待つ前の規則を見る。
		if _, err := q.LockGroupForMembership(ctx, member.GroupID); err != nil {
			return false, err
		}
		n, err := q.AddDynamicGroupMember(ctx, AddDynamicGroupMemberParams{
			GroupID: member.GroupID, UserID: member.UserID, RuleVersion: *member.RuleVersion, CreatedAt: member.CreatedAt,
		})
		return n > 0, err
	})
}

func (r *GroupRepository) RemoveMember(ctx context.Context, tenantID, groupID, userID string) (bool, error) {
	if !sharedpg.IsUUIDText(groupID) || !sharedpg.IsUUIDText(userID) {
		return false, nil
	}
	n, err := New(r.Pool).RemoveGroupMember(ctx, RemoveGroupMemberParams{
		TenantID: tenantID, GroupID: groupID, UserID: userID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *GroupRepository) ListAgentMembersByGroup(ctx context.Context, tenantID, groupID string) ([]*groupdomain.GroupAgentMember, error) {
	if !sharedpg.IsUUIDText(groupID) {
		return []*groupdomain.GroupAgentMember{}, nil
	}
	rows, err := New(r.Pool).ListGroupAgentMembers(ctx, ListGroupAgentMembersParams{TenantID: tenantID, GroupID: groupID})
	if err != nil {
		return nil, err
	}
	out := make([]*groupdomain.GroupAgentMember, 0, len(rows))
	for _, row := range rows {
		out = append(out, &groupdomain.GroupAgentMember{GroupID: row.GroupID, AgentID: row.AgentID, CreatedAt: row.CreatedAt})
	}
	return out, nil
}

func (r *GroupRepository) ListGroupIDsByAgent(ctx context.Context, tenantID, agentID string) ([]string, error) {
	if !sharedpg.IsUUIDText(agentID) {
		return []string{}, nil
	}
	return New(r.Pool).ListGroupIDsByAgent(ctx, ListGroupIDsByAgentParams{TenantID: tenantID, AgentID: agentID})
}

func (r *GroupRepository) AddAgentMember(ctx context.Context, tenantID string, member *groupdomain.GroupAgentMember) (bool, error) {
	n, err := New(r.Pool).AddGroupAgentMember(ctx, AddGroupAgentMemberParams{
		TenantID: tenantID, GroupID: member.GroupID, AgentID: member.AgentID, CreatedAt: member.CreatedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *GroupRepository) RemoveAgentMember(ctx context.Context, tenantID, groupID, agentID string) (bool, error) {
	if !sharedpg.IsUUIDText(groupID) || !sharedpg.IsUUIDText(agentID) {
		return false, nil
	}
	n, err := New(r.Pool).RemoveGroupAgentMember(ctx, RemoveGroupAgentMemberParams{TenantID: tenantID, GroupID: groupID, AgentID: agentID})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *GroupRepository) RemoveAgentMemberships(ctx context.Context, tenantID, agentID string) error {
	if !sharedpg.IsUUIDText(agentID) {
		return nil
	}
	return New(r.Pool).RemoveAgentGroupMemberships(ctx, RemoveAgentGroupMembershipsParams{TenantID: tenantID, AgentID: agentID})
}
