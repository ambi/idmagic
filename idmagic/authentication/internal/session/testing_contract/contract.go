// Package testing_contract defines the shared login-session persistence contract.
package testing_contract

import (
	"context"
	"testing"
	"time"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

type Fixture struct {
	Store   sessionports.SessionStore
	Context func(context.Context) context.Context
	Other   func(context.Context) context.Context
	TenantA string
	UserID  string
	Now     time.Time
}

type NewFixture func(t *testing.T) Fixture

func newID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := f.Context(context.Background())
	session := &sessiondomain.LoginSession{
		ID: newID(t), TenantID: f.TenantA, UserID: f.UserID, AuthTime: f.Now.Unix(), AMR: []string{"pwd"},
		ACR: "urn:idmagic:acr:pwd", ExpiresAt: f.Now.Add(time.Hour),
	}
	if err := f.Store.Save(ctx, session); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, err := f.Store.Find(ctx, session.ID, f.Now); err != nil || got == nil || got.UserID != f.UserID {
		t.Fatalf("Find = (%+v, %v)", got, err)
	}
	if got, err := f.Store.Find(f.Other(context.Background()), session.ID, f.Now); err != nil || got != nil {
		t.Fatalf("cross-tenant Find = (%+v, %v)", got, err)
	}
	list, err := f.Store.ListBySub(ctx, f.UserID, f.Now)
	if err != nil || len(list) != 1 || list[0].ID != session.ID {
		t.Fatalf("ListBySub = (%+v, %v)", list, err)
	}
	if revoked, err := f.Store.Revoke(ctx, session.ID, spec.SessionEndAdminRevoke, f.Now); err != nil || !revoked {
		t.Fatalf("Revoke = (%v, %v), want (true, nil)", revoked, err)
	}
	if got, err := f.Store.Find(ctx, session.ID, f.Now); err != nil || got != nil {
		t.Fatalf("Find revoked = (%+v, %v), want nil", got, err)
	}
	if revoked, err := f.Store.Revoke(ctx, session.ID, spec.SessionEndLogout, f.Now.Add(time.Minute)); err != nil || revoked {
		t.Fatalf("idempotent Revoke = (%v, %v), want (false, nil)", revoked, err)
	}
	owned, err := f.Store.FindOwned(ctx, session.ID, f.UserID)
	if err != nil || owned == nil || owned.RevokedAt == nil || !owned.RevokedAt.Equal(f.Now) ||
		owned.RevokeReason == nil || *owned.RevokeReason != spec.SessionEndAdminRevoke {
		t.Fatalf("FindOwned = (%+v, %v), want the first revocation kept", owned, err)
	}
	if revoked, err := f.Store.Revoke(f.Other(context.Background()), session.ID, spec.SessionEndLogout, f.Now); err != nil || revoked {
		t.Fatalf("cross-tenant Revoke = (%v, %v), want (false, nil)", revoked, err)
	}
	runCountActive(t, f)
	runRoundTrip(t, f)
}

