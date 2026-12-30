package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
)

// emailRacingUsers は、確定が User を読んで新しいアドレスの重なりを調べた直後に、別の操作を一度だけ確定させる。
type emailRacingUsers struct {
	userports.UserRepository
	afterFind func()
}

func (r *emailRacingUsers) FindByEmail(ctx context.Context, tenantID, email string) (*userdomain.User, error) {
	user, err := r.UserRepository.FindByEmail(ctx, tenantID, email)
	fireOnce(&r.afterFind)
	return user, err
}

//spec:covers REQ-IDMANAGEMENT-017: メールアドレスの確定が、読んだ後に確定した無効化とパスワードの変更を戻さず、完全削除した User を作り直さないこと。
func TestConfirmEmailChangeKeepsAConcurrentChange(t *testing.T) {
	for _, purge := range []bool{false, true} {
		f := newEmailChangeFixture(t)
		at, sub := f.now.Add(time.Minute), ""
		racing := &emailRacingUsers{UserRepository: f.users, afterFind: func() {
			user, err := f.users.FindByEmail(f.ctx, "00000000-0000-4000-8000-000000000000", "old@example.com")
			if err != nil || user == nil {
				t.Fatalf("FindByEmail = (%+v, %v)", user, err)
			}
			sub = user.ID
			if _, err := f.users.Update(f.ctx, sub, func(user *userdomain.User) (bool, error) {
				user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = idmdomain.UserStatusDisabled, &at
				user.PasswordHash = "changed-hash"
				if purge {
					user.Lifecycle.Status, user.Email = idmdomain.UserStatusDeleted, nil
				}
				return true, nil
			}); err != nil {
				t.Error(err)
			}
		}}
		_, err := userusecases.ConfirmEmailChange(f.ctx, userusecases.ConfirmEmailChangeDeps{UserRepo: racing, TokenStore: f.tokenStore},
			userusecases.ConfirmEmailChangeInput{Token: f.rawToken, Now: at})
		if purge != errors.Is(err, userusecases.ErrInvalidEmailChangeToken) || (!purge && err != nil) {
			t.Errorf("purge = %v, err = %v", purge, err)
		}
		stored, err := f.users.FindBySubIncludingDeleted(f.ctx, sub)
		if err != nil || stored == nil {
			t.Fatalf("FindBySubIncludingDeleted = (%+v, %v)", stored, err)
		}
		if stored.PasswordHash != "changed-hash" || stored.IsActive() || stored.IsDeleted() != purge {
			t.Errorf("purge = %v, stored = %+v, want the concurrent change kept", purge, stored)
		}
		if confirmed := stored.Email != nil && *stored.Email == "new@example.com"; confirmed == purge {
			t.Errorf("purge = %v, email = %v", purge, stored.Email)
		}
	}
}
