package usecases

import (
	"context"
	"time"

	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type VerifyTOTPFactorResult struct {
	OK     bool
	Reason string
}

func VerifyTOTPFactor(
	ctx context.Context,
	repo totpports.MfaFactorRepository,
	sub string,
	code string,
	now time.Time,
) (*VerifyTOTPFactorResult, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	factor, err := repo.Find(ctx, sub, spec.MfaFactorTOTP)
	if err != nil {
		return nil, err
	}
	if factor == nil || factor.Secret == nil || *factor.Secret == "" {
		return &VerifyTOTPFactorResult{OK: false, Reason: "no_factor"}, nil
	}
	if !VerifyTOTP(*factor.Secret, code, now.Unix(), TOTPWindow) {
		return &VerifyTOTPFactorResult{OK: false, Reason: "invalid_code"}, nil
	}
	usedAt := now.UTC()
	factor.LastUsedAt = &usedAt
	if err := repo.Save(ctx, factor); err != nil {
		return nil, err
	}
	return &VerifyTOTPFactorResult{OK: true}, nil
}
