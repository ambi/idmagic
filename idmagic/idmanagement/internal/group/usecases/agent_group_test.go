package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

var agentGroupNow = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

func seedAgents(t *testing.T, agents *pgstore.AgentRepository, list ...*agentdomain.Agent) {
	t.Helper()
	for _, agent := range list {
		agent.Kind, agent.OwnerUserID, agent.CreatedAt, agent.UpdatedAt = idmdomain.AgentKindAutonomous, pgstore.ID("user_alice"), agentGroupNow, agentGroupNow
		if agent.Status == "" {
			agent.Status = idmdomain.AgentStatusActive
		}
		if err := agents.Create(context.Background(), agent); err != nil {
			t.Fatal(err)
		}
	}
}

//spec:covers REQ-IDMANAGEMENT-117: エージェントの Group は手動の所属で同じテナントの killed でない Agent だけを成員にし、冪等にイベントを発行し、下流へ通知しない。
func TestAgentGroupHoldsOnlyAgents(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, events := newGroupDeps(t)
	notifier := &recordingGroupNotifier{}
	deps.ProvisioningNotifier = notifier
	agents := pgstore.NewAgentRepository(t)
	deps.AgentRepo = agents
	seedAgents(t, agents,
		&agentdomain.Agent{ID: pgstore.ID("agent-bot"), TenantID: tenancydomain.DefaultTenantID, Name: "Bot"},
		&agentdomain.Agent{ID: pgstore.ID("agent-killed"), TenantID: tenancydomain.DefaultTenantID, Name: "Killed", Status: idmdomain.AgentStatusKilled},
		&agentdomain.Agent{ID: pgstore.ID("agent-other"), TenantID: pgstore.ID("acme"), Name: "Other"},
	)

	group, err := groupusecases.CreateGroup(ctx, deps, groupusecases.CreateGroupInput{ActorUserID: "operator", Name: "bots", MemberType: groupdomain.GroupMemberAgent, Now: agentGroupNow})
	if err != nil || group.MemberType != groupdomain.GroupMemberAgent || group.MembershipType != groupdomain.GroupMembershipManual {
		t.Fatalf("create = (%+v, %v)", group, err)
	}
	if err := groupusecases.AddAgentMember(ctx, deps, "operator", group.ID, pgstore.ID("agent-bot"), agentGroupNow); err != nil {
		t.Fatal(err)
	}
	if err := groupusecases.AddAgentMember(ctx, deps, "operator", group.ID, pgstore.ID("agent-bot"), agentGroupNow); err != nil {
		t.Fatalf("repeated add: %v", err)
	}
	for _, missing := range []string{pgstore.ID("agent-killed"), pgstore.ID("agent-other"), pgstore.ID("agent-none")} {
		if err := groupusecases.AddAgentMember(ctx, deps, "operator", group.ID, missing, agentGroupNow); !errors.Is(err, groupusecases.ErrAgentNotFound) {
			t.Fatalf("add %s: %v, want agent not found", missing, err)
		}
	}
	if err := groupusecases.AddMember(ctx, deps, "operator", group.ID, pgstore.ID("user_alice"), agentGroupNow); !errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
		t.Fatalf("user into agent group: %v", err)
	}
	roles := []string{"auditor"}
	if _, err := groupusecases.UpdateGroup(ctx, deps, groupusecases.UpdateGroupInput{ActorUserID: "operator", ID: group.ID, Roles: &roles, Now: agentGroupNow}); !errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
		t.Fatalf("roles on agent group: %v", err)
	}
	members, err := groupusecases.GroupAgentMembers(ctx, deps, group)
	if err != nil || len(members) != 1 || members[0].AgentID != pgstore.ID("agent-bot") || members[0].Name != "Bot" || members[0].Status != idmdomain.AgentStatusActive {
		t.Fatalf("members = (%+v, %v)", members, err)
	}
	if err := groupusecases.RemoveAgentMember(ctx, deps, "operator", group.ID, pgstore.ID("agent-bot"), agentGroupNow); err != nil {
		t.Fatal(err)
	}
	if err := groupusecases.RemoveAgentMember(ctx, deps, "operator", group.ID, pgstore.ID("agent-bot"), agentGroupNow); err != nil {
		t.Fatalf("repeated remove: %v", err)
	}
	if got, want := eventTypes(*events), []string{"GroupCreated", "GroupAgentMemberAdded", "GroupAgentMemberRemoved"}; !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if notifier.calls != 0 {
		t.Fatalf("agent group notified provisioning %d times", notifier.calls)
	}

	people, err := groupusecases.CreateGroup(ctx, deps, groupusecases.CreateGroupInput{ActorUserID: "operator", Name: "people", Now: agentGroupNow})
	if err != nil || people.MemberType != groupdomain.GroupMemberUser {
		t.Fatalf("default member type = (%+v, %v)", people, err)
	}
	if err := groupusecases.AddAgentMember(ctx, deps, "operator", people.ID, pgstore.ID("agent-bot"), agentGroupNow); !errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
		t.Fatalf("agent into user group: %v", err)
	}
}

//spec:covers REQ-IDMANAGEMENT-117: エージェントの Group に動的な所属、ロール、上流の管理を指定した作成は拒否し、Group を作らない。
func TestAgentGroupRejectsUserOnlySettings(t *testing.T) {
	for name, in := range map[string]groupusecases.CreateGroupInput{
		"dynamic":  {MembershipType: groupdomain.GroupMembershipDynamic},
		"roles":    {Roles: []string{"auditor"}},
		"upstream": {UpstreamManaged: true},
	} {
		t.Run(name, func(t *testing.T) {
			deps, _ := newGroupDeps(t)
			ctx := testing_tenant.Default(context.Background())
			in.ActorUserID, in.Name, in.MemberType, in.Now = "operator", "bots", groupdomain.GroupMemberAgent, agentGroupNow
			if _, err := groupusecases.CreateGroup(ctx, deps, in); !errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
				t.Fatalf("err = %v, want member type mismatch", err)
			}
			if count, err := deps.GroupRepo.Count(ctx, tenancydomain.DefaultTenantID); err != nil || count != 0 {
				t.Fatalf("rejected create stored a group: (%d, %v)", count, err)
			}
		})
	}
}
