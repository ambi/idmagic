package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// manySessions は、一度に取り出す件数 (50) の二回分を超え、三回目の取り出しまで要る件数である。
const manySessions = 101

// loginMany は sub のセッションを、認証時刻を一秒ずつずらして古い順に manySessions 件作る。
func (f *sessionEndFixture) loginMany(t *testing.T, sub string, now time.Time) []string {
	t.Helper()
	ids := make([]string, manySessions)
	for i := range ids {
		created, err := f.manager.Create(f.ctx, sub, []string{"pwd"}, now.Add(time.Duration(i-manySessions)*time.Second))
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		ids[i] = created.SessionID
	}
	return ids
}

func (f *sessionEndFixture) deps(t *testing.T) SessionDeps {
	t.Helper()
	return SessionDeps{
		Store: f.store, Emit: f.manager.Emit, QuotaRepo: f.quota,
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
	}
}

// requireEnded は、ids のうち kept 以外が reason で一度ずつ終わり、kept と他人のセッションだけが残ることを確かめる。
func (f *sessionEndFixture) requireEnded(t *testing.T, ids []string, kept string, reason spec.SessionEndReason, now time.Time) {
	t.Helper()
	ended := map[string]int{}
	for _, event := range f.events {
		if event.Reason != reason {
			t.Errorf("SessionEnded.Reason = %q, want %q", event.Reason, reason)
		}
		ended[event.SessionID]++
	}
	remaining := 0
	for _, id := range ids {
		session, err := f.store.Find(f.ctx, id, now)
		if err != nil {
			t.Fatal(err)
		}
		wantActive, wantEvents := id == kept, 1
		if wantActive {
			remaining++
			wantEvents = 0
		}
		if active := session != nil; active != wantActive {
			t.Errorf("session %s active = %v, want %v", id, active, wantActive)
		}
		if ended[id] != wantEvents {
			t.Errorf("session %s: SessionEnded = %d events, want %d", id, ended[id], wantEvents)
		}
		delete(ended, id)
	}
	if len(ended) != 0 {
		t.Errorf("SessionEnded for other users' sessions: %v", ended)
	}
	if got, want := f.activeSessions(t), remaining+1; got != want {
		t.Errorf("active_sessions = %d, want %d (kept and the other user's)", got, want)
	}
}

//spec:covers REQ-AUTHENTICATION-021, REQ-AUTHENTICATION-045: 件数によらず、管理者の全失効と侵害への処置が有効なセッションを一つも残さず、一件ごとに一度だけ使用量を減らして `SessionEnded` を発行する。
func TestAdminRevocationEndsEverySessionHoweverMany(t *testing.T) {
	for name, revoke := range map[string]func(*sessionEndFixture, SessionDeps, []string, time.Time) error{
		"全失効": func(f *sessionEndFixture, deps SessionDeps, _ []string, now time.Time) error {
			return AdminRevokeUserSessions(f.ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-1"), now)
		},
		"侵害への処置": func(f *sessionEndFixture, deps SessionDeps, ids []string, now time.Time) error {
			return AdminEndUserAccess(f.ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-1"), ids[0], now)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSessionEndFixture(t)
			now := time.Now().UTC().Truncate(time.Second)
			ids := f.loginMany(t, pgstore.ID("user-1"), now)
			f.login(t, pgstore.ID("user-2"))

			if err := revoke(f, f.deps(t), ids, now); err != nil {
				t.Fatal(err)
			}
			f.requireEnded(t, ids, "", spec.SessionEndAdminRevoke, now)
		})
	}
}

//spec:covers REQ-AUTHENTICATION-013, REQ-AUTHENTICATION-045: 件数と現在のセッションの新しさによらず、本人の一括の失効が現在のセッションだけを残し、現在のセッションを持たないアクセストークンの要求ではすべてを終わらせる。
func TestRevokeOtherSessionsEndsEveryOtherSessionHoweverMany(t *testing.T) {
	for name, current := range map[string]func(ids []string) string{
		"現在が最も新しい":    func(ids []string) string { return ids[len(ids)-1] },
		"現在が最も古い":     func(ids []string) string { return ids[0] },
		"現在のセッションがない": func([]string) string { return "" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newSessionEndFixture(t)
			now := time.Now().UTC().Truncate(time.Second)
			ids := f.loginMany(t, pgstore.ID("user-1"), now)
			f.login(t, pgstore.ID("user-2"))
			keep := current(ids)

			if err := RevokeOtherSessions(f.ctx, f.deps(t), pgstore.ID("user-1"), keep, now); err != nil {
				t.Fatal(err)
			}
			f.requireEnded(t, ids, keep, spec.SessionEndSelfRevoke, now)
		})
	}
}

