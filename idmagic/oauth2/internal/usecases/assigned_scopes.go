package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ErrAssignmentsUnavailable は、スコープを割当に絞る判定を完了できないことを表す。呼び出し側は
// 絞らずに発行してはならない (REQ-OAUTH2-124)。
var ErrAssignmentsUnavailable = errors.New("assigned scopes: assignments are unavailable")

// ErrNotAssigned は、主体と行為者の割当が、要求したスコープを接続先に一つも許さないことを表す (REQ-OAUTH2-124)。
var ErrNotAssigned = errors.New("assigned scopes: the subject is assigned none of the requested scopes")

// ErrClientNotBound は、要求したクライアントが Agent にもアプリケーションにも結び付いていないことを表す (REQ-OAUTH2-147)。
var ErrClientNotBound = errors.New("assigned scopes: the client is bound to neither an agent nor an application")

// ClientNotBoundReason は、結び付きのないクライアントの拒否を監査に残す理由である。
const ClientNotBoundReason = "client_not_bound"

// AssignedScopes は、candidates のうち server に登録され、主体と行為者の全員が現在の割当で持つスコープを返す。
// assigned は接続先を使えるかを表し、スコープを登録していない接続先では全員が「すべて」の割当を持つことを、
// 登録した接続先ではスコープが一つ以上残ることを表す (REQ-OAUTH2-124)。
func AssignedScopes(
	ctx context.Context, relations accessports.RelationChecker, server *oauthdomain.McpResourceServer,
	subject accessports.PrincipalRef, actors []accessports.PrincipalRef, candidates []string,
) (held []string, assigned bool, err error) {
	if relations == nil {
		return nil, false, ErrAssignmentsUnavailable
	}
	permitted := func(scope string) (bool, error) {
		decision, err := relations.CheckRelation(ctx, accessports.RelationCheck{
			TenantID: server.TenantID, ResourceType: spec.ResourceTypeMcpOperation, ResourceID: server.ID,
			Relation: spec.RelationMcpUse, Scope: scope, Subject: subject, Actors: actors,
		})
		if err != nil {
			return false, errors.Join(ErrAssignmentsUnavailable, err)
		}
		return decision.Permitted, nil
	}
	registered := slices.DeleteFunc(slices.Clone(candidates), func(scope string) bool { return !slices.Contains(server.Scopes, scope) })
	// 全員が「すべて」を持つ割当が普通なので、先に一度だけ確かめて、スコープごとの判定を省く。
	all, err := permitted("")
	if err != nil {
		return nil, false, err
	}
	if all {
		return registered, len(server.Scopes) == 0 || len(registered) > 0, nil
	}
	for _, scope := range registered {
		ok, err := permitted(scope)
		if err != nil {
			return nil, false, err
		}
		if ok {
			held = append(held, scope)
		}
	}
	return held, len(held) > 0, nil
}

// ScopeNarrower は、接続先宛てのトークンのスコープを、主体と行為者の現在の割当に絞る
// (REQ-OAUTH2-124、REQ-OAUTH2-125)。RequestingAgentID は、トークンを要求したクライアントに束縛した Agent で、
// 発行器が agent_chain に加える Agent と同じものである。
type ScopeNarrower struct {
	Servers           oauthports.McpResourceServerRepository
	Relations         accessports.RelationChecker
	RequestingAgentID string
	// Applications は、Agent に束縛していないクライアントに関連付いた Application を確かめる (REQ-OAUTH2-147)。
	Applications ClientApplications
}

// RequireBoundClient は、要求したクライアントが Agent かアプリケーションに結び付いていることを確かめ、なければ
// ErrClientNotBound を、確かめられなければ ErrAssignmentsUnavailable を返す (REQ-OAUTH2-147)。
func (n ScopeNarrower) RequireBoundClient(ctx context.Context, clientID string) error {
	if n.RequestingAgentID != "" {
		return nil
	}
	if n.Applications == nil {
		return ErrAssignmentsUnavailable
	}
	bound, err := n.Applications.HasApplication(ctx, tenantports.TenantID(ctx), appdomain.ApplicationProtocolOIDC, clientID)
	if err != nil {
		return errors.Join(ErrAssignmentsUnavailable, err)
	}
	if !bound {
		return ErrClientNotBound
	}
	return nil
}

