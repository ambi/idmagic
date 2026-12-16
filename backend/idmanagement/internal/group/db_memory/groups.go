package db_memory

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ambi/idmagic/backend/shared/kernel"

	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"
)

// =====================================================================
// GroupRepository
// =====================================================================

type GroupRepository struct {
	mu      sync.RWMutex
	groups  map[string]*groupdomain.Group         // key: sharedmem.TenantKey(tenant_id, id)
	members map[string][]*groupdomain.GroupMember // key: sharedmem.TenantKey(tenant_id, group_id)
	// agents はエージェントの Group の所属である。key は members と同じ。
	agents map[string][]*groupdomain.GroupAgentMember
	rules  map[string]*groupdomain.DynamicGroupRule
}

func NewGroupRepository() *GroupRepository {
	return &GroupRepository{
		groups:  map[string]*groupdomain.Group{},
		members: map[string][]*groupdomain.GroupMember{},
		agents:  map[string][]*groupdomain.GroupAgentMember{},
		rules:   map[string]*groupdomain.DynamicGroupRule{},
	}
}

func cloneGroup(group *groupdomain.Group) *groupdomain.Group {
	cloned := *group
	cloned.Roles = slices.Clone(group.Roles)
	if group.RoleDelegation != nil {
		delegation := *group.RoleDelegation
		delegation.Roles = slices.Clone(delegation.Roles)
		cloned.RoleDelegation = &delegation
	}
	cloned.Attributes = maps.Clone(group.Attributes)
	return &cloned
}

func (r *GroupRepository) ListAll(_ context.Context, tenantID string) ([]*groupdomain.Group, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*groupdomain.Group, 0)
	for _, group := range r.groups {
		if group.TenantID == tenantID {
			out = append(out, cloneGroup(group))
		}
	}
	slices.SortFunc(out, func(a, b *groupdomain.Group) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// ListPage implements ports.GroupRepository.ListPage: keyset
// pagination ordered by (Name, ID) ascending, strictly after the given keyset.
func (r *GroupRepository) ListPage(ctx context.Context, tenantID, afterName, afterID string, limit int) ([]*groupdomain.Group, error) {
	return r.ListPageFiltered(ctx, tenantID, "", afterName, afterID, limit)
}

func (r *GroupRepository) ListPageBefore(ctx context.Context, tenantID, beforeName, beforeID string, limit int) ([]*groupdomain.Group, error) {
	return r.ListPageBeforeFiltered(ctx, tenantID, "", beforeName, beforeID, limit)
}

func (r *GroupRepository) Count(ctx context.Context, tenantID string) (int64, error) {
	return r.CountFiltered(ctx, tenantID, "")
}

func (r *GroupRepository) ListPageFiltered(_ context.Context, tenantID, query, afterName, afterID string, limit int) ([]*groupdomain.Group, error) {
	key := func(g *groupdomain.Group) (string, string) { return g.Name, g.ID }
	return sharedmem.KeysetPage(r.filteredGroups(tenantID, query), key, false, afterName, afterID, limit), nil
}

func (r *GroupRepository) ListPageBeforeFiltered(_ context.Context, tenantID, query, beforeName, beforeID string, limit int) ([]*groupdomain.Group, error) {
	key := func(g *groupdomain.Group) (string, string) { return g.Name, g.ID }
	return sharedmem.KeysetPageBefore(r.filteredGroups(tenantID, query), key, false, beforeName, beforeID, limit), nil
}

func (r *GroupRepository) CountFiltered(_ context.Context, tenantID, query string) (int64, error) {
	return int64(len(r.filteredGroups(tenantID, query))), nil
}

// filteredGroups は、テナントの Group のうち query に一致するものを複製して返す。
func (r *GroupRepository) filteredGroups(tenantID, query string) []*groupdomain.Group {
	r.mu.RLock()
	defer r.mu.RUnlock()
	needle := strings.ToLower(query)
	out := make([]*groupdomain.Group, 0)
	for _, group := range r.groups {
		if group.TenantID == tenantID && groupMatchesQuery(group, needle) {
			out = append(out, cloneGroup(group))
		}
	}
	return out
}

func groupMatchesQuery(group *groupdomain.Group, needle string) bool {
	if needle == "" {
		return true
	}
	email := ""
	if group.Email != nil {
		email = *group.Email
	}
	for _, field := range []string{group.Name, email, group.ID} {
		if strings.Contains(strings.ToLower(field), needle) {
			return true
		}
	}
	return false
}

func (r *GroupRepository) FindByID(_ context.Context, tenantID, id string) (*groupdomain.Group, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	group := r.groups[sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)]
	if group == nil {
		return nil, nil
	}
	return cloneGroup(group), nil
}

