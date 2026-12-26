package usecases_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	memory "github.com/ambi/idmagic/idmagic/authentication/internal/session/db_memory"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	trusteddevicememory "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/db_memory"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// pagedSessions は、PostgreSQL の保存先と同じく、有効なセッションの一覧を limit 件で切る。
type pagedSessions struct {
	*memory.SessionStore
	limit int
}

func (s pagedSessions) ListBySub(ctx context.Context, sub string, now time.Time) ([]*sessiondomain.LoginSession, error) {
	all, err := s.SessionStore.ListBySub(ctx, sub, now)
	return all[:min(s.limit, len(all))], err
}

//spec:covers REQ-AUTHENTICATION-050: 一覧の上限を超えるセッションもすべて終わらせ、トークンの失効に失敗した後のやり直しで、残ったトークンをすべて失効させる。
func TestAdminEndUserAccessRetriesWithoutLeavingTokens(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	const sessions = 5
	// n 回目のトークンの失効が失敗しても、やり直しの後にトークンの残るセッションがあってはならない。
	for failAt := range 4*sessions + 1 {
		t.Run(fmt.Sprintf("fail at %d", failAt), func(t *testing.T) {
			store := memory.NewSessionStore()
			tokens := map[string]bool{}
			for i := range sessions {
				id := fmt.Sprintf("s%d", i)
				seedSession(t, store, id, "alice", now) //nolint:contextcheck // seedSession は default テナントの文脈を自分で作る。
				tokens[id] = true
			}
			seedSession(t, store, "bob", "bob", now) //nolint:contextcheck // 同上。
			deps := sessionusecases.SessionDeps{
				Store:          pagedSessions{store, 2},
				TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: trusteddevicememory.NewTrustedDeviceRepository()},
			}
			failure := errors.New("token store down")
			calls := 0
			revoke := func(_ context.Context, sessionID string) error {
				calls++
				if calls == failAt {
					return failure
				}
				delete(tokens, sessionID)
				return nil
			}
			err := sessionusecases.AdminEndUserAccess(ctx, deps, revoke, "admin", "alice", "s0", now)
			if err != nil && !errors.Is(err, failure) {
				t.Fatal(err)
			}
			if err != nil {
				if err := sessionusecases.AdminEndUserAccess(ctx, deps, revoke, "admin", "alice", "s0", now); err != nil {
					t.Fatal(err)
				}
			}
			if len(tokens) != 0 {
				t.Fatalf("tokens left for %v", tokens)
			}
			if left, err := store.ListBySub(ctx, "alice", now); err != nil || len(left) != 0 {
				t.Fatalf("sessions left = %d, %v", len(left), err)
			}
			if left, err := store.ListBySub(ctx, "bob", now); err != nil || len(left) != 1 {
				t.Fatalf("other user's sessions = %d, %v, want kept", len(left), err)
			}
		})
	}
}

// 保持期間の掃除で消えたセッションでも、ほかのセッションを終わらせる。
func TestAdminEndUserAccessToleratesAMissingSuspectSession(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	store := memory.NewSessionStore()
	seedSession(t, store, "s1", "alice", now)
	deps := sessionusecases.SessionDeps{
		Store:          store,
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: trusteddevicememory.NewTrustedDeviceRepository()},
	}
	noTokens := func(context.Context, string) error { return nil }
	if err := sessionusecases.AdminEndUserAccess(ctx, deps, noTokens, "admin", "alice", "gone", now); err != nil {
		t.Fatal(err)
	}
	if left, err := store.ListBySub(ctx, "alice", now); err != nil || len(left) != 0 {
		t.Fatalf("sessions left = %d, %v", len(left), err)
	}
}
