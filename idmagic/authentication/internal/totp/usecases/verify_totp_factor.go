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

// VerifyTOTPFactor が返す拒否の理由。記録にだけ使い、応答では区別しない。
const (
	ReasonNoFactor     = "no_factor"
	ReasonInvalidCode  = "invalid_code"
	ReasonCodeReplayed = "code_replayed"
)

// VerifyTOTPFactor は、登録済みの要素でコードを受け付ける。一致したステップを
// 使用済みにできたときだけ OK を返すので、同じコードは操作とレプリカを問わず二度は通らない
// (REQ-AUTHENTICATION-059)。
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
	step, result, err := MatchTOTPFactor(ctx, repo, sub, code, now)
	if err != nil || !result.OK {
		return result, err
	}
	consumed, err := repo.ConsumeTOTPStep(ctx, sub, step, now.UTC())
	if err != nil {
		return nil, err
	}
	if !consumed {
		return &VerifyTOTPFactorResult{OK: false, Reason: ReasonCodeReplayed}, nil
	}
	return result, nil
}

// MatchTOTPFactor は、コードを登録済みの要素と照合し、一致したステップを返す。ステップを使用済みに
// しないので、呼び出し側は、ほかの書き込みと一緒にステップを受け付けるときだけ使う。
func MatchTOTPFactor(
	ctx context.Context, repo totpports.MfaFactorRepository, sub, code string, now time.Time,
) (int64, *VerifyTOTPFactorResult, error) {
	factor, err := repo.Find(ctx, sub, spec.MfaFactorTOTP)
	if err != nil {
		return 0, nil, err
	}
	if factor == nil || factor.Secret == nil || *factor.Secret == "" {
		return 0, &VerifyTOTPFactorResult{OK: false, Reason: ReasonNoFactor}, nil
	}
	step, ok := VerifyTOTP(*factor.Secret, code, now.Unix(), TOTPWindow)
	if !ok {
		return 0, &VerifyTOTPFactorResult{OK: false, Reason: ReasonInvalidCode}, nil
	}
	return step, &VerifyTOTPFactorResult{OK: true}, nil
}
