package usecases_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

//spec:covers REQ-IDMANAGEMENT-046: 無効化と再有効化の途中で確定した変更を保ち、確定した状態で可否と変更の有無を判断すること。
func TestSetUserDisabledKeepsAConcurrentChange(t *testing.T) {
	now := time.Date(2026, 6, 20, 13, 0, 0, 0, time.UTC)
	status := func(status idmdomain.UserStatus) func(*userdomain.User) {
		return func(user *userdomain.User) {
			user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = status, &now
		}
	}
	credentials := func(user *userdomain.User) {
		user.PasswordHash = "changed-hash"
		user.Lifecycle.RequiredActions = []idmdomain.RequiredAction{idmdomain.RequiredActionVerifyEmail}
	}
	for name, tc := range map[string]struct {
		initial    idmdomain.UserStatus
		disabled   bool
		concurrent func(*userdomain.User)
		want       idmdomain.UserStatus
		wantErr    error
		wantEvents int
	}{
		"無効化とパスワードの変更":  {idmdomain.UserStatusActive, true, credentials, idmdomain.UserStatusDisabled, nil, 1},
		"再有効化とパスワードの変更": {idmdomain.UserStatusDisabled, false, credentials, idmdomain.UserStatusActive, nil, 1},
		"無効化と削除の予約":     {idmdomain.UserStatusActive, true, status(idmdomain.UserStatusPendingDeletion), idmdomain.UserStatusPendingDeletion, userusecases.ErrUserPendingDeletion, 0},
		"再有効化と削除の予約":    {idmdomain.UserStatusDisabled, false, status(idmdomain.UserStatusPendingDeletion), idmdomain.UserStatusPendingDeletion, userusecases.ErrUserPendingDeletion, 0},
		"無効化と別の無効化":     {idmdomain.UserStatusActive, true, status(idmdomain.UserStatusDisabled), idmdomain.UserStatusDisabled, nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, deps, events, user := newRequiredActionFixture(t)
			users := deps.UserRepo.(*pgstore.UserRepository)
			commit := func(change func(*userdomain.User)) *userdomain.User {
				saved, err := users.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
					change(current)
					return true, nil
				})
				if err != nil || saved == nil {
					t.Fatalf("Update = (%+v, %v)", saved, err)
				}
				return saved
			}
			commit(status(tc.initial))
			var committed *userdomain.User
			racing := deps
			racing.UserRepo = changedAfterLoad{users, func() { committed = commit(tc.concurrent) }}

			if _, err := userusecases.SetUserDisabled(ctx, racing, "admin", user.ID, tc.disabled, now.Add(time.Minute)); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			stored, err := users.FindBySub(ctx, user.ID)
			if err != nil || stored == nil {
				t.Fatalf("FindBySub = (%+v, %v)", stored, err)
			}
			if stored.Lifecycle.Status != tc.want {
				t.Errorf("status = %q, want %q", stored.Lifecycle.Status, tc.want)
			}
			if stored.PasswordHash != committed.PasswordHash || !slices.Equal(stored.Lifecycle.RequiredActions, committed.Lifecycle.RequiredActions) {
				t.Errorf("password=%q actions=%v, want the committed %q %v", stored.PasswordHash, stored.Lifecycle.RequiredActions, committed.PasswordHash, committed.Lifecycle.RequiredActions)
			}
			if tc.wantEvents == 0 && !stored.Lifecycle.StatusChangedAt.Equal(now) {
				t.Errorf("status_changed_at = %v, want the committed %v", stored.Lifecycle.StatusChangedAt, now)
			}
			if len(*events) != tc.wantEvents {
				t.Errorf("events = %d, want %d", len(*events), tc.wantEvents)
			}
		})
	}
}
