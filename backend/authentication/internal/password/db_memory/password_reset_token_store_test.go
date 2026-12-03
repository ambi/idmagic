package db_memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"

	passwordports "github.com/ambi/idmagic/backend/authentication/password/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/shared/security/actiontoken"
)

func envelope(digest actiontoken.Digest, now time.Time) actiontoken.Envelope {
	return actiontoken.Envelope{
		ID: string(digest) + "-id", Purpose: actiontoken.PurposePasswordReset, Subject: "user",
		IssuedAt: now, ExpiresAt: now.Add(time.Minute), Digest: digest,
	}
}

func commitFor(digest actiontoken.Digest, now time.Time, hash string) passwordports.PasswordResetCommit {
	return passwordports.PasswordResetCommit{
		Digest: digest, Now: now, PasswordEncoded: hash, UserID: "user",
		Apply: func(latest *userdomain.User) (bool, error) {
			latest.PasswordHash = hash
			latest.UpdatedAt = now
			return true, nil
		},
	}
}

// 用途の束縛は保存の入口から効く。ほかの用途のエンベロープはこの store に入らない。

// Find は読むだけである。リンクの先読みが状態を変えないことの土台になる。

// 作用が失敗したら、トークンは未使用のまま残り、対象も元の姿に戻る。
func TestPasswordResetTokenStoreLeavesTheTokenUnusedWhenTheEffectFails(t *testing.T) {
	users := idmanagement.NewMemoryModule().UserRepo
	now := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	_ = users.Save(context.Background(), &userdomain.User{
		ID: "user", PreferredUsername: "alice", PasswordHash: "before",
		CreatedAt: now, UpdatedAt: now,
	})
	store := NewPasswordResetTokenStore(users, failingHistory{})
	if err := store.Save(context.Background(), envelope("token", now)); err != nil {
		t.Fatal(err)
	}

	if err := store.ConsumeAndApply(
		context.Background(), commitFor("token", now, "after"),
	); !errors.Is(err, errHistoryUnavailable) {
		t.Fatalf("error = %v, want the history failure", err)
	}
	stored, _ := users.FindBySub(context.Background(), "user")
	if stored.PasswordHash != "before" {
		t.Fatalf("password = %q, want the effect rolled back", stored.PasswordHash)
	}
	found, err := store.Find(context.Background(), "token")
	if err != nil || found == nil {
		t.Fatalf("token was consumed by a failed effect: %#v %v", found, err)
	}
}

var errHistoryUnavailable = errors.New("password history is unavailable")

type failingHistory struct{}

var _ passwordports.PasswordHistoryRepository = failingHistory{}

func (failingHistory) Recent(context.Context, string, int) ([]passwordports.PasswordHistoryEntry, error) {
	return nil, nil
}

func (failingHistory) Add(context.Context, string, string, time.Time) error {
	return errHistoryUnavailable
}

func (failingHistory) DeleteAllForSub(context.Context, string) error { return nil }
