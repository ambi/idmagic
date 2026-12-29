package usecases

import (
	"context"
	"errors"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
)

// BoundApplicationStatus は、クライアントに関連付いた Application が有効かを答える Application の口である。
type BoundApplicationStatus interface {
	// BoundApplicationActive は、関連付いた Application が有効か、関連付いた Application がなければ true を返す。
	BoundApplicationActive(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey string) (bool, error)
	ClientApplications
}

// ClientApplications は、クライアントに関連付いた Application があるかを答える Application の口である。
type ClientApplications interface {
	HasApplication(ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType, bindingKey string) (bool, error)
}

// AgentDelegation は、Agent がユーザーの代理で動いてよいかを判定する (REQ-OAUTH2-122、REQ-OAUTH2-142)。
// Agents がなければ、どのクライアントも Agent として扱わない。ほかの依存の不足は、許可せずに error とする。
type AgentDelegation struct {
	Agents       agentports.AgentRepository
	Users        userports.UserRepository
	Groups       groupports.GroupRepository
	Applications BoundApplicationStatus
	Servers      oauthports.McpResourceServerRepository
	Relations    accessports.RelationChecker
	Policies     policyports.AgentSignInPolicyRepository
	Defaults     policyports.DefaultSignInPolicyRepository
	// UserRisks が nil なら、利用者のリスクを条件にした規則を、条件を満たしたものとして評価する。
	UserRisks policyports.UserRisks
}

var errAgentDelegationUnavailable = errors.New("agent delegation: a dependency is unavailable")

// Agent は、クライアントに束縛した Agent を返す。束縛がなければ nil を返す。
func (d AgentDelegation) Agent(ctx context.Context, tenantID, clientID string) (*agentdomain.Agent, error) {
	if d.Agents == nil || clientID == "" {
		return nil, nil //nolint:nilnil // 束縛がないことはエラーではない。
	}
	return d.Agents.FindByClientID(ctx, tenantID, clientID)
}

// CheckAssignments は、resource が Active な MCP サーバーを指し、ユーザーと Agent の両方がその MCP サーバーに
// 共通して許すスコープを持つかを確かめ、拒否する OAuth のエラーを返す。空文字列は通過を表す。読み取りの失敗は error として返し、許可へ倒さない。
func (d AgentDelegation) CheckAssignments(ctx context.Context, agent *agentdomain.Agent, sub, resource string) (string, error) {
	if resource == "" {
		return "invalid_target", nil
	}
	if d.Servers == nil {
		return "", errAgentDelegationUnavailable
	}
	server, err := d.Servers.FindByResource(ctx, agent.TenantID, resource)
	if err != nil {
		return "", err
	}
	return d.checkServer(ctx, agent, sub, server)
}

func (d AgentDelegation) checkServer(ctx context.Context, agent *agentdomain.Agent, sub string, server *oauthdomain.McpResourceServer) (string, error) {
	if server == nil || !server.IsActive() {
		return "access_denied", nil
	}
	_, assigned, err := AssignedScopes(ctx, d.Relations, server, accessports.PrincipalRef{Type: "user", ID: sub},
		[]accessports.PrincipalRef{{Type: oauthdomain.PrincipalTypeAgent, ID: agent.ID}}, server.Scopes)
	if err != nil {
		return "", err
	}
	if !assigned {
		return "access_denied", nil
	}
	return "", nil
}

// AllowsAccessTokenUse は、発行済みのアクセストークンの使用を続けてよいかを返す (REQ-OAUTH2-116)。割当を
// 確かめるのは MCP サーバー宛てのトークンだけである。ほかの宛先のトークンは MCP サーバーで使えない。
func (d AgentDelegation) AllowsAccessTokenUse(ctx context.Context, agent *agentdomain.Agent, clientID, sub, resource string) (bool, error) {
	if resource != "" && d.Servers != nil {
		server, err := d.Servers.FindByResource(ctx, agent.TenantID, resource)
		if err != nil {
			return false, err
		}
		if server != nil {
			refusal, err := d.checkServer(ctx, agent, sub, server)
			if err != nil || refusal != "" {
				return false, err
			}
		}
	}
	return d.applicationActive(ctx, agent.TenantID, clientID)
}

