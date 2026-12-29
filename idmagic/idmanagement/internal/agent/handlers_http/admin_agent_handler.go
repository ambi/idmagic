package handlers_http

import (
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	agentusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/agent/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type agentRegisterRequest struct {
	Name         string               `json:"name"`
	Description  *string              `json:"description"`
	Kind         *idmdomain.AgentKind `json:"kind"`
	OwnerUserID  *string              `json:"owner_user_id"`
	OwnerGroupID *string              `json:"owner_group_id"`
}

type agentUpdateRequest struct {
	Name         *string              `json:"name"`
	Description  *string              `json:"description"`
	Kind         *idmdomain.AgentKind `json:"kind"`
	OwnerUserID  *string              `json:"owner_user_id"`
	OwnerGroupID *string              `json:"owner_group_id"`
}

type agentCredentialBindRequest struct {
	ClientID string `json:"client_id"`
}

type agentSummaryResponse struct {
	ID           string                `json:"id"`
	TenantID     string                `json:"tenant_id"`
	Name         string                `json:"name"`
	Description  *string               `json:"description,omitempty"`
	Kind         idmdomain.AgentKind   `json:"kind"`
	OwnerUserID  string                `json:"owner_user_id,omitempty"`
	OwnerGroupID string                `json:"owner_group_id,omitempty"`
	Status       idmdomain.AgentStatus `json:"status"`
	ClientIDs    []string              `json:"client_ids"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at"`
	DisabledAt   *time.Time            `json:"disabled_at,omitempty"`
	KilledAt     *time.Time            `json:"killed_at,omitempty"`
}

const (
	listAgentsQuery        = "ListAgents"
	listAgentsDefaultLimit = support.DefaultPageLimit
	listAgentsMaxLimit     = support.MaxPageLimit
)

func HandleListAgents(d Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, listAgentsQuery, listAgentsDefaultLimit, listAgentsMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	ctx := c.Request().Context()
	var views []agentusecases.AgentView
	var pageErr, countErr error
	var totalItems int64
	var wg sync.WaitGroup
	wg.Go(func() {
		if page.Direction == support.PageBackward {
			views, pageErr = agentusecases.ListAgentsBefore(ctx, adminAgentDeps(d), page.AfterPrimary, page.AfterID, page.Limit+1)
		} else {
			views, pageErr = agentusecases.ListAgents(ctx, adminAgentDeps(d), page.AfterPrimary, page.AfterID, page.Limit+1)
		}
	})
	wg.Go(func() { totalItems, countErr = d.AgentRepo.Count(ctx, tenantID) })
	wg.Wait()
	if pageErr != nil {
		return pageErr
	}
	if countErr != nil {
		return countErr
	}
	views, hasPrevious, hasNext := support.TrimPage(views, page)
	if page.Anchor == support.PageAnchorEnd {
		views = support.TrimEndPage(views, totalItems, page.Limit)
	}
	metadata := support.CalculatePaginationMetadata(totalItems, page)
	support.SetPaginationHeaders(c, metadata)
	agents := make([]agentSummaryResponse, len(views))
	for i, view := range views {
		agents[i] = toAgentSummaryResponse(view.Agent, view.ClientIDs)
	}
	var firstPrimary, firstID, lastPrimary, lastID string
	if len(views) > 0 {
		first := views[0]
		last := views[len(views)-1]
		firstPrimary, firstID = first.Agent.Name, first.Agent.ID
		lastPrimary, lastID = last.Agent.Name, last.Agent.ID
	}
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, listAgentsQuery, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"agents": agents})
}

func HandleGetAgent(d Deps, c *echo.Context) error {
	r := contract.GetAgent{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	view, err := agentusecases.GetAgent(c.Request().Context(), adminAgentDeps(d), c.Param("agent_id"))
	if body, ok := agentMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAgentSummaryResponse(view.Agent, view.ClientIDs)))
}

