package usecases

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	approvalports "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/ports"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type StartApprovalInput struct {
	ClientID                string
	LoginHint               string
	IDTokenHint             string
	Scope                   string
	AuthorizationDetailsRaw string
	BindingMessage          string
	RequestedExpiry         *int
}

type StartApprovalDeps struct {
	ClientRepo          oauthports.OAuth2ClientRepository
	UserRepo            userports.UserRepository
	GroupRepo           groupports.GroupRepository
	AgentRepo           agentports.AgentRepository
	Store               approvalports.ApprovalRequestStore
	HintVerifier        oauthports.IDTokenHintVerifier
	AuthzDetailTypeRepo oauthports.AuthorizationDetailTypeRepository
	Notifier            notificationports.Notifier
	ApprovalURL         string
	Emit                func(spec.DomainEvent)
	// ResourceServers は、クライアントの登録の外で要求されたスコープを接続先の登録と照合する (REQ-OAUTH2-124)。
	ResourceServers oauthports.McpResourceServerRepository
}

type StartApprovalResult struct {
	AuthReqID string `json:"auth_req_id"`
	ExpiresIn int    `json:"expires_in"`
	Interval  int    `json:"interval"`
}

func ValidateStartApprovalInput(in StartApprovalInput) error {
	hints := 0
	if strings.TrimSpace(in.LoginHint) != "" {
		hints++
	}
	if strings.TrimSpace(in.IDTokenHint) != "" {
		hints++
	}
	if hints != 1 {
		return oauthusecases.NewOAuthError("invalid_request", "exactly one user hint is required")
	}
	scopes := strings.Fields(in.Scope)
	if len(scopes) == 0 || !slices.Contains(scopes, "openid") {
		return oauthusecases.NewOAuthError("invalid_scope", "scope must contain openid")
	}
	if utf8.RuneCountInString(in.BindingMessage) > approvaldomain.MaxBindingMessageLength ||
		strings.IndexFunc(in.BindingMessage, unicode.IsControl) >= 0 {
		return oauthusecases.NewOAuthError("invalid_binding_message", "binding_message is not suitable for display")
	}
	if in.RequestedExpiry != nil && (*in.RequestedExpiry <= 0 || *in.RequestedExpiry > int(approvaldomain.MaxTTL.Seconds())) {
		return oauthusecases.NewOAuthError("invalid_request", "requested_expiry must be between 1 and 600 seconds")
	}
	return nil
}

