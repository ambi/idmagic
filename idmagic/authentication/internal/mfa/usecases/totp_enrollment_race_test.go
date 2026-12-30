package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	totpusecases "github.com/ambi/idmagic/idmagic/authentication/internal/totp/usecases"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// factorEnrolledAfterFind は、登録済みの要素を確かめた直後に、別の操作を一度だけ確定させる。
type factorEnrolledAfterFind struct {
	totpports.MfaFactorRepository
	commit func()
}

func (r *factorEnrolledAfterFind) Find(ctx context.Context, sub string, factorType spec.MfaFactorType) (*totpdomain.MfaFactor, error) {
	got, err := r.MfaFactorRepository.Find(ctx, sub, factorType)
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
	return got, err
}

//spec:covers REQ-AUTHENTICATION-011: TOTP の登録の確定が重なっても、先に確定したシークレットを置き換えず、後の確定を登録済みとして拒否し、MfaFactorEnrolled を一度だけ発行すること。
func TestTOTPEnrollmentKeepsTheFactorConfirmedFirst(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, events := newMfaDeps(t)
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	sub := pgstore.ID("user-alice")
	confirm := func(deps mfausecases.AccountMfaDeps) (string, func() error) {
		start, err := mfausecases.StartTOTPEnrollment(ctx, deps, sub)
		if err != nil {
			t.Fatal(err)
		}
		code, err := totpusecases.GenerateTOTP(start.Secret, now.Unix())
		if err != nil {
			t.Fatal(err)
		}
		return start.Secret, func() error {
			return mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{Sub: sub, Secret: start.Secret, Code: code, Now: now})
		}
	}
	firstSecret, confirmFirst := confirm(deps)
	raced := deps
	race := &factorEnrolledAfterFind{MfaFactorRepository: deps.MfaFactorRepo}
	raced.MfaFactorRepo = race
	_, confirmSecond := confirm(raced)
	race.commit = func() {
		if err := confirmFirst(); err != nil {
			t.Fatalf("先の確定: %v", err)
		}
	}

	if err := confirmSecond(); !errors.Is(err, mfausecases.ErrMfaAlreadyEnrolled) {
		t.Fatalf("後の確定 = %v、ErrMfaAlreadyEnrolled のはず", err)
	}
	stored, err := deps.MfaFactorRepo.Find(ctx, sub, spec.MfaFactorTOTP)
	if err != nil || stored == nil || stored.Secret == nil || *stored.Secret != firstSecret {
		t.Fatalf("保存した要素 = (%+v, %v)、先に確定したシークレットのはず", stored, err)
	}
	enrolled := 0
	for _, event := range *events {
		if event.EventType() == "MfaFactorEnrolled" {
			enrolled++
		}
	}
	if enrolled != 1 {
		t.Fatalf("MfaFactorEnrolled = %d 件、1 件のはず", enrolled)
	}
}
