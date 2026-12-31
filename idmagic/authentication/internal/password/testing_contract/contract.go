// Package testing_contract defines the shared password persistence contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/actiontoken"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// Fixture の User は呼び出しごとに新しい、保存済みの利用者である。NewID は UUID を返す。
type Fixture struct {
	History passwordports.PasswordHistoryRepository
	Reset   passwordports.PasswordResetTokenStore
	// Users は Reset が書く User の保存先である。
	Users userports.UserRepository
	User  *userdomain.User
	Now   time.Time
	NewID func() string
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"パスワードの履歴", history},
		{"再設定のトークンの往復", resetRoundTrip},
		{"再設定のトークンの用途", resetPurpose},
		{"利用者ごとに最新のトークン", resetLatestOnly},
		{"最新の利用者への確定", resetApplyToLatest},
		{"一度だけの確定", resetOnce},
		{"作用の失敗", resetEffectFails},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func newEnvelope(f Fixture) actiontoken.Envelope {
	return actiontoken.Envelope{
		ID: f.NewID(), Purpose: actiontoken.PurposePasswordReset, Subject: f.User.ID,
		IssuedAt: f.Now, ExpiresAt: f.Now.Add(time.Hour), Digest: actiontoken.Digest("digest-" + f.NewID()),
	}
}

func saveEnvelope(t *testing.T, f Fixture, envelope actiontoken.Envelope) {
	t.Helper()
	if err := f.Reset.Create(context.Background(), envelope); err != nil {
		t.Fatalf("Reset.Save: %v", err)
	}
}

func findEnvelope(t *testing.T, f Fixture, digest actiontoken.Digest) *actiontoken.Envelope {
	t.Helper()
	got, err := f.Reset.Find(context.Background(), digest)
	if err != nil {
		t.Fatalf("Reset.Find: %v", err)
	}
	return got
}

func commitFor(f Fixture, digest actiontoken.Digest, hash string) passwordports.PasswordResetCommit {
	return passwordports.PasswordResetCommit{
		Digest: digest, Now: f.Now.Add(time.Minute), UserID: f.User.ID, PasswordEncoded: hash,
		Apply: func(latest *userdomain.User) (bool, error) {
			latest.PasswordHash = hash
			return true, nil
		},
	}
}

func storedUser(t *testing.T, f Fixture) *userdomain.User {
	t.Helper()
	got, err := f.Users.FindBySub(context.Background(), f.User.ID)
	if err != nil || got == nil {
		t.Fatalf("Users.FindBySub = (%+v, %v)", got, err)
	}
	return got
}

// history は、パスワードの履歴を新しい順に読み、利用者の削除で消えることを確かめる。パスワードの変更は読み出した
// 履歴との一致で再利用を拒む。
//
//spec:covers REQ-AUTHENTICATION-010, REQ-AUTHENTICATION-016: パスワードの履歴を新しい順に件数まで読み、利用者の履歴の削除で消えること。
func history(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if err := f.History.Add(ctx, f.User.ID, "hash-old", f.Now); err != nil {
		t.Fatalf("History.Add: %v", err)
	}
	if err := f.History.Add(ctx, f.User.ID, "hash-new", f.Now.Add(time.Minute)); err != nil {
		t.Fatalf("History.Add: %v", err)
	}
	recent, err := f.History.Recent(ctx, f.User.ID, 2)
	if err != nil || len(recent) != 2 || recent[0].Encoded != "hash-new" || recent[1].Encoded != "hash-old" {
		t.Fatalf("History.Recent = (%+v, %v)", recent, err)
	}
	if one, err := f.History.Recent(ctx, f.User.ID, 1); err != nil || len(one) != 1 || one[0].Encoded != "hash-new" {
		t.Fatalf("History.Recent(1) = (%+v, %v)", one, err)
	}
	if err := f.History.DeleteAllForSub(ctx, f.User.ID); err != nil {
		t.Fatalf("History.DeleteAllForSub: %v", err)
	}
	if recent, err := f.History.Recent(ctx, f.User.ID, 2); err != nil || len(recent) != 0 {
		t.Fatalf("History after delete = (%+v, %v)", recent, err)
	}
}