func (r *GroupRepository) Save(_ context.Context, group *groupdomain.Group) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(group.TenantID, group.ID, kernel.DefaultTenantID)
	cloned := cloneGroup(group)
	if previous := r.groups[key]; previous != nil {
		cloned.UpstreamManaged = cloned.UpstreamManaged || previous.UpstreamManaged
		cloned.RoleDelegation = cloneGroup(previous).RoleDelegation
	}
	r.groups[key] = cloned
	return nil
}

func (r *GroupRepository) Delete(_ context.Context, tenantID, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.groups, sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID))
	delete(r.members, sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID))
	delete(r.agents, sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID))
	delete(r.rules, sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID))
	return nil
}

func (r *GroupRepository) Update(_ context.Context, tenantID, id string, change groupports.GroupChange) (*groupdomain.Group, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)
	var current *groupdomain.Group
	if stored := r.groups[key]; stored != nil {
		current = cloneGroup(stored)
	}
	members := make([]*groupdomain.GroupMember, 0, len(r.members[key]))
	for _, member := range r.members[key] {
		cloned := *member
		members = append(members, &cloned)
	}
	slices.SortFunc(members, func(a, b *groupdomain.GroupMember) int { return strings.Compare(a.UserID, b.UserID) })
	updated, err := change(current, members, cloneDynamicRule(r.rules[key]))
	if err != nil {
		return nil, err
	}
	if updated == nil {
		delete(r.groups, key)
		delete(r.members, key)
		delete(r.agents, key)
		delete(r.rules, key)
		return nil, nil
	}
	r.groups[key] = cloneGroup(updated)
	return cloneGroup(updated), nil
}

func (r *GroupRepository) SetRoleDelegation(_ context.Context, tenantID, groupID string, delegation *groupdomain.GroupRoleDelegation, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)
	group := r.groups[key]
	if group == nil {
		return groupdomain.ErrDelegationGroupNotFound
	}
	updated := *group
	updated.RoleDelegation = delegation
	updated.UpdatedAt = now
	r.groups[key] = cloneGroup(&updated)
	return nil
}

func cloneDynamicRule(rule *groupdomain.DynamicGroupRule) *groupdomain.DynamicGroupRule {
	if rule == nil {
		return nil
	}
	cloned := *rule
	cloned.ReferencedAttributes = slices.Clone(rule.ReferencedAttributes)
	return &cloned
}

func (r *GroupRepository) FindDynamicRule(_ context.Context, tenantID, groupID string) (*groupdomain.DynamicGroupRule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneDynamicRule(r.rules[sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)]), nil
}

func (r *GroupRepository) ListDynamicRules(_ context.Context, tenantID string) ([]*groupdomain.DynamicGroupRule, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []*groupdomain.DynamicGroupRule{}
	for _, rule := range r.rules {
		if rule.TenantID == tenantID {
			out = append(out, cloneDynamicRule(rule))
		}
	}
	return out, nil
}

func (r *GroupRepository) SaveDynamicRule(_ context.Context, rule *groupdomain.DynamicGroupRule) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules[sharedmem.ScopedKey(rule.TenantID, rule.GroupID, kernel.DefaultTenantID)] = cloneDynamicRule(rule)
	return nil
}

func (r *GroupRepository) ListMembersByGroup(_ context.Context, tenantID, groupID string) ([]*groupdomain.GroupMember, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	stored := r.members[sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)]
	out := make([]*groupdomain.GroupMember, 0, len(stored))
	for _, member := range stored {
		cloned := *member
		out = append(out, &cloned)
	}
	slices.SortFunc(out, func(a, b *groupdomain.GroupMember) int { return strings.Compare(a.UserID, b.UserID) })
	return out, nil
}

func (r *GroupRepository) ListRoleNames(_ context.Context, tenantID string) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	roles := []string{}
	for _, group := range r.groups {
		if group.TenantID == tenantID {
			roles = append(roles, group.Roles...)
		}
	}
	return roles, nil
}

func (r *GroupRepository) ListGroupsByUser(ctx context.Context, tenantID, userID string) ([]*groupdomain.Group, error) {
	groups, err := r.ListGroupsByUsers(ctx, tenantID, []string{userID})
	return groups[userID], err
}

