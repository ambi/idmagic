package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"

	"github.com/ambi/idmagic/idmagic/authentication"

	passwordpg "github.com/ambi/idmagic/idmagic/authentication/internal/password/db_postgres"
	passwordusecases "github.com/ambi/idmagic/idmagic/authentication/internal/password/usecases"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func TestChangePasswordAutoClearsUpdatePasswordAction(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	idm := idmanagement.NewPostgresModule(pgstore.DB(t)).WithPasswordHistory(authentication.PasswordHistoryWriterInTx)
	hasher := testing_passwords.NewHasher()
	history := &passwordpg.PasswordHistoryRepository{Pool: pgstore.DB(t)}
	lifecycle := idmanagement.LifecycleDeps{
		ValidateInitialPassword: authentication.ValidateInitialPassword,
		UserCredentials:         authentication.Module{}.UserCredentials(),
		PasswordHasher:          hasher,
	}
	events := &[]spec.DomainEvent{}
	emit := func(event spec.DomainEvent) error { *events = append(*events, event); return nil }
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	email := "carol@example.com"
	user, err := idm.AdminUsers(lifecycle, emit, ignoreRevocation{}).CreateUser(ctx, idmanagement.CreateUserInput{
		ActorUserID: "admin", PreferredUsername: "carol", Password: "initial-password-9182",
		Email: &email, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 6, 20, 14, 0, 0, 0, time.UTC)
	user.Lifecycle.RequiredActions = []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword}
	if err := testing_put.User(ctx, idm.UserRepo, user); err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	updated, err := passwordusecases.ChangePassword(ctx, passwordusecases.ChangePasswordDeps{
		TrustedDevices:      trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
		UserRepo:            idm.UserRepo,
		PasswordHasher:      hasher,
		PasswordHistoryRepo: history,
		Changes:             &passwordpg.PasswordChangeStore{Pool: pgstore.DB(t), UsersInTx: idmanagement.UserWriterInTx},
		Emit:                emit,
	}, passwordusecases.ChangePasswordInput{
		Sub:             user.ID,
		CurrentPassword: "initial-password-9182",
		NewPassword:     "fresh-pass-77182",
		Now:             now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("change password: %v", err)
	}
	if len(updated.Lifecycle.RequiredActions) != 0 {
		t.Fatalf("update_password should be auto-cleared, got %v", updated.Lifecycle.RequiredActions)
	}
	if updated.Lifecycle.PasswordChangedAt == nil {
		t.Fatal("password_changed_at was not set")
	}
	var sawCleared bool
	for _, e := range *events {
		if cleared, ok := e.(*idmdomain.UserRequiredActionCleared); ok {
			sawCleared = true
			if cleared.ActorUserID != user.ID {
				t.Fatalf("auto-clear actorUserID=%s, want self %s", cleared.ActorUserID, user.ID)
			}
		}
	}
	if !sawCleared {
		t.Fatal("UserRequiredActionCleared was not emitted on auto-clear")
	}
}
