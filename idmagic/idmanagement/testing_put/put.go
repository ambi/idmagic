// Package testing_put は、テストの準備として IdManagement の記録を置く。すでにあれば全体を置き換える。
// 製品の保存は、既存の行を拒む Create と、最新の行を変える Update に分かれている。
package testing_put

import (
	"context"
	"errors"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
)

// errNotStored は、置き換える行が固定までの間に消えたことを表す。
var errNotStored = errors.New("the replaced record is gone")

// User は、テストの準備として User を置く。すでにあれば全体を置き換える。
func User(ctx context.Context, users userports.UserRepository, user *userdomain.User) error {
	stored, err := users.FindBySub(ctx, user.ID)
	if err != nil {
		return err
	}
	if stored == nil {
		return users.Create(ctx, user)
	}
	stored, err = users.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		*current = *user
		return true, nil
	})
	if err == nil && stored == nil {
		return errNotStored
	}
	return err
}

// Group は、テストの準備として Group を置く。すでにあれば全体を置き換える。
func Group(ctx context.Context, groups groupports.GroupRepository, group *groupdomain.Group) error {
	stored, err := groups.FindByID(ctx, group.TenantID, group.ID)
	if err != nil {
		return err
	}
	if stored == nil {
		return groups.Create(ctx, group)
	}
	_, err = groups.Update(ctx, group.TenantID, group.ID, func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
		return group, nil
	})
	return err
}

// Agent は、テストの準備として Agent を置く。すでにあれば全体を置き換える。
func Agent(ctx context.Context, agents agentports.AgentRepository, agent *agentdomain.Agent) error {
	stored, err := agents.FindByID(ctx, agent.TenantID, agent.ID)
	if err != nil {
		return err
	}
	if stored == nil {
		return agents.Create(ctx, agent)
	}
	stored, err = agents.Update(ctx, agent.TenantID, agent.ID, func(current *agentdomain.Agent) (bool, error) {
		*current = *agent
		return true, nil
	})
	if err == nil && stored == nil {
		return errNotStored
	}
	return err
}

// DynamicRule は、テストの準備として規則を置く。すでにあれば全体を置き換える。
func DynamicRule(ctx context.Context, groups groupports.GroupRepository, rule *groupdomain.DynamicGroupRule) error {
	stored, err := groups.UpdateDynamicRule(ctx, rule.TenantID, rule.GroupID, func(*groupdomain.DynamicGroupRule) (*groupdomain.DynamicGroupRule, error) {
		return rule, nil
	})
	if err == nil && stored == nil {
		return errNotStored
	}
	return err
}

// UserAttributeSchema は、テストの準備として User のカスタム属性の定義を置く。すでにあれば全体を置き換える。
func UserAttributeSchema(ctx context.Context, schemas userports.TenantUserAttributeSchemaRepository, schema *userdomain.TenantUserAttributeSchema) error {
	_, err := schemas.Update(ctx, schema.TenantID, func(*userdomain.TenantUserAttributeSchema) (*userdomain.TenantUserAttributeSchema, error) {
		return schema, nil
	})
	return err
}

// GroupAttributeSchema は、テストの準備として Group のカスタム属性の定義を置く。すでにあれば全体を置き換える。
func GroupAttributeSchema(ctx context.Context, schemas groupports.TenantGroupAttributeSchemaRepository, schema *groupdomain.TenantGroupAttributeSchema) error {
	_, err := schemas.Update(ctx, schema.TenantID, func(*groupdomain.TenantGroupAttributeSchema) (*groupdomain.TenantGroupAttributeSchema, error) {
		return schema, nil
	})
	return err
}
