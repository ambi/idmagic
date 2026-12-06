package usecases

// フェデレーション開始経路の割当ゲート (wi-69, invariant AssignmentGatesProtocol)。
//
// protocol row の application_id relation を持つ Application に対し、
// 解決された subject (本人 + 所属グループ) が割当済みかを fail-closed で判定する。
// catalog に属さない protocol record (application_id=NULL) は gating 対象外とする。

import (
	"context"
	"time"

	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/backend/signinpolicy/ports"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
)

// AccessGate はフェデレーション開始時のアプリ割当ゲートに必要な依存を保持する。
type AccessGate struct {
	ApplicationRepo             appports.ApplicationRepository
	ApplicationAssignmentRepo   appports.AssignmentRepository
	GroupMemberships            appports.GroupMemberships
	ApplicationSignInPolicyRepo policyports.SignInPolicyRepository
	DefaultSignInPolicyRepo     policyports.DefaultSignInPolicyRepository
}

// EvaluateApplicationAccess は binding 経由のフェデレーション開始を許可してよいかを判定する。
// Application が見つからない (catalog 外) なら許可する。見つかった場合は active かつ
// subject が割当済みのときだけ、サインインポリシーの評価へ進む。判定不能・未割当・disabled は
// 拒否する (fail-closed)。
func (g *AccessGate) EvaluateApplicationAccess(
	ctx context.Context,
	tenantID string,
	bindingType appdomain.ApplicationProtocolType,
	bindingKey, sub string,
	authn policydomain.SignInAuthentication,
	clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	if g.ApplicationRepo == nil {
		return appdomain.ApplicationAccessDecision{Allowed: true}, nil
	}
	app, err := g.ApplicationRepo.FindByProtocol(ctx, tenantID, bindingType, bindingKey)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	if app == nil {
		return appdomain.ApplicationAccessDecision{Allowed: true}, nil
	}
	return g.evaluate(ctx, tenantID, app, sub, authn, clientIP)
}

// EvaluateAccessToApplication は、経路がアプリを直接指すフェデレーション開始（Entra の Microsoft 365 の
// アプリ）を判定する。アプリが見つからなければ、カタログ外として許可せず拒否する。
func (g *AccessGate) EvaluateAccessToApplication(
	ctx context.Context,
	tenantID, applicationID, sub string,
	authn policydomain.SignInAuthentication,
	clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	if g.ApplicationRepo == nil {
		return appdomain.ApplicationAccessDecision{Reason: "applications are unavailable"}, nil
	}
	app, err := g.ApplicationRepo.FindByID(ctx, tenantID, applicationID)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	if app == nil {
		return appdomain.ApplicationAccessDecision{Reason: "application not found"}, nil
	}
	return g.evaluate(ctx, tenantID, app, sub, authn, clientIP)
}

func (g *AccessGate) evaluate(
	ctx context.Context,
	tenantID string,
	app *appdomain.Application,
	sub string,
	authn policydomain.SignInAuthentication,
	clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	if app.Status != appdomain.ApplicationActive {
		return appdomain.ApplicationAccessDecision{ApplicationID: app.ID, Reason: "application is disabled"}, nil
	}
	if g.ApplicationAssignmentRepo == nil {
		return appdomain.ApplicationAccessDecision{ApplicationID: app.ID, Reason: "application assignments are unavailable"}, nil
	}
	subjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: sub}}
	if g.GroupMemberships != nil {
		groupIDs, err := g.GroupMemberships.GroupIDsOfUser(ctx, tenantID, sub)
		if err != nil {
			return appdomain.ApplicationAccessDecision{}, err
		}
		for _, groupID := range groupIDs {
			subjects = append(subjects, appports.SubjectRef{Type: appdomain.AssignmentSubjectGroup, ID: groupID})
		}
	}
	assignments, err := g.ApplicationAssignmentRepo.ListBySubjects(ctx, tenantID, subjects)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	assigned := false
	for _, a := range assignments {
		if a.ApplicationID == app.ID {
			assigned = true
			break
		}
	}
	if !assigned {
		return appdomain.ApplicationAccessDecision{ApplicationID: app.ID, Reason: "subject not assigned to application"}, nil
	}
	if g.ApplicationSignInPolicyRepo == nil {
		return appdomain.ApplicationAccessDecision{Allowed: true, ApplicationID: app.ID}, nil
	}
	policy, err := g.ApplicationSignInPolicyRepo.Get(ctx, tenantID, app.ID)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	// アプリ個別ポリシーがあればそれを、なければテナントデフォルトを適用する (上書きモデル)。
	var defaultPolicy *policydomain.TenantDefaultSignInPolicy
	if g.DefaultSignInPolicyRepo != nil {
		defaultPolicy, err = g.DefaultSignInPolicyRepo.Get(ctx, tenantID)
		if err != nil {
			return appdomain.ApplicationAccessDecision{}, err
		}
	}
	effective := policydomain.EffectivePolicyForEvaluation(defaultPolicy, policy)
	evaluation := policydomain.EvaluateSignInPolicy(effective, authn, clientIP, time.Now().UTC())
	switch evaluation.Decision {
	case policydomain.PolicyAllow:
		return appdomain.ApplicationAccessDecision{Allowed: true, ApplicationID: app.ID}, nil
	case policydomain.PolicyStepUpRequired:
		return appdomain.ApplicationAccessDecision{
			ApplicationID: app.ID, StepUpRequired: true, Reason: evaluation.Reason,
			TrustedDeviceAllowed: evaluation.TrustedDeviceAllowed, EnrollmentAllowed: evaluation.EnrollmentAllowed,
		}, nil
	default:
		return appdomain.ApplicationAccessDecision{ApplicationID: app.ID, Reason: evaluation.Reason}, nil
	}
}
