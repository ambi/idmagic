package usecases

import (
	"context"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// importRacingUsers は、取り込みの計画が全員を読んだ直後に、別の操作を一度だけ確定させる。
type importRacingUsers struct {
	*pgstore.UserRepository
	afterList func()
}

func (r *importRacingUsers) ListPage(ctx context.Context, tenantID, afterUsername, afterID string, limit int) ([]*userdomain.User, error) {
	users, err := r.UserRepository.ListPage(ctx, tenantID, afterUsername, afterID, limit)
	if commit := r.afterList; commit != nil {
		r.afterList = nil
		commit()
	}
	return users, err
}

// 取り込みは開始時に全員を読むので、終わるまでの間に確定した変更を古い値で戻しうる。
//
//spec:covers REQ-IDMANAGEMENT-004: 取り込みが全員を読んだ後に確定した無効化とパスワードと別の属性の変更を保ち、CSV で変わる項目だけを書くこと。
func TestApplyUserImportKeepsAConcurrentChange(t *testing.T) {
	ctx, id := importPlannerContext(), pgstore.ID("user-alice")
	csv := "id,email,attr:department\n" + id + ",new-alice@example.com,Engineering\n"
	at := time.Date(2026, 8, 10, 11, 0, 0, 0, time.UTC)
	apply := func(t *testing.T, commit func(*pgstore.UserRepository)) (*pgstore.UserRepository, userdomain.UserImportPlanSummary) {
		t.Helper()
		repo := pgstore.NewUserRepository(t)      //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
		repo.Seed(importPlannerUser(id, "alice")) //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
		deps := UserImportApplyDeps{
			Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
			Committer:      pgstore.NewUserImportRowCommitter(t, tenancy.QuotaRepositoryInTx),                          //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
			PasswordHasher: importTestHasher{}, DynamicGroups: importDynamicGroups(t, repo), Emit: discardImportEvents, //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
		}
		deps.Plan.UserRepo = &importRacingUsers{UserRepository: repo, afterList: func() { commit(repo) }}
		summary, _, err := applyUserImportForTest(ctx, deps, csv)
		if err != nil {
			t.Fatal(err)
		}
		return repo, summary
	}

	t.Run("無効化とパスワードの変更", func(t *testing.T) {
		repo, summary := apply(t, func(repo *pgstore.UserRepository) {
			if _, err := repo.Update(ctx, id, func(user *userdomain.User) (bool, error) {
				user.Lifecycle.Status, user.Lifecycle.StatusChangedAt = idmdomain.UserStatusDisabled, &at
				user.PasswordHash, user.Name = "changed-hash", new("Alice Changed")
				return true, nil
			}); err != nil {
				t.Error(err)
			}
		})
		stored, err := repo.FindBySub(ctx, id)
		if err != nil || stored == nil {
			t.Fatalf("FindBySub = (%+v, %v)", stored, err)
		}
		if summary.UpdatedRows != 1 || *stored.Email != "new-alice@example.com" || *stored.Attributes["department"].String != "Engineering" {
			t.Errorf("summary = %+v, stored = %+v, want the CSV values", summary, stored)
		}
		if stored.Lifecycle.Status != idmdomain.UserStatusDisabled || stored.PasswordHash != "changed-hash" || stored.Name == nil {
			t.Errorf("stored = %+v, want the concurrent change kept", stored)
		}
	})

	t.Run("完全削除", func(t *testing.T) {
		repo, summary := apply(t, func(repo *pgstore.UserRepository) {
			if _, err := repo.Update(ctx, id, func(user *userdomain.User) (bool, error) {
				*user = *anonymizeUser(user, at)
				return true, nil
			}); err != nil {
				t.Error(err)
			}
		})
		stored, err := repo.FindBySubIncludingDeleted(ctx, id)
		if err != nil || stored == nil || !stored.IsDeleted() || stored.Email != nil {
			t.Errorf("stored = (%+v, %v), want the tombstone", stored, err)
		}
		if summary.RejectedRows != 1 {
			t.Errorf("summary = %+v, want the row rejected", summary)
		}
	})
}
