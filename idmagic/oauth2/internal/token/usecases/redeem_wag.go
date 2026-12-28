package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

const wagAccessTokenTTL = 60 * time.Second

type RedeemWAGDeps struct {
	Trust   oauthports.WAGTrust
	Servers oauthports.McpResourceServerRepository
	// Relations はスコープを対応先の Agent の割当で絞る (REQ-OAUTH2-124)。
	Relations accessports.RelationChecker
	// Agents は対応先の Agent の状態と所有者を読む。読めない配線では発行しない (REQ-OAUTH2-146)。
	Agents AgentIssuanceDeps
	// Guardrails は対応先の Agent のガードレールを評価する。要求したクライアントとグラントはこのユースケースが決める。
	Guardrails AgentGuardrailDeps
	Issuer     oauthports.TokenIssuer
	Emit       func(spec.DomainEvent)
	Now        func() time.Time
}

type RedeemWAGInput struct {
	TenantID  string
	Audience  string
	Assertion string
	Resource  string
	Scope     string
}

type RedeemWAGOutput struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

func RedeemWAG(ctx context.Context, deps RedeemWAGDeps, in RedeemWAGInput) (RedeemWAGOutput, error) {
	now := deps.Now()
	event := oauthdomain.WorkloadAuthorizationGrantExchanged{
		At: now, TenantID: in.TenantID, Outcome: "denied",
	}
	if workloaddomain.ValidWAGResource(in.Resource) {
		event.Resource = in.Resource
	}
	if len(in.Scope) <= 32*256 {
		requested := strings.Fields(in.Scope)
		if len(requested) <= 32 && !slices.ContainsFunc(requested, func(scope string) bool { return !workloaddomain.ValidWAGScope(scope) }) {
			event.Scopes = requested
		}
	}
	defer func() {
		if deps.Emit != nil {
			deps.Emit(&event)
		}
	}()
	deny := func(reason, code, description string) (RedeemWAGOutput, error) {
		event.Reason = reason
		return RedeemWAGOutput{}, NewOAuthError(code, description)
	}
	const invalidGrant = "The workload authorization grant was not accepted."
	const invalidTarget = "The requested resource is not available for this workload authorization grant."
	const invalidScope = "The requested scopes are not permitted for this workload authorization grant."
	if deps.Trust == nil || deps.Servers == nil || deps.Issuer == nil || deps.Agents.AgentRepo == nil || deps.Agents.UserRepo == nil {
		return deny("wag_unavailable", "invalid_grant", invalidGrant)
	}
	grant, reason, err := deps.Trust.VerifyWAG(ctx, in.TenantID, in.Audience, in.Assertion, now)
	event.ProviderID, event.AgentLinkID, event.AgentID = grant.ProviderID, grant.Link.ID, grant.Link.AgentID
	if grant.ExternalSubject != "" {
		event.SubjectID = grant.SubjectID()
		event.ExternalSubject = grant.ExternalSubject
	}
	if err != nil {
		event.Reason = "provider_lookup_failed"
		return RedeemWAGOutput{}, err
	}
	if reason != "" {
		return deny(reason, "invalid_grant", invalidGrant)
	}
	if reason, err := rejectLinkedAgent(ctx, deps.Agents, grant, now); err != nil {
		event.Reason = reason
		return RedeemWAGOutput{}, err
	}
	if event.Resource == "" || in.Resource == in.Audience {
		return deny("invalid_resource", "invalid_target", invalidTarget)
	}
	server, err := deps.Servers.FindByResource(ctx, in.TenantID, in.Resource)
	if err != nil {
		event.Reason = "resource_lookup_failed"
		return RedeemWAGOutput{}, err
	}
	if server == nil || !server.IsActive() {
		return deny("unknown_resource", "invalid_target", invalidTarget)
	}
	if server.RequiresDPoP() {
		return deny("sender_constraint_required", "invalid_target", invalidTarget)
	}
	scopes, ok := requestedWAGScopes(in.Scope, server.Scopes)
	if !ok {
		return deny("forbidden_scope", "invalid_scope", invalidScope)
	}
	guardrails := deps.Guardrails
	guardrails.ClientID, guardrails.GrantType, guardrails.Now = grant.SubjectID(), string(spec.GrantJWTBearer), now
	issuer := IssuerWithAgentGuardrail(deps.Issuer, guardrails)
	lifetime := min(int(wagAccessTokenTTL/time.Second), int(server.TokenLifetimeSeconds()))
	input := oauthports.AccessTokenInput{
		Sub: grant.SubjectID(), AgentID: grant.Link.AgentID, AgentChain: []string{grant.Link.AgentID},
		Audiences: []string{in.Resource}, Scopes: scopes, ExpiresAt: now.Unix() + int64(lifetime),
		WAG: &oauthdomain.WAGIssuance{ProviderID: grant.ProviderID, AgentLinkID: grant.Link.ID, ProviderRevision: grant.ProviderRevision},
	}
	narrower := ScopeNarrower{Servers: deps.Servers, Relations: deps.Relations, RequestingAgentID: grant.Link.AgentID}
	if err := narrower.NarrowIssuance(ctx, &input, "invalid_scope"); err != nil {
		if oe, isOAuth := errors.AsType[*OAuthError](err); isOAuth && oe.Code == "invalid_scope" {
			return deny("forbidden_scope", "invalid_scope", invalidScope)
		}
		event.Reason = "assignment_unavailable"
		return RedeemWAGOutput{}, err
	}
	if signed := grant.Claims["scope"]; signed != "" {
		asserted := strings.Fields(signed)
		input.Scopes = slices.DeleteFunc(input.Scopes, func(scope string) bool { return !slices.Contains(asserted, scope) })
		if len(input.Scopes) == 0 {
			return deny("forbidden_scope", "invalid_scope", invalidScope)
		}
	}
	accessToken, jti, err := issuer.SignAccessToken(ctx, input)
	if err != nil {
		event.Reason = "signing_failed"
		if _, denied := errors.AsType[*OAuthError](err); denied {
			event.Reason = "guardrail_rejected"
		}
		return RedeemWAGOutput{}, err
	}
	scopes = input.Scopes
	// 発行器は、ガードレールの上限が短ければ有効期間を縮める。
	expiresAt := now.Unix() + int64(min(lifetime, issuer.AccessTokenTTLSeconds()))
	commitAt := deps.Now()
	expiresIn := int(expiresAt - commitAt.Unix())
	if expiresIn <= 0 {
		return deny("issuance_expired", "invalid_grant", invalidGrant)
	}
	committed, err := deps.Trust.CommitWAG(ctx, grant, commitAt)
	if err != nil {
		event.Reason = "replay_store_failed"
		return RedeemWAGOutput{}, err
	}
	if committed != workloaddomain.WAGCommitted {
		return deny(string(committed), "invalid_grant", invalidGrant)
	}
	event.JTI = jti
	event.Scopes = scopes
	event.Outcome = "issued"
	emit(deps.Emit, &oauthdomain.AccessTokenIssued{
		At: now, TenantID: in.TenantID, JTI: jti, ClientID: input.Sub, Scopes: scopes,
		SenderConstraint: senderConstraintTag(nil), AgentID: input.AgentID,
	})
	return RedeemWAGOutput{AccessToken: accessToken, TokenType: "Bearer", ExpiresIn: expiresIn, Scope: strings.Join(scopes, " ")}, nil
}

