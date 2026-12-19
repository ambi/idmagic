package handlers_http

import (
	"context"
	"errors"
	"strings"
	"time"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	authorizationusecases "github.com/ambi/idmagic/backend/oauth2/internal/authorization/usecases"
	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/labstack/echo/v5"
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

// evaluateClientAccess は、AI アプリなら割り当てを確かめずに、それ以外は割り当てを含めて、クライアントの
// アプリケーションの関門を評価する。AI アプリの接続先の割当は、呼び出し側が先に確かめる。
func (d Deps) evaluateClientAccess(
	ctx context.Context, tenantID string, ai oauthusecases.AIAccess, clientID string,
	authn *authdomain.AuthenticationContext, clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	if ai.AI() {
		return d.AIApplications.Gate.EvaluateApplicationAccessWithoutAssignment(
			ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID, authn.UserID, authn, clientIP,
		)
	}
	return d.EvaluateApplicationAccess(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID, authn.UserID, authn, clientIP)
}

// issueCode は割当ゲートを通った利用者に認可コードを発行し、クライアントへの応答を返す。
// 第二要素が要るときだけ、IdMagic の画面への遷移を返す。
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
		// AI アプリは、割り当ての代わりに接続先の割当で判定し、満たせば状態とポリシーだけを評価する (REQ-OAUTH2-122)。
		ai, err := d.AIApplications.Check(ctx, tenantID, req.ClientID, authn.UserID, resource)
		if err != nil {
			return authorizationNext{}, err
		}
		if ai.Error == "invalid_target" {
			return respondNext(authorizationErrorResponse(req, iss, "invalid_target", "The AI application must request a resource.")), nil
		}
		if ai.Error != "" {
			if d.Emit != nil {
				d.Emit(&appdomain.AppAccessDeniedByPolicy{
					At: time.Now().UTC(), TenantID: tenantID, ApplicationID: ai.Application,
					Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: authn.UserID, Reason: "subject not assigned to the connection",
				})
			}
			return respondNext(authorizationErrorResponse(req, iss, "access_denied", "The user is not allowed to use this connection from the AI application.")), nil
		}
		decision, err := d.evaluateClientAccess(ctx, tenantID, ai, req.ClientID, authn, c.RealIP())
		if err != nil {
			return authorizationNext{}, err
		}
		if decision.StepUpRequired {
			if d.Emit != nil {
				d.Emit(&appdomain.AppStepUpRequired{
					At: time.Now().UTC(), TenantID: tenantID, ApplicationID: decision.ApplicationID,
					Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: authn.UserID,
				})
			}
			if len(d.SignIn.SecondFactorMethods(c, authn.UserID)) > 0 {
				pending, err := d.SignIn.RequireSecondFactor(ctx, c, authn.SessionID)
				if err != nil {
					return authorizationNext{}, err
				}
				if pending == nil {
					return respondNext(authorizationErrorResponse(req, iss, "login_required", "The existing session does not satisfy the authentication requirements.")), nil
				}
				return authorizationNext{RedirectTo: support.TenantRoute(c, "/totp")}, nil //nolint:contextcheck // Redirect URL is derived from the Echo request.
			}
			return respondNext(authorizationErrorResponse(req, iss, "access_denied", "The application's sign-in policy requirements were not met.")), nil
		}
		if !decision.Allowed {
			reason := decision.Reason
			if reason == "" {
				reason = "subject not assigned to application"
			}
			if d.Emit != nil && decision.ApplicationID != "" {
				d.Emit(&appdomain.AppAccessDeniedByPolicy{
					At: time.Now().UTC(), TenantID: tenantID, ApplicationID: decision.ApplicationID,
					Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: authn.UserID, Reason: reason,
				})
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
			At: time.Now().UTC(), TenantID: tenantID, ClientID: req.ClientID, UserID: authn.UserID,
			Scopes: out.Code.Scopes, CodeChallengeMethod: req.CodeChallengeMethod,
		})
	}
	return respondNext(authorizationCodeResponse(out.Request, iss, out.Code.Code)), nil
}

// narrowAuthorizationScopes は、接続先を指す認可の要求の段階のスコープを、認証した利用者と要求したクライアントの
// Agent の現在の割当に絞って要求に保存する (REQ-OAUTH2-124)。同意の画面と認可コードは絞った範囲を使う。
// 何も残らなければ、割当のない AI アプリの利用者には access_denied を (REQ-OAUTH2-122)、ほかには invalid_scope を
// 返す。stop が true のときは、返した遷移で認可を終える。
func (d Deps) narrowAuthorizationScopes(ctx context.Context, req *oauthdomain.AuthorizationRequest, userID string) (authorizationNext, bool, error) {
	if req.Resource == nil {
		return authorizationNext{}, false, nil
	}
	iss := tenantports.Issuer(ctx, d.Issuer)
	var requestingAgentID string
	if d.AgentRepo != nil {
		agent, err := d.AgentRepo.FindByClientID(ctx, req.TenantID, req.ClientID)
		if err != nil {
			return authorizationNext{}, false, err
		}
		if agent != nil {
			requestingAgentID = agent.ID
		}
	}
	narrower := oauthusecases.TierScopeNarrower{Servers: d.McpResourceServerRepo, Relations: d.RelationChecker, RequestingAgentID: requestingAgentID}
	requested := strings.Fields(req.Scope)
	narrowed, err := narrower.Narrow(ctx, []string{*req.Resource}, oauthusecases.TierPrincipal{Sub: userID, ClientID: req.ClientID}, requested)
	if errors.Is(err, oauthusecases.ErrTierScopesUnavailable) {
		return respondNext(authorizationErrorResponse(req, iss, "temporarily_unavailable", "The assignments of the resource are unavailable.")), true, nil
	}
	if err != nil {
		return authorizationNext{}, false, err
	}
	if !oauthusecases.GrantsResourceAccess(narrowed) {
		ai, err := d.AIApplications.Check(ctx, req.TenantID, req.ClientID, userID, *req.Resource)
		if err != nil {
			return authorizationNext{}, false, err
		}
		if ai.Error != "" {
			return respondNext(authorizationErrorResponse(req, iss, "access_denied", "The user is not allowed to use this connection from the AI application.")), true, nil
		}
		return respondNext(authorizationErrorResponse(req, iss, "invalid_scope", "The user is assigned none of the requested scopes of the resource.")), true, nil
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
