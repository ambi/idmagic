package usecases_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func newRequiredActionFixture(t *testing.T) (context.Context, userusecases.AdminUserDeps, *[]spec.DomainEvent, *userdomain.User) {
	t.Helper()
	ctx := testing_tenant.Default(context.Background())
	userRepo := pgstore.NewUserRepository(t)
	historyRepo := authentication.NewPostgresModule(pgstore.DB(t), nil, nil).PasswordHistoryRepo
	hasher := testing_passwords.NewHasher()
	events := &[]spec.DomainEvent{}
	deps := userusecases.AdminUserDeps{
		Revocation:              ignoreRevocation{},
		ValidateInitialPassword: authentication.ValidateInitialPassword,
		UserCredentials:         authentication.Module{}.UserCredentials(),
		UserRepo:                userRepo, PasswordHasher: hasher, PasswordHistoryRepo: historyRepo,
		Emit: func(event spec.DomainEvent) error { *events = append(*events, event); return nil },
	}
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	email := "carol@example.com"
	user, err := userusecases.CreateUser(ctx, deps, userusecases.CreateUserInput{
		ActorUserID: "admin", PreferredUsername: "carol", Password: "initial-password-9182",
		Email: &email, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 作成が付けた必須操作を外し、付与と解除を何もない状態から始める。
	user, err = userusecases.ClearUserRequiredAction(ctx, deps, "admin", user.ID, idmdomain.RequiredActionUpdatePassword, now)
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]
	return ctx, deps, events, user
}

//spec:covers REQ-IDMANAGEMENT-047: 必須操作の付与と解除は状態と対応イベントを変更し、同じ付与を繰り返しても重複しないことを固定する。
func TestSetAndClearUserRequiredAction(t *testing.T) {
	ctx, deps, events, user := newRequiredActionFixture(t)
	now := time.Date(2026, 6, 20, 13, 0, 0, 0, time.UTC)

	updated, err := userusecases.SetUserRequiredAction(
		ctx, deps, "admin", user.ID, idmdomain.RequiredActionUpdatePassword, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(updated.Lifecycle.RequiredActions, idmdomain.RequiredActionUpdatePassword) {
		t.Fatalf("required actions=%v, want update_password", updated.Lifecycle.RequiredActions)
	}
	if got := (*events)[len(*events)-1]; got.EventType() != "UserRequiredActionSet" {
		t.Fatalf("event=%s, want UserRequiredActionSet", got.EventType())
	}

	// 冪等: 二重付与してもイベントを増やさず単一のまま。
	before := len(*events)
	updated, err = userusecases.SetUserRequiredAction(
		ctx, deps, "admin", user.ID, idmdomain.RequiredActionUpdatePassword, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Lifecycle.RequiredActions) != 1 {
		t.Fatalf("required actions=%v, want single", updated.Lifecycle.RequiredActions)
	}
	if len(*events) != before {
		t.Fatalf("idempotent set emitted extra events: %d", len(*events)-before)
	}

	updated, err = userusecases.ClearUserRequiredAction(
		ctx, deps, "admin", user.ID, idmdomain.RequiredActionUpdatePassword, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Lifecycle.RequiredActions) != 0 {
		t.Fatalf("required actions=%v, want empty", updated.Lifecycle.RequiredActions)
	}
	if got := (*events)[len(*events)-1]; got.EventType() != "UserRequiredActionCleared" {
		t.Fatalf("event=%s, want UserRequiredActionCleared", got.EventType())
	}
}

//spec:covers REQ-IDMANAGEMENT-047: 付与していない必須操作の解除と、別テナントの User への付与は、状態を変えずイベントを出さないことを固定する。
func TestUserRequiredActionLeavesNoEventWithoutAChange(t *testing.T) {
	ctx, deps, events, user := newRequiredActionFixture(t)
	now := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	updated, err := userusecases.ClearUserRequiredAction(ctx, deps, "admin", user.ID, idmdomain.RequiredActionUpdatePassword, now)
	if err != nil || len(updated.Lifecycle.RequiredActions) != 0 {
		t.Fatalf("clear = %+v, %v", updated, err)
	}
	foreign := tenantports.WithTenantID(ctx, pgstore.ID("foreign-tenant"))
	if _, err := userusecases.SetUserRequiredAction(foreign, deps, "admin", user.ID, idmdomain.RequiredActionUpdatePassword, now); err == nil {
		t.Fatal("expected the foreign tenant to be refused")
	}
	if len(*events) != 0 {
		t.Fatalf("event count = %d", len(*events))
	}
}

func TestSetUserRequiredActionRejectsUnknownAction(t *testing.T) {
	ctx, deps, _, user := newRequiredActionFixture(t)
	_, err := userusecases.SetUserRequiredAction(
		ctx, deps, "admin", user.ID, idmdomain.RequiredAction("teleport"), time.Now().UTC(),
	)
	if err == nil {
		t.Fatal("expected error for unknown required action")
	}
}
