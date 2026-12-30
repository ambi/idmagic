// Device Authorization Grant (RFC 8628) のユースケース群:
// /device_authorization (RequestDeviceAuthorization), verify_user_code, exchange_device_code.
package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	deviceports "github.com/ambi/idmagic/idmagic/oauth2/internal/device/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// =====================================================================
// /device_authorization
// =====================================================================

type DeviceAuthorizationInput struct {
	ClientID string
	Scope    string
}

type DeviceAuthorizationResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type DeviceAuthorizationDeps struct {
	ClientRepo       oauthports.OAuth2ClientRepository
	DeviceCodeStore  oauthports.DeviceCodeStore
	BaseVerification string // e.g., "https://idp/device"
	// McpResourceServerRepo は、クライアントの登録の外で要求されたスコープを接続先の登録と照合する (REQ-OAUTH2-124)。
	McpResourceServerRepo oauthports.McpResourceServerRepository
	Emit                  func(spec.DomainEvent)
}

func RequestDeviceAuthorization(ctx context.Context, deps DeviceAuthorizationDeps, in DeviceAuthorizationInput, now time.Time) (*DeviceAuthorizationResponse, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NewOAuthError("invalid_client", "unknown client_id")
	}
	if !spec.GrantAllowsClientType(spec.GrantDeviceCode, client.ClientType) ||
		!containsGrant(client.GrantTypes, spec.GrantDeviceCode) {
		return nil, NewOAuthError("unauthorized_client", "device_code grant not allowed")
	}

	deviceCode, err := oauthdomain.GenerateDeviceCode(entropy.Crypto())
	if err != nil {
		return nil, err
	}
	userCode, err := oauthdomain.GenerateUserCode(entropy.Crypto())
	if err != nil {
		return nil, err
	}
	scopes := strings.Fields(in.Scope)
	if len(scopes) == 0 {
		scopes = []string{"openid"}
	}
	// 宛先はトークンの要求の resource で決まるので、ここではどれかの接続先のスコープであることだけを確かめる。
	requestable, err := RequestableScopes(ctx, deps.McpResourceServerRepo, client, scopes)
	if err != nil {
		return nil, err
	}
	if !requestable {
		return nil, NewOAuthError("invalid_scope", "contains undeclared scope")
	}
	rec := &oauthdomain.DeviceAuthorization{
		TenantID:        tenantID,
		DeviceCodeHash:  oauthdomain.HashDeviceCode(deviceCode),
		UserCode:        oauthdomain.NormalizeUserCode(userCode),
		ClientID:        client.ClientID,
		Scopes:          scopes,
		State:           spec.DeviceFlowIssued,
		IntervalSeconds: 5,
		IssuedAt:        now,
		ExpiresAt:       now.Add(oauthdomain.DeviceCodeTTL),
	}
	if err := rec.Validate(); err != nil {
		return nil, err
	}
	if err := deps.DeviceCodeStore.Create(ctx, rec); err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.DeviceAuthorizationRequested{At: now, TenantID: tenantID, ClientID: client.ClientID, Scopes: scopes})
	return &DeviceAuthorizationResponse{
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURI:         deps.BaseVerification,
		VerificationURIComplete: deps.BaseVerification + "?user_code=" + userCode,
		ExpiresIn:               int(oauthdomain.DeviceCodeTTL.Seconds()),
		Interval:                5,
	}, nil
}

// =====================================================================
// /device (verify user code + approve/deny)
// =====================================================================

type VerifyUserCodeDeps struct {
	DeviceCodeStore oauthports.DeviceCodeStore
	Emit            func(spec.DomainEvent)
	// Delegation は、Agent に束縛したクライアントの承認を、Agent の状態とサインインポリシーで判定する。割当は
	// デバイスコードの交換で、要求の resource について確かめる (REQ-OAUTH2-122)。
	Delegation AgentDelegation
}

type ApproveUserCodeInput struct {
	UserCode string
	Authn    *authdomain.AuthenticationContext
	ClientIP string
}

