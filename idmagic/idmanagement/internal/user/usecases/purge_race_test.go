package usecases_test

import (
	"context"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// purgeRacingUsers は、完全削除が対象を読んだ直後に、別の操作を一度だけ確定させる。
type purgeRacingUsers struct {
	userports.UserRepository
	afterFind, afterList func()
}

func fireOnce(commit *func()) {
	if run := *commit; run != nil {
		*commit = nil
		run()
	}
}

func (r *purgeRacingUsers) FindBySubIncludingDeleted(ctx context.Context, sub string) (*userdomain.User, error) {
	user, err := r.UserRepository.FindBySubIncludingDeleted(ctx, sub)
	fireOnce(&r.afterFind)
	return user, err
}

func (r *purgeRacingUsers) ListPurgeCandidates(ctx context.Context, tenantID string) ([]*userdomain.User, error) {
	users, err := r.UserRepository.ListPurgeCandidates(ctx, tenantID)
	fireOnce(&r.afterList)
	return users, err
}

// credentialsThen は、資格情報の削除の途中で、別の操作を一度だけ確定させる。
type credentialsThen struct{ commit func() }

func (c *credentialsThen) PurgeUserCredentials(context.Context, string) error {
	fireOnce(&c.commit)
	return nil
}

// 二つの完全削除が重なっても、使用量の減算と UserDeleted の発行は一度だけである。
//
//spec:covers REQ-IDMANAGEMENT-050: 同時に進んだ二つの完全削除が、使用量を一度だけ減らし、UserDeleted を一度だけ発行すること。
func TestConcurrentPurgesReleaseUsageOnce(t *testing.T) {
	for _, moment := range []string{"対象を読んだ後", "資格情報を消す間"} {
		t.Run(moment, func(t *testing.T) {
			f := newUserRulesFixture(t)
			ctx := testing_tenant.Default(t.Context())
			target := f.seed("purge-race", nil)
			if err := f.quota.CheckAndIncrement(ctx, tenancydomain.DefaultTenantID, tenancydomain.ResourceUsers, 2); err != nil {
				t.Fatal(err)
			}
			purge := func(deps userusecases.AdminUserDeps, actor string) error {
				return userusecases.DeleteUser(ctx, deps, userusecases.DeleteUserInput{ActorUserID: actor, Sub: target.ID, Reason: actor, Now: userRulesNow})
			}
			other := f.deps
			other.UserCredentials = &credentialsThen{}
			commit := func() {
				if err := purge(other, "first"); err != nil {
					t.Errorf("割り込んだ削除: %v", err)
				}
			}
			racing := other
			if moment == "対象を読んだ後" {
				racing.UserRepo = &purgeRacingUsers{UserRepository: f.deps.UserRepo, afterFind: commit}
			} else {
				racing.UserCredentials = &credentialsThen{commit: commit}
			}
			if err := purge(racing, "second"); err != nil {
				t.Fatal(err)
			}
			usage, err := f.quota.GetUsage(ctx, tenancydomain.DefaultTenantID)
			if err != nil || usage.Users != 1 {
				t.Errorf("usage = %+v, err = %v, want one user", usage, err)
			}
			if stored := f.stored(t, target.ID); !stored.IsDeleted() || stored.Lifecycle.PendingPurge != nil {
				t.Errorf("stored = %+v, want a finished tombstone", stored)
			}
			if len(*f.events) != 1 {
				t.Errorf("events = %v, want one UserDeleted", *f.events)
			}
		})
	}
}

// 保持期限の削除は、対象を選んだ後に復元された User を消さない。
//
//spec:covers REQ-IDMANAGEMENT-050: 保持期限の削除が候補を読んだ後に確定した復元を取り消さず、復元した User を残すこと。
func TestExpiredPurgeKeepsAConcurrentlyRestoredUser(t *testing.T) {
	f := newUserRulesFixture(t)
	ctx := testing_tenant.Default(t.Context())
	requested := userRulesNow.Add(-365 * 24 * time.Hour)
	target := f.seed("restored-user", func(user *userdomain.User) {
		user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = idmdomain.UserStatusPendingDeletion, &requested
	})
	racing := f.deps
	racing.UserCredentials = &credentialsThen{}
	racing.UserRepo = &purgeRacingUsers{UserRepository: f.deps.UserRepo, afterList: func() {
		if _, err := f.deps.UserRepo.Update(ctx, target.ID, func(user *userdomain.User) (bool, error) {
			user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = idmdomain.UserStatusActive, &userRulesNow
			return true, nil
		}); err != nil {
			t.Error(err)
		}
	}}
	if err := userusecases.PurgeExpiredSoftDeleted(ctx, racing, userRulesNow); err != nil {
		t.Fatal(err)
	}
	if stored := f.stored(t, target.ID); !stored.IsActive() || stored.PreferredUsername != target.PreferredUsername {
		t.Fatalf("stored = %+v, want the restored user", stored)
	}
}
