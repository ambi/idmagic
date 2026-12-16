package usecases

// フェデレーション開始経路の割当ゲート (invariant AssignmentGatesProtocol)。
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

// AllowsContinuedUse は、発行済みのトークンの使用を続けてよいかを判定する (REQ-APPLICATION-022)。
// フェデレーションの開始と同じ binding と割り当ての関門を通すが、使用時には認証の文脈がないので
// サインインポリシーは評価しない。読み取りの失敗は error として返し、許可へ倒さない。
func (g *AccessGate) AllowsContinuedUse(
	ctx context.Context,
	tenantID string,
	bindingType appdomain.ApplicationProtocolType,
	bindingKey, sub string,
) (bool, error) {
	if g.ApplicationRepo == nil {
		return true, nil
	}
	app, err := g.ApplicationRepo.FindByProtocol(ctx, tenantID, bindingType, bindingKey)
	if err != nil || app == nil {
		return err == nil, err
	}
	reason, err := g.assignmentGate(ctx, tenantID, app, sub)
	return err == nil && reason == "", err
}

// ApplicationIDForBinding は binding が属する Application の ID を返す。カタログ外なら空を返す。
// OAuth2 が、クライアントが AI アプリとして許可されたアプリケーションかを確かめるのに使う (REQ-OAUTH2-122)。
func (g *AccessGate) ApplicationIDForBinding(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey string) (string, error) {
	if g.ApplicationRepo == nil {
		return "", nil
	}
	app, err := g.ApplicationRepo.FindByProtocol(ctx, tenantID, bindingType, bindingKey)
	if err != nil || app == nil {
		return "", err
	}
	return app.ID, nil
}

// OIDCApplicationIDs は、ids のうち同じテナントの OIDC のアプリケーションの ID を返す。接続先が AI アプリとして
// 許可できるかを確かめ、削除したアプリケーションを許可の一覧から除くのに使う (REQ-OAUTH2-121)。
func (g *AccessGate) OIDCApplicationIDs(ctx context.Context, tenantID string, ids []string) (map[string]bool, error) {
	found := map[string]bool{}
	if g.ApplicationRepo == nil {
		return found, nil
	}
	for _, id := range ids {
		app, err := g.ApplicationRepo.FindByID(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if app != nil && app.TenantID == tenantID && app.Protocol != nil && app.Protocol.Type == appdomain.ApplicationProtocolOIDC {
			found[id] = true
		}
	}
	return found, nil
}

// EvaluateApplicationAccessWithoutAssignment は、割り当てを確かめずに、アプリケーションが有効かと
// サインインポリシーだけを評価する (REQ-APPLICATION-011)。呼び出し側は、割り当ての代わりの確認
// (AI アプリでは接続先の割当、REQ-OAUTH2-122) を済ませてから呼ぶ。カタログ外の binding は拒否する。
func (g *AccessGate) EvaluateApplicationAccessWithoutAssignment(
	ctx context.Context,
	tenantID string,
	bindingType appdomain.ApplicationProtocolType,
	bindingKey, sub string,
	authn policydomain.SignInAuthentication,
	clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	if g.ApplicationRepo == nil {
		return appdomain.ApplicationAccessDecision{Reason: "applications are unavailable"}, nil
	}
	app, err := g.ApplicationRepo.FindByProtocol(ctx, tenantID, bindingType, bindingKey)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	if app == nil {
		return appdomain.ApplicationAccessDecision{Reason: "application not found"}, nil
	}
	if app.Status != appdomain.ApplicationActive {
		return appdomain.ApplicationAccessDecision{ApplicationID: app.ID, Reason: "application is disabled"}, nil
	}
	return g.evaluatePolicy(ctx, tenantID, app, authn, clientIP)
}

// AllowsContinuedUseWithoutAssignment は、割り当てを確かめずに、発行済みのトークンのアプリケーションが
// 有効かだけを答える。呼び出し側が割り当ての代わりの確認を済ませる。カタログ外の binding は許可しない。
func (g *AccessGate) AllowsContinuedUseWithoutAssignment(
	ctx context.Context,
	tenantID string,
	bindingType appdomain.ApplicationProtocolType,
	bindingKey string,
) (bool, error) {
	if g.ApplicationRepo == nil {
		return false, nil
	}
	app, err := g.ApplicationRepo.FindByProtocol(ctx, tenantID, bindingType, bindingKey)
	if err != nil || app == nil {
		return false, err
	}
	return app.Status == appdomain.ApplicationActive, nil
}

// assignmentGate は、アプリケーションが有効で subject (本人 + 所属グループ) が割り当てを持つかを
// 確かめ、拒否の理由を返す。空文字列は通過を表す。
func (g *AccessGate) assignmentGate(ctx context.Context, tenantID string, app *appdomain.Application, sub string) (string, error) {
	if app.Status != appdomain.ApplicationActive {
		return "application is disabled", nil
	}
	if g.ApplicationAssignmentRepo == nil {
		return "application assignments are unavailable", nil
	}
	subjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: sub}}
	if g.GroupMemberships != nil {
		groupIDs, err := g.GroupMemberships.GroupIDsOfUser(ctx, tenantID, sub)
		if err != nil {
			return "", err
		}
		for _, groupID := range groupIDs {
			subjects = append(subjects, appports.SubjectRef{Type: appdomain.AssignmentSubjectGroup, ID: groupID})
		}
	}
	assignments, err := g.ApplicationAssignmentRepo.ListBySubjects(ctx, tenantID, subjects)
	if err != nil {
		return "", err
	}
	for _, a := range assignments {
		if a.ApplicationID == app.ID {
			return "", nil
		}
	}
	return "subject not assigned to application", nil
}

func (g *AccessGate) evaluate(
	ctx context.Context,
	tenantID string,
	app *appdomain.Application,
	sub string,
	authn policydomain.SignInAuthentication,
	clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	reason, err := g.assignmentGate(ctx, tenantID, app, sub)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	if reason != "" {
		return appdomain.ApplicationAccessDecision{ApplicationID: app.ID, Reason: reason}, nil
	}
	return g.evaluatePolicy(ctx, tenantID, app, authn, clientIP)
}

// evaluatePolicy は、関門を通ったアプリケーションのサインインポリシーを評価する。
func (g *AccessGate) evaluatePolicy(
	ctx context.Context,
	tenantID string,
	app *appdomain.Application,
	authn policydomain.SignInAuthentication,
	clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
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
