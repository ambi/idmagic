// Package usecases は、ほかのモジュールも使う Agent の所有者の判定を公開する。
package usecases

import (
	"context"

	agentdomain "github.com/ambi/idmagic/backend/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
)

// AgentOwners は、Agent の所有者である User か Group の現在の状態を読む。Group の所有者は、判定のたびに現在の
// メンバーを読む。動的グループの所属の変化はイベントを発行しないので、所属の変化を契機にした反映には頼れない。
type AgentOwners struct {
	Users  userports.UserRepository
	Groups groupports.GroupRepository
}

// Active は、所有者が責任を負える状態かを返す。User なら Active であること、Group なら Active なメンバーが一人でも
// いることを確かめる。所有者を解決できなければ false を返す。
func (o AgentOwners) Active(ctx context.Context, agent *agentdomain.Agent) (bool, error) {
	status, err := o.Status(ctx, agent)
	return status == agentdomain.OwnerStatusActive, err
}

// Status は所有者の状態を返す。Group に Active なメンバーがいなければ Disabled、別のテナントか削除済みの
// 所有者は Missing とする。
func (o AgentOwners) Status(ctx context.Context, agent *agentdomain.Agent) (agentdomain.OwnerStatus, error) {
	if agent.OwnerGroupID != "" {
		return o.groupStatus(ctx, agent.TenantID, agent.OwnerGroupID)
	}
	owner, err := o.user(ctx, agent.TenantID, agent.OwnerUserID)
	if err != nil {
		return "", err
	}
	if owner == nil {
		return agentdomain.OwnerStatusMissing, nil
	}
	if owner.IsActive() {
		return agentdomain.OwnerStatusActive, nil
	}
	if owner.Lifecycle.EffectiveStatus() == idmdomain.UserStatusPendingDeletion {
		return agentdomain.OwnerStatusPendingDeletion, nil
	}
	return agentdomain.OwnerStatusDisabled, nil
}

// IsActiveOwner は、userID が Active な所有者本人か、所有者の Group の Active なメンバーかを返す。
func (o AgentOwners) IsActiveOwner(ctx context.Context, agent *agentdomain.Agent, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	if agent.OwnerGroupID == "" {
		if agent.OwnerUserID != userID {
			return false, nil
		}
	} else {
		members, err := o.groupMembers(ctx, agent.TenantID, agent.OwnerGroupID)
		if err != nil {
			return false, err
		}
		member := false
		for _, m := range members {
			member = member || m.UserID == userID
		}
		if !member {
			return false, nil
		}
	}
	user, err := o.user(ctx, agent.TenantID, userID)
	return user != nil && user.IsActive(), err
}

func (o AgentOwners) groupStatus(ctx context.Context, tenantID, groupID string) (agentdomain.OwnerStatus, error) {
	if o.Groups == nil {
		return agentdomain.OwnerStatusMissing, nil
	}
	group, err := o.Groups.FindByID(ctx, tenantID, groupID)
	if err != nil {
		return "", err
	}
	if group == nil || group.MemberType.Effective() != groupdomain.GroupMemberUser {
		return agentdomain.OwnerStatusMissing, nil
	}
	members, err := o.groupMembers(ctx, tenantID, groupID)
	if err != nil {
		return "", err
	}
	for _, member := range members {
		user, err := o.user(ctx, tenantID, member.UserID)
		if err != nil {
			return "", err
		}
		if user != nil && user.IsActive() {
			return agentdomain.OwnerStatusActive, nil
		}
	}
	return agentdomain.OwnerStatusDisabled, nil
}

func (o AgentOwners) groupMembers(ctx context.Context, tenantID, groupID string) ([]*groupdomain.GroupMember, error) {
	if o.Groups == nil {
		return nil, nil
	}
	return o.Groups.ListMembersByGroup(ctx, tenantID, groupID)
}

func (o AgentOwners) user(ctx context.Context, tenantID, userID string) (*userdomain.User, error) {
	if o.Users == nil {
		return nil, nil //nolint:nilnil // 読めない所有者は、存在しない所有者として扱う。
	}
	user, err := o.Users.FindBySub(ctx, userID)
	if err != nil || user == nil || user.TenantID != tenantID || user.IsDeleted() {
		return nil, err
	}
	return user, nil
}
