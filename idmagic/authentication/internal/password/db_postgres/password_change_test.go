package db_postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/jackc/pgx/v5"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

// パスワードの変更も再設定も、以前のトークンを失効できなければ何も変えず、同じ要求でやり直せる。
//
//spec:covers REQ-SHAREDSIGNALS-012: 以前のトークンを失効できないパスワードの変更と再設定が、パスワード、履歴、再設定トークンを変えないこと。
func TestPasswordChangeRollsBackWhenAccessCannotBeRevoked(t *testing.T) {
	db := pgtest.Require(t)
	users := idmanagement.NewPostgresModule(db).UserRepo
	tenant := pgfixtures.SeedTenant(t, db)
	errRevocation := errors.New("revocation failed")
	for _, name := range []string{"変更", "再設定"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			user := pgfixtures.SeedUser(t, users, tenant.ID)
			_, envelope := seedResetToken(t, db, user.ID)
			commit := resetCommit(envelope.Digest, user, "encoded-new")
			fail := true
			var revoked []string
			revoke := func(_ context.Context, _ pgx.Tx, tenantID, userID string, at time.Time) error {
				if fail {
					return errRevocation
				}
				if tenantID != tenant.ID || !at.Equal(commit.Now) {
					t.Errorf("revoke tenant=%s at=%v", tenantID, at)
				}
				revoked = append(revoked, userID)
				return nil
			}
			resets := NewPasswordResetTokenStore(db, idmanagement.UserWriterInTx).WithAccessRevocation(revoke)
			apply := func() error {
				_, err := resets.ConsumeAndApply(ctx, commit)
				return err
			}
			if name == "変更" {
				changes := &PasswordChangeStore{Pool: db, UsersInTx: idmanagement.UserWriterInTx, RevokeInTx: revoke}
				apply = func() error {
					_, err := changes.ApplyChange(ctx, passwordports.PasswordChange{UserID: user.ID, Now: commit.Now, PasswordEncoded: commit.PasswordEncoded, Apply: commit.Apply})
					return err
				}
			}
			if err := apply(); !errors.Is(err, errRevocation) {
				t.Fatalf("err=%v, want the revocation failure", err)
			}
			stored, err := users.FindBySub(ctx, user.ID)
			if err != nil || stored == nil || stored.PasswordHash != user.PasswordHash {
				t.Fatalf("user=%+v err=%v, want the password unchanged", stored, err)
			}
			if recent, err := (&PasswordHistoryRepository{Pool: db}).Recent(ctx, user.ID, 5); err != nil || len(recent) != 0 {
				t.Fatalf("history=%v err=%v, want empty", recent, err)
			}
			if found, err := resets.Find(ctx, envelope.Digest); err != nil || found == nil {
				t.Fatalf("token=%+v err=%v, want unused", found, err)
			}
			fail = false
			if err := apply(); err != nil {
				t.Fatalf("retry: %v", err)
			}
			if stored, err := users.FindBySub(ctx, user.ID); err != nil || stored.PasswordHash != "encoded-new" {
				t.Fatalf("user=%+v err=%v, want the new password", stored, err)
			}
			if len(revoked) != 1 || revoked[0] != user.ID {
				t.Fatalf("revoked=%v", revoked)
			}
		})
	}
}
