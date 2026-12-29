package handlers_http

import (
	"context"
	"errors"
	"strings"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	authorizationusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/usecases"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

const (
	// delegationNotAssigned は、割当の不足による拒否を監査に残す理由である。
	delegationNotAssigned            = "user or agent not assigned to the mcp server"
	delegationNotAssignedDescription = "The user and the agent must both be assigned to the MCP server."
)

// completeAfterAuthn は認証済みセッションから OAuth フローの続きを決める。同意が必要な
// 場合は同意画面への遷移を、不要なら認可コード発行後のリダイレクトを返す。
func (d Deps) completeAfterAuthn(
	c *echo.Context,
	req *oauthdomain.AuthorizationRequest,
	client *oauthdomain.OAuth2Client,
	authn *authdomain.AuthenticationContext,
) (authorizationNext, error) {
	prompt := oauthdomain.PromptTokens{}
	if req.Prompt != nil {
		prompt, _ = oauthdomain.ParsePromptTokens(*req.Prompt)
	}
	if authn.AuthenticationPending {
		return authorizationNext{Path: d.SignIn.PendingPath(c, authn)}, nil
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	if req.State != spec.AuthFlowConsentPending && req.State != spec.AuthFlowConsented {
		if err := d.RequestStore.AttachAuthentication(
			ctx, req.ID, authn.UserID, authn.AuthTime, authn.AMR, authn.ACR, authn.SessionID,
		); err != nil {
			return authorizationNext{}, err
		}
	}
	if req.State == spec.AuthFlowReceived {
		if err := d.RequestStore.UpdateState(ctx, req.ID, spec.AuthFlowAuthenticationPending); err != nil {
			return authorizationNext{}, err
		}
		req.State = spec.AuthFlowAuthenticationPending
	}
	if req.State == spec.AuthFlowAuthenticationPending {
		if err := d.RequestStore.UpdateState(ctx, req.ID, spec.AuthFlowAuthenticated); err != nil {
			return authorizationNext{}, err
		}
		req.State = spec.AuthFlowAuthenticated
	}
	if req.State == spec.AuthFlowConsentPending {
		return authorizationNext{Path: support.TenantRoute(c, "/consent")}, nil
	}
	if req.State == spec.AuthFlowAuthenticated {
		if next, stop, err := d.narrowAuthorizationScopes(ctx, req, authn.UserID); err != nil || stop {
			return next, err
		}
	}
	// first-party クライアント (IdP 自身の管理コンソール / アカウントポータル) は
	// resource owner が IdP 利用者自身であるため consent をスキップする。
	if req.State != spec.AuthFlowConsented && d.ConsentRepo != nil && !client.FirstParty {
		consent, _ := d.ConsentRepo.Find(
			c.Request().Context(), support.RequestTenantID(c), authn.UserID, client.ClientID,
		)
		covered := consent != nil &&
			consent.State == oauthdomain.ConsentGranted &&
			consent.RevokedAt == nil &&
			time.Now().Before(consent.ExpiresAt)
		if covered {
			for scope := range strings.FieldsSeq(req.Scope) {
				if !containsString(consent.Scopes, scope) {
					covered = false
					break
				}
			}
		}
		if prompt.Consent {
			covered = false
		}
		// RFC 9396 — 構造化された authorization_details は粗い scope 同意では代替できない。
		// 明示同意を要求し、過去 scope 同意での自動スキップを許さない (fail-closed)。
		if len(req.AuthorizationDetails) > 0 {
			covered = false
		}
		if !covered {
			if prompt.None {
				return respondNext(authorizationErrorResponse(req, tenantports.Issuer(c.Request().Context(), d.Issuer), "consent_required", "Existing consent is required.")), nil
			}
			if err := d.RequestStore.UpdateState(ctx, req.ID, spec.AuthFlowConsentPending); err != nil {
				return authorizationNext{}, err
			}
			req.State = spec.AuthFlowConsentPending
			return authorizationNext{Path: support.TenantRoute(c, "/consent")}, nil
		}
	}
	return d.issueCode(ctx, c, req, authn, time.Unix(authn.AuthTime, 0))
}

// clientIsFirstParty は client_id が first-party クライアントかを返す。解決不能なら false
// (fail-closed で割当ゲートを適用する)。
func (d Deps) clientIsFirstParty(ctx context.Context, clientID string) bool {
	if d.ClientRepo == nil {
		return false
	}
	client, err := d.ClientRepo.FindByID(ctx, tenantports.TenantID(ctx), clientID)
	return err == nil && client != nil && client.FirstParty
}

// evaluateClientAccess は、Agent に束縛したクライアントなら Agent の状態とサインインポリシーを、それ以外は
// アプリケーションの関門を評価する。Agent の MCP サーバーの割当は、呼び出し側が確かめる。
func (d Deps) evaluateClientAccess(
	ctx context.Context, tenantID string, agent *agentdomain.Agent, clientID string,
	authn *authdomain.AuthenticationContext, clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	if agent != nil {
		return d.Delegation.EvaluateSignIn(ctx, agent, clientID, authn.UserID, authn, clientIP)
	}
	return d.EvaluateApplicationAccess(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID, authn.UserID, authn, clientIP)
}

// recordClientAccessDenied は、認可コードを出さない拒否を監査へ残す (REQ-OAUTH2-122、REQ-APPLICATION-009)。
// Agent もアプリケーションもないクライアントの拒否は、対象を示せないので残さない。
func (d Deps) recordClientAccessDenied(tenantID string, agent *agentdomain.Agent, applicationID, clientID, userID, reason string) {
	if d.Emit == nil {
		return
	}
	now := clock.Now()
	if agent != nil {
		d.Emit(&oauthdomain.AgentDelegationDenied{
			At: now, TenantID: tenantID, AgentID: agent.ID, ClientID: clientID, UserID: userID, Reason: reason,
		})
		return
	}
	if applicationID == "" {
		return
	}
	if reason == "" {
		reason = "subject not assigned to application"
	}
	d.Emit(&appdomain.AppAccessDeniedByPolicy{
		At: now, TenantID: tenantID, ApplicationID: applicationID,
		Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: userID, Reason: reason,
	})
}

// issueCode は割当ゲートを通った利用者に認可コードを発行し、クライアントへの応答を返す。
// 第二要素かパスワードの変更が要るときだけ、トランザクションを続ける IdMagic の画面への遷移を返す。
// prompt=none は画面を出せないので、どちらも login_required で拒否する。
func (d Deps) issueCode(
	ctx context.Context,
	c *echo.Context,
	req *oauthdomain.AuthorizationRequest,
	authn *authdomain.AuthenticationContext,
	authTime time.Time,
) (authorizationNext, error) {
	iss := tenantports.Issuer(ctx, d.Issuer)
	tenantID := tenantports.TenantID(ctx)
	// 割当ゲート: client が Application binding に属する場合、未割当 subject には
	// 認可コードを発行せず access_denied で RP へ返す (fail-closed, AssignmentGatesProtocol)。
	// ただし first-party クライアント (IdP 自身の管理コンソール / アカウントポータル) は
	// resource owner が IdP 利用者自身であり、アプリ割当でログインをゲートしない。
	if !d.clientIsFirstParty(ctx, req.ClientID) {
		resource := ""
		if req.Resource != nil {
			resource = *req.Resource
		}
		// Agent は、アプリケーションの割り当ての代わりに MCP サーバーの割当で判定する (REQ-OAUTH2-122)。
		agent, err := d.Delegation.Agent(ctx, tenantID, req.ClientID)
		if err != nil {
			return authorizationNext{}, err
		}
		if agent != nil {
			refusal, err := d.Delegation.CheckAssignments(ctx, agent, authn.UserID, resource)
			if err != nil {
				return authorizationNext{}, err
			}
			if refusal == "invalid_target" {
				return respondNext(authorizationErrorResponse(req, iss, refusal, "The agent must request the resource of an MCP server.")), nil
			}
			if refusal != "" {
				d.recordClientAccessDenied(tenantID, agent, "", req.ClientID, authn.UserID, delegationNotAssigned)
				return respondNext(authorizationErrorResponse(req, iss, refusal, delegationNotAssignedDescription)), nil
			}
		}
		decision, err := d.evaluateClientAccess(ctx, tenantID, agent, req.ClientID, authn, c.RealIP())
		if err != nil {
			return authorizationNext{}, err
		}
		if decision.StepUpRequired {
			if d.Emit != nil && decision.ApplicationID != "" {
				d.Emit(&appdomain.AppStepUpRequired{
					At: clock.Now(), TenantID: tenantID, ApplicationID: decision.ApplicationID,
					Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: authn.UserID,
				})
			}
			if promptsNone(req) {
				return respondNext(authorizationErrorResponse(req, iss, "login_required", "The existing session does not satisfy the authentication requirements.")), nil
			}
			if len(d.SignIn.SecondFactorMethods(c, authn.UserID)) > 0 {
				pending, err := d.SignIn.RequireSecondFactor(ctx, c, authn.SessionID)
				if err != nil {
					return authorizationNext{}, err
				}
				if pending == nil {
					return respondNext(authorizationErrorResponse(req, iss, "login_required", "The existing session does not satisfy the authentication requirements.")), nil
				}
				return authorizationNext{Path: support.TenantRoute(c, "/totp")}, nil //nolint:contextcheck // Redirect URL is derived from the Echo request.
			}
			return respondNext(authorizationErrorResponse(req, iss, "access_denied", "The application's sign-in policy requirements were not met.")), nil
		}
		if decision.PasswordChangeRequired && !promptsNone(req) {
			held, err := d.SignIn.RequirePasswordChange(ctx, authn)
			if err != nil {
				return authorizationNext{}, err
			}
			if held {
				return authorizationNext{Path: d.SignIn.PendingPath(c, authn)}, nil
			}
		}
		if !decision.Allowed {
			d.recordClientAccessDenied(tenantID, agent, decision.ApplicationID, req.ClientID, authn.UserID, decision.Reason)
			if decision.PasswordChangeRequired && promptsNone(req) {
				return respondNext(authorizationErrorResponse(req, iss, "login_required", "The existing session does not satisfy the authentication requirements.")), nil
			}
			return respondNext(authorizationErrorResponse(req, iss, "access_denied", "The user is not allowed to access this application.")), nil
		}
	}
	out, err := authorizationusecases.CompleteLogin(ctx, authorizationusecases.CompleteLoginDeps{
		RequestStore: d.RequestStore,
		CodeStore:    d.CodeStore,
	}, authorizationusecases.CompleteLoginInput{
		RequestID: req.ID,
		Sub:       authn.UserID,
		AuthTime:  authTime,
		AMR:       authn.AMR,
		ACR:       authn.ACR,
		Sid:       authn.SessionID,
	})
	if err != nil {
		if oauthErr, ok := errors.AsType[*authorizationusecases.OAuthError](err); ok {
			return respondNext(authorizationErrorResponse(req, iss, oauthErr.Code, oauthErr.Description)), nil
		}
		return authorizationNext{}, err
	}
	if d.Emit != nil {
		d.Emit(&oauthdomain.AuthorizationCodeIssued{
			At: clock.Now(), TenantID: tenantID, ClientID: req.ClientID, UserID: authn.UserID,
			Scopes: out.Code.Scopes, CodeChallengeMethod: req.CodeChallengeMethod,
		})
	}
	return respondNext(authorizationCodeResponse(out.Request, iss, out.Code.Code)), nil
}

// narrowAuthorizationScopes は、接続先を指す認可の要求のスコープを、認証した利用者と要求したクライアントの
// Agent の現在の割当に絞って要求に保存する (REQ-OAUTH2-124)。同意の画面と認可コードは絞った範囲を使う。
// Agent にもアプリケーションにも結び付かないクライアントには access_denied を返す (REQ-OAUTH2-147)。
// 何も残らなければ、割当のない Agent の代理には access_denied を (REQ-OAUTH2-122)、ほかには invalid_scope を
// 返す。stop が true のときは、返した遷移で認可を終える。
func (d Deps) narrowAuthorizationScopes(ctx context.Context, req *oauthdomain.AuthorizationRequest, userID string) (authorizationNext, bool, error) {
	if req.Resource == nil {
		return authorizationNext{}, false, nil
	}
	iss := tenantports.Issuer(ctx, d.Issuer)
	agent, err := d.Delegation.Agent(ctx, req.TenantID, req.ClientID)
	if err != nil {
		return authorizationNext{}, false, err
	}
	var requestingAgentID string
	if agent != nil {
		requestingAgentID = agent.ID
	}
	narrower := d.scopeNarrower(requestingAgentID)
	requested := strings.Fields(req.Scope)
	narrowed, err := narrower.Narrow(ctx, []string{*req.Resource}, oauthusecases.ScopePrincipal{Sub: userID, ClientID: req.ClientID}, requested)
	if errors.Is(err, oauthusecases.ErrAssignmentsUnavailable) {
		return respondNext(authorizationErrorResponse(req, iss, "temporarily_unavailable", "The assignments of the resource are unavailable.")), true, nil
	}
	if errors.Is(err, oauthusecases.ErrClientNotBound) {
		if d.Emit != nil {
			d.Emit(&oauthdomain.ResourceAudienceRejected{
				At: clock.Now(), TenantID: req.TenantID, ClientID: req.ClientID, Reason: oauthusecases.ClientNotBoundReason,
			})
		}
		return respondNext(authorizationErrorResponse(req, iss, "access_denied", "The client is not allowed to access the resource.")), true, nil
	}
	if errors.Is(err, oauthusecases.ErrNotAssigned) {
		if agent != nil {
			refusal, err := d.Delegation.CheckAssignments(ctx, agent, userID, *req.Resource)
			if err != nil {
				return authorizationNext{}, false, err
			}
			if refusal != "" {
				d.recordClientAccessDenied(req.TenantID, agent, "", req.ClientID, userID, delegationNotAssigned)
				return respondNext(authorizationErrorResponse(req, iss, refusal, delegationNotAssignedDescription)), true, nil
			}
		}
		return respondNext(authorizationErrorResponse(req, iss, "invalid_scope", "The user is assigned none of the requested scopes of the resource.")), true, nil
	}
	if err != nil {
		return authorizationNext{}, false, err
	}
	if len(narrowed) == len(requested) {
		return authorizationNext{}, false, nil
	}
	req.Scope = strings.Join(narrowed, " ")
	if err := d.RequestStore.ReplaceScope(ctx, req.ID, req.Scope); err != nil {
		return authorizationNext{}, false, err
	}
	return authorizationNext{}, false, nil
}

// promptsNone は、認可要求が画面を出さないことを求めているかを返す。
func promptsNone(req *oauthdomain.AuthorizationRequest) bool {
	if req.Prompt == nil {
		return false
	}
	prompt, _ := oauthdomain.ParsePromptTokens(*req.Prompt)
	return prompt.None
}
