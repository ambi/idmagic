package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentusecases "github.com/ambi/idmagic/idmagic/idmanagement/agent/usecases"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

//spec:covers REQ-OAUTH2-046, REQ-IDMANAGEMENT-094, REQ-OAUTH2-076: Group の所有者の状態と、承認できる所有者本人かを、現在の Active なメンバーで判定する
func TestAgentOwnersReadsCurrentGroupMembers(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	module := idmanagement.NewMemoryModule()
	owners := agentusecases.AgentOwners{Users: module.UserRepo, Groups: module.GroupRepo}
	for id, user := range map[string]struct {
		tenant string
		status idmdomain.UserStatus
	}{
		"active": {"tenant", idmdomain.UserStatusActive}, "outsider": {"tenant", idmdomain.UserStatusActive},
		"disabled": {"tenant", idmdomain.UserStatusDisabled},
	} {
		if err := module.UserRepo.Save(ctx, &userdomain.User{
			ID: id, TenantID: user.tenant, PreferredUsername: id, PasswordHash: "x",
			Lifecycle: userdomain.UserLifecycle{Status: user.status}, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for id, group := range map[string]struct {
		kind    groupdomain.GroupMemberType
		members []string
	}{
		"mixed": {groupdomain.GroupMemberUser, []string{"disabled", "active"}}, "stopped": {groupdomain.GroupMemberUser, []string{"disabled"}},
		"empty": {groupdomain.GroupMemberUser, nil}, "agents": {groupdomain.GroupMemberAgent, nil},
	} {
		if err := module.GroupRepo.Save(ctx, &groupdomain.Group{ID: id, TenantID: "tenant", Name: id, MemberType: group.kind, Roles: []string{}, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		for _, member := range group.members {
			if _, err := module.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: id, UserID: member, Source: groupdomain.MembershipSourceManual, CreatedAt: now}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		tenant, user, group string
		want                agentdomain.OwnerStatus
	}{
		{"tenant", "active", "", agentdomain.OwnerStatusActive},
		{"tenant", "disabled", "", agentdomain.OwnerStatusDisabled},
		{"tenant", "nobody", "", agentdomain.OwnerStatusMissing},
		{"other", "active", "", agentdomain.OwnerStatusMissing},
		{"tenant", "", "mixed", agentdomain.OwnerStatusActive},
		{"tenant", "", "stopped", agentdomain.OwnerStatusDisabled},
		{"tenant", "", "empty", agentdomain.OwnerStatusDisabled},
		{"tenant", "", "agents", agentdomain.OwnerStatusMissing},
		{"tenant", "", "deleted", agentdomain.OwnerStatusMissing},
		{"other", "", "mixed", agentdomain.OwnerStatusMissing},
	} {
		agent := &agentdomain.Agent{TenantID: tc.tenant, OwnerUserID: tc.user, OwnerGroupID: tc.group}
		status, err := owners.Status(ctx, agent)
		if err != nil || status != tc.want {
			t.Errorf("%+v: status=%s err=%v", tc, status, err)
		}
		if active, err := owners.Active(ctx, agent); err != nil || active != (tc.want == agentdomain.OwnerStatusActive) {
			t.Errorf("%+v: active=%v err=%v", tc, active, err)
		}
	}
	for _, tc := range []struct {
		user, group, approver string
		want                  bool
	}{
		{"", "mixed", "active", true},
		{"", "mixed", "disabled", false},
		{"", "mixed", "outsider", false},
		{"", "mixed", "", false},
		{"active", "", "active", true},
		{"active", "", "outsider", false},
		{"disabled", "", "disabled", false},
	} {
		agent := &agentdomain.Agent{TenantID: "tenant", OwnerUserID: tc.user, OwnerGroupID: tc.group}
		if got, err := owners.IsActiveOwner(ctx, agent, tc.approver); err != nil || got != tc.want {
			t.Errorf("%+v: owner=%v err=%v", tc, got, err)
		}
	}
	// Group を読めない配線では、Group が所有する Agent を通さない。
	if active, err := (agentusecases.AgentOwners{Users: module.UserRepo}).Active(ctx, &agentdomain.Agent{TenantID: "tenant", OwnerGroupID: "mixed"}); err != nil || active {
		t.Errorf("without groups: active=%v err=%v", active, err)
	}
}