func ApproveUserCode(ctx context.Context, deps VerifyUserCodeDeps, gate deviceports.ApplicationGate, in ApproveUserCodeInput, now time.Time) (appdomain.ApplicationAccessDecision, error) {
	refused := appdomain.ApplicationAccessDecision{}
	if gate == nil || in.Authn == nil || in.Authn.UserID == "" {
		return refused, NewOAuthError("access_denied", "application access evaluation requires an authenticated user and a gate")
	}
	if now.IsZero() {
		now = clock.Now()
	}
	rec, err := deps.DeviceCodeStore.FindByUserCode(ctx, oauthdomain.NormalizeUserCode(in.UserCode))
	if err != nil {
		return refused, err
	}
	if rec == nil || rec.TenantID != tenantports.TenantID(ctx) {
		return refused, NewOAuthError("invalid_request", "unknown user_code")
	}
	if oauthdomain.IsDeviceExpired(rec, now) {
		return refused, NewOAuthError("expired_token", "user_code expired")
	}
	// 遷移と関門の両方が成立するまで、保存したコードと本人を結び付けない。
	if _, err := decideUserCode(rec.State, spec.DeviceEventApprove); err != nil {
		return refused, err
	}
	agent, err := deps.Delegation.Agent(ctx, rec.TenantID, rec.ClientID)
	if err != nil {
		return refused, err
	}
	var decision appdomain.ApplicationAccessDecision
	if agent != nil {
		decision, err = deps.Delegation.EvaluateSignIn(ctx, agent, rec.ClientID, in.Authn.UserID, in.Authn, in.ClientIP)
	} else {
		decision, err = gate.EvaluateApplicationAccess(ctx, rec.TenantID, appdomain.ApplicationProtocolOIDC,
			rec.ClientID, in.Authn.UserID, in.Authn, in.ClientIP)
	}
	if err != nil {
		return refused, err
	}
	if !decision.Allowed || decision.StepUpRequired {
		if agent != nil {
			emit(deps.Emit, &oauthdomain.AgentDelegationDenied{
				At: now, TenantID: rec.TenantID, AgentID: agent.ID, ClientID: rec.ClientID, UserID: in.Authn.UserID, Reason: decision.Reason,
			})
		}
		if deps.Emit != nil && decision.ApplicationID != "" {
			if decision.StepUpRequired {
				deps.Emit(&appdomain.AppStepUpRequired{
					At: now, TenantID: rec.TenantID, ApplicationID: decision.ApplicationID,
					Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: in.Authn.UserID,
				})
			}
			deps.Emit(&appdomain.AppAccessDeniedByPolicy{
				At: now, TenantID: rec.TenantID, ApplicationID: decision.ApplicationID,
				Protocol: string(appdomain.ApplicationProtocolOIDC), Subject: in.Authn.UserID, Reason: decision.Reason,
			})
		}
		return decision, nil
	}
	// 関門の評価の間に確定した拒否やポーリングを保つため、遷移は最新の記録から計算し直す。
	authTime := now.Unix()
	sub := in.Authn.UserID
	rec, err = deps.DeviceCodeStore.Update(ctx, rec.DeviceCodeHash, func(latest *oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error) {
		approved, err := decideUserCode(latest.State, spec.DeviceEventApprove)
		if err != nil {
			return nil, err
		}
		latest.State = approved
		latest.UserID, latest.AuthTime = &sub, &authTime
		return latest, nil
	})
	if err != nil {
		return refused, err
	}
	if rec == nil {
		return refused, NewOAuthError("invalid_request", "unknown user_code")
	}
	emit(deps.Emit, &oauthdomain.DeviceAuthorizationApproved{At: now, TenantID: rec.TenantID, ClientID: rec.ClientID, UserID: sub})
	return decision, nil
}

