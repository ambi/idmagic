// Agent のガードレールの管理 API (REQ-OAUTH2-077)。参照は agents:read、変更は agents:write で守る。
package handlers_http

import (
	"context"
	"errors"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type agentGuardrailRequest struct {
	oauthdomain.AgentGuardrailLimits
	ExpectedVersion *string `json:"expected_version"`
}

type agentGuardrailResponse struct {
	agentGuardrailLimitsResponse
	AgentID   string    `json:"agent_id,omitempty"`
	Version   string    `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

type agentGuardrailSetResponse struct {
	Agent         *agentGuardrailResponse `json:"agent,omitempty"`
	TenantDefault *agentGuardrailResponse `json:"tenant_default,omitempty"`
}

func toAgentGuardrailResponse(policy *oauthdomain.AgentGuardrailPolicy) *agentGuardrailResponse {
	if policy == nil {
		return nil
	}
	return &agentGuardrailResponse{agentGuardrailLimitsResponse: toAgentGuardrailLimitsResponse(policy.AgentGuardrailLimits), AgentID: policy.AgentID, Version: policy.Version(), UpdatedAt: policy.UpdatedAt}
}

// agentInTenant は対象の Agent が要求のテナントにあるかを返す。別のテナントの Agent は存在しないものとして扱う。
func (d Deps) agentInTenant(ctx context.Context, tenantID, agentID string) (bool, error) {
	if d.AgentRepo == nil {
		return false, nil
	}
	agent, err := d.AgentRepo.FindByID(ctx, tenantID, agentID)
	return agent != nil, err
}

var problemAgentNotFound = contract.Problem("agent_not_found", "The agent does not exist.")

// guardrailSaveResponses は、ガードレールを保存する操作の型が満たす。
type guardrailSaveResponses interface {
	Status200(c *echo.Context, body contract.Body) error
	Status400(c *echo.Context, body contract.Body) error
	Status409(c *echo.Context, body contract.Body) error
}

// guardrailDeleteResponses は、ガードレールを削除する操作の型が満たす。
type guardrailDeleteResponses interface {
	Status204(c *echo.Context, body contract.Body) error
}

func (d Deps) handleGetAdminAgentGuardrailPolicy(c *echo.Context) error {
	r := contract.GetAdminAgentGuardrailPolicy{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx, tenantID, agentID := c.Request().Context(), support.RequestTenantID(c), c.Param("agent_id")
	found, err := d.agentInTenant(ctx, tenantID, agentID)
	if err != nil {
		return err
	}
	if !found {
		return r.Status404(c, problemAgentNotFound)
	}
	policy, err := d.AgentGuardrailPolicies.Find(ctx, tenantID, agentID)
	if err != nil {
		return err
	}
	tenantDefault, err := d.AgentGuardrailPolicies.Find(ctx, tenantID, "")
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(agentGuardrailSetResponse{Agent: toAgentGuardrailResponse(policy), TenantDefault: toAgentGuardrailResponse(tenantDefault)}))
}

func (d Deps) handleGetAdminAgentGuardrailDefault(c *echo.Context) error {
	r := contract.GetAdminAgentGuardrailDefault{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantDefault, err := d.AgentGuardrailPolicies.Find(c.Request().Context(), support.RequestTenantID(c), "")
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(agentGuardrailSetResponse{TenantDefault: toAgentGuardrailResponse(tenantDefault)}))
}

func (d Deps) handlePutAdminAgentGuardrailPolicy(c *echo.Context) error {
	r := contract.PutAdminAgentGuardrailPolicy{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	principal, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	agentID := c.Param("agent_id")
	found, err := d.agentInTenant(c.Request().Context(), support.RequestTenantID(c), agentID)
	if err != nil {
		return err
	}
	if !found {
		return r.Status404(c, problemAgentNotFound)
	}
	return d.saveAgentGuardrail(c, r, principal.ID, agentID)
}

func (d Deps) handlePutAdminAgentGuardrailDefault(c *echo.Context) error {
	r := contract.PutAdminAgentGuardrailDefault{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	principal, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return d.saveAgentGuardrail(c, r, principal.ID, "")
}

func (d Deps) saveAgentGuardrail(c *echo.Context, r guardrailSaveResponses, actorUserID, agentID string) error {
	var req agentGuardrailRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil || req.ExpectedVersion == nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body with expected_version is required."))
	}
	if err := req.Validate(); err != nil {
		return r.Status400(c, contract.Problem("invalid_agent_guardrail", "The guardrail policy is invalid."))
	}
	tenantID := support.RequestTenantID(c)
	now := clock.Now()
	policy := &oauthdomain.AgentGuardrailPolicy{TenantID: tenantID, AgentID: agentID, AgentGuardrailLimits: req.AgentGuardrailLimits, UpdatedAt: now}
	err := d.AgentGuardrailPolicies.Save(c.Request().Context(), policy, *req.ExpectedVersion)
	if errors.Is(err, oauthports.ErrAgentGuardrailConflict) {
		return r.Status409(c, contract.Problem("agent_guardrail_conflict", "The guardrail policy was changed by another request."))
	}
	if err != nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&oauthdomain.AgentGuardrailPolicyChanged{At: now, TenantID: tenantID, AgentID: agentID, ActorUserID: actorUserID, Version: policy.Version(), Limits: &policy.AgentGuardrailLimits})
	}
	return r.Status200(c, contract.JSON(toAgentGuardrailResponse(policy)))
}

func (d Deps) handleDeleteAdminAgentGuardrailPolicy(c *echo.Context) error {
	r := contract.DeleteAdminAgentGuardrailPolicy{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	principal, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	agentID := c.Param("agent_id")
	found, err := d.agentInTenant(c.Request().Context(), support.RequestTenantID(c), agentID)
	if err != nil {
		return err
	}
	if !found {
		return r.Status404(c, problemAgentNotFound)
	}
	return d.deleteAgentGuardrail(c, r, principal.ID, agentID)
}

func (d Deps) handleDeleteAdminAgentGuardrailDefault(c *echo.Context) error {
	r := contract.DeleteAdminAgentGuardrailDefault{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	principal, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return d.deleteAgentGuardrail(c, r, principal.ID, "")
}

func (d Deps) deleteAgentGuardrail(c *echo.Context, r guardrailDeleteResponses, actorUserID, agentID string) error {
	tenantID := support.RequestTenantID(c)
	if err := d.AgentGuardrailPolicies.Delete(c.Request().Context(), tenantID, agentID); err != nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&oauthdomain.AgentGuardrailPolicyChanged{At: clock.Now(), TenantID: tenantID, AgentID: agentID, ActorUserID: actorUserID})
	}
	return r.Status204(c, contract.NoContent())
}
