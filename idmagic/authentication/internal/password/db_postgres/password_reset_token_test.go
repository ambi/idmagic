package db_postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/actiontoken"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

func seedResetToken(
	t *testing.T, db sharedpg.DB, subject string,
) (*PasswordResetTokenStore, actiontoken.Envelope) {
	t.Helper()
	store := NewPasswordResetTokenStore(db, idmanagement.UserWriterInTx)
	envelope := actiontoken.Envelope{
		ID:      pgfixtures.NewUUID(t),
		Purpose: actiontoken.PurposePasswordReset,
		Subject: subject,
		// テストは行の内容だけを見るので、ダイジェストは一意な文字列で足りる。
		Digest:    actiontoken.Digest(pgfixtures.UniqueID("digest")),
		IssuedAt:  pgfixtures.TestClock(),
		ExpiresAt: pgfixtures.TestClock().Add(time.Hour),
	}
	if err := store.Create(context.Background(), envelope); err != nil {
		t.Fatalf("save: %v", err)
	}
	return store, envelope
}

func resetCommit(
	digest actiontoken.Digest, user *userdomain.User, hash string,
) passwordports.PasswordResetCommit {
	return passwordports.PasswordResetCommit{
		Digest: digest, Now: pgfixtures.TestClock().Add(time.Minute),
		UserID: user.ID, PasswordEncoded: hash,
		Apply: func(latest *userdomain.User) (bool, error) {
			latest.PasswordHash = hash
			latest.UpdatedAt = pgfixtures.TestClock().Add(time.Minute)
			return true, nil
		},
	}
}

// 並行する二つの確定要求のうち、作用が起きるのは一方だけである。

// 作用が失敗したらトランザクションごと巻き戻る。トークンは未使用のまま残り、
// パスワードも履歴も変わらない。
func TestPasswordResetTokenStoreRollsBackWhenTheEffectFails(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	rival := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	store, envelope := seedResetToken(t, db, user.ID)
	ctx := context.Background()

	// 同じテナントで使われている preferred_username へ変えようとして、一意制約に当てる。
	// トークンを使用済みにした後で作用が失敗する経路である。
	commit := resetCommit(envelope.Digest, user, "encoded-1")
	applyPassword := commit.Apply
	commit.Apply = func(latest *userdomain.User) (bool, error) {
		latest.PreferredUsername = rival.PreferredUsername
		return applyPassword(latest)
	}
	if _, err := store.ConsumeAndApply(ctx, commit); err == nil {
		t.Fatal("the conflicting effect was accepted")
	}

	found, err := store.Find(ctx, envelope.Digest)
	if err != nil || found == nil {
		t.Fatalf("the failed effect consumed the token: %+v %v", found, err)
	}
	recent, err := (&PasswordHistoryRepository{Pool: db}).Recent(ctx, user.ID, 5)
	if err != nil || len(recent) != 0 {
		t.Fatalf("the failed effect left history behind: %+v %v", recent, err)
	}
	stored, err := (&PasswordHistoryRepository{Pool: db}).Recent(ctx, rival.ID, 5)
	if err != nil || len(stored) != 0 {
		t.Fatalf("the failed effect touched the rival: %+v %v", stored, err)
	}
}

// historyFailingDB は、トランザクションの中のパスワード履歴の追加だけを失敗させる。
// User の保存が成功した後で確定が失敗する経路を作るために使う。
type historyFailingDB struct{ sharedpg.DB }

func (d historyFailingDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return historyFailingTx{tx}, nil
}

type historyFailingTx struct{ pgx.Tx }

var errHistoryInsert = errors.New("password history insert failed")

func (t historyFailingTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO password_history") {
		return pgconn.CommandTag{}, errHistoryInsert
	}
	return t.Tx.Exec(ctx, sql, args...)
}

// User を保存した後の書き込みが失敗しても、User の変更はトークンの使用済み化と一緒に巻き戻る。
// User の保存が呼び出し側のトランザクションの外で確定する誤りを検出する。
func TestPasswordResetTokenStoreRollsBackTheUserWhenALaterWriteFails(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	_, envelope := seedResetToken(t, db, user.ID)
	ctx := context.Background()

	store := NewPasswordResetTokenStore(historyFailingDB{db}, idmanagement.UserWriterInTx)
	if _, err := store.ConsumeAndApply(ctx, resetCommit(envelope.Digest, user, "encoded-rolled-back")); !errors.Is(err, errHistoryInsert) {
		t.Fatalf("consume error = %v, want the history failure", err)
	}

	stored, err := idmanagement.NewPostgresModule(db).UserRepo.FindBySub(ctx, user.ID)
	if err != nil || stored == nil || stored.PasswordHash != user.PasswordHash {
		t.Fatalf("user after the failed commit = %+v, %v; want the password unchanged", stored, err)
	}
	if found, err := store.Find(ctx, envelope.Digest); err != nil || found == nil {
		t.Fatalf("the failed commit consumed the token: %+v %v", found, err)
	}
}
