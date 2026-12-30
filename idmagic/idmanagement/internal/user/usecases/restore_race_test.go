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

//spec:covers REQ-IDMANAGEMENT-049: 復元の途中で確定した変更を保ち、確定した状態と予約の時刻で可否を判断すること。
func TestRestoreUserKeepsAConcurrentChange(t *testing.T) {
	reservedAt := time.Date(2026, 6, 20, 13, 0, 0, 0, time.UTC)
	now := reservedAt.Add(time.Hour)
	expiredAt := reservedAt.Add(-31 * 24 * time.Hour)
	setStatus := func(status idmdomain.UserStatus, at time.Time) func(*userdomain.User) {
		return func(user *userdomain.User) {
			user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = status, &at
		}
	}
	for name, tc := range map[string]struct {
		change  func(*userdomain.User)
		purge   bool
		want    idmdomain.UserStatus
		wantErr error
	}{
		"パスワードの変更": {change: func(user *userdomain.User) { user.PasswordHash = "changed-hash" }, want: idmdomain.UserStatusActive},
		"完全削除":     {purge: true, want: idmdomain.UserStatusDeleted, wantErr: idmusecases.ErrUserNotFound},
		"復元と無効化":   {change: setStatus(idmdomain.UserStatusDisabled, now), want: idmdomain.UserStatusDisabled, wantErr: userusecases.ErrUserNotPendingDeletion},
		"猶予期間の終了":  {change: setStatus(idmdomain.UserStatusPendingDeletion, expiredAt), want: idmdomain.UserStatusPendingDeletion, wantErr: userusecases.ErrRestoreGracePeriodExpired},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, deps, events, user := newRequiredActionFixture(t)
			users := deps.UserRepo.(*pgstore.UserRepository)
			commit := func(change func(*userdomain.User)) {
				if saved, err := users.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
					change(current)
					return true, nil
				}); err != nil || saved == nil {
					t.Fatalf("Update = (%+v, %v)", saved, err)
				}
			}
			stored := func() *userdomain.User {
				got, err := users.FindBySubIncludingDeleted(context.WithoutCancel(ctx), user.ID)
				if err != nil || got == nil {
					t.Fatalf("FindBySubIncludingDeleted = (%+v, %v)", got, err)
				}
				return got
			}
			commit(setStatus(idmdomain.UserStatusPendingDeletion, reservedAt))
			var committed *userdomain.User
			racing := deps
			racing.UserRepo = changedAfterLoad{users, func() {
				if tc.purge {
					if err := userusecases.DeleteUser(ctx, deps, userusecases.DeleteUserInput{ActorUserID: "admin", Sub: user.ID, Now: now}); err != nil {
						t.Fatal(err)
					}
				} else {
					commit(tc.change)
				}
				committed = stored()
			}}

			if _, err := userusecases.RestoreUser(ctx, racing, "admin", user.ID, now); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			got := stored()
			if got.Lifecycle.Status != tc.want {
				t.Errorf("status = %q, want %q", got.Lifecycle.Status, tc.want)
			}
			if got.PasswordHash != committed.PasswordHash || got.PreferredUsername != committed.PreferredUsername {
				t.Errorf("user = (%q, %q), want the committed (%q, %q)", got.PreferredUsername, got.PasswordHash, committed.PreferredUsername, committed.PasswordHash)
			}
			restored := 0
			for _, event := range *events {
				if event.EventType() == "UserRestored" {
					restored++
				}
			}
			if want := tc.wantErr == nil; (restored == 1) != want {
				t.Errorf("UserRestored events = %d, restored = %v", restored, want)
			}
		})
	}
}
