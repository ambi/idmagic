package handlers_http

import (
	"fmt"
	"net/http"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// errUnknownClient は、認可要求のクライアントが見つからず 400 を書き終えたことを表す。
var errUnknownClient = fmt.Errorf("%w: the client of the authorization request does not exist", support.ErrResponseWritten)

// SignInContinuation は、Authentication の対話のログインが認証を終えたあとに、Cookie の
// 認可要求を続ける。組み立て地点が Authentication へ渡す。
type SignInContinuation struct{ d Deps }

// NewSignInContinuation は d の保存先と判定で認可要求を続ける SignInContinuation を返す。
func NewSignInContinuation(d Deps) SignInContinuation { return SignInContinuation{d: d} }

var _ signinports.PendingAuthorizations = SignInContinuation{}

// Find はリクエストの Cookie が指す、まだ認証されていない認可要求を返す。
func (s SignInContinuation) Find(c *echo.Context) (signinports.Authorization, error) {
	req, err := s.d.transactionRequest(c)
	if err != nil {
		return nil, err
	}
	return &pendingAuthorization{d: s.d, req: req}, nil
}

// pendingAuthorization は一つの認可要求の続きである。Requirement で解決したクライアントと束縛した Agent を、
// 同じ要求の EnrollmentPolicy と ContinueAfterPassword でも使う。
type pendingAuthorization struct {
	d      Deps
	req    *oauthdomain.AuthorizationRequest
	client *oauthdomain.OAuth2Client
	agent  *agentdomain.Agent
}

func (p *pendingAuthorization) ClientID() string { return p.req.ClientID }

func (p *pendingAuthorization) Requirement(
	c *echo.Context, authn *authdomain.AuthenticationContext,
) (signinports.SignInRequirement, error) {
	client, err := p.d.ClientRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), p.req.ClientID)
	if err != nil || client == nil {
		if writeErr := support.WriteProblem(c, http.StatusBadRequest, "invalid_transaction", "The client does not exist."); writeErr != nil {
			return signinports.SignInRequirement{}, writeErr
		}
		return signinports.SignInRequirement{}, errUnknownClient
	}
	p.client = client
	assurance := p.req.RequestedAssurance()
	requested := signinports.RequestedAssurance{MFA: assurance.MFA, Reauthentication: assurance.Reauthentication}
	if client.FirstParty {
		return signinports.SignInRequirement{TenantDefault: true, Requested: requested}, nil
	}
	// Agent の MCP サーバーの割当は認可コードの発行の前に確かめるので、ここではサインインの要件だけを決める (REQ-OAUTH2-122)。
	ctx, tenantID := c.Request().Context(), support.RequestTenantID(c)
	p.agent, err = p.d.Delegation.Agent(ctx, tenantID, p.req.ClientID)
	if err != nil {
		return signinports.SignInRequirement{}, err
	}
	decision, err := p.d.evaluateClientAccess(ctx, tenantID, p.agent, p.req.ClientID, authn, c.RealIP())
	if err != nil {
		return signinports.SignInRequirement{}, err
	}
	// 認可コードを出さない拒否は、既存のセッションで続ける経路 (issueCode) と同じく記録する
	// (REQ-APPLICATION-009)。ステップアップとパスワードの変更は、その後に同じ判定をやり直すので、ここでは記録しない。
	if !decision.Allowed && !decision.StepUpRequired && !decision.PasswordChangeRequired {
		p.d.recordClientAccessDenied(tenantID, p.agent, decision.ApplicationID, p.req.ClientID, authn.UserID, decision.Reason)
	}
	return signinports.SignInRequirement{
		Allowed: decision.Allowed, StepUpRequired: decision.StepUpRequired,
		TrustedDeviceAllowed: decision.TrustedDeviceAllowed, EnrollmentAllowed: decision.EnrollmentAllowed,
		PasswordChangeRequired: decision.PasswordChangeRequired,
		ApplicationID:          decision.ApplicationID,
		Requested:              requested,
	}, nil
}

func (p *pendingAuthorization) EnrollmentPolicy(c *echo.Context, applicationID string) (*policydomain.MfaEnrollmentPolicy, error) {
	if p.agent != nil {
		rules, err := p.d.Delegation.EffectiveSignInRules(c.Request().Context(), p.agent)
		return policydomain.MfaEnrollmentPolicyFromRules(rules), err
	}
	return p.d.applicationMfaEnrollmentPolicy(c, applicationID)
}

func (p *pendingAuthorization) DeniedRedirect(c *echo.Context, code, description string) (string, error) {
	return p.d.browserRedirectTarget(c, p.req.ID, authorizationErrorResponse(p.req, support.RequestIssuer(c, p.d.Issuer), code, description))
}

func (p *pendingAuthorization) ContinueAfterPassword(c *echo.Context, authn *authdomain.AuthenticationContext) error {
	return p.continueAuthorization(c, p.client, authn)
}

func (p *pendingAuthorization) ContinueAfterSecondFactor(c *echo.Context, completed *authdomain.AuthenticationContext) error {
	client, err := p.d.ClientRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), p.req.ClientID)
	if err != nil || client == nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_transaction", "The client does not exist.")
	}
	return p.continueAuthorization(c, client, completed)
}

func (p *pendingAuthorization) continueAuthorization(c *echo.Context, client *oauthdomain.OAuth2Client, authn *authdomain.AuthenticationContext) error {
	next, err := p.d.completeAfterAuthn(c, p.req, client, authn)
	if err != nil {
		return err
	}
	return p.d.writeAuthorizationNext(c, p.req.ID, next)
}

// applicationMfaEnrollmentPolicy は、アプリケーションの実効のサインインポリシーから、第二要素を
// 持たない利用者に MFA の登録を始めさせるかの方針を返す。
func (d Deps) applicationMfaEnrollmentPolicy(c *echo.Context, applicationID string) (*policydomain.MfaEnrollmentPolicy, error) {
	if d.ApplicationGate == nil {
		return &policydomain.MfaEnrollmentPolicy{}, nil
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	var appPolicy *policydomain.AppSignInPolicy
	var defaultPolicy *policydomain.TenantDefaultSignInPolicy
	var err error
	if d.ApplicationSignInPolicyRepo != nil {
		appPolicy, err = d.ApplicationSignInPolicyRepo.Get(ctx, tenantID, applicationID)
		if err != nil {
			return nil, err
		}
	}
	if d.DefaultSignInPolicyRepo != nil {
		defaultPolicy, err = d.DefaultSignInPolicyRepo.Get(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	}
	return policydomain.MfaEnrollmentPolicyFromRules(policydomain.EffectiveSignInRules(defaultPolicy, appPolicy)), nil
}
