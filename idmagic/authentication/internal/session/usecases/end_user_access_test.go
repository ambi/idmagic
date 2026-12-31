package usecases_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/jackc/pgx/v5"
)

// pagedSessions は、失効の対象を limit 件ずつ取り出し、少ない件数で繰り返しを起こす。
type pagedSessions struct {
	*pgstore.SessionRepository
	limit int
}

func (s pagedSessions) NextToRevoke(ctx context.Context, sub, keep string, now time.Time) ([]*sessiondomain.LoginSession, error) {
	all, err := s.SessionRepository.NextToRevoke(ctx, sub, keep, now)
	return all[:min(s.limit, len(all))], err
}

//spec:covers REQ-AUTHENTICATION-050: 一度に取り出す件数を超えるセッションもすべて終わらせ、トークンの失効に失敗した後のやり直しで、残ったトークンをすべて失効させる。
func TestAdminEndUserAccessRetriesWithoutLeavingTokens(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	const sessions = 5
	// n 回目のトークンの失効が失敗しても、やり直しの後にトークンの残るセッションがあってはならない。
	for failAt := range sessions + 2 {
		t.Run(fmt.Sprintf("fail at %d", failAt), func(t *testing.T) {
			store := newSessionStore(t) //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
			tokens := map[string]bool{}
			for i := range sessions {
				id := pgstore.ID(fmt.Sprintf("s%d", i))
				seedSession(t, store, id, pgstore.ID("alice"), now) //nolint:contextcheck // seedSession は default テナントの文脈を自分で作る。
				tokens[id] = true
			}
			seedSession(t, store, pgstore.ID("bob"), pgstore.ID("bob"), now) //nolint:contextcheck // 同上。
			deps := sessionusecases.SessionDeps{
				Store:          pagedSessions{store, 2},
				TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)}, //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
			}
			failure := errors.New("token store down")
			calls := 0
			store.RevokeTokensInTx = func(_ context.Context, _ pgx.Tx, _, sessionID string) error {
				calls++
				if calls == failAt {
					return failure
				}
				delete(tokens, sessionID)
				return nil
			}
			err := sessionusecases.AdminEndUserAccess(ctx, deps, pgstore.ID("admin"), pgstore.ID("alice"), pgstore.ID("s0"), now)
			if err != nil && !errors.Is(err, failure) {
				t.Fatal(err)
			}
			if err != nil {
				if err := sessionusecases.AdminEndUserAccess(ctx, deps, pgstore.ID("admin"), pgstore.ID("alice"), pgstore.ID("s0"), now); err != nil {
					t.Fatal(err)
				}
			}
			if len(tokens) != 0 {
				t.Fatalf("tokens left for %v", tokens)
			}
			if left, err := store.ListBySub(ctx, pgstore.ID("alice"), now); err != nil || len(left) != 0 {
				t.Fatalf("sessions left = %d, %v", len(left), err)
			}
			if left, err := store.ListBySub(ctx, pgstore.ID("bob"), now); err != nil || len(left) != 1 {
				t.Fatalf("other user's sessions = %d, %v, want kept", len(left), err)
			}
		})
	}
}

// 保持期間の掃除で消えたセッションでも、残ったトークンを失効させ、ほかのセッションを終わらせる。
func TestAdminEndUserAccessToleratesAMissingSuspectSession(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	store := newSessionStore(t)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), now)
	var tokens []string
	store.RevokeTokensInTx = func(_ context.Context, _ pgx.Tx, _, sessionID string) error {
		tokens = append(tokens, sessionID)
		return nil
	}
	deps := sessionusecases.SessionDeps{
		Store:          store,
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
	}
	if err := sessionusecases.AdminEndUserAccess(ctx, deps, pgstore.ID("admin"), pgstore.ID("alice"), pgstore.ID("gone"), now); err != nil {
		t.Fatal(err)
	}
	if left, err := store.ListBySub(ctx, pgstore.ID("alice"), now); err != nil || len(left) != 0 {
		t.Fatalf("sessions left = %d, %v", len(left), err)
	}
	if want := []string{pgstore.ID("gone"), pgstore.ID("s1")}; !slices.Equal(tokens, want) {
		t.Fatalf("tokens revoked for %v, want %v", tokens, want)
	}
}
