// Package principals_idmanagement は代行チェーン上のプリンシパルの有効性と、利用者の Group の
// 所属を IdManagement の記録から解決する。AccessControl は判断の実体を持たず、記録の正である
// こちらへ問い合わせるだけである。
package principals_idmanagement

import (
	"context"
	"errors"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
)

var errGroupsUnavailable = errors.New("group repository is not configured")

// Resolver は認可モデルの主体型を IdManagement の Repository へ写す。
// 知らない主体型は有効とみなさない (fail-closed)。
type Resolver struct {
	Agents agentports.AgentRepository
	Users  userports.UserRepository
	Groups groupports.GroupRepository
}

func (r Resolver) IsPrincipalActive(ctx context.Context, tenantID, principalType, principalID string) (bool, error) {
	switch principalType {
	case "agent":
		if r.Agents == nil {
			return false, nil
		}
		agent, err := r.Agents.FindByID(ctx, tenantID, principalID)
		if err != nil || agent == nil {
			return false, err
		}
		return agent.IsActive(), nil
	case "user":
		if r.Users == nil {
			return false, nil
		}
		user, err := r.Users.FindBySub(ctx, principalID)
		if err != nil || user == nil {
			return false, err
		}
		// 別テナントの User を代行者として通さない。
		return user.TenantID == tenantID && user.IsActive(), nil
	default:
		return false, nil
	}
}

// GroupIDs は主体が現在所属する Group の ID を返す。利用者は人の Group に、手動の所属と、有効な規則の
// 現在のバージョンによる動的グループの所属で属し、Agent はエージェントの Group に手動の所属で属する。
// 判定は IdManagement が行う。ほかの主体は Group に所属しない。
func (r Resolver) GroupIDs(ctx context.Context, tenantID, principalType, principalID string) ([]string, error) {
	if principalType != "user" && principalType != "agent" {
		return nil, nil
	}
	if r.Groups == nil {
		return nil, errGroupsUnavailable
	}
	if principalType == "agent" {
		return r.Groups.ListGroupIDsByAgent(ctx, tenantID, principalID)
	}
	groups, err := r.Groups.ListGroupsByUser(ctx, tenantID, principalID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.ID)
	}
	return ids, nil
}