// runRoundTrip は、保存したセッションのすべての項目を読み戻すことを確かめる。認証の解決は、読み出した
// セッションの認証時刻、方式、保留の目的、登録の期限、段階昇格の時刻で判定する。
func runRoundTrip(t *testing.T, f Fixture) {
	t.Helper()
	ctx := f.Context(context.Background())
	deadline, revokedAt, reason := f.Now.Add(2*time.Hour), f.Now.Add(-time.Minute), spec.SessionEndAdminRevoke
	full := &sessiondomain.LoginSession{
		ID: newID(t), TenantID: f.TenantA, UserID: f.UserID, AuthTime: f.Now.Add(-time.Hour).Unix(), AMR: []string{"pwd", "otp"},
		ACR: "urn:idmagic:acr:mfa", AuthenticationPending: true, PendingPurpose: sessiondomain.LoginPendingEnrollment,
		EnrollmentDeadline: &deadline, EnrollmentBypassID: newID(t), ExpiresAt: f.Now.Add(time.Hour),
		StepUpAt: f.Now.Add(-time.Minute).Unix(), LastSeenAt: f.Now.Add(-30 * time.Second), RevokedAt: &revokedAt, RevokeReason: &reason,
		SignInRiskLevel: "medium", SignInRiskSignals: []string{"unfamiliar_device", "unfamiliar_network"},
	}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	if err := f.Store.Save(ctx, full); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Store.FindOwned(ctx, full.ID, f.UserID)
	if err != nil || got == nil {
		t.Fatalf("FindOwned = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got,
		testing_roundtrip.Except("LastSeenAt", "保存は利用の時刻を保存した時刻にし、以後は Touch だけが進める"),
		testing_roundtrip.Except("RevokedAt", "失効は Revoke だけが記録し、保存は失効の状態を変えない（runSaveKeepsRevocation）"),
		testing_roundtrip.Except("RevokeReason", "失効は Revoke だけが記録し、保存は失効の状態を変えない（runSaveKeepsRevocation）"))
	testing_invariants.RequireRejected(t, *full,
		func(s *sessiondomain.LoginSession) error { return f.Store.Save(ctx, s) },
		func() (*sessiondomain.LoginSession, error) { return f.Store.FindOwned(ctx, full.ID, f.UserID) })
	runSaveKeepsRevocation(t, f)
	runSaveKeepsSignInRisk(t, f)
	runSavesEveryPendingPurpose(t, f)
}

// runSavesEveryPendingPurpose は、宣言した待ちの目的をどれも保存して読み戻せることを確かめる。
// データベースの制約が目的の一覧を別に持つので、片方だけに足した目的はサインインの途中で失敗する。
func runSavesEveryPendingPurpose(t *testing.T, f Fixture) {
	t.Helper()
	ctx := f.Context(context.Background())
	for _, purpose := range []sessiondomain.LoginPendingPurpose{
		sessiondomain.LoginPendingChallenge, sessiondomain.LoginPendingEnrollment, sessiondomain.LoginPendingPasswordChange,
	} {
		session := &sessiondomain.LoginSession{
			ID: newID(t), TenantID: f.TenantA, UserID: f.UserID, AuthTime: f.Now.Unix(), AMR: []string{"pwd"},
			ACR: "urn:idmagic:acr:pwd", ExpiresAt: f.Now.Add(time.Hour), AuthenticationPending: true, PendingPurpose: purpose,
		}
		if err := f.Store.Save(ctx, session); err != nil {
			t.Fatalf("Save(%s): %v", purpose, err)
		}
		got, err := f.Store.Find(ctx, session.ID, f.Now)
		if err != nil || got == nil || got.PendingPurpose != purpose || !got.AuthenticationPending {
			t.Fatalf("Find(%s) = (%+v, %v)", purpose, got, err)
		}
	}
}

// runSaveKeepsSignInRisk は、セッションを書き戻しても一次認証の時点のリスクが変わらないことを確かめる。
// 第二要素の完了や段階昇格は読み出したセッションを書き戻すが、リスクはセッションの寿命の間変えない。
//
//spec:covers REQ-AUTHENTICATION-046: 一次認証の時点で記録したリスクは、セッションの書き戻しで変わらないこと。
func runSaveKeepsSignInRisk(t *testing.T, f Fixture) {
	t.Helper()
	ctx := f.Context(context.Background())
	session := &sessiondomain.LoginSession{
		ID: newID(t), TenantID: f.TenantA, UserID: f.UserID, AuthTime: f.Now.Unix(), AMR: []string{"pwd"},
		ACR: "urn:idmagic:acr:pwd", ExpiresAt: f.Now.Add(time.Hour),
		SignInRiskLevel: "high", SignInRiskSignals: []string{"ip_failure_burst"},
	}
	if err := f.Store.Save(ctx, session); err != nil {
		t.Fatalf("Save: %v", err)
	}
	rewritten := *session
	rewritten.AMR = []string{"pwd", "otp"}
	rewritten.SignInRiskLevel, rewritten.SignInRiskSignals = "none", nil
	if err := f.Store.Save(ctx, &rewritten); err != nil {
		t.Fatalf("Save again: %v", err)
	}
	got, err := f.Store.Find(ctx, session.ID, f.Now)
	if err != nil || got == nil {
		t.Fatalf("Find = (%+v, %v)", got, err)
	}
	if got.SignInRiskLevel != "high" || len(got.SignInRiskSignals) != 1 || got.SignInRiskSignals[0] != "ip_failure_burst" {
		t.Fatalf("risk = %q %v, want the first recorded high [ip_failure_burst]", got.SignInRiskLevel, got.SignInRiskSignals)
	}
	if len(got.AMR) != 2 {
		t.Fatalf("amr = %v, want the rewritten amr", got.AMR)
	}
}

// runSaveKeepsRevocation は、失効の後に失効前の値で保存しても、セッションが失効したままであることを確かめる。
// 段階昇格や第二要素の完了は読み出したセッションを書き戻すので、並行のサインアウトや管理者の失効の後に
// 書き戻しが届いても、失効を取り消してはならない。
//
//spec:covers REQ-AUTHENTICATION-035: 失効したセッションは、失効前の値の書き戻しを受けても認証に使えないこと。
func runSaveKeepsRevocation(t *testing.T, f Fixture) {
	t.Helper()
	ctx := f.Context(context.Background())
	session := &sessiondomain.LoginSession{
		ID: newID(t), TenantID: f.TenantA, UserID: f.UserID, AuthTime: f.Now.Unix(), AMR: []string{"pwd"},
		ACR: "urn:idmagic:acr:pwd", ExpiresAt: f.Now.Add(time.Hour),
	}
	if err := f.Store.Save(ctx, session); err != nil {
		t.Fatalf("Save: %v", err)
	}
	stale := *session
	if revoked, err := f.Store.Revoke(ctx, session.ID, spec.SessionEndLogout, f.Now); err != nil || !revoked {
		t.Fatalf("Revoke = (%v, %v)", revoked, err)
	}
	stale.StepUpAt = f.Now.Unix()
	if err := f.Store.Save(ctx, &stale); err != nil {
		t.Fatalf("Save after Revoke: %v", err)
	}
	if got, err := f.Store.Find(ctx, session.ID, f.Now); err != nil || got != nil {
		t.Fatalf("失効後の書き戻しでセッションが有効に戻った: (%+v, %v)", got, err)
	}
	owned, err := f.Store.FindOwned(ctx, session.ID, f.UserID)
	if err != nil || owned == nil || owned.RevokedAt == nil || owned.RevokeReason == nil || *owned.RevokeReason != spec.SessionEndLogout {
		t.Fatalf("FindOwned = (%+v, %v)、最初の失効を保つはず", owned, err)
	}
}

// runCountActive は、有効なセッションの件数が確認待ちを含み、失効と期限切れ (expires_at が
// 数える時刻ちょうどのものを含む) を除くことを確かめる (REQ-TENANCY-051)。数える時刻を一日先に
// 置き、同じデータベースで期限切れの一括削除を確かめるテストの窓へ行を入れない。
func runCountActive(t *testing.T, f Fixture) {
	t.Helper()
	ctx := f.Context(context.Background())
	tenantA := f.TenantA
	at := f.Now.Add(24 * time.Hour)
	base, err := f.Store.CountActive(ctx, tenantA, at)
	if err != nil {
		t.Fatalf("CountActive: %v", err)
	}
	save := func(ctx context.Context, tenantID string, expiresAt time.Time, pending bool) string {
		t.Helper()
		session := &sessiondomain.LoginSession{
			ID: newID(t), TenantID: tenantID, UserID: f.UserID, AuthTime: f.Now.Unix(), AMR: []string{"pwd"},
			ACR: "urn:idmagic:acr:pwd", ExpiresAt: expiresAt, AuthenticationPending: pending,
		}
		if pending {
			session.PendingPurpose = sessiondomain.LoginPendingChallenge
		}
		if err := f.Store.Save(ctx, session); err != nil {
			t.Fatalf("Save: %v", err)
		}
		return session.ID
	}
	save(ctx, tenantA, at.Add(time.Second), false)
	save(ctx, tenantA, at.Add(time.Hour), true)
	save(ctx, tenantA, at, false)
	revoked := save(ctx, tenantA, at.Add(time.Hour), false)
	if _, err := f.Store.Revoke(ctx, revoked, spec.SessionEndLogout, at); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if got, err := f.Store.CountActive(ctx, tenantA, at); err != nil || got != base+2 {
		t.Fatalf("CountActive = (%d, %v), want %d (unexpired and pending, not expired at now or revoked)", got, err, base+2)
	}
}
