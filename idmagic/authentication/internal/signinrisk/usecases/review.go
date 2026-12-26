package usecases

import (
	"context"
	"errors"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ErrRiskySignInNotFound は、リスクのあるサインインの記録がテナントにないことを表す。
var ErrRiskySignInNotFound = errors.New("risky sign-in not found")

// ConfirmSafe は、リスクのあるサインインを本人のものと確認し、その端末、ネットワーク、国、ASN を
// 見慣れた性質にする (REQ-AUTHENTICATION-049)。
func (d Deps) ConfirmSafe(ctx context.Context, tenantID, id, actorUserID string, now time.Time) (signinriskports.RiskySignIn, error) {
	return d.review(ctx, signinriskports.Review{
		TenantID: tenantID, ID: id, State: signinriskports.ConfirmedSafe, ReviewerID: actorUserID, At: now,
		PropertyLimit: FamiliarPropertyLimit,
	}, func(signIn signinriskports.RiskySignIn) spec.DomainEvent {
		return &authdomain.RiskySignInConfirmedSafe{
			At: now, TenantID: tenantID, UserID: signIn.UserID, ActorUserID: actorUserID, RiskySignInID: signIn.ID,
		}
	})
}

// ConfirmCompromised は、リスクのあるサインインを本人のものでないと確認する
// (REQ-AUTHENTICATION-050)。endAccess は User のセッション、トークン、信頼済みデバイスを失効させ、
// 利用者のリスクを高にする。状態は endAccess の成功の後に確定するので、失敗した確認は同じ要求でやり直せる。
func (d Deps) ConfirmCompromised(
	ctx context.Context, tenantID, id, actorUserID string, now time.Time,
	endAccess func(context.Context, signinriskports.RiskySignIn) error,
) (signinriskports.RiskySignIn, error) {
	signIn, err := d.Repo.Find(ctx, tenantID, id)
	if err != nil {
		return signinriskports.RiskySignIn{}, err
	}
	if signIn == nil {
		return signinriskports.RiskySignIn{}, ErrRiskySignInNotFound
	}
	if signIn.State == signinriskports.ConfirmedCompromised {
		return *signIn, nil
	}
	if err := endAccess(ctx, *signIn); err != nil {
		return signinriskports.RiskySignIn{}, err
	}
	return d.review(ctx, signinriskports.Review{
		TenantID: tenantID, ID: id, State: signinriskports.ConfirmedCompromised, ReviewerID: actorUserID, At: now,
	}, func(signIn signinriskports.RiskySignIn) spec.DomainEvent {
		return &authdomain.RiskySignInConfirmedCompromised{
			At: now, TenantID: tenantID, UserID: signIn.UserID, ActorUserID: actorUserID, RiskySignInID: signIn.ID,
		}
	})
}

// review は確認を確定し、状態が変わったときだけ event を発行する。
func (d Deps) review(
	ctx context.Context, review signinriskports.Review, event func(signinriskports.RiskySignIn) spec.DomainEvent,
) (signinriskports.RiskySignIn, error) {
	signIn, changed, err := d.Repo.Review(ctx, review)
	if err != nil {
		return signinriskports.RiskySignIn{}, err
	}
	if signIn == nil {
		return signinriskports.RiskySignIn{}, ErrRiskySignInNotFound
	}
	if changed && d.Emit != nil {
		d.Emit(event(*signIn))
	}
	return *signIn, nil
}
