package handlers_http

import (
	"context"

	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	wsfedusecases "github.com/ambi/idmagic/backend/wsfederation/internal/usecases"
)

// ApplicationGate は、パッシブサインインの開始を Application の割り当てとサインインポリシーで
// 判定する。判定は Application が所有し、組み立て地点が結ぶ。
type ApplicationGate interface {
	EvaluateApplicationAccess(
		ctx context.Context,
		tenantID string,
		bindingType appdomain.ApplicationProtocolType,
		bindingKey, sub string,
		authn policydomain.SignInAuthentication,
		clientIP string,
	) (appdomain.ApplicationAccessDecision, error)
	// EvaluateAccessToApplication は、Microsoft 365 のアプリのエンドポイントの要求をアプリで判定する。
	EvaluateAccessToApplication(
		ctx context.Context,
		tenantID, applicationID, sub string,
		authn policydomain.SignInAuthentication,
		clientIP string,
	) (appdomain.ApplicationAccessDecision, error)
}

// signInService は Deps の依存から passive sign-in usecase を組み立てる。
func (d Deps) signInService() wsfedusecases.SignInService {
	return wsfedusecases.SignInService{
		RPRepo:         d.WsFedRPRepo,
		UserRepo:       d.UserRepo,
		Gate:           gateAdapter{d.ApplicationGate},
		Emit:           d.Emit,
		AttrSchemaRepo: d.AttrSchemaRepo,
	}
}

// wsTrustService は Deps の依存から WS-Trust の発行の usecase を組み立てる。パッシブサインインと
// 同じアプリケーションの関門を使う。
func (d Deps) wsTrustService() wsfedusecases.WsTrustService {
	return wsfedusecases.WsTrustService{Gate: gateAdapter{d.ApplicationGate}, Emit: d.Emit}
}

// signOutService は Deps の依存から sign-out usecase を組み立てる。
func (d Deps) signOutService() wsfedusecases.SignOutService {
	return wsfedusecases.SignOutService{RPRepo: d.WsFedRPRepo}
}

// gateAdapter は Application の割り当てのゲートを usecase の ApplicationGate へ橋渡しする。
type gateAdapter struct{ ApplicationGate }

func (g gateAdapter) EvaluateApplicationAccess(
	ctx context.Context,
	tenantID string,
	bindingType appdomain.ApplicationProtocolType,
	bindingKey, sub string,
	authn *authdomain.AuthenticationContext,
	clientIP string,
) (wsfedusecases.ApplicationAccessDecision, error) {
	return accessDecision(g.ApplicationGate.EvaluateApplicationAccess(ctx, tenantID, bindingType, bindingKey, sub, authn, clientIP))
}

func (g gateAdapter) EvaluateAccessToApplication(
	ctx context.Context,
	tenantID, applicationID, sub string,
	authn *authdomain.AuthenticationContext,
	clientIP string,
) (wsfedusecases.ApplicationAccessDecision, error) {
	return accessDecision(g.ApplicationGate.EvaluateAccessToApplication(ctx, tenantID, applicationID, sub, authn, clientIP))
}

func accessDecision(dec appdomain.ApplicationAccessDecision, err error) (wsfedusecases.ApplicationAccessDecision, error) {
	// 項目ごとに写す。このモジュールには step-up の遷移先が無く、信頼済みデバイスの判定も
	// 使わないので、共有の判定に項目が増えてもここは follow しない。
	return wsfedusecases.ApplicationAccessDecision{
		Allowed: dec.Allowed, StepUpRequired: dec.StepUpRequired,
		ApplicationID: dec.ApplicationID, Reason: dec.Reason,
	}, err
}