func DenyUserCode(ctx context.Context, deps VerifyUserCodeDeps, userCode, sub string, now time.Time) error {
	if now.IsZero() {
		now = clock.Now()
	}
	rec, err := deps.DeviceCodeStore.FindByUserCode(ctx, oauthdomain.NormalizeUserCode(userCode))
	if err != nil {
		return err
	}
	if rec == nil {
		return NewOAuthError("invalid_request", "unknown user_code")
	}
	if rec.TenantID != tenantports.TenantID(ctx) {
		return NewOAuthError("invalid_request", "unknown user_code")
	}
	if oauthdomain.IsDeviceExpired(rec, now) {
		return NewOAuthError("expired_token", "user_code expired")
	}
	rec, err = deps.DeviceCodeStore.Update(ctx, rec.DeviceCodeHash, func(latest *oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error) {
		denied, err := decideUserCode(latest.State, spec.DeviceEventDeny)
		if err != nil {
			return nil, err
		}
		latest.State = denied
		return latest, nil
	})
	if err != nil {
		return err
	}
	if rec == nil {
		return NewOAuthError("invalid_request", "unknown user_code")
	}
	emit(deps.Emit, &oauthdomain.DeviceAuthorizationDenied{At: now, TenantID: rec.TenantID, ClientID: rec.ClientID, UserID: sub})
	return nil
}

// decideUserCode は、利用者の承認か拒否による遷移先を返す。Issued の記録は、同じ要求の中でユーザーコードの入力を経て遷移する。
func decideUserCode(state spec.DeviceCodeFlowState, event spec.DeviceCodeFlowEvent) (spec.DeviceCodeFlowState, error) {
	if state == spec.DeviceFlowIssued {
		entered, err := spec.TransitionDeviceCodeFlow(state, spec.DeviceEventEnterUserCode)
		if err != nil {
			return "", err
		}
		state = entered
	}
	next, err := spec.TransitionDeviceCodeFlow(state, event)
	if err != nil {
		return "", NewOAuthError("invalid_request", err.Error())
	}
	return next, nil
}

func isAwaitingApproval(state spec.DeviceCodeFlowState) bool {
	return state == spec.DeviceFlowIssued || state == spec.DeviceFlowUserCodeEntered
}

// recordPoll は、承認を待つ記録にポーリングの時刻を書き、間隔より短ければ間隔を延ばして slow_down、そうでなければ
// authorization_pending を返す。承認を待たない記録は変えずに nil を返す。
func recordPoll(rec *oauthdomain.DeviceAuthorization, now time.Time) error {
	if !isAwaitingApproval(rec.State) {
		return nil
	}
	tooSoon := rec.LastPolledAt != nil && now.Sub(*rec.LastPolledAt) < time.Duration(rec.IntervalSeconds)*time.Second
	polled := now
	rec.LastPolledAt = &polled
	if tooSoon {
		rec.IntervalSeconds += spec.DefaultDeviceCodePolling().SlowDownIncrementSeconds
		return NewOAuthError("slow_down", "polling interval is too short")
	}
	return NewOAuthError("authorization_pending", "authorization pending")
}

// =====================================================================
// /token (device_code grant)
// =====================================================================

type ExchangeDeviceCodeInput struct {
	ClientID     string
	DeviceCode   string
	ProofJKT     string
	ProofX5TS256 string
	// Resource は RFC 8707 resource indicator。form の resource は
	// 複数指定され得るため slice で受ける (単一値以外は invalid_target)。
	Resource []string
}

type ExchangeDeviceCodeResult struct {
	AccessToken  string
	RefreshToken string
	IDToken      string
	TokenType    string
	ExpiresIn    int
	Scope        string
}

type ExchangeDeviceCodeDeps struct {
	ClientRepo            oauthports.OAuth2ClientRepository
	UserRepo              userports.UserRepository
	DeviceCodeStore       oauthports.DeviceCodeStore
	RefreshStore          oauthports.RefreshTokenStore
	TokenIssuer           oauthports.TokenIssuer
	McpResourceServerRepo oauthports.McpResourceServerRepository
	Emit                  func(spec.DomainEvent)
	// Delegation は、Agent に束縛したクライアントのトークンを、要求の resource の MCP サーバーの割当で判定する (REQ-OAUTH2-122)。
	Delegation AgentDelegation
	// Narrower は接続先のスコープを利用者と要求したクライアントの Agent の割当に絞る (REQ-OAUTH2-124)。
	Narrower ScopeNarrower
	// ResolveAttributeDefs は ID Token の属性 claim 生成用。nil 可。
	ResolveAttributeDefs func(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error)
}

