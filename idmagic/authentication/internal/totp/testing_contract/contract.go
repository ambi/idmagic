// Package testing_contract defines the shared MFA-factor persistence contract.
package testing_contract

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

type Fixture struct {
	Repository totpports.MfaFactorRepository
	Context    func(context.Context) context.Context
	UserID     string
	Now        time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := f.Context(context.Background())
	if got, err := f.Repository.Find(ctx, f.UserID, spec.MfaFactorTOTP); err != nil || got != nil {
		t.Fatalf("missing Find = (%+v, %v)", got, err)
	}
	secret, label := "JBSWY3DPEHPK3PXP", "Authenticator"
	factor := &totpdomain.MfaFactor{UserID: f.UserID, Type: spec.MfaFactorTOTP, Secret: &secret, Label: &label, CreatedAt: f.Now}
	if err := f.Repository.Create(ctx, factor); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Repository.Find(ctx, f.UserID, spec.MfaFactorTOTP)
	if err != nil || got == nil || got.Secret == nil || *got.Secret != secret || got.Label == nil || *got.Label != label {
		t.Fatalf("Find = (%+v, %v), want round trip", got, err)
	}
	list, err := f.Repository.ListBySub(ctx, f.UserID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListBySub = (%+v, %v), want one factor", list, err)
	}
	testing_invariants.RequireRejected(t, *factor, func(m *totpdomain.MfaFactor) error { return f.Repository.Create(ctx, m) }, func() (*totpdomain.MfaFactor, error) { return f.Repository.Find(ctx, f.UserID, spec.MfaFactorTOTP) })
	recreated := *factor
	recreated.Secret = new("KRSXG5CTMVRXEZLU")
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(m *totpdomain.MfaFactor) error { return f.Repository.Create(ctx, m) }, func() (*totpdomain.MfaFactor, error) { return f.Repository.Find(ctx, f.UserID, spec.MfaFactorTOTP) })
	consumeStepOnce(ctx, t, f, secret)
	if err := f.Repository.Delete(ctx, f.UserID, spec.MfaFactorTOTP); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if consumed, err := f.Repository.ConsumeTOTPStep(ctx, f.UserID, 200, f.Now); err != nil || consumed {
		t.Fatalf("ConsumeTOTPStep without a factor = (%v, %v), want false", consumed, err)
	}
	if got, err := f.Repository.Find(ctx, f.UserID, spec.MfaFactorTOTP); err != nil || got != nil {
		t.Fatalf("Find after Delete = (%+v, %v)", got, err)
	}
	// 利用者の匿名化は、利用者のすべての要素を消す。
	if err := f.Repository.Create(ctx, factor); err != nil {
		t.Fatalf("Save again: %v", err)
	}
	if err := f.Repository.DeleteAllForSub(ctx, f.UserID); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
	if list, err := f.Repository.ListBySub(ctx, f.UserID); err != nil || len(list) != 0 {
		t.Fatalf("ListBySub after DeleteAllForSub = (%+v, %v)", list, err)
	}
}

// consumeStepOnce は、並行する提示のうち一つだけがステップを使用済みにできること、古いステップが
// 通らないこと、消費がシークレットを変えないことを確かめる。
func consumeStepOnce(ctx context.Context, t *testing.T, f Fixture, secret string) {
	t.Helper()
	const step, attempts = int64(100), 16
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for range attempts {
		wg.Go(func() {
			consumed, err := f.Repository.ConsumeTOTPStep(ctx, f.UserID, step, f.Now)
			if err != nil {
				t.Errorf("ConsumeTOTPStep: %v", err)
			}
			if consumed {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if got := accepted.Load(); got != 1 {
		t.Fatalf("同じステップを %d 回受け付けた, want 1", got)
	}
	if consumed, err := f.Repository.ConsumeTOTPStep(ctx, f.UserID, step-1, f.Now); err != nil || consumed {
		t.Fatalf("前のステップの消費 = (%v, %v), want false", consumed, err)
	}
	if consumed, err := f.Repository.ConsumeTOTPStep(ctx, f.UserID, step+1, f.Now); err != nil || !consumed {
		t.Fatalf("次のステップの消費 = (%v, %v), want true", consumed, err)
	}
	got, err := f.Repository.Find(ctx, f.UserID, spec.MfaFactorTOTP)
	if err != nil || got == nil || got.LastUsedStep == nil || *got.LastUsedStep != step+1 ||
		got.LastUsedAt == nil || !got.LastUsedAt.Equal(f.Now) || got.Secret == nil || *got.Secret != secret {
		t.Fatalf("Find after consume = (%+v, %v)", got, err)
	}
}
