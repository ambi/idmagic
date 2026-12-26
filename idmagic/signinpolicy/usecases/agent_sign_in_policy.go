package usecases

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ErrAgentNotFound は、テナントに存在しない Agent のポリシーを求められたことを表す。
var ErrAgentNotFound = errors.New("agent not found")

// AgentSignInPolicyDeps は Agent のポリシーの取得と更新の依存である。どれも省けない。
type AgentSignInPolicyDeps struct {
	Agents   policyports.AgentLookup
	Policies policyports.AgentSignInPolicyRepository
	Defaults policyports.DefaultSignInPolicyRepository
	Emit     func(spec.DomainEvent)
}

// AgentSignInPolicySet は、Agent の規則、テナントのデフォルト、実効の規則を分けて表す (REQ-OAUTH2-142)。
type AgentSignInPolicySet struct {
	Policy            *policydomain.AgentSignInPolicy
	TenantDefault     *policydomain.TenantDefaultSignInPolicy
	EffectiveRules    []policydomain.SignInRule
	WeakerThanDefault bool
}

func newAgentSignInPolicySet(policy *policydomain.AgentSignInPolicy, def *policydomain.TenantDefaultSignInPolicy) AgentSignInPolicySet {
	return AgentSignInPolicySet{
		Policy: policy, TenantDefault: def,
		EffectiveRules:    policydomain.OverriddenRules(def, policy.Rules),
		WeakerThanDefault: rulesWeakerThanDefault(def, policy.Rules),
	}
}

// GetAgentSignInPolicy は Agent のポリシーを返す。未設定なら空の規則を返す。
func GetAgentSignInPolicy(ctx context.Context, deps AgentSignInPolicyDeps, agentID string) (AgentSignInPolicySet, error) {
	tenantID := tenantports.TenantID(ctx)
	if err := ensureAgentExists(ctx, deps.Agents, tenantID, agentID); err != nil {
		return AgentSignInPolicySet{}, err
	}
	policy, err := deps.Policies.Get(ctx, tenantID, agentID)
	if err != nil {
		return AgentSignInPolicySet{}, err
	}
	def, err := GetDefaultSignInPolicy(ctx, SignInPolicyDeps{DefaultRepo: deps.Defaults})
	if err != nil {
		return AgentSignInPolicySet{}, err
	}
	return newAgentSignInPolicySet(orEmptyAgentPolicy(policy, tenantID, agentID), def), nil
}

type UpdateAgentSignInPolicyInput struct {
	// CheckCurrent は、読んだときの内容から変わっていないかを、保存と同じ排他の中で確かめる。
	CheckCurrent func(AgentSignInPolicySet) error
	ActorUserID  string
	AgentID      string
	Rules        []policydomain.SignInRule
	Now          time.Time
}

// UpdateAgentSignInPolicy は Agent のポリシーを置き換える。空の規則で保存するとテナントのデフォルトに戻る。
func UpdateAgentSignInPolicy(ctx context.Context, deps AgentSignInPolicyDeps, in UpdateAgentSignInPolicyInput) (AgentSignInPolicySet, error) {
	tenantID := tenantports.TenantID(ctx)
	if err := ensureAgentExists(ctx, deps.Agents, tenantID, in.AgentID); err != nil {
		return AgentSignInPolicySet{}, err
	}
	rules := slices.Clone(in.Rules)
	if err := ValidateSignInPolicyRulesAt(rules, in.Now); err != nil {
		return AgentSignInPolicySet{}, err
	}
	def, err := GetDefaultSignInPolicy(ctx, SignInPolicyDeps{DefaultRepo: deps.Defaults})
	if err != nil {
		return AgentSignInPolicySet{}, err
	}
	now := adminNow(in.Now)
	policy, err := deps.Policies.Update(ctx, tenantID, in.AgentID, func(existing *policydomain.AgentSignInPolicy) (*policydomain.AgentSignInPolicy, error) {
		if in.CheckCurrent != nil {
			if err := in.CheckCurrent(newAgentSignInPolicySet(orEmptyAgentPolicy(existing, tenantID, in.AgentID), def)); err != nil {
				return nil, err
			}
		}
		updated := &policydomain.AgentSignInPolicy{TenantID: tenantID, AgentID: in.AgentID, Rules: rules, CreatedAt: now, UpdatedAt: now}
		if existing != nil {
			updated.CreatedAt = existing.CreatedAt
		}
		return updated, nil
	})
	if err != nil {
		return AgentSignInPolicySet{}, err
	}
	emit(deps.Emit, &policydomain.AgentSignInPolicyUpdated{
		At: policy.UpdatedAt, TenantID: tenantID, ActorUserID: in.ActorUserID, AgentID: in.AgentID,
	})
	return newAgentSignInPolicySet(orEmptyAgentPolicy(policy, tenantID, in.AgentID), def), nil
}

func orEmptyAgentPolicy(policy *policydomain.AgentSignInPolicy, tenantID, agentID string) *policydomain.AgentSignInPolicy {
	if policy == nil {
		policy = &policydomain.AgentSignInPolicy{TenantID: tenantID, AgentID: agentID}
	}
	if policy.Rules == nil {
		policy.Rules = []policydomain.SignInRule{}
	}
	return policy
}

func ensureAgentExists(ctx context.Context, agents policyports.AgentLookup, tenantID, agentID string) error {
	exists, err := agents.AgentExists(ctx, tenantID, agentID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrAgentNotFound
	}
	return nil
}