// AllowsUnboundUse は、Agent に束縛していないクライアントの、resource 宛てのトークンの使用を続けてよいかを返す。
// MCP サーバー宛てなら Application への関連付けを求める (REQ-OAUTH2-147)。
func (d AgentDelegation) AllowsUnboundUse(ctx context.Context, tenantID, clientID, resource string) (bool, error) {
	if resource == "" || d.Servers == nil {
		return true, nil
	}
	server, err := d.Servers.FindByResource(ctx, tenantID, resource)
	if err != nil || server == nil {
		return err == nil, err
	}
	if d.Applications == nil {
		return false, errAgentDelegationUnavailable
	}
	return d.Applications.HasApplication(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID)
}

// AllowsRefresh は、リフレッシュトークンの使用を続けてよいかを返す (REQ-OAUTH2-116)。MCP サーバーを指さない
// リフレッシュトークンは Agent に発行しないので、束縛の前に発行したものとして拒否する。
func (d AgentDelegation) AllowsRefresh(ctx context.Context, agent *agentdomain.Agent, clientID, sub, resource string) (bool, error) {
	refusal, err := d.CheckAssignments(ctx, agent, sub, resource)
	if err != nil || refusal != "" {
		return false, err
	}
	return d.applicationActive(ctx, agent.TenantID, clientID)
}

func (d AgentDelegation) applicationActive(ctx context.Context, tenantID, clientID string) (bool, error) {
	if d.Applications == nil {
		return true, nil
	}
	return d.Applications.BoundApplicationActive(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID)
}

// EvaluateSignIn は、Agent、所有者、関連付いた Application の状態と、Agent のサインインポリシーを評価する。
// 割当は確かめないので、呼び出し側が CheckAssignments で確かめる。
func (d AgentDelegation) EvaluateSignIn(
	ctx context.Context, agent *agentdomain.Agent, clientID, sub string, authn policydomain.SignInAuthentication, clientIP string,
) (appdomain.ApplicationAccessDecision, error) {
	refused := func(reason string) (appdomain.ApplicationAccessDecision, error) {
		return appdomain.ApplicationAccessDecision{Reason: reason}, nil
	}
	if !agent.IsActive() {
		return refused("agent is not active")
	}
	ownerActive, err := AgentOwnerIsActive(ctx, d.Users, d.Groups, agent)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	if !ownerActive {
		return refused("agent owner is not active")
	}
	applicationActive, err := d.applicationActive(ctx, agent.TenantID, clientID)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	if !applicationActive {
		return refused("application is disabled")
	}
	rules, err := d.EffectiveSignInRules(ctx, agent)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	userRisk, err := policyports.UserRiskForRules(ctx, d.UserRisks, rules, agent.TenantID, sub)
	if err != nil {
		return appdomain.ApplicationAccessDecision{}, err
	}
	evaluation := policydomain.EvaluateSignInRules(rules, authn, userRisk, clientIP, clock.Now())
	return appdomain.ApplicationAccessDecision{
		Allowed:        evaluation.Decision == policydomain.PolicyAllow,
		StepUpRequired: evaluation.Decision == policydomain.PolicyStepUpRequired, Reason: evaluation.Reason,
		TrustedDeviceAllowed: evaluation.TrustedDeviceAllowed, EnrollmentAllowed: evaluation.EnrollmentAllowed,
		PasswordChangeRequired: evaluation.Decision == policydomain.PolicyPasswordChangeRequired,
	}, nil
}

// EffectiveSignInRules は、Agent の規則か、なければテナントのデフォルトの規則を返す (REQ-OAUTH2-142)。
func (d AgentDelegation) EffectiveSignInRules(ctx context.Context, agent *agentdomain.Agent) ([]policydomain.SignInRule, error) {
	if d.Policies == nil || d.Defaults == nil {
		return nil, errAgentDelegationUnavailable
	}
	policy, err := d.Policies.Get(ctx, agent.TenantID, agent.ID)
	if err != nil {
		return nil, err
	}
	def, err := d.Defaults.Get(ctx, agent.TenantID)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return policydomain.OverriddenRules(def, nil), nil
	}
	return policydomain.OverriddenRules(def, policy.Rules), nil
}
