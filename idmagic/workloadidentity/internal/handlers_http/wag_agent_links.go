package handlers_http

import (
	"errors"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
	"github.com/labstack/echo/v5"
)

type wagAgentLinkCreateRequest struct {
	ProviderID string                          `json:"provider_id"`
	AgentID    string                          `json:"agent_id"`
	Subject    *string                         `json:"subject"`
	Claims     *[]workloaddomain.WAGClaimMatch `json:"claims"`
}

type wagAgentLinkUpdateRequest struct {
	AgentID *string `json:"agent_id"`
	Enabled *bool   `json:"enabled"`
}

type wagAgentLinkResponse struct {
	ID         string `json:"id"`
	ProviderID string `json:"provider_id"`
	AgentID    string `json:"agent_id,omitempty"`
	Subject    string `json:"subject,omitempty"`
	// Claims は、条件の対応付けでは空でも載せる。空の配列が発行元の全体を表すためである。
	Claims    *[]workloaddomain.WAGClaimMatch `json:"claims,omitempty"`
	Enabled   bool                            `json:"enabled"`
	CreatedAt time.Time                       `json:"created_at"`
	UpdatedAt time.Time                       `json:"updated_at"`
}

type wagAgentLinksResponse struct {
	AgentLinks []wagAgentLinkResponse `json:"agent_links"`
}

func toWAGAgentLinkResponse(l workloaddomain.WAGAgentLink) wagAgentLinkResponse {
	out := wagAgentLinkResponse{
		ID: l.ID, ProviderID: l.ProviderID, AgentID: l.AgentID, Subject: l.Subject,
		Enabled: l.Enabled, CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
	}
	if l.Subject == "" {
		out.Claims = &l.Claims
	}
	return out
}

func (d Deps) wagAgentLinks() workloadusecases.WAGAgentLinks {
	return workloadusecases.WAGAgentLinks{Store: d.WAG.Store, Agents: d.AgentRepo, Emit: d.Emit}
}

func (d Deps) handleListWAGAgentLinks(c *echo.Context) error {
	r := contract.ListWagAgentLinks{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	links, err := d.wagAgentLinks().List(c.Request().Context(), support.RequestTenantID(c), c.QueryParam("provider_id"), c.QueryParam("agent_id"))
	if err != nil {
		return err
	}
	out := make([]wagAgentLinkResponse, len(links))
	for i, link := range links {
		out[i] = toWAGAgentLinkResponse(link)
	}
	return r.Status200(c, contract.JSON(wagAgentLinksResponse{AgentLinks: out}))
}

func (d Deps) handleCreateWAGAgentLink(c *echo.Context) error {
	r := contract.CreateWagAgentLink{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var request wagAgentLinkCreateRequest
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	link, err := d.wagAgentLinks().Create(c.Request().Context(), support.RequestTenantID(c), workloadusecases.WAGAgentLinkInput{
		ProviderID: request.ProviderID, AgentID: request.AgentID, Subject: request.Subject, Claims: request.Claims,
	}, clock.Now())
	switch {
	case errors.Is(err, workloaddomain.ErrInvalidWAGAgentLink):
		return r.Status400(c, contract.Problem("invalid_request", "Specify either a valid subject or a list of claim conditions."))
	case errors.Is(err, workloadusecases.ErrWAGProviderNotFound):
		return r.Status404(c, wagProviderNotFound())
	case errors.Is(err, workloaddomain.ErrWAGAgentLinkConflict):
		return r.Status409(c, contract.Problem("wag_agent_link_conflict", "The provider already has a link for the same subject or conditions."))
	case errors.Is(err, workloadusecases.ErrWAGAgentLinkAgentNotFound):
		return r.Status422(c, wagAgentLinkAgentNotFound())
	case err != nil:
		return err
	}
	return r.Status201(c, contract.JSON(toWAGAgentLinkResponse(*link)))
}

func (d Deps) handleUpdateWAGAgentLink(c *echo.Context) error {
	r := contract.UpdateWagAgentLink{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var request wagAgentLinkUpdateRequest
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	link, err := d.wagAgentLinks().Update(c.Request().Context(), support.RequestTenantID(c), c.Param("link_id"), request.AgentID, request.Enabled, clock.Now())
	switch {
	case errors.Is(err, workloadusecases.ErrWAGAgentLinkNothingToUpdate):
		return r.Status400(c, contract.Problem("invalid_request", "Specify agent_id or enabled."))
	case errors.Is(err, workloadusecases.ErrWAGAgentLinkNotFound):
		return r.Status404(c, wagAgentLinkNotFound())
	case errors.Is(err, workloadusecases.ErrWAGAgentLinkAgentNotFound):
		return r.Status422(c, wagAgentLinkAgentNotFound())
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toWAGAgentLinkResponse(*link)))
}

func (d Deps) handleDeleteWAGAgentLink(c *echo.Context) error {
	r := contract.DeleteWagAgentLink{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err := d.wagAgentLinks().Delete(c.Request().Context(), support.RequestTenantID(c), c.Param("link_id"), clock.Now())
	if errors.Is(err, workloadusecases.ErrWAGAgentLinkNotFound) {
		return r.Status404(c, wagAgentLinkNotFound())
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func wagAgentLinkNotFound() contract.Body {
	return contract.Problem("wag_agent_link_not_found", "The agent link does not exist in this tenant.")
}

func wagAgentLinkAgentNotFound() contract.Body {
	return contract.Problem("wag_agent_link_agent_not_found", "The agent does not exist in this tenant.")
}
