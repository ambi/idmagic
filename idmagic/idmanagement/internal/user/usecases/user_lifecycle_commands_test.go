package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/authentication"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

var lifecycleNow = time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)

type lifecycleFixture struct {
	adapter userusecases.UserLifecycleCommands
	users   *pgstore.UserRepository
	agents  *pgstore.AgentRepository
	events  *[]spec.DomainEvent
}

func newLifecycleFixture(t *testing.T, status idmdomain.UserStatus) *lifecycleFixture {
	t.Helper()
	f := &lifecycleFixture{users: pgstore.NewUserRepository(t), agents: pgstore.NewAgentRepository(t), events: &[]spec.DomainEvent{}}
	f.users.Seed(&userdomain.User{
		ID: pgstore.ID("alice"), TenantID: pgstore.ID("tenant-a"), PreferredUsername: "alice", PasswordHash: "hash", Roles: []string{},
		Lifecycle: userdomain.UserLifecycle{Status: status}, CreatedAt: lifecycleNow, UpdatedAt: lifecycleNow,
	})
	if err := testing_put.Agent(context.Background(), f.agents, &agentdomain.Agent{
		ID: pgstore.ID("deploy-bot"), TenantID: pgstore.ID("tenant-a"), Name: "deploy-bot", Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: pgstore.ID("alice"), Status: idmdomain.AgentStatusActive, CreatedAt: lifecycleNow, UpdatedAt: lifecycleNow,
	}); err != nil {
		t.Fatal(err)
	}
	f.adapter = userusecases.UserLifecycleCommands{
		Deps: userusecases.AdminUserDeps{
			Revocation:              ignoreRevocation{},
			ValidateInitialPassword: authentication.ValidateInitialPassword,
			UserCredentials:         authentication.Module{}.UserCredentials(),
			UserRepo:                f.users, AgentRepo: f.agents,
			Emit: func(event spec.DomainEvent) error { *f.events = append(*f.events, event); return nil },
		},
		Actor: "scim",
	}
	return f
}

type reactorFunc func(context.Context, spec.DomainEvent) error

func (f reactorFunc) React(ctx context.Context, event spec.DomainEvent) error { return f(ctx, event) }

// 停止のイベントはすべて失効の反応器へ渡り、反応の失敗は停止の操作の誤りとして返る。
func TestStoppingAUserPassesEveryStopEventToTheRevocationReactor(t *testing.T) {
	f := newLifecycleFixture(t, idmdomain.UserStatusActive)
	var reacted []string
	f.adapter.Deps.Revocation = reactorFunc(func(_ context.Context, event spec.DomainEvent) error {
		reacted = append(reacted, event.EventType())
		return nil
	})
	if _, err := f.adapter.SetUserDisabled(context.Background(), pgstore.ID("tenant-a"), pgstore.ID("alice"), true, lifecycleNow); err != nil {
		t.Fatal(err)
	}
	if len(reacted) != 2 || reacted[0] != "UserDisabled" || reacted[1] != "AgentDisabled" {
		t.Fatalf("reacted=%v, want [UserDisabled AgentDisabled]", reacted)
	}

	failing := errors.New("epoch store down")
	g := newLifecycleFixture(t, idmdomain.UserStatusActive)
	g.adapter.Deps.Revocation = reactorFunc(func(context.Context, spec.DomainEvent) error { return failing })
	if _, err := g.adapter.SetUserDisabled(context.Background(), pgstore.ID("tenant-a"), pgstore.ID("alice"), true, lifecycleNow); !errors.Is(err, failing) {
		t.Fatalf("err=%v, want the reactor failure", err)
	}
}

// 失効の反応器を配線していない組み立ては、停止を監査だけで済ませず失敗させる。
func TestStoppingAUserWithoutTheRevocationReactorFails(t *testing.T) {
	f := newLifecycleFixture(t, idmdomain.UserStatusActive)
	f.adapter.Deps.Revocation = nil
	if _, err := f.adapter.SetUserDisabled(context.Background(), pgstore.ID("tenant-a"), pgstore.ID("alice"), true, lifecycleNow); !errors.Is(err, idmusecases.ErrAccessRevocationUnavailable) {
		t.Fatalf("err=%v, want ErrAccessRevocationUnavailable", err)
	}
}

//spec:covers REQ-IDMANAGEMENT-081: 管理 API の外のモジュールからの無効化が IdManagement の無効化を通り、User を Disabled にして UserDisabled を発行し、所有する Agent を Disabled にすること。
func TestModuleDisableStopsTheUserAndTheAgentsTheyOwn(t *testing.T) {
	f := newLifecycleFixture(t, idmdomain.UserStatusActive)
	changed, err := f.adapter.SetUserDisabled(context.Background(), pgstore.ID("tenant-a"), pgstore.ID("alice"), true, lifecycleNow)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v, want changed", changed, err)
	}
	user, _ := f.users.FindBySub(context.Background(), pgstore.ID("alice"))
	if user.Lifecycle.Status != idmdomain.UserStatusDisabled {
		t.Fatalf("User の状態=%s, want disabled", user.Lifecycle.Status)
	}
	agent, _ := f.agents.FindByID(context.Background(), pgstore.ID("tenant-a"), pgstore.ID("deploy-bot"))
	if agent.Status != idmdomain.AgentStatusDisabled {
		t.Fatalf("Agent の状態=%s, want disabled", agent.Status)
	}
	var types []string
	for _, event := range *f.events {
		types = append(types, event.EventType())
	}
	if len(types) != 2 || types[0] != "UserDisabled" || types[1] != "AgentDisabled" {
		t.Fatalf("events=%v, want [UserDisabled AgentDisabled]", types)
	}
}

// 削除予約中の User は IdManagement が無効化を拒否する。呼び出したモジュールには変更なしと返す。
func TestModuleDisableLeavesAPendingDeletionUserUnchanged(t *testing.T) {
	f := newLifecycleFixture(t, idmdomain.UserStatusPendingDeletion)
	changed, err := f.adapter.SetUserDisabled(context.Background(), pgstore.ID("tenant-a"), pgstore.ID("alice"), true, lifecycleNow)
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v, want unchanged", changed, err)
	}
	user, _ := f.users.FindBySub(context.Background(), pgstore.ID("alice"))
	if user.Lifecycle.Status != idmdomain.UserStatusPendingDeletion || len(*f.events) != 0 {
		t.Fatalf("status=%s events=%d, want pending deletion and none", user.Lifecycle.Status, len(*f.events))
	}
}