// ScopePrincipal は割当を判定するトークンの主体の材料である。発行の入力と同じ値を渡す。
type ScopePrincipal struct {
	// Sub はトークンの sub。ClientID と等しく Agent がなければ、利用者でも Agent でもない主体である。
	Sub        string
	ClientID   string
	AgentID    string
	AgentChain []string
}

// PrincipalOf は発行の入力から割当を判定する主体の材料を作る。
func PrincipalOf(in oauthports.AccessTokenInput) ScopePrincipal {
	principal := ScopePrincipal{Sub: in.Sub, AgentID: in.AgentID, AgentChain: in.AgentChain}
	if in.Client != nil {
		principal.ClientID = in.Client.ClientID
	}
	return principal
}

// protocolScopes は接続先への権限ではないスコープで、接続先の登録と割当で絞らない。
var protocolScopes = []string{"openid", oauthdomain.OfflineAccessScope}

// Narrow は、scopes を audiences のすべての接続先で主体と行為者の全員が使えるものに絞って返す。audiences が
// なければ変えない。要求したクライアントに結び付きがなければ ErrClientNotBound を、どれかの接続先が Active でないか、使えるスコープがなければ ErrNotAssigned を、判定を
// 完了できなければ ErrAssignmentsUnavailable を返す。
func (n ScopeNarrower) Narrow(ctx context.Context, audiences []string, principal ScopePrincipal, scopes []string) ([]string, error) {
	if len(audiences) == 0 {
		return scopes, nil
	}
	if n.Servers == nil {
		return nil, ErrAssignmentsUnavailable
	}
	// 利用者でも Agent でもない主体は割当を持てないので、結び付きによらず割当の不足として拒否する。
	if _, _, ok := n.principals(principal); ok {
		if err := n.RequireBoundClient(ctx, principal.ClientID); err != nil {
			return nil, err
		}
	}
	tenantID := tenantports.TenantID(ctx)
	registered, denied := map[string]bool{}, map[string]bool{}
	for _, audience := range audiences {
		server, err := n.Servers.FindByResource(ctx, tenantID, audience)
		if err != nil {
			return nil, errors.Join(ErrAssignmentsUnavailable, err)
		}
		if server == nil || !server.IsActive() {
			return nil, ErrNotAssigned
		}
		held, err := n.NarrowFor(ctx, server, principal, scopes)
		if err != nil {
			return nil, err
		}
		// 複数の宛先が同じ名前のスコープを登録していれば、そのすべてで許したものだけを残す。
		for _, scope := range server.Scopes {
			registered[scope] = true
			if !slices.Contains(held, scope) {
				denied[scope] = true
			}
		}
	}
	narrowed := slices.DeleteFunc(slices.Clone(scopes), func(scope string) bool {
		return !slices.Contains(protocolScopes, scope) && (!registered[scope] || denied[scope])
	})
	if len(registered) > 0 && !slices.ContainsFunc(narrowed, func(scope string) bool { return registered[scope] }) {
		return nil, ErrNotAssigned
	}
	return narrowed, nil
}

// NarrowFor は、解決済みの接続先について、scopes のうち使えるスコープだけを返す。接続先を使えなければ
// ErrNotAssigned を返す。
func (n ScopeNarrower) NarrowFor(ctx context.Context, server *oauthdomain.McpResourceServer, principal ScopePrincipal, scopes []string) ([]string, error) {
	subject, actors, ok := n.principals(principal)
	if !ok {
		return nil, ErrNotAssigned
	}
	held, assigned, err := AssignedScopes(ctx, n.Relations, server, subject, actors, scopes)
	if err != nil {
		return nil, err
	}
	if !assigned {
		return nil, ErrNotAssigned
	}
	return held, nil
}