func (r *GroupRepository) ListGroupsByUsers(_ context.Context, tenantID string, userIDs []string) (map[string][]*groupdomain.Group, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string][]*groupdomain.Group, len(userIDs))
	for _, userID := range userIDs {
		out[userID] = []*groupdomain.Group{}
	}
	for key, members := range r.members {
		group := r.groups[key]
		if group == nil || group.TenantID != tenantID {
			continue
		}
		expression := ""
		if rule := r.rules[key]; rule != nil && group.MembershipType.Effective() == groupdomain.GroupMembershipDynamic {
			expression = rule.Expression
		}
		for _, member := range members {
			if groups, requested := out[member.UserID]; requested && r.membershipEffective(key, group, member) {
				cloned := cloneGroup(group)
				cloned.Roles = group.RolesForMembership(expression)
				out[member.UserID] = append(groups, cloned)
			}
		}
	}
	for _, groups := range out {
		slices.SortFunc(groups, func(a, b *groupdomain.Group) int {
			if order := strings.Compare(a.Name, b.Name); order != 0 {
				return order
			}
			return strings.Compare(a.ID, b.ID)
		})
	}
	return out, nil
}

func (r *GroupRepository) membershipEffective(key string, group *groupdomain.Group, member *groupdomain.GroupMember) bool {
	if group.MembershipType.Effective() == groupdomain.GroupMembershipManual {
		return member.Source.Effective() == groupdomain.MembershipSourceManual
	}
	rule := r.rules[key]
	return rule != nil && rule.Enabled && member.Source == groupdomain.MembershipSourceDynamicRule && member.RuleVersion != nil && *member.RuleVersion == rule.Version
}

func (r *GroupRepository) CountMembers(_ context.Context, tenantID, groupID string) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)
	return len(r.members[key]) + len(r.agents[key]), nil
}

func (r *GroupRepository) AddMember(_ context.Context, member *groupdomain.GroupMember) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.memberKey(member.GroupID)
	for _, existing := range r.members[key] {
		if existing.UserID == member.UserID {
			return false, nil
		}
	}
	cloned := *member
	r.members[key] = append(r.members[key], &cloned)
	return true, nil
}

func (r *GroupRepository) RemoveMember(_ context.Context, tenantID, groupID, userID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)
	members := r.members[key]
	for i, existing := range members {
		if existing.UserID == userID {
			r.members[key] = slices.Delete(members, i, i+1)
			return true, nil
		}
	}
	return false, nil
}

// memberKey は group_id から所属する group のテナントを解決して member マップの
// キーを作る。GroupMember は tenant_id を持たないため group から引く。
func (r *GroupRepository) memberKey(groupID string) string {
	for key, group := range r.groups {
		if group.ID == groupID {
			return key
		}
	}
	return groupID
}

func (r *GroupRepository) ListAgentMembersByGroup(_ context.Context, tenantID, groupID string) ([]*groupdomain.GroupAgentMember, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	stored := r.agents[sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)]
	out := make([]*groupdomain.GroupAgentMember, 0, len(stored))
	for _, member := range stored {
		cloned := *member
		out = append(out, &cloned)
	}
	slices.SortFunc(out, func(a, b *groupdomain.GroupAgentMember) int { return strings.Compare(a.AgentID, b.AgentID) })
	return out, nil
}

func (r *GroupRepository) ListGroupIDsByAgent(_ context.Context, tenantID, agentID string) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := []string{}
	for key, members := range r.agents {
		group := r.groups[key]
		if group == nil || group.TenantID != tenantID {
			continue
		}
		if slices.ContainsFunc(members, func(m *groupdomain.GroupAgentMember) bool { return m.AgentID == agentID }) {
			ids = append(ids, group.ID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (r *GroupRepository) AddAgentMember(_ context.Context, tenantID string, member *groupdomain.GroupAgentMember) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, member.GroupID, kernel.DefaultTenantID)
	if r.groups[key] == nil {
		return false, nil
	}
	if slices.ContainsFunc(r.agents[key], func(m *groupdomain.GroupAgentMember) bool { return m.AgentID == member.AgentID }) {
		return false, nil
	}
	cloned := *member
	r.agents[key] = append(r.agents[key], &cloned)
	return true, nil
}

func (r *GroupRepository) RemoveAgentMember(_ context.Context, tenantID, groupID, agentID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, groupID, kernel.DefaultTenantID)
	members := r.agents[key]
	index := slices.IndexFunc(members, func(m *groupdomain.GroupAgentMember) bool { return m.AgentID == agentID })
	if index < 0 {
		return false, nil
	}
	r.agents[key] = slices.Delete(members, index, index+1)
	return true, nil
}

func (r *GroupRepository) RemoveAgentMemberships(_ context.Context, tenantID, agentID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, members := range r.agents {
		if group := r.groups[key]; group == nil || group.TenantID != tenantID {
			continue
		}
		r.agents[key] = slices.DeleteFunc(members, func(m *groupdomain.GroupAgentMember) bool { return m.AgentID == agentID })
	}
	return nil
}
