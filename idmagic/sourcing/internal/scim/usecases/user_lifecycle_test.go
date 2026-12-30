package usecases_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	scimusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/usecases"
)

// scimUserLifecycle は、組み立ての地点と同じく IdManagement の操作を SCIM のポートへ渡す。
func scimUserLifecycle(users userports.UserRepository) scimports.UserLifecycle {
	return idmanagement.Module{UserRepo: users}.UserLifecycleCommands(idmanagement.LifecycleDeps{}, nil, ignoreRevocation{}, "scim")
}

type scimOwnerFixture struct {
	u       *scimusecases.Usecases
	users   userports.UserRepository
	agents  agentports.AgentRepository
	events  []string
	scimID  string
	ownerID string
}

func newScimOwnerFixture(t *testing.T) *scimOwnerFixture {
	t.Helper()
	ctx := context.Background()
	f := &scimOwnerFixture{users: idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo, agents: idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo}
	lifecycle := idmanagement.Module{UserRepo: f.users, AgentRepo: f.agents}.UserLifecycleCommands(idmanagement.LifecycleDeps{}, func(event spec.DomainEvent) error { f.events = append(f.events, event.EventType()); return nil }, ignoreRevocation{}, "scim")
	refs, groups := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo, idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	f.u = scimusecases.NewUsecases(refs, f.users, groups, lifecycle, func(spec.DomainEvent) {}, scimIdentityWrites(t, refs, f.users, groups, func(spec.DomainEvent) {}))
	created, err := f.u.CreateUser(ctx, scimTenant, map[string]any{"userName": "alice", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	f.scimID, _ = created["id"].(string)
	owner, err := f.users.FindByUsername(ctx, scimTenant, "alice")
	if err != nil || owner == nil {
		t.Fatalf("owner=%v err=%v", owner, err)
	}
	f.ownerID = owner.ID
	now := time.Now()
	if err := testing_put.Agent(ctx, f.agents, &agentdomain.Agent{
		ID: rows.ID("deploy-bot"), TenantID: scimTenant, Name: "deploy-bot", Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: owner.ID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *scimOwnerFixture) agentStatus(t *testing.T) idmdomain.AgentStatus {
	t.Helper()
	agent, err := f.agents.FindByID(context.Background(), scimTenant, rows.ID("deploy-bot"))
	if err != nil || agent == nil {
		t.Fatalf("agent=%v err=%v", agent, err)
	}
	return agent.Status
}

// REQ-IDMANAGEMENT-081 の主要な使い方：SCIM の取り込みが所有者を止めると、所有する Agent も止まる。
//
//spec:covers EX-IDMANAGEMENT-081-03: SCIM の PATCH による active=false が IdManagement の無効化を通り、User を Disabled にして UserDisabled を発行し、所有する Agent を Disabled にすること。
func TestScimDeactivationStopsTheUserAndTheAgentsTheyOwn(t *testing.T) {
	f := newScimOwnerFixture(t)
	out, err := f.u.PatchUser(context.Background(), scimTenant, f.scimID, patchBody(patchOp("replace", "active", false)))
	if err != nil {
		t.Fatal(err)
	}
	if out["active"] != false {
		t.Fatalf("応答の active=%v, want false", out["active"])
	}
	owner, _ := f.users.FindBySub(context.Background(), f.ownerID)
	if owner.Lifecycle.Status != idmdomain.UserStatusDisabled {
		t.Fatalf("User の状態=%s, want disabled", owner.Lifecycle.Status)
	}
	if got := f.agentStatus(t); got != idmdomain.AgentStatusDisabled {
		t.Fatalf("Agent の状態=%s, want disabled", got)
	}
	if len(f.events) != 2 || f.events[0] != "UserDisabled" || f.events[1] != "AgentDisabled" {
		t.Fatalf("events=%v, want [UserDisabled AgentDisabled]", f.events)
	}
}

// active に触れない PATCH は、Active の User も Disabled の User も止めず、再開もしない。
func TestScimPatchWithoutActiveLeavesTheUserStatusAlone(t *testing.T) {
	for _, active := range []bool{true, false} {
		t.Run(strconv.FormatBool(active), func(t *testing.T) {
			f := newScimOwnerFixture(t)
			ctx := context.Background()
			if !active {
				if _, err := f.u.PatchUser(ctx, scimTenant, f.scimID, patchBody(patchOp("replace", "active", false))); err != nil {
					t.Fatal(err)
				}
			}
			f.events = nil
			out, err := f.u.PatchUser(ctx, scimTenant, f.scimID, patchBody(patchOp("replace", "name.givenName", "Alice")))
			if err != nil {
				t.Fatal(err)
			}
			if out["active"] != active || len(f.events) != 0 {
				t.Fatalf("active=%v events=%v, want active=%v and no events", out["active"], f.events, active)
			}
		})
	}
}

// PUT の全置換でも active=false は IdManagement の無効化を通る。再び active=true にしても Agent は止まったままである。
func TestScimReplaceDeactivatesThroughIdManagementAndReactivationKeepsAgentsStopped(t *testing.T) {
	f := newScimOwnerFixture(t)
	ctx := context.Background()
	if _, err := f.u.UpdateUser(ctx, scimTenant, f.scimID, map[string]any{"userName": "alice", "active": false}); err != nil {
		t.Fatal(err)
	}
	if got := f.agentStatus(t); got != idmdomain.AgentStatusDisabled {
		t.Fatalf("無効化の後の Agent の状態=%s, want disabled", got)
	}
	out, err := f.u.UpdateUser(ctx, scimTenant, f.scimID, map[string]any{"userName": "alice", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	if out["active"] != true {
		t.Fatalf("応答の active=%v, want true", out["active"])
	}
	if got := f.agentStatus(t); got != idmdomain.AgentStatusDisabled {
		t.Fatalf("再有効化の後の Agent の状態=%s, want disabled", got)
	}
	if f.events[len(f.events)-1] != "UserEnabled" {
		t.Fatalf("events=%v, want UserEnabled last", f.events)
	}
}

// SCIM の削除は IdManagement の削除の予約を通り、User を PendingDeletion にして所有する Agent を止める。
func TestScimDeleteSchedulesDeletionThroughIdManagement(t *testing.T) {
	f := newScimOwnerFixture(t)
	if err := f.u.DeleteUser(context.Background(), scimTenant, f.scimID); err != nil {
		t.Fatal(err)
	}
	owner, _ := f.users.FindBySub(context.Background(), f.ownerID)
	if owner.Lifecycle.Status != idmdomain.UserStatusPendingDeletion {
		t.Fatalf("User の状態=%s, want pending deletion", owner.Lifecycle.Status)
	}
	if got := f.agentStatus(t); got != idmdomain.AgentStatusDisabled {
		t.Fatalf("Agent の状態=%s, want disabled", got)
	}
	if len(f.events) == 0 || f.events[0] != "UserSoftDeleted" {
		t.Fatalf("events=%v, want UserSoftDeleted first", f.events)
	}
}