func HandleRegisterAgent(d Deps, c *echo.Context) error {
	r := contract.RegisterAgent{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input agentRegisterRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	ownerUserID, ownerGroupID := "", ""
	if input.OwnerUserID != nil {
		ownerUserID = *input.OwnerUserID
	}
	if input.OwnerGroupID != nil {
		ownerGroupID = *input.OwnerGroupID
	}
	// kind の省略は空文字として使い分けに渡す。use case が「未指定」と「既知でない値」を
	// 別の error で拒否し、どちらも既定値へは倒さない (REQ-OAUTH2-050)。
	kind := idmdomain.AgentKind("")
	if input.Kind != nil {
		kind = *input.Kind
	}
	agent, err := agentusecases.RegisterAgent(c.Request().Context(), adminAgentDeps(d), agentusecases.RegisterAgentInput{
		ActorUserID: actor.ID, Name: input.Name, Description: input.Description,
		Kind: kind, OwnerUserID: ownerUserID, OwnerGroupID: ownerGroupID, Now: clock.Now(),
	})
	if body, ok := agentConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidAgent(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toAgentSummaryResponse(agent, []string{})))
}

func HandleUpdateAgent(d Deps, c *echo.Context) error {
	r := contract.UpdateAgent{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input agentUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	agentID := c.Param("agent_id")
	_, err = agentusecases.UpdateAgent(c.Request().Context(), adminAgentDeps(d), agentusecases.UpdateAgentInput{
		ActorUserID: actor.ID, ID: agentID,
		Name: input.Name, Description: input.Description, Kind: input.Kind,
		OwnerUserID: input.OwnerUserID, OwnerGroupID: input.OwnerGroupID, Now: clock.Now(),
	})
	if body, ok := agentMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := agentConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidAgent(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	view, err := agentusecases.GetAgent(c.Request().Context(), adminAgentDeps(d), agentID)
	if body, ok := agentMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAgentSummaryResponse(view.Agent, view.ClientIDs)))
}

func HandleDisableAgent(d Deps, c *echo.Context) error {
	return changeAgentStatus(d, c, contract.DisableAgent{}, func(actorUserID, id string) error {
		_, err := agentusecases.SetAgentDisabled(c.Request().Context(), adminAgentDeps(d), actorUserID, id, true, clock.Now())
		return err
	})
}

func HandleEnableAgent(d Deps, c *echo.Context) error {
	return changeAgentStatus(d, c, contract.EnableAgent{}, func(actorUserID, id string) error {
		_, err := agentusecases.SetAgentDisabled(c.Request().Context(), adminAgentDeps(d), actorUserID, id, false, clock.Now())
		return err
	})
}

func HandleKillAgent(d Deps, c *echo.Context) error {
	return changeAgentStatus(d, c, contract.KillAgent{}, func(actorUserID, id string) error {
		_, err := agentusecases.KillAgent(c.Request().Context(), adminAgentDeps(d), actorUserID, id, clock.Now())
		return err
	})
}

func HandleDeleteAgent(d Deps, c *echo.Context) error {
	return changeAgentStatus(d, c, contract.DeleteAgent{}, func(actorUserID, id string) error {
		return agentusecases.DeleteAgent(c.Request().Context(), adminAgentDeps(d), actorUserID, id, clock.Now())
	})
}