// resetRoundTrip は、再設定のトークンの封筒を読み戻し、読んでも使用済みにならず、知らない digest を見つけないことを
// 確かめる。再設定の画面は読み出した封筒の用途、主体、期限を actiontoken.Verify で検証する。
//
//spec:covers REQ-AUTHENTICATION-016: 再設定のトークンの ID、用途、主体、発行と期限の時刻を読み戻し、読んでも使用済みにならず、知らない digest は見つからないこと。
func resetRoundTrip(t *testing.T, f Fixture) {
	t.Helper()
	envelope := newEnvelope(f)
	payload := testing_roundtrip.Except("Payload", "パスワードの再設定は内容を運ばず、PostgreSQL は内容を保存しない")
	testing_roundtrip.RequireFullyPopulated(t, envelope, payload)
	saveEnvelope(t, f, envelope)
	for range 2 {
		got := findEnvelope(t, f, envelope.Digest)
		if got == nil {
			t.Fatal("保存した封筒を読めない")
		}
		testing_roundtrip.AssertEqual(t, envelope, *got, payload)
	}
	if got := findEnvelope(t, f, "digest-unknown"); got != nil {
		t.Fatalf("知らない digest の Find = %+v", got)
	}
}

// resetPurpose は、ほかの用途の封筒を保存しないことを確かめる。別の用途のトークンで再設定できないようにする。
//
//spec:covers REQ-AUTHENTICATION-016: パスワードの再設定以外の用途の封筒は ErrPurposeMismatch で拒み、保存しないこと。
func resetPurpose(t *testing.T, f Fixture) {
	t.Helper()
	envelope := newEnvelope(f)
	envelope.Purpose = actiontoken.PurposeEmailChange
	if err := f.Reset.Create(context.Background(), envelope); !errors.Is(err, actiontoken.ErrPurposeMismatch) {
		t.Fatalf("ほかの用途の Save = %v、ErrPurposeMismatch のはず", err)
	}
	if got := findEnvelope(t, f, envelope.Digest); got != nil {
		t.Fatalf("拒んだ封筒が残る: %+v", got)
	}
}

// resetLatestOnly は、新しいトークンの保存が同じ利用者の前のトークンを使えなくすることを確かめる。
//
//spec:covers REQ-AUTHENTICATION-016: 同じ利用者へ新しいトークンを保存すると、前のトークンは見つからなくなること。
func resetLatestOnly(t *testing.T, f Fixture) {
	t.Helper()
	first, second := newEnvelope(f), newEnvelope(f)
	saveEnvelope(t, f, first)
	saveEnvelope(t, f, second)
	if got := findEnvelope(t, f, first.Digest); got != nil {
		t.Fatalf("置き換えたトークンが使える: %+v", got)
	}
	if got := findEnvelope(t, f, second.Digest); got == nil {
		t.Fatal("最新のトークンを読めない")
	}
	if _, err := f.Reset.ConsumeAndApply(context.Background(), commitFor(f, first.Digest, "hash-first")); !errors.Is(err, actiontoken.ErrAlreadyConsumed) {
		t.Fatalf("置き換えたトークンの ConsumeAndApply = %v、ErrAlreadyConsumed のはず", err)
	}
}

