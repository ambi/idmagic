package db_postgres

import (
	"context"
	"encoding/json"
	"errors"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/jackc/pgx/v5"
)

// AgentSignInPolicyRepository は Agent の sign-in policy を PostgreSQL に永続化する。
type AgentSignInPolicyRepository struct{ Pool sharedpg.DB }

func (r *AgentSignInPolicyRepository) Get(ctx context.Context, tenantID, agentID string) (*policydomain.AgentSignInPolicy, error) {
	row, err := New(r.Pool).GetAgentSignInPolicy(ctx, GetAgentSignInPolicyParams{TenantID: tenantID, AgentID: agentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	policy := &policydomain.AgentSignInPolicy{
		TenantID: row.TenantID, AgentID: row.AgentID, Rules: []policydomain.SignInRule{},
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.Rules, &policy.Rules); err != nil {
		return nil, err
	}
	return policy, nil
}

// Update は、Agent の行を固定してから現在の値に変更を適用する。同じ Agent への同時の更新は直列になる。
func (r *AgentSignInPolicyRepository) Update(ctx context.Context, tenantID, agentID string, change func(*policydomain.AgentSignInPolicy) (*policydomain.AgentSignInPolicy, error)) (*policydomain.AgentSignInPolicy, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*policydomain.AgentSignInPolicy, error) {
		if _, err := New(tx).LockAgentForPolicy(ctx, LockAgentForPolicyParams{TenantID: tenantID, ID: agentID}); err != nil {
			return nil, err
		}
		bound := &AgentSignInPolicyRepository{Pool: sharedpg.BindTransaction(tx)}
		current, err := bound.Get(ctx, tenantID, agentID)
		if err != nil {
			return nil, err
		}
		updated, err := change(current)
		if err != nil {
			return nil, err
		}
		rules := updated.Rules
		if rules == nil {
			rules = []policydomain.SignInRule{}
		}
		encoded, err := json.Marshal(rules)
		if err != nil {
			return nil, err
		}
		return updated, New(tx).UpsertAgentSignInPolicy(ctx, UpsertAgentSignInPolicyParams{
			AgentID: agentID, Rules: encoded, CreatedAt: updated.CreatedAt, UpdatedAt: updated.UpdatedAt,
		})
	})
}