func HandleBindAgentCredential(d Deps, c *echo.Context) error {
	r := contract.BindAgentCredential{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input agentCredentialBindRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	err = agentusecases.BindCredential(c.Request().Context(), adminAgentDeps(d), actor.ID, c.Param("agent_id"), input.ClientID, clock.Now())
	if body, ok := agentMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := agentConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidAgent(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func HandleUnbindAgentCredential(d Deps, c *echo.Context) error {
	r := contract.UnbindAgentCredential{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = agentusecases.UnbindCredential(c.Request().Context(), adminAgentDeps(d), actor.ID, c.Param("agent_id"), support.PathParam(c, "client_id"), clock.Now())
	if body, ok := agentMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// changeAgentStatus は disable / enable / kill / delete の共通処理 (verify + admin gate
// + 204)。
// agentStatusResponses は、エージェントを無効、有効、停止、削除にする操作の型が満たす。
type agentStatusResponses interface {
	Status204(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
	Status409(c *echo.Context, body contract.Body) error
}

func changeAgentStatus(d Deps, c *echo.Context, r agentStatusResponses, action func(actorUserID, id string) error) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = action(actor.ID, c.Param("agent_id"))
	if body, ok := agentMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := agentConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func adminAgentDeps(d Deps) agentusecases.AdminAgentDeps {
	return agentusecases.AdminAgentDeps{
		AgentRepo: d.AgentRepo, ClientRepo: d.ClientRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, Activity: d.AgentActivity,
		Observations: d.AgentObservationRepo, WorkloadSubjects: d.WorkloadSubjects,
		Emit: d.LegacyEmit(), Revocation: d.Reactor, QuotaRepo: d.QuotaRepo, GroupMemberships: d.GroupRepo,
	}
}

func toAgentSummaryResponse(agent *agentdomain.Agent, clientIDs []string) agentSummaryResponse {
	if clientIDs == nil {
		clientIDs = []string{}
	}
	return agentSummaryResponse{
		ID: agent.ID, TenantID: agent.TenantID, Name: agent.Name, Description: agent.Description,
		Kind: agent.Kind, OwnerUserID: agent.OwnerUserID, OwnerGroupID: agent.OwnerGroupID, Status: agent.Status,
		ClientIDs: slices.Clone(clientIDs),
		CreatedAt: agent.CreatedAt, UpdatedAt: agent.UpdatedAt,
		DisabledAt: agent.DisabledAt, KilledAt: agent.KilledAt,
	}
}

var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// agentMissing は、対象のエージェントがなければ、その本文を返す。
func agentMissing(err error) (contract.Body, bool) {
	if errors.Is(err, agentusecases.ErrAgentNotFound) {
		return contract.Problem("agent_not_found", "The agent does not exist."), true
	}
	return contract.Body{}, false
}

// agentConflict は、エージェントの現在の状態か、ほかのエージェントとの重なりで操作できなければ、その本文を返す。
func agentConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, agentusecases.ErrAgentNameConflict):
		return contract.Problem("agent_name_conflict", "The agent name is already in use."), true
	case errors.Is(err, agentusecases.ErrAgentKilled):
		return contract.Problem("agent_killed", "A stopped agent cannot be modified."), true
	case errors.Is(err, agentusecases.ErrAgentOwnerInactive):
		return contract.Problem("agent_owner_inactive", "The agent owner is not active."), true
	case errors.Is(err, agentusecases.ErrAgentClientBound):
		return contract.Problem("agent_client_already_bound", "The client is already bound to another agent."), true
	}
	return contract.Body{}, false
}

// invalidAgent は、エージェントの内容か結び付けるクライアントが意味の検証に失敗していれば、その本文を返す。
func invalidAgent(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, agentusecases.ErrAgentClientNotFound):
		return contract.Problem("client_not_found", "The client does not exist."), true
	case errors.Is(err, agentusecases.ErrAgentNameEmpty):
		return contract.Problem("agent_name_required", "The agent name is required."), true
	case errors.Is(err, agentusecases.ErrAgentOwnerRequired):
		return contract.Problem("agent_owner_required", "An owner is required."), true
	case errors.Is(err, agentusecases.ErrAgentOwnerNotFound):
		return contract.Problem("agent_owner_not_found", "The owner user does not exist."), true
	case errors.Is(err, agentusecases.ErrAgentKindRequired):
		return contract.Problem("agent_kind_required", "The agent kind is required."), true
	case errors.Is(err, agentusecases.ErrAgentKindInvalid):
		return contract.Problem("invalid_agent_kind", "The agent kind is invalid."), true
	case errors.Is(err, agentusecases.ErrAgentClientAuthMethodNotAllowed):
		return contract.Problem("agent_client_auth_method_not_allowed",
			"An agent can only be bound to a client that authenticates with private_key_jwt, tls_client_auth, spiffe_jwt, or federated_jwt."), true
	}
	return contract.Body{}, false
}