// resetApplyToLatest は、確定がトークンを使用済みにし、トークンを読んだ後の別の書き込みを書き戻さずに最新の利用者へ
// 新しいパスワードを当て、履歴へ加えることを確かめる。
//
//spec:covers REQ-AUTHENTICATION-016, REQ-AUTHENTICATION-010: 確定はトークンを使用済みにし、最新の利用者に新しいパスワードだけを当て、同じ確定で履歴へ加えること。
func resetApplyToLatest(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	envelope := newEnvelope(f)
	saveEnvelope(t, f, envelope)
	disabled := storedUser(t, f)
	disabled.Lifecycle.Status = idmdomain.UserStatusDisabled
	if err := testing_put.User(ctx, f.Users, disabled); err != nil {
		t.Fatalf("Users.Save: %v", err)
	}
	if _, err := f.Reset.ConsumeAndApply(ctx, commitFor(f, envelope.Digest, "hash-reset")); err != nil {
		t.Fatalf("Reset.ConsumeAndApply: %v", err)
	}
	if got := findEnvelope(t, f, envelope.Digest); got != nil {
		t.Fatalf("確定したトークンが残る: %+v", got)
	}
	if stored := storedUser(t, f); stored.PasswordHash != "hash-reset" || stored.Lifecycle.Status != idmdomain.UserStatusDisabled {
		t.Fatalf("確定の後の利用者 = %+v、無効のまま新しいパスワードのはず", stored)
	}
	if recent, err := f.History.Recent(ctx, f.User.ID, 1); err != nil || len(recent) != 1 || recent[0].Encoded != "hash-reset" {
		t.Fatalf("確定の後の履歴 = (%+v, %v)", recent, err)
	}
}

// resetOnce は、同じトークンの並行した確定のうち一つだけが作用を起こし、ほかと知らない digest が ErrAlreadyConsumed に
// なることを確かめる。
//
//spec:covers REQ-AUTHENTICATION-016: 同じトークンの並行した確定は一つだけが成功し、ほかと知らない digest は ErrAlreadyConsumed になること。
func resetOnce(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	envelope := newEnvelope(f)
	saveEnvelope(t, f, envelope)
	const callers = 8
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { _, errs[i] = f.Reset.ConsumeAndApply(ctx, commitFor(f, envelope.Digest, "hash-once")) })
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, actiontoken.ErrAlreadyConsumed):
			t.Fatalf("負けた確定 = %v、ErrAlreadyConsumed のはず", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("成功した確定 = %d、1 のはず", succeeded)
	}
	if recent, err := f.History.Recent(ctx, f.User.ID, callers); err != nil || len(recent) != 1 {
		t.Fatalf("確定の後の履歴 = (%+v, %v)、1 件のはず", recent, err)
	}
	if _, err := f.Reset.ConsumeAndApply(ctx, commitFor(f, "digest-unknown", "hash-unknown")); !errors.Is(err, actiontoken.ErrAlreadyConsumed) {
		t.Fatalf("知らない digest の ConsumeAndApply = %v、ErrAlreadyConsumed のはず", err)
	}
}

var errEffect = errors.New("contract: effect failed")

// resetEffectFails は、利用者への作用が失敗すれば、トークンを未使用のまま残し、利用者と履歴を変えないことを確かめる。
// 利用者はもう一度同じリンクから再設定できる。
//
//spec:covers REQ-AUTHENTICATION-016: 作用が失敗した確定は、トークンを未使用のまま残し、利用者と履歴を変えないこと。
func resetEffectFails(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	envelope := newEnvelope(f)
	saveEnvelope(t, f, envelope)
	before := storedUser(t, f).PasswordHash
	commit := commitFor(f, envelope.Digest, "hash-failed")
	commit.Apply = func(*userdomain.User) (bool, error) { return false, errEffect }
	if _, err := f.Reset.ConsumeAndApply(ctx, commit); !errors.Is(err, errEffect) {
		t.Fatalf("失敗する ConsumeAndApply = %v", err)
	}
	if got := findEnvelope(t, f, envelope.Digest); got == nil {
		t.Fatal("失敗した確定がトークンを使用済みにした")
	}
	if stored := storedUser(t, f); stored.PasswordHash != before {
		t.Fatalf("失敗した確定の後のパスワード = %q、%q のままのはず", stored.PasswordHash, before)
	}
	if recent, err := f.History.Recent(ctx, f.User.ID, 1); err != nil || len(recent) != 0 {
		t.Fatalf("失敗した確定の後の履歴 = (%+v, %v)", recent, err)
	}
}
