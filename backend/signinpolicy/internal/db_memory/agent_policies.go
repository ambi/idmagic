package db_memory

import (
	"context"
	"slices"
	"sync"

	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"
	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
)

func cloneAgentSignInPolicy(policy *policydomain.AgentSignInPolicy) *policydomain.AgentSignInPolicy {
	if policy == nil {
		return nil
	}
	cloned := *policy
	cloned.Rules = slices.Clone(policy.Rules)
	return &cloned
}

// AgentSignInPolicyRepository は Agent の sign-in policy をメモリに保存する。
type AgentSignInPolicyRepository struct {
	mu       sync.RWMutex
	policies map[string]*policydomain.AgentSignInPolicy // key: sharedmem.ScopedKey(tenant_id, agent_id)
}

func NewAgentSignInPolicyRepository() *AgentSignInPolicyRepository {
	return &AgentSignInPolicyRepository{policies: map[string]*policydomain.AgentSignInPolicy{}}
}

func (r *AgentSignInPolicyRepository) Get(_ context.Context, tenantID, agentID string) (*policydomain.AgentSignInPolicy, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneAgentSignInPolicy(r.policies[sharedmem.ScopedKey(tenantID, agentID, kernel.DefaultTenantID)]), nil
}

func (r *AgentSignInPolicyRepository) Update(_ context.Context, tenantID, agentID string, change func(*policydomain.AgentSignInPolicy) (*policydomain.AgentSignInPolicy, error)) (*policydomain.AgentSignInPolicy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, agentID, kernel.DefaultTenantID)
	updated, err := change(cloneAgentSignInPolicy(r.policies[key]))
	if err != nil {
		return nil, err
	}
	r.policies[key] = cloneAgentSignInPolicy(updated)
	return cloneAgentSignInPolicy(updated), nil
}
