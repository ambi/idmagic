package usecases

import (
	"context"
	"errors"
	"slices"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// ErrTierScopesUnavailable は、段階のスコープを割当に絞る判定を完了できないことを表す。呼び出し側は
// 絞らずに発行してはならない (REQ-OAUTH2-124)。
var ErrTierScopesUnavailable = errors.New("tier scopes: assignments are unavailable")

// TierScopeNarrower は、接続先宛てのトークンの段階のスコープを、主体と行為者の現在の割当に絞る
// (REQ-OAUTH2-124、REQ-OAUTH2-125)。RequestingAgentID は、トークンを要求したクライアントに束縛した Agent で、
// 発行器が agent_chain に加える Agent と同じものである。
type TierScopeNarrower struct {
	Servers           oauthports.McpResourceServerRepository
	Relations         accessports.RelationChecker
	RequestingAgentID string
}

// TierPrincipal は段階を判定するトークンの主体の材料である。発行の入力と同じ値を渡す。
type TierPrincipal struct {
	// Sub はトークンの sub。ClientID と等しく Agent がなければ、利用者でも Agent でもない主体である。
	Sub        string
	ClientID   string
	AgentID    string
	AgentChain []string
	WAG        *oauthdomain.WAGIssuance
}

// PrincipalOf は発行の入力から段階を判定する主体の材料を作る。
func PrincipalOf(in oauthports.AccessTokenInput) TierPrincipal {
	principal := TierPrincipal{Sub: in.Sub, AgentID: in.AgentID, AgentChain: in.AgentChain}
	if in.Client != nil {
		principal.ClientID = in.Client.ClientID
	}
	if in.ExternalWorkload {
		principal.WAG = in.WAG
	}
	return principal
}

// Narrow は、scopes の段階のスコープを主体と行為者の全員が現在の割当で持つものに絞って返す。段階のスコープ
// 以外は変えない。段階のスコープはどの接続先のものかを aud が決めるので、audiences が Active な接続先を
// ちょうど一つ指さなければ、段階のスコープを一つも残さない。判定を完了できなければ ErrTierScopesUnavailable を返す。
func (n TierScopeNarrower) Narrow(ctx context.Context, audiences []string, principal TierPrincipal, scopes []string) ([]string, error) {
	if !slices.ContainsFunc(scopes, spec.IsMcpTierScope) {
		return scopes, nil
	}
	if len(audiences) != 1 {
		return withoutTierScopes(scopes), nil
	}
	if n.Servers == nil {
		return nil, ErrTierScopesUnavailable
	}
	tenantID := tenantports.TenantID(ctx)
	server, err := n.Servers.FindByResource(ctx, tenantID, audiences[0])
	if err != nil {
		return nil, errors.Join(ErrTierScopesUnavailable, err)
	}
	if server == nil || !server.IsActive() {
		return withoutTierScopes(scopes), nil
	}
	return n.NarrowFor(ctx, server, principal, scopes)
}

func withoutTierScopes(scopes []string) []string {
	return slices.DeleteFunc(slices.Clone(scopes), spec.IsMcpTierScope)
}

// NarrowFor は Narrow と同じ規則で、解決済みの接続先について段階のスコープを絞る。
func (n TierScopeNarrower) NarrowFor(ctx context.Context, server *oauthdomain.McpResourceServer, principal TierPrincipal, scopes []string) ([]string, error) {
	if !slices.ContainsFunc(scopes, spec.IsMcpTierScope) {
		return scopes, nil
	}
	subject, actors, ok := n.principals(principal)
	held := map[string]bool{}
	if ok {
		if n.Relations == nil {
			return nil, ErrTierScopesUnavailable
		}
		for i, relation := range spec.McpStageRelations {
			tier := spec.McpTierScopes[i]
			if !slices.Contains(scopes, tier) {
				continue
			}
			decision, err := n.Relations.CheckRelation(ctx, accessports.RelationCheck{
				TenantID: server.TenantID, ResourceType: spec.ResourceTypeMcpOperation, ResourceID: server.ID,
				Relation: relation, Subject: subject, Actors: actors,
			})
			if err != nil {
				return nil, errors.Join(ErrTierScopesUnavailable, err)
			}
			held[tier] = decision.Permitted
		}
	}
	narrowed := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if !spec.IsMcpTierScope(scope) || held[scope] {
			narrowed = append(narrowed, scope)
		}
	}
	return narrowed, nil
}

// principals は評価と同じ規則で、主体と行為者の Agent を導く (resource-access の主体と行為者の表)。
// 利用者でも Agent でも発行ポリシーでもない主体なら ok は false で、段階のスコープを一つも残さない。
func (n TierScopeNarrower) principals(p TierPrincipal) (accessports.PrincipalRef, []accessports.PrincipalRef, bool) {
	if p.WAG != nil {
		return accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeWAGPolicy, ID: p.WAG.PolicySubjectID()}, nil, true
	}
	agents := oauthdomain.MergeAgentChain([]string{p.AgentID}, p.AgentChain, []string{n.RequestingAgentID})
	var subject accessports.PrincipalRef
	switch {
	case p.AgentID != "":
		subject = accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: p.AgentID}
	case p.Sub != "" && p.Sub != p.ClientID:
		subject = accessports.PrincipalRef{Type: "user", ID: p.Sub}
	default:
		return accessports.PrincipalRef{}, nil, false
	}
	actors := make([]accessports.PrincipalRef, 0, len(agents))
	for _, agentID := range agents {
		if subject.Type == oauthdomain.PrincipalTypeAgent && agentID == subject.ID {
			continue
		}
		actors = append(actors, accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: agentID})
	}
	return subject, actors, true
}

// GrantsResourceAccess は、offline_access のほかにスコープが一つでも残るかを返す。残らなければ発行しない
// (REQ-OAUTH2-124、REQ-OAUTH2-125)。
func GrantsResourceAccess(scopes []string) bool {
	return slices.ContainsFunc(scopes, func(scope string) bool { return scope != oauthdomain.OfflineAccessScope })
}

// NarrowIssuance は発行の入力の段階のスコープを絞り、絞り済みの印を付ける (REQ-OAUTH2-124、REQ-OAUTH2-125)。
// 割当を読めなければ temporarily_unavailable を、段階のスコープを求めたのに offline_access のほかに何も
// 残らなければ emptyCode (トークンの要求では invalid_scope、更新では invalid_grant) の OAuthError を返す。
func (n TierScopeNarrower) NarrowIssuance(ctx context.Context, in *oauthports.AccessTokenInput, emptyCode string) error {
	requested := in.Scopes
	narrowed, err := n.Narrow(ctx, in.Audiences, PrincipalOf(*in), requested)
	if errors.Is(err, ErrTierScopesUnavailable) {
		return NewOAuthError("temporarily_unavailable", "The assignments of the resource are unavailable.")
	}
	if err != nil {
		return err
	}
	if slices.ContainsFunc(requested, spec.IsMcpTierScope) && !GrantsResourceAccess(narrowed) {
		return NewOAuthError(emptyCode, "The subject is assigned none of the requested scopes of the resource.")
	}
	in.Scopes, in.TierScopesNarrowed = narrowed, true
	return nil
}
