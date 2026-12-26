// Package usecases は利用者のリスクの記録と解消を編成し、変わったことをイベントに残す
// (REQ-AUTHENTICATION-052、REQ-AUTHENTICATION-053、REQ-AUTHENTICATION-054)。
package usecases

import (
	"context"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
)

// Remediation は利用者のリスクを解消した操作である。
type Remediation string

const (
	RemediatedByPasswordChange Remediation = "password_change"
	RemediatedByPasswordReset  Remediation = "password_reset"
	RemediatedByAdmin          Remediation = "admin"
)

// Deps は利用者のリスクの依存。Repo が nil の構成は利用者のリスクを持たず、記録も解消も何もしない。
type Deps struct {
	Repo userriskports.Repository
	Emit func(spec.DomainEvent)
}

var _ policyports.UserRisks = Deps{}

// UserRiskLevel は現在の水準を返す。記録がなければ none である。
func (d Deps) UserRiskLevel(ctx context.Context, tenantID, userID string) (policydomain.SignInRiskLevel, error) {
	risk, err := d.Current(ctx, tenantID, userID)
	return risk.Level, err
}

// Current は現在の利用者のリスクを返す。記録がなければ、水準 none と空の理由を返す。
func (d Deps) Current(ctx context.Context, tenantID, userID string) (userriskports.UserRisk, error) {
	none := userriskports.UserRisk{TenantID: tenantID, UserID: userID, Level: policydomain.SignInRiskNone}
	if d.Repo == nil {
		return none, nil
	}
	risk, err := d.Repo.Find(ctx, tenantID, userID)
	if err != nil || risk == nil {
		return none, err
	}
	return *risk, nil
}

// RaiseToHigh は利用者のリスクを高にし、理由を加える。変わったときだけ UserRiskRaised を発行する。
func (d Deps) RaiseToHigh(ctx context.Context, tenantID, userID string, reason userriskports.Reason, now time.Time) error {
	if d.Repo == nil {
		return nil
	}
	raised, err := d.Repo.Raise(ctx, userriskports.UserRisk{
		TenantID: tenantID, UserID: userID, Level: policydomain.SignInRiskHigh,
		Reasons: []userriskports.Reason{reason}, UpdatedAt: now,
	})
	if err != nil || raised == nil {
		return err
	}
	if d.Emit != nil {
		reasons := make([]string, len(raised.Reasons))
		for i, r := range raised.Reasons {
			reasons[i] = string(r)
		}
		d.Emit(&authdomain.UserRiskRaised{
			At: now, TenantID: tenantID, UserID: userID, RiskLevel: string(raised.Level), RiskReasons: reasons,
		})
	}
	return nil
}

// Clear は利用者のリスクを解消する。記録があったときだけ UserRiskCleared を発行する。
func (d Deps) Clear(ctx context.Context, tenantID, userID, actorUserID string, remediation Remediation, now time.Time) error {
	if d.Repo == nil {
		return nil
	}
	cleared, err := d.Repo.Clear(ctx, tenantID, userID)
	if err != nil || cleared == nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&authdomain.UserRiskCleared{
			At: now, TenantID: tenantID, UserID: userID, ActorUserID: actorUserID,
			Remediation: string(remediation), PreviousRiskLevel: string(cleared.Level),
		})
	}
	return nil
}