// rejectLinkedAgent は、対応先の Agent が発行を受けられなければ、監査の理由とエラーを返す (REQ-OAUTH2-146)。
// Agent の状態と所有者の拒否は、対応先のない拒否と同じ応答にし、対応付けの構成を提示者に区別させない。
func rejectLinkedAgent(ctx context.Context, deps AgentIssuanceDeps, grant workloaddomain.VerifiedWAG, now time.Time) (string, error) {
	inactive := NewOAuthError("invalid_grant", "The workload authorization grant was not accepted.")
	if grant.Link.AgentID == "" {
		return "agent_inactive", inactive
	}
	agent, err := deps.AgentRepo.FindByID(ctx, grant.TenantID, grant.Link.AgentID)
	if err != nil {
		if refusal := rejectUnknownAgentKind(ctx, deps.Emit, err, grant.SubjectID(), string(spec.GrantJWTBearer), now); refusal != nil {
			return "agent_requires_approval", refusal
		}
		return "agent_lookup_failed", err
	}
	if agent == nil || !agent.IsActive() {
		return "agent_inactive", inactive
	}
	ownerActive, err := AgentOwnerIsActive(ctx, deps.UserRepo, deps.GroupRepo, agent)
	if err != nil {
		return "agent_lookup_failed", err
	}
	if !ownerActive {
		return "agent_owner_inactive", inactive
	}
	if err := RejectAgentIssuanceWithoutApproval(ctx, deps.Emit, agent, grant.SubjectID(), string(spec.GrantJWTBearer), now); err != nil {
		return "agent_requires_approval", err
	}
	return "", nil
}

// requestedWAGScopes は、割当に絞る前のスコープを返す。省いた要求は接続先のすべてのスコープを求める。
// 接続先に登録のないスコープを一つでも求めていれば ok は偽になる。
func requestedWAGScopes(scope string, registered []string) (scopes []string, ok bool) {
	requested := strings.Fields(scope)
	if len(requested) == 0 {
		return slices.Clone(registered), true
	}
	if len(requested) > 32 {
		return nil, false
	}
	for _, name := range requested {
		if !slices.Contains(registered, name) {
			return nil, false
		}
		if !slices.Contains(scopes, name) {
			scopes = append(scopes, name)
		}
	}
	return scopes, true
}