//spec:covers REQ-AUTHENTICATION-013, REQ-AUTHENTICATION-021, REQ-AUTHENTICATION-045: 一括の失効が二回目以降に取り出したセッションで失敗しても、同じ操作のやり直しが残りをすべて終わらせ、終了の作用を重ねない。
func TestRetryingAnInterruptedRevocationEndsTheRest(t *testing.T) {
	for name, tc := range map[string]struct {
		keepOldest bool
		reason     spec.SessionEndReason
		revoke     func(f *sessionEndFixture, deps SessionDeps, keep string, now time.Time) error
	}{
		"管理者の全失効": {false, spec.SessionEndAdminRevoke, func(f *sessionEndFixture, deps SessionDeps, _ string, now time.Time) error {
			return AdminRevokeUserSessions(f.ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-1"), now)
		}},
		"本人の一括の失効": {true, spec.SessionEndSelfRevoke, func(f *sessionEndFixture, deps SessionDeps, keep string, now time.Time) error {
			return RevokeOtherSessions(f.ctx, deps, pgstore.ID("user-1"), keep, now)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSessionEndFixture(t)
			now := time.Now().UTC().Truncate(time.Second)
			ids := f.loginMany(t, pgstore.ID("user-1"), now)
			f.login(t, pgstore.ID("user-2"))
			keep := ""
			if tc.keepOldest {
				keep = ids[0]
			}
			failure := errors.New("token store down")
			calls := 0
			f.store.RevokeTokensInTx = func(context.Context, pgx.Tx, string, string) error {
				calls++
				if calls == 60 {
					return failure
				}
				return nil
			}

			if err := tc.revoke(f, f.deps(t), keep, now); !errors.Is(err, failure) {
				t.Fatalf("interrupted revocation = %v, want %v", err, failure)
			}
			if err := tc.revoke(f, f.deps(t), keep, now); err != nil {
				t.Fatalf("retry: %v", err)
			}
			f.requireEnded(t, ids, keep, tc.reason, now)
		})
	}
}

//spec:covers REQ-AUTHENTICATION-013, REQ-AUTHENTICATION-021: 本人と管理者の一覧が、件数によらず有効なセッションをすべて新しい順に返す。
func TestListingReturnsEverySessionHoweverMany(t *testing.T) {
	f := newSessionEndFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	ids := f.loginMany(t, pgstore.ID("user-1"), now)
	f.login(t, pgstore.ID("user-2"))

	own, err := ListSessions(f.ctx, f.store, pgstore.ID("user-1"), ids[0], now)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := AdminListSessions(f.ctx, f.store, pgstore.ID("user-1"), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != manySessions || len(admin) != manySessions {
		t.Fatalf("own = %d, admin = %d, want %d", len(own), len(admin), manySessions)
	}
	for i := range own {
		want := ids[manySessions-1-i]
		if own[i].ID != want || admin[i].ID != want {
			t.Fatalf("row %d: own = %s, admin = %s, want %s", i, own[i].ID, admin[i].ID, want)
		}
	}
}