func ExchangeDeviceCode(ctx context.Context, deps ExchangeDeviceCodeDeps, in ExchangeDeviceCodeInput, now time.Time) (*ExchangeDeviceCodeResult, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	hash := oauthdomain.HashDeviceCode(in.DeviceCode)
	rec, err := deps.DeviceCodeStore.FindByDeviceCodeHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, NewOAuthError("invalid_grant", "unknown device_code")
	}
	tenantID := tenantports.TenantID(ctx)
	if rec.TenantID != tenantID {
		return nil, NewOAuthError("invalid_grant", "unknown device_code")
	}
	if rec.ClientID != in.ClientID {
		return nil, NewOAuthError("invalid_grant", "device_code is not bound to the client")
	}
	if oauthdomain.IsDeviceExpired(rec, now) {
		return nil, NewOAuthError("expired_token", "The device_code has expired.")
	}
	if isAwaitingApproval(rec.State) {
		// 読み出しの後に確定した承認、拒否、別のポーリングを書き戻さないよう、判定は最新の記録で行い、
		// 承認を待たなくなっていればその状態に従って応答する。
		var polled error
		rec, err = deps.DeviceCodeStore.Update(ctx, hash, func(latest *oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error) {
			polled = recordPoll(latest, now)
			return latest, nil
		})
		if err != nil {
			return nil, err
		}
		if rec == nil {
			return nil, NewOAuthError("invalid_grant", "unknown device_code")
		}
		if polled != nil {
			return nil, polled
		}
	}
	switch rec.State {
	case spec.DeviceFlowDenied:
		return nil, NewOAuthError("access_denied", "user denied")
	case spec.DeviceFlowExchanged:
		return nil, NewOAuthError("invalid_grant", "device_code has already been exchanged")
	}
	if rec.State != spec.DeviceFlowApproved {
		return nil, NewOAuthError("invalid_grant", "invalid device_code state: "+string(rec.State))
	}
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil || rec.UserID == nil {
		return nil, NewOAuthError("server_error", "client or sub missing")
	}
	user, err := deps.UserRepo.FindBySub(ctx, *rec.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, NewOAuthError("invalid_grant", "user is unavailable")
	}
	if user.TenantID != tenantID {
		return nil, NewOAuthError("invalid_grant", "unknown device_code")
	}
	if !user.IsActive() {
		return nil, NewOAuthError("invalid_grant", "user is disabled")
	}
	scopes, issueRefresh := oauthdomain.ExchangeScopes(client.GrantTypes, rec.Scopes)

	var sc *oauthdomain.SenderConstraint
	if in.ProofJKT != "" {
		sc = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: in.ProofJKT}
	} else if in.ProofX5TS256 != "" {
		sc = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: in.ProofX5TS256}
	}

	// RFC 8707 resource indicator — 指定時は登録済み Active な
	// McpResourceServer に audience を限定する。未指定時は従来どおり client_id。
	mcpResourceServer, err := ResolveResourceIndicator(ctx, deps.McpResourceServerRepo, tenantID, in.Resource, rec.Scopes)
	if err != nil {
		return nil, err
	}
	var resource *string
	var audiences []string
	requested := ""
	if mcpResourceServer != nil {
		resource = &mcpResourceServer.Resource
		audiences = []string{mcpResourceServer.Resource}
		requested = mcpResourceServer.Resource
	}
	agent, err := deps.Delegation.Agent(ctx, tenantID, client.ClientID)
	if err != nil {
		return nil, err
	}
	if agent != nil {
		refusal, err := deps.Delegation.CheckAssignments(ctx, agent, user.ID, requested)
		if err != nil {
			return nil, err
		}
		if refusal != "" {
			return nil, NewOAuthError(refusal, "The agent must request an MCP server that both the user and the agent are assigned to.")
		}
	}

	if ExceedsClientScopes(client, mcpResourceServer != nil, scopes) {
		return nil, NewOAuthError("invalid_scope", "scopes of a resource require the resource parameter")
	}
	accessConstraint, bindingErr := ResourceAccessTokenConstraint(mcpResourceServer, client, sc)
	if bindingErr != nil {
		return nil, bindingErr
	}
	input := oauthports.AccessTokenInput{
		Client: client, Sub: user.ID, Scopes: scopes, SenderConstraint: accessConstraint, AuthTime: *rec.AuthTime,
		Audiences:          audiences,
		MaxLifetimeSeconds: mcpResourceServer.TokenLifetimeSeconds(),
	}
	if err := deps.Narrower.NarrowIssuance(ctx, &input, "invalid_scope"); err != nil {
		if oe, ok := errors.AsType[*OAuthError](err); ok && oe.Code == "invalid_target" {
			emit(deps.Emit, &oauthdomain.ResourceAudienceRejected{At: now, TenantID: tenantID, ClientID: client.ClientID, Reason: oauthusecases.ClientNotBoundReason})
		}
		return nil, err
	}
	scopes = input.Scopes
	exchanged, err := deps.DeviceCodeStore.Exchange(ctx, hash)
	if err != nil {
		return nil, err
	}
	if exchanged == nil {
		return nil, NewOAuthError("invalid_grant", "device_code has been exchanged by a concurrent request")
	}
	rec = exchanged
	access, jti, err := deps.TokenIssuer.SignAccessToken(ctx, input)
	if err != nil {
		return nil, err
	}
	if mcpResourceServer != nil {
		emit(deps.Emit, &oauthdomain.ResourceScopedTokenIssued{At: now, TenantID: tenantID, ClientID: client.ClientID, Resource: mcpResourceServer.Resource, Scopes: scopes})
	}
	emit(deps.Emit, &oauthdomain.AccessTokenIssued{At: now, TenantID: tenantID, JTI: jti, ClientID: client.ClientID, UserID: user.ID, Scopes: scopes, SenderConstraint: senderConstraintTag(accessConstraint)})

	idTok, err := deps.TokenIssuer.SignIDToken(ctx, oauthports.IDTokenInput{
		Client: client, User: user, Scopes: scopes, AuthTime: *rec.AuthTime, AtHashFor: access,
		ResolveAttributeDefs: deps.ResolveAttributeDefs,
	})
	if err != nil {
		return nil, err
	}

	var refreshToken string
	if issueRefresh {
		refresh, err := oauthdomain.GenerateInitialRefreshToken(client.ClientID, user.ID, scopes, sc, nil, resource, now, entropy.Crypto())
		if err != nil {
			return nil, err
		}
		refresh.Record.TenantID = tenantID
		refresh.Record.AuthTime = rec.AuthTime
		if err := deps.RefreshStore.Create(ctx, refresh.Record); err != nil {
			return nil, err
		}
		emit(deps.Emit, &oauthdomain.RefreshTokenIssued{At: now, TenantID: tenantID, TokenID: refresh.Record.ID, FamilyID: refresh.Record.FamilyID, ClientID: client.ClientID, UserID: user.ID})
		fam := refresh.Record.FamilyID
		_, _ = deps.DeviceCodeStore.Update(ctx, hash, func(latest *oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error) {
			latest.IssuedFamilyID = &fam
			return latest, nil
		})
		refreshToken = refresh.Token
	}

	tokenType := oauthdomain.PresentationTokenType(accessConstraint)
	return &ExchangeDeviceCodeResult{
		AccessToken:  access,
		RefreshToken: refreshToken,
		IDToken:      idTok,
		TokenType:    tokenType,
		ExpiresIn:    input.LifetimeSeconds(deps.TokenIssuer.AccessTokenTTLSeconds()),
		Scope:        strings.Join(scopes, " "),
	}, nil
}

func containsGrant(grants []spec.GrantType, g spec.GrantType) bool {
	return slices.Contains(grants, g)
}