func StartApproval(ctx context.Context, deps StartApprovalDeps, in StartApprovalInput, now time.Time) (*StartApprovalResult, error) {
	if err := ValidateStartApprovalInput(in); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = clock.Now()
	}
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, oauthusecases.NewOAuthError("invalid_client", "unknown client")
	}
	if client.ClientType != spec.ClientConfidential || !slices.Contains(client.GrantTypes, spec.GrantCiba) {
		return nil, oauthusecases.NewOAuthError("unauthorized_client", "ciba grant is not allowed")
	}
	scopes := strings.Fields(in.Scope)
	// 宛先は承認した明細から決まるので、ここではどれかの接続先のスコープであることだけを確かめる。
	requestable, err := oauthusecases.RequestableScopes(ctx, deps.ResourceServers, client, scopes)
	if err != nil {
		return nil, err
	}
	if !requestable {
		return nil, oauthusecases.NewOAuthError("invalid_scope", "scope is not declared by the client")
	}
	details, err := oauthusecases.ParseAuthorizationDetails(in.AuthorizationDetailsRaw)
	if err != nil {
		return nil, err
	}
	if err := oauthusecases.ValidateAuthorizationDetails(ctx, deps.AuthzDetailTypeRepo, details); err != nil {
		return nil, err
	}
	user, err := resolveApprovalUser(ctx, deps, in, client.ClientID, now)
	if err != nil {
		return nil, err
	}
	agent, err := oauthusecases.ResolveIssuableAgent(ctx, oauthusecases.AgentIssuanceDeps{
		AgentRepo: deps.AgentRepo, UserRepo: deps.UserRepo, GroupRepo: deps.GroupRepo,
	}, client.ClientID)
	if err != nil {
		return nil, err
	}
	var agentID *string
	agentName := ""
	if agent != nil {
		agentID = &agent.ID
		agentName = agent.Name
	}
	id, err := approvaldomain.NewApprovalRequestID()
	if err != nil {
		return nil, err
	}
	authReqID, err := approvaldomain.GenerateAuthReqID(entropy.Crypto())
	if err != nil {
		return nil, err
	}
	ttl := approvaldomain.ResolveTTL(in.RequestedExpiry)
	interval := spec.DefaultDeviceCodePolling().DefaultIntervalSeconds
	binding := optionalString(in.BindingMessage)
	rec := &approvaldomain.ApprovalRequest{
		ID: id, TenantID: tenantID, ClientID: client.ClientID, AgentID: agentID, UserID: user.ID,
		Scopes: slices.Clone(scopes), AuthorizationDetails: details, BindingMessage: binding,
		State: spec.ApprovalPending, AuthReqIDHash: approvaldomain.HashAuthReqID(authReqID),
		IntervalSeconds: interval, RequestedAt: now, ExpiresAt: now.Add(ttl),
	}
	if err := rec.Validate(); err != nil {
		return nil, err
	}
	if err := deps.Store.Create(ctx, rec); err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.BackchannelAuthRequested{
		At: now, TenantID: tenantID, ApprovalRequestID: rec.ID, ClientID: rec.ClientID,
		AgentID: deref(agentID), UserID: rec.UserID, Scopes: slices.Clone(rec.Scopes),
	})
	notifyApproval(ctx, deps, client, user, agentName, in.BindingMessage, ttl)
	return &StartApprovalResult{AuthReqID: authReqID, ExpiresIn: int(ttl.Seconds()), Interval: interval}, nil
}

func resolveApprovalUser(ctx context.Context, deps StartApprovalDeps, in StartApprovalInput, clientID string, now time.Time) (*userdomain.User, error) {
	var user *userdomain.User
	var err error
	if in.IDTokenHint != "" {
		if deps.HintVerifier == nil {
			return nil, oauthusecases.NewOAuthError("unknown_user_id", "user could not be resolved")
		}
		claims, verifyErr := deps.HintVerifier.VerifyIDTokenHint(ctx, in.IDTokenHint)
		if verifyErr == nil && claims != nil && hintAudienceContains(claims, clientID) &&
			claims.Subject != "" && claims.ExpiresAt > now.Unix() {
			user, err = deps.UserRepo.FindBySub(ctx, claims.Subject)
		}
	} else {
		hint := strings.TrimSpace(in.LoginHint)
		user, err = deps.UserRepo.FindByUsername(ctx, tenantports.TenantID(ctx), hint)
		if err == nil && user == nil {
			user, err = deps.UserRepo.FindByEmail(ctx, tenantports.TenantID(ctx), hint)
		}
	}
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantports.TenantID(ctx) || !user.IsActive() {
		return nil, oauthusecases.NewOAuthError("unknown_user_id", "user could not be resolved")
	}
	return user, nil
}

func hintAudienceContains(claims *oauthports.IDTokenHintClaims, clientID string) bool {
	if len(claims.Audiences) > 0 {
		return slices.Contains(claims.Audiences, clientID)
	}
	return claims.Audience == clientID
}

type ExchangeApprovalInput struct {
	ClientID     string
	AuthReqID    string
	ProofJKT     string
	ProofX5TS256 string
}

type ExchangeApprovalDeps struct {
	ClientRepo           oauthports.OAuth2ClientRepository
	UserRepo             userports.UserRepository
	GroupRepo            groupports.GroupRepository
	AgentRepo            agentports.AgentRepository
	Store                approvalports.ApprovalRequestStore
	TokenIssuer          oauthports.TokenIssuer
	ResolveAttributeDefs func(context.Context, string) ([]userdomain.UserAttributeDef, error)
	ResourceServers      oauthports.McpResourceServerRepository
	// Narrower は接続先のスコープを利用者と Agent の割当に絞る (REQ-OAUTH2-124)。
	Narrower oauthusecases.ScopeNarrower
	Emit     func(spec.DomainEvent)
}

