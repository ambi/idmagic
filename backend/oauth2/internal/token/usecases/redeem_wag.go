package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

const wagAccessTokenTTL = 60 * time.Second

type RedeemWAGDeps struct {
	Trust   oauthports.WAGTrust
	Servers oauthports.McpResourceServerRepository
	// Gateways は、マネージド型の Gateway が中継する接続先を外部ワークロードに使わせないために引く。
	Gateways oauthports.McpGatewayRepository
	// Relations は段階のスコープを発行ポリシーの割当で絞る (REQ-OAUTH2-124)。
	Relations accessports.RelationChecker
	Issuer    oauthports.TokenIssuer
	Emit      func(spec.DomainEvent)
	Now       func() time.Time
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
	expiresAt := now.Add(wagAccessTokenTTL)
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
	if deps.Trust == nil || deps.Servers == nil || deps.Gateways == nil || deps.Issuer == nil {
		return deny("wag_unavailable", "invalid_grant", invalidGrant)
	}
	grant, reason, err := deps.Trust.VerifyWAG(ctx, in.TenantID, in.Audience, in.Assertion, now)
	event.ProviderID = grant.ProviderID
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
	gateway, err := deps.Gateways.FindByResourceServer(ctx, in.TenantID, server.ID)
	if err != nil {
		event.Reason = "resource_lookup_failed"
		return RedeemWAGOutput{}, err
	}
	if gateway != nil && gateway.IsManaged() {
		return deny("unknown_resource", "invalid_target", invalidTarget)
	}
	policy, reason := selectWAGPolicy(grant, in.Resource)
	if reason != "" {
		return deny(reason, "invalid_target", invalidTarget)
	}
	if len(in.Scope) > 32*256 {
		return deny("forbidden_scope", "invalid_scope", invalidScope)
	}
	requested := strings.Fields(in.Scope)
	if in.Scope == "" {
		requested = policy.DefaultScopes
	}
	// 段階のスコープはすべての接続先が持つ (REQ-OAUTH2-124)。上限は発行ポリシーと署名した scope が決める。
	scopes, ok := allowedWAGScopes(requested, policy.Scopes, append(slices.Clone(server.Scopes), spec.McpTierScopes...), grant.Claims["scope"])
	if !ok {
		return deny("forbidden_scope", "invalid_scope", invalidScope)
	}
	input := oauthports.AccessTokenInput{
		ExternalWorkload: true, Sub: grant.SubjectID(), Audiences: []string{in.Resource}, Scopes: scopes,
		ExpiresAt: expiresAt.Unix(),
		WAG:       &oauthdomain.WAGIssuance{ProviderID: grant.ProviderID, PolicyID: policy.ID, ProviderRevision: grant.ProviderRevision},
	}
	// 段階のスコープを発行ポリシーの割当に絞る (REQ-OAUTH2-124)。
	narrower := TierScopeNarrower{Servers: deps.Servers, Relations: deps.Relations}
	if err := narrower.NarrowIssuance(ctx, &input, "invalid_scope"); err != nil {
		if oe, isOAuth := errors.AsType[*OAuthError](err); isOAuth && oe.Code == "invalid_scope" {
			return deny("forbidden_scope", "invalid_scope", invalidScope)
		}
		event.Reason = "assignment_unavailable"
		return RedeemWAGOutput{}, err
	}
	scopes = input.Scopes
	accessToken, jti, err := deps.Issuer.SignAccessToken(ctx, input)
	if err != nil {
		event.Reason = "signing_failed"
		return RedeemWAGOutput{}, err
	}
	commitAt := deps.Now()
	expiresIn := int(expiresAt.Unix() - commitAt.Unix())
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
	return RedeemWAGOutput{AccessToken: accessToken, TokenType: "Bearer", ExpiresIn: expiresIn, Scope: strings.Join(scopes, " ")}, nil
}

func selectWAGPolicy(grant workloaddomain.VerifiedWAG, resource string) (*workloaddomain.WAGPolicy, string) {
	var selected *workloaddomain.WAGPolicy
	for i := range grant.Policies {
		policy := &grant.Policies[i]
		if policy.Resource != resource || slices.ContainsFunc(policy.Claims, func(match workloaddomain.WAGClaimMatch) bool { return grant.Claims[match.Name] != match.Value }) {
			continue
		}
		if selected != nil {
			return nil, "ambiguous_policy"
		}
		selected = policy
	}
	if selected == nil {
		return nil, "resource_policy_not_matched"
	}
	return selected, ""
}

func allowedWAGScopes(requested, allowed, resourceScopes []string, signedScopes string) ([]string, bool) {
	if len(requested) == 0 || len(requested) > 32 {
		return nil, false
	}
	asserted := strings.Fields(signedScopes)
	out := make([]string, 0, len(requested))
	for _, scope := range requested {
		if !workloaddomain.ValidWAGScope(scope) || !slices.Contains(allowed, scope) || !slices.Contains(resourceScopes, scope) ||
			(signedScopes != "" && !slices.Contains(asserted, scope)) {
			return nil, false
		}
		if !slices.Contains(out, scope) {
			out = append(out, scope)
		}
	}
	return out, true
}
