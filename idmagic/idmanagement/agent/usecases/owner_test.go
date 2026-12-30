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
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

//spec:covers REQ-OAUTH2-046, REQ-IDMANAGEMENT-094, REQ-OAUTH2-076: Group の所有者の状態と、承認できる所有者本人かを、現在の Active なメンバーで判定する
func TestAgentOwnersReadsCurrentGroupMembers(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	module := idmanagement.NewPostgresModule(pgstore.DB(t))
	owners := agentusecases.AgentOwners{Users: module.UserRepo, Groups: module.GroupRepo}
	for id, user := range map[string]struct {
		tenant string
		status idmdomain.UserStatus
	}{
		"active": {pgstore.ID("tenant-a"), idmdomain.UserStatusActive}, "outsider": {pgstore.ID("tenant-a"), idmdomain.UserStatusActive},
		"disabled": {pgstore.ID("tenant-a"), idmdomain.UserStatusDisabled},
	} {
		if err := module.UserRepo.Create(ctx, &userdomain.User{
			ID: pgstore.ID(id), TenantID: user.tenant, PreferredUsername: id, PasswordHash: "x",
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
		if err := module.GroupRepo.Create(ctx, &groupdomain.Group{ID: pgstore.ID(id), TenantID: pgstore.ID("tenant-a"), Name: id, MembershipType: groupdomain.GroupMembershipManual, MemberType: group.kind, Roles: []string{}, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		for _, member := range group.members {
			if _, err := module.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: pgstore.ID(id), UserID: pgstore.ID(member), Source: groupdomain.MembershipSourceManual, CreatedAt: now}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		tenant, user, group string
		want                agentdomain.OwnerStatus
	}{
		{pgstore.ID("tenant-a"), "active", "", agentdomain.OwnerStatusActive},
		{pgstore.ID("tenant-a"), "disabled", "", agentdomain.OwnerStatusDisabled},
		{pgstore.ID("tenant-a"), "nobody", "", agentdomain.OwnerStatusMissing},
		{pgstore.ID("tenant-b"), "active", "", agentdomain.OwnerStatusMissing},
		{pgstore.ID("tenant-a"), "", "mixed", agentdomain.OwnerStatusActive},
		{pgstore.ID("tenant-a"), "", "stopped", agentdomain.OwnerStatusDisabled},
		{pgstore.ID("tenant-a"), "", "empty", agentdomain.OwnerStatusDisabled},
		{pgstore.ID("tenant-a"), "", "agents", agentdomain.OwnerStatusMissing},
		{pgstore.ID("tenant-a"), "", "deleted", agentdomain.OwnerStatusMissing},
		{pgstore.ID("tenant-b"), "", "mixed", agentdomain.OwnerStatusMissing},
	} {
		agent := &agentdomain.Agent{TenantID: tc.tenant, OwnerUserID: optionalID(tc.user), OwnerGroupID: optionalID(tc.group)}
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
		agent := &agentdomain.Agent{TenantID: pgstore.ID("tenant-a"), OwnerUserID: optionalID(tc.user), OwnerGroupID: optionalID(tc.group)}
		if got, err := owners.IsActiveOwner(ctx, agent, optionalID(tc.approver)); err != nil || got != tc.want {
			t.Errorf("%+v: owner=%v err=%v", tc, got, err)
		}
	}
	// Group を読めない配線では、Group が所有する Agent を通さない。
	if active, err := (agentusecases.AgentOwners{Users: module.UserRepo}).Active(ctx, &agentdomain.Agent{TenantID: pgstore.ID("tenant-a"), OwnerGroupID: pgstore.ID("mixed")}); err != nil || active {
		t.Errorf("without groups: active=%v err=%v", active, err)
	}
}

// optionalID は、空の名前を「指定なし」のまま渡す。
func optionalID(name string) string {
	if name == "" {
		return ""
	}
	return pgstore.ID(name)
}
