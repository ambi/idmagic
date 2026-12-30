package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

//spec:covers REQ-IDMANAGEMENT-045, REQ-IDMANAGEMENT-011: If-Match のない User の更新と削除の予約が、途中で確定した変更を保ち、完全削除を取り消さず、先に確定した予約に重ねて記録しないこと。
func TestUserUpdateAndReservationKeepAConcurrentChange(t *testing.T) {
	earlier := time.Date(2026, 6, 20, 13, 0, 0, 0, time.UTC)
	now := earlier.Add(time.Hour)
	name, email := "Carol Changed", "carol@new.example.com"
	update := func(in userusecases.UpdateUserInput) func(context.Context, userusecases.AdminUserDeps, string) error {
		return func(ctx context.Context, deps userusecases.AdminUserDeps, sub string) error {
			in.ActorUserID, in.Sub, in.Now = "admin", sub, now
			_, err := userusecases.UpdateUser(ctx, deps, in)
			return err
		}
	}
	rename := update(userusecases.UpdateUserInput{Name: &name})
	reserve := func(ctx context.Context, deps userusecases.AdminUserDeps, sub string) error {
		return userusecases.SoftDeleteUser(ctx, deps, userusecases.SoftDeleteUserInput{ActorUserID: "admin", Sub: sub, Now: now})
	}
	purge := func(ctx context.Context, deps userusecases.AdminUserDeps, sub string) error {
		return userusecases.DeleteUser(ctx, deps, userusecases.DeleteUserInput{ActorUserID: "admin", Sub: sub, Now: earlier})
	}
	change := func(edit func(*userdomain.User)) func(context.Context, userusecases.AdminUserDeps, string) error {
		return func(ctx context.Context, deps userusecases.AdminUserDeps, sub string) error {
			_, err := deps.UserRepo.Update(ctx, sub, func(current *userdomain.User) (bool, error) {
				edit(current)
				return true, nil
			})
			return err
		}
	}
	setStatus := func(status idmdomain.UserStatus) func(*userdomain.User) {
		return func(user *userdomain.User) {
			user.PasswordHash = "changed-hash"
			user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = status, &earlier
		}
	}
	for label, tc := range map[string]struct {
		operate    func(context.Context, userusecases.AdminUserDeps, string) error
		concurrent func(context.Context, userusecases.AdminUserDeps, string) error
		wantErr    error
		event      string
		wantEvents int
		verify     func(*testing.T, *userdomain.User)
	}{
		"更新と無効化": {rename, change(setStatus(idmdomain.UserStatusDisabled)), nil, "UserUpdated", 1, func(t *testing.T, got *userdomain.User) {
			t.Helper()
			if got.Lifecycle.Status != idmdomain.UserStatusDisabled || got.PasswordHash != "changed-hash" || got.Name == nil || *got.Name != name {
				t.Errorf("user = %+v, want the committed disable and password with the new name", got)
			}
		}},
		"更新と完全削除": {rename, purge, idmusecases.ErrUserNotFound, "UserUpdated", 0, func(t *testing.T, got *userdomain.User) {
			t.Helper()
			if !got.IsDeleted() || got.Name != nil {
				t.Errorf("user = %+v, want the tombstone", got)
			}
		}},
		"メールアドレスの変更と古いアドレスの確認": {update(userusecases.UpdateUserInput{Email: &email}), change(func(user *userdomain.User) { user.EmailVerified = true }), nil, "UserUpdated", 1, func(t *testing.T, got *userdomain.User) {
			t.Helper()
			if got.Email == nil || *got.Email != email || got.EmailVerified {
				t.Errorf("email = %v verified = %v, want the new unverified address", got.Email, got.EmailVerified)
			}
		}},
		"予約とパスワードの変更": {reserve, change(func(user *userdomain.User) { user.PasswordHash = "changed-hash" }), nil, "UserSoftDeleted", 1, func(t *testing.T, got *userdomain.User) {
			t.Helper()
			if got.Lifecycle.Status != idmdomain.UserStatusPendingDeletion || got.PasswordHash != "changed-hash" {
				t.Errorf("status = %q password = %q, want a reservation with the committed password", got.Lifecycle.Status, got.PasswordHash)
			}
		}},
		"予約と別の予約": {reserve, change(setStatus(idmdomain.UserStatusPendingDeletion)), nil, "UserSoftDeleted", 0, func(t *testing.T, got *userdomain.User) {
			t.Helper()
			if at := got.Lifecycle.StatusChangedAt; at == nil || !at.Equal(earlier) {
				t.Errorf("status_changed_at = %v, want the first reservation %v", at, earlier)
			}
		}},
		"予約と完全削除": {reserve, purge, idmusecases.ErrUserNotFound, "UserSoftDeleted", 0, func(t *testing.T, got *userdomain.User) {
			t.Helper()
			if !got.IsDeleted() {
				t.Errorf("status = %q, want deleted", got.Lifecycle.Status)
			}
		}},
	} {
		t.Run(label, func(t *testing.T) {
			ctx, deps, events, user := newRequiredActionFixture(t)
			users := deps.UserRepo.(*pgstore.UserRepository)
			racing := deps
			racing.UserRepo = changedAfterLoad{users, func() {
				if err := tc.concurrent(ctx, deps, user.ID); err != nil {
					t.Fatal(err)
				}
			}}
			if err := tc.operate(ctx, racing, user.ID); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			stored, err := users.FindBySubIncludingDeleted(ctx, user.ID)
			if err != nil || stored == nil {
				t.Fatalf("FindBySubIncludingDeleted = (%+v, %v)", stored, err)
			}
			tc.verify(t, stored)
			emitted := 0
			for _, event := range *events {
				if event.EventType() == tc.event {
					emitted++
				}
			}
			if emitted != tc.wantEvents {
				t.Errorf("%s events = %d, want %d", tc.event, emitted, tc.wantEvents)
			}
		})
	}
}