// principals は評価と同じ規則で、主体と行為者の Agent を導く (resource-access の主体と行為者の表)。
// 利用者でも Agent でもない主体なら ok は false で、割当を持てない。
func (n ScopeNarrower) principals(p ScopePrincipal) (accessports.PrincipalRef, []accessports.PrincipalRef, bool) {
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

// BindingOAuthError は、RequireBoundClient のエラーをトークンの要求への応答に写す。
func BindingOAuthError(err error) error {
	switch {
	case errors.Is(err, ErrAssignmentsUnavailable):
		return NewOAuthError("temporarily_unavailable", "The assignments of the resource are unavailable.")
	case errors.Is(err, ErrClientNotBound):
		return NewOAuthError("invalid_target", "The client is not allowed to access the resource.")
	default:
		return err
	}
}

// NarrowIssuance は発行の入力のスコープを絞り、絞り済みの印を付ける (REQ-OAUTH2-124、REQ-OAUTH2-125)。
// 割当を読めなければ temporarily_unavailable を、接続先を使えなければ emptyCode (トークンの要求では
// invalid_scope、更新では invalid_grant) の OAuthError を返す。
func (n ScopeNarrower) NarrowIssuance(ctx context.Context, in *oauthports.AccessTokenInput, emptyCode string) error {
	narrowed, err := n.Narrow(ctx, in.Audiences, PrincipalOf(*in), in.Scopes)
	switch {
	case errors.Is(err, ErrAssignmentsUnavailable), errors.Is(err, ErrClientNotBound):
		return BindingOAuthError(err)
	case errors.Is(err, ErrNotAssigned):
		return NewOAuthError(emptyCode, "The subject is assigned none of the requested scopes of the resource.")
	case err != nil:
		return err
	}
	in.Scopes, in.ScopesNarrowed = narrowed, true
	return nil
}

// ExceedsClientScopes は、scopes がクライアントの登録を超えるかを返す。接続先を指す要求のスコープは、クライアントの
// 登録の外でも要求でき、接続先の登録と割当が上限を決める (REQ-OAUTH2-124)。呼び出し側は、接続先の登録と別に照合する。
// offline_access は接続先への権限ではないので、つねにクライアントの登録を求める。
func ExceedsClientScopes(client *oauthdomain.OAuth2Client, namesResource bool, scopes []string) bool {
	declared := strings.Fields(client.Scope)
	return slices.ContainsFunc(scopes, func(scope string) bool {
		return !slices.Contains(declared, scope) && (!namesResource || scope == oauthdomain.OfflineAccessScope)
	})
}

// RequestableScopes は、要求の時点で宛先が決まらないグラントが scopes を受け付けてよいかを返す。クライアントの登録に
// ないスコープは、どれかの Active な接続先が登録していれば受け付け、宛先が決まった発行で改めて照合する (REQ-OAUTH2-124)。
func RequestableScopes(ctx context.Context, servers oauthports.McpResourceServerRepository, client *oauthdomain.OAuth2Client, scopes []string) (bool, error) {
	if !ExceedsClientScopes(client, false, scopes) {
		return true, nil
	}
	if ExceedsClientScopes(client, true, scopes) || servers == nil {
		return false, nil
	}
	known, err := servers.ListAll(ctx, client.TenantID)
	if err != nil {
		return false, err
	}
	var registered []string
	for _, server := range known {
		if server.IsActive() {
			registered = append(registered, server.Scopes...)
		}
	}
	declared := strings.Fields(client.Scope)
	return !slices.ContainsFunc(scopes, func(scope string) bool {
		return !slices.Contains(declared, scope) && !slices.Contains(registered, scope)
	}), nil
}