type ExchangeApprovalResult struct {
	AccessToken string
	IDToken     string
	TokenType   string
	ExpiresIn   int
	Scope       string
}

func ExchangeApproval(ctx context.Context, deps ExchangeApprovalDeps, in ExchangeApprovalInput, now time.Time) (*ExchangeApprovalResult, error) {
	if strings.TrimSpace(in.AuthReqID) == "" {
		return nil, oauthusecases.NewOAuthError("invalid_request", "auth_req_id is required")
	}
	if now.IsZero() {
		now = clock.Now()
	}
	hash := approvaldomain.HashAuthReqID(in.AuthReqID)
	rec, err := deps.Store.FindByAuthReqIDHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if rec == nil || rec.ClientID != in.ClientID {
		return nil, oauthusecases.NewOAuthError("invalid_grant", "unknown auth_req_id")
	}
	if approvaldomain.IsExpired(rec, now) {
		if expired, expireErr := deps.Store.Expire(ctx, hash, now); expireErr != nil {
			return nil, expireErr
		} else if expired != nil {
			emit(deps.Emit, &oauthdomain.BackchannelAuthExpired{At: now, TenantID: rec.TenantID, ApprovalRequestID: rec.ID, ClientID: rec.ClientID, UserID: rec.UserID})
		}
		return nil, oauthusecases.NewOAuthError("expired_token", "auth_req_id has expired")
	}
	switch rec.State {
	case spec.ApprovalPending:
		polled, tooFast, pollErr := deps.Store.RecordPoll(ctx, hash, now)
		if pollErr != nil {
			return nil, pollErr
		}
		if polled == nil {
			return nil, oauthusecases.NewOAuthError("invalid_grant", "unknown auth_req_id")
		}
		if polled.State != spec.ApprovalPending {
			rec = polled
			break
		}
		if tooFast {
			return nil, oauthusecases.NewOAuthError("slow_down", "polling interval is too short")
		}
		return nil, oauthusecases.NewOAuthError("authorization_pending", "authorization is pending")
	case spec.ApprovalDenied:
		return nil, oauthusecases.NewOAuthError("access_denied", "the user denied the request")
	case spec.ApprovalConsumed:
		return nil, oauthusecases.NewOAuthError("invalid_grant", "auth_req_id has already been consumed")
	case spec.ApprovalExpired:
		return nil, oauthusecases.NewOAuthError("expired_token", "auth_req_id has expired")
	}
	if rec.State != spec.ApprovalApproved {
		switch rec.State {
		case spec.ApprovalDenied:
			return nil, oauthusecases.NewOAuthError("access_denied", "the user denied the request")
		case spec.ApprovalConsumed:
			return nil, oauthusecases.NewOAuthError("invalid_grant", "auth_req_id has already been consumed")
		case spec.ApprovalExpired:
			return nil, oauthusecases.NewOAuthError("expired_token", "auth_req_id has expired")
		default:
			return nil, oauthusecases.NewOAuthError("invalid_grant", "approval request is not approved")
		}
	}
	client, err := deps.ClientRepo.FindByID(ctx, tenantports.TenantID(ctx), in.ClientID)
	if err != nil || client == nil {
		if err != nil {
			return nil, err
		}
		return nil, oauthusecases.NewOAuthError("invalid_grant", "client is unavailable")
	}
	user, err := deps.UserRepo.FindBySub(ctx, rec.UserID)
	if err != nil || user == nil || !user.IsActive() || user.TenantID != tenantports.TenantID(ctx) {
		if err != nil {
			return nil, err
		}
		return nil, oauthusecases.NewOAuthError("invalid_grant", "user is unavailable")
	}
	if rec.AgentID != nil {
		if deps.AgentRepo == nil {
			return nil, oauthusecases.NewOAuthError("invalid_grant", "agent status cannot be verified")
		}
		agent, findErr := deps.AgentRepo.FindByID(ctx, tenantports.TenantID(ctx), *rec.AgentID)
		if findErr != nil {
			return nil, findErr
		}
		if agent == nil || !agent.IsActive() {
			return nil, oauthusecases.NewOAuthError("invalid_grant", "agent is disabled or killed")
		}
		ownerActive, ownerErr := oauthusecases.AgentOwnerIsActive(ctx, deps.UserRepo, deps.GroupRepo, agent)
		if ownerErr != nil {
			return nil, ownerErr
		}
		if !ownerActive {
			return nil, oauthusecases.NewOAuthError("invalid_grant", "agent owner is offboarded")
		}
	}
	audiences, maxLifetimeSeconds, err := approvedAudiences(ctx, deps.ResourceServers, rec)
	if err != nil {
		return nil, err
	}
	if oauthusecases.ExceedsClientScopes(client, len(audiences) > 0, rec.Scopes) {
		return nil, oauthusecases.NewOAuthError("invalid_scope", "scopes of a resource require the approved details to name it")
	}
	var proof *oauthdomain.SenderConstraint
	if in.ProofJKT != "" {
		proof = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: in.ProofJKT}
	} else if in.ProofX5TS256 != "" {
		proof = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: in.ProofX5TS256}
	}
	constraint, err := oauthusecases.ResolveAccessTokenConstraint(ctx, deps.ResourceServers, tenantports.TenantID(ctx), audiences, client, proof)
	if err != nil {
		return nil, err
	}
	consumed, err := deps.Store.Consume(ctx, hash, now)
	if err != nil {
		return nil, err
	}
	if consumed == nil {
		return nil, oauthusecases.NewOAuthError("invalid_grant", "auth_req_id was consumed concurrently")
	}
	authTime := now.Unix()
	if consumed.DecidedAt != nil {
		authTime = consumed.DecidedAt.Unix()
	}
	agentID := deref(consumed.AgentID)
	input := oauthports.AccessTokenInput{
		Client: client, Sub: user.ID, Scopes: consumed.Scopes, SenderConstraint: constraint,
		// 主体は承認した利用者で、Agent は行為者である。AgentID に置くと Agent が主体と読まれ、利用者の割当を確かめない。
		AuthTime: authTime, AgentChain: oauthdomain.MergeAgentChain([]string{agentID}), AuthorizationDetails: consumed.AuthorizationDetails,
		Audiences: audiences, ApprovalRequestID: consumed.ID,
		MaxLifetimeSeconds: maxLifetimeSeconds,
	}
	// 接続先のスコープを利用者と Agent の割当に絞る (REQ-OAUTH2-124)。
	if err := deps.Narrower.NarrowIssuance(ctx, &input, "invalid_scope"); err != nil {
		return nil, err
	}
	scopes := input.Scopes
	access, jti, err := deps.TokenIssuer.SignAccessToken(ctx, input)
	if err != nil {
		return nil, err
	}
	idToken, err := deps.TokenIssuer.SignIDToken(ctx, oauthports.IDTokenInput{
		Client: client, User: user, Scopes: consumed.Scopes, AuthTime: authTime,
		AtHashFor: access, ResolveAttributeDefs: deps.ResolveAttributeDefs,
	})
	if err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.AccessTokenIssued{At: now, TenantID: consumed.TenantID, JTI: jti, ClientID: client.ClientID, UserID: user.ID, Scopes: slices.Clone(scopes), SenderConstraint: senderConstraintTag(constraint), AgentID: agentID})
	tokenType := oauthdomain.PresentationTokenType(constraint)
	return &ExchangeApprovalResult{AccessToken: access, IDToken: idToken, TokenType: tokenType, ExpiresIn: input.LifetimeSeconds(deps.TokenIssuer.AccessTokenTTLSeconds()), Scope: strings.Join(scopes, " ")}, nil
}

