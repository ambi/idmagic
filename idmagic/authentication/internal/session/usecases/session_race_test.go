package usecases_test

import (
	"context"
	"slices"
	"testing"
	"time"

	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// changedAfterLoad は、操作がセッションを読んだ直後に、別の操作を一度だけ確定させる。
type changedAfterLoad struct {
	*pgstore.SessionRepository
	commit func()
}

func (s *changedAfterLoad) fire() {
	if commit := s.commit; commit != nil {
		s.commit = nil
		commit()
	}
}

func (s *changedAfterLoad) Find(ctx context.Context, id string, now time.Time) (*sessiondomain.LoginSession, error) {
	session, err := s.SessionRepository.Find(ctx, id, now)
	s.fire()
	return session, err
}

// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
func (s *changedAfterLoad) Update(ctx context.Context, id string, now time.Time, change sessionports.SessionChange) (*sessiondomain.LoginSession, error) {
	s.fire()
	return s.SessionRepository.Update(ctx, id, now, change)
}

// セッションを変える操作は、読んでから保存するまでに確定した別の操作の結果を保つ。
//
//spec:covers REQ-AUTHENTICATION-039: ステップアップ認証の完了と第二要素の成立が重なっても、両方の結果が残ること。
//spec:covers REQ-AUTHENTICATION-051: 必須のパスワードの変更の待ちが、同時に終わる第二要素やステップアップ認証で解けないこと。
func TestSessionManagerKeepsAConcurrentChange(t *testing.T) {
	now := time.Date(2026, 7, 15, 9, 0, 0, 0, time.UTC)
	stepUp := now.Add(time.Minute)
	type operation = func(context.Context, *sessionusecases.SessionManager, string) error
	completeOTP := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.CompleteFactor(ctx, id, []string{"otp"})
		return err
	}
	completeWebAuthn := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.CompleteFactor(ctx, id, []string{"webauthn"})
		return err
	}
	recordStepUp := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.RecordStepUp(ctx, id, stepUp)
		return err
	}
	requirePassword := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.RequirePasswordChange(ctx, id)
		return err
	}
	completePassword := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.CompletePasswordChange(ctx, id)
		return err
	}
	requireFactor := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.RequireFactor(ctx, id)
		return err
	}
	requireEnrollment := func(ctx context.Context, m *sessionusecases.SessionManager, id string) error {
		_, err := m.RequireEnrollment(ctx, id, now.Add(time.Hour), pgstore.ID("bypass"))
		return err
	}
	for name, tc := range map[string]struct {
		before, operation, concurrent operation
		wantAMR                       []string
		wantPurpose                   sessiondomain.LoginPendingPurpose
		wantStepUp                    bool
	}{
		"第二要素の成立とステップアップ認証":     {nil, completeOTP, recordStepUp, []string{"pwd", "otp"}, sessiondomain.LoginPendingNone, true},
		"ステップアップ認証と第二要素の成立":     {nil, recordStepUp, completeOTP, []string{"pwd", "otp"}, sessiondomain.LoginPendingNone, true},
		"二つの第二要素の成立":            {nil, completeOTP, completeWebAuthn, []string{"pwd", "webauthn", "otp"}, sessiondomain.LoginPendingNone, false},
		"第二要素の成立とパスワードの変更の待ち":   {requireFactor, completeOTP, requirePassword, []string{"pwd"}, sessiondomain.LoginPendingPasswordChange, false},
		"ステップアップ認証とパスワードの変更の待ち": {nil, recordStepUp, requirePassword, []string{"pwd"}, sessiondomain.LoginPendingPasswordChange, false},
		"パスワードの変更の完了と第二要素の待ち":   {requirePassword, completePassword, requireFactor, []string{"pwd"}, sessiondomain.LoginPendingChallenge, false},
		"パスワードの変更の待ちとステップアップ認証": {nil, requirePassword, recordStepUp, []string{"pwd"}, sessiondomain.LoginPendingPasswordChange, true},
		"第二要素の待ちとステップアップ認証":     {nil, requireFactor, recordStepUp, []string{"pwd"}, sessiondomain.LoginPendingChallenge, true},
		"登録の待ちとステップアップ認証":       {nil, requireEnrollment, recordStepUp, []string{"pwd"}, sessiondomain.LoginPendingEnrollment, true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testing_tenant.Default(context.Background())
			store := newSessionStore(t)
			direct := sessionusecases.NewSessionManager(store)
			direct.Now = func() time.Time { return now }
			created, err := direct.Create(ctx, pgstore.ID("user-alice"), []string{"pwd"}, now)
			if err != nil {
				t.Fatal(err)
			}
			run := func(manager *sessionusecases.SessionManager, op operation) {
				if err := op(ctx, manager, created.SessionID); err != nil {
					t.Fatal(err)
				}
			}
			if tc.before != nil {
				run(direct, tc.before)
			}
			racing := sessionusecases.NewSessionManager(&changedAfterLoad{store, func() { run(direct, tc.concurrent) }})
			racing.Now = direct.Now
			run(racing, tc.operation)

			got, err := store.Find(ctx, created.SessionID, now)
			if err != nil || got == nil {
				t.Fatalf("Find = (%+v, %v)", got, err)
			}
			if !slices.Equal(got.AMR, tc.wantAMR) || got.PendingPurpose != tc.wantPurpose ||
				got.AuthenticationPending != (tc.wantPurpose != sessiondomain.LoginPendingNone) ||
				(got.StepUpAt == stepUp.Unix()) != tc.wantStepUp {
				t.Fatalf("amr=%v pending=%v purpose=%q step_up_at=%d", got.AMR, got.AuthenticationPending, got.PendingPurpose, got.StepUpAt)
			}
		})
	}
}
