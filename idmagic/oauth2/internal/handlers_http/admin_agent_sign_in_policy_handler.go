// Agent のサインインポリシーの管理 API (REQ-OAUTH2-142)。参照は agents:read、変更は agents:write で守る。
package handlers_http

import (
	"context"
	"errors"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyusecases "github.com/ambi/idmagic/idmagic/signinpolicy/usecases"

	"github.com/labstack/echo/v5"
)

type agentSignInPolicyRequest struct {
	Rules []policydomain.SignInRule `json:"rules"`
}

type agentSignInPolicyResponse struct {
	AgentID   string                    `json:"agent_id"`
	Rules     []policyusecases.RuleView `json:"rules"`
	CreatedAt time.Time                 `json:"created_at"`
	UpdatedAt time.Time                 `json:"updated_at"`
}

type tenantDefaultSignInPolicyResponse struct {
	TenantID  string                    `json:"tenant_id"`
	Rules     []policyusecases.RuleView `json:"rules"`
	CreatedAt time.Time                 `json:"created_at"`
	UpdatedAt time.Time                 `json:"updated_at"`
}

type agentSignInPolicySetResponse struct {
	Policy            agentSignInPolicyResponse         `json:"policy"`
	TenantDefault     tenantDefaultSignInPolicyResponse `json:"tenant_default"`
	EffectiveRules    []policyusecases.RuleView         `json:"effective_rules"`
	WeakerThanDefault bool                              `json:"weaker_than_default"`
}

func toAgentSignInPolicySetResponse(set policyusecases.AgentSignInPolicySet) agentSignInPolicySetResponse {
	return agentSignInPolicySetResponse{
		Policy: agentSignInPolicyResponse{
			AgentID: set.Policy.AgentID, Rules: policyusecases.RuleViews(set.Policy.Rules),
			CreatedAt: set.Policy.CreatedAt, UpdatedAt: set.Policy.UpdatedAt,
		},
		TenantDefault: tenantDefaultSignInPolicyResponse{
			TenantID: set.TenantDefault.TenantID, Rules: policyusecases.RuleViews(set.TenantDefault.Rules),
			CreatedAt: set.TenantDefault.CreatedAt, UpdatedAt: set.TenantDefault.UpdatedAt,
		},
		EffectiveRules: policyusecases.RuleViews(set.EffectiveRules), WeakerThanDefault: set.WeakerThanDefault,
	}
}

// AgentExists は SignInPolicy が Agent の実在だけを確かめる口である。
func (d Deps) AgentExists(ctx context.Context, tenantID, agentID string) (bool, error) {
	return d.agentInTenant(ctx, tenantID, agentID)
}

func (d Deps) agentSignInPolicyDeps() policyusecases.AgentSignInPolicyDeps {
	return policyusecases.AgentSignInPolicyDeps{
		Agents: d, Policies: d.AgentSignInPolicyRepo, Defaults: d.DefaultSignInPolicyRepo, Emit: d.Emit,
	}
}

func (d Deps) handleGetAdminAgentSignInPolicy(c *echo.Context) error {
	r := contract.GetAdminAgentSignInPolicy{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	set, err := policyusecases.GetAgentSignInPolicy(c.Request().Context(), d.agentSignInPolicyDeps(), c.Param("agent_id"))
	if errors.Is(err, policyusecases.ErrAgentNotFound) {
		return r.Status404(c, problemAgentNotFound)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(toAgentSignInPolicySetResponse(set)))
}

func (d Deps) handleUpdateAdminAgentSignInPolicy(c *echo.Context) error {
	r := contract.UpdateAdminAgentSignInPolicy{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req agentSignInPolicyRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	set, err := policyusecases.UpdateAgentSignInPolicy(c.Request().Context(), d.agentSignInPolicyDeps(), policyusecases.UpdateAgentSignInPolicyInput{
		CheckCurrent: func(current policyusecases.AgentSignInPolicySet) error {
			return condition.Check(toAgentSignInPolicySetResponse(current))
		},
		ActorUserID: actor.ID, AgentID: c.Param("agent_id"), Rules: req.Rules, Now: clock.Now(),
	})
	switch {
	case errors.Is(err, policyusecases.ErrInvalidSignInPolicy):
		return r.Status400(c, contract.Problem("invalid_sign_in_policy", err.Error()))
	case errors.Is(err, policyusecases.ErrAgentNotFound):
		return r.Status404(c, problemAgentNotFound)
	case err != nil:
		return err
	}
	return r.Status200(c, contract.ETagJSON(toAgentSignInPolicySetResponse(set)))
}