// approvedAudiences は、承認した明細の locations のうち登録済みの Active なリソースを返す
// (REQ-OAUTH2-041)。未登録の location を aud にすると、任意の宛先のトークンを作れてしまう。
func approvedAudiences(ctx context.Context, servers oauthports.McpResourceServerRepository, rec *approvaldomain.ApprovalRequest) ([]string, int32, error) {
	if servers == nil {
		return nil, 0, nil
	}
	var audiences []string
	var maxLifetimeSeconds int32
	for _, detail := range rec.AuthorizationDetails {
		for _, location := range detail.Locations {
			if slices.Contains(audiences, location) {
				continue
			}
			server, err := servers.FindByResource(ctx, tenantports.TenantID(ctx), location)
			if err != nil {
				return nil, 0, err
			}
			if server != nil && server.IsActive() {
				audiences = append(audiences, location)
				if maxLifetimeSeconds == 0 || server.TokenLifetimeSeconds() < maxLifetimeSeconds {
					maxLifetimeSeconds = server.TokenLifetimeSeconds()
				}
			}
		}
	}
	return audiences, maxLifetimeSeconds, nil
}

func ListPendingApprovals(ctx context.Context, store approvalports.ApprovalRequestStore, userID string, now time.Time) ([]*approvaldomain.ApprovalRequest, error) {
	return store.ListPendingForUser(ctx, userID, now)
}

func DecideApproval(ctx context.Context, store approvalports.ApprovalRequestStore, emitFn func(spec.DomainEvent), userID, id string, approve bool, now time.Time) error {
	rec, err := store.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if rec == nil || rec.UserID != userID {
		return oauthusecases.NewOAuthError("access_denied", "approval request is not owned by the user")
	}
	if approvaldomain.IsExpired(rec, now) || rec.State != spec.ApprovalPending {
		return oauthusecases.NewOAuthError("invalid_request", "approval request is no longer pending")
	}
	event := spec.ApprovalEventDeny
	if approve {
		event = spec.ApprovalEventApprove
	}
	decided, err := store.Decide(ctx, id, userID, event, now)
	if err != nil {
		return err
	}
	if decided == nil {
		return oauthusecases.NewOAuthError("invalid_request", "approval request was already decided")
	}
	if approve {
		// AgentID を載せるのは、Supervised な Agent が得たトークンを、それを許可した
		// 人間へ監査から結び付けるためである (REQ-OAUTH2-050)。
		emit(emitFn, &oauthdomain.BackchannelAuthApproved{At: now, TenantID: decided.TenantID, ApprovalRequestID: decided.ID, ClientID: decided.ClientID, AgentID: deref(decided.AgentID), UserID: userID})
	} else {
		emit(emitFn, &oauthdomain.BackchannelAuthDenied{At: now, TenantID: decided.TenantID, ApprovalRequestID: decided.ID, ClientID: decided.ClientID, UserID: userID})
	}
	return nil
}

func notifyApproval(ctx context.Context, deps StartApprovalDeps, client *oauthdomain.OAuth2Client, user *userdomain.User, agentName, binding string, ttl time.Duration) {
	if deps.Notifier == nil || user.Email == nil || strings.TrimSpace(*user.Email) == "" {
		return
	}
	clientName := client.ClientID
	if client.ClientName != nil && strings.TrimSpace(*client.ClientName) != "" {
		clientName = *client.ClientName
	}
	if agentName == "" {
		agentName = "—"
	}
	if binding == "" {
		binding = "—"
	}
	deps.Notifier.Notify(ctx, notificationports.Notification{
		TenantID: user.TenantID, To: *user.Email, Key: notificationports.TemplateKeyAgentActionApprovalRequest,
		RecipientLocale: user.LocaleAttribute(), Vars: map[string]string{
			"approval_url": deps.ApprovalURL, "client_name": clientName, "agent_name": agentName,
			"binding_message": binding, "expires_in_minutes": fmt.Sprintf("%d", int(ttl.Minutes())),
			"user_display_name": user.DisplayName(),
		},
	})
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func emit(fn func(spec.DomainEvent), event spec.DomainEvent) {
	if fn != nil {
		fn(event)
	}
}

func senderConstraintTag(sc *oauthdomain.SenderConstraint) string {
	if sc == nil {
		return "none"
	}
	return string(sc.Type)
}
