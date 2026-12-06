package handlers_http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	mfadomain "github.com/ambi/idmagic/backend/authentication/mfa/domain"

	approvalusecases "github.com/ambi/idmagic/backend/oauth2/internal/approval/usecases"
	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

func (d Deps) handleBackchannelAuthenticate(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return writeOAuthError(c, oauthusecases.NewOAuthError("invalid_request", "form parse failed"))
	}
	authed, err := d.authenticateTokenClient(c)
	if err != nil {
		return writeOAuthError(c, err)
	}
	clientIP := c.RealIP()
	if blocked, rateErr := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "backchannel_authentication", authed.ID+"|"+clientIP); rateErr != nil {
		return rateErr
	} else if blocked {
		return nil
	}
	requestedExpiryValue, requestedExpiryPresent, err := optionalInt(c.Request().PostFormValue("requested_expiry"))
	if err != nil {
		return writeOAuthError(c, oauthusecases.NewOAuthError("invalid_request", "requested_expiry must be an integer"))
	}
	var requestedExpiry *int
	if requestedExpiryPresent {
		requestedExpiry = &requestedExpiryValue
	}
	result, err := approvalusecases.StartApproval(c.Request().Context(), approvalusecases.StartApprovalDeps{
		ClientRepo: d.ClientRepo, UserRepo: d.UserRepo, AgentRepo: d.AgentRepo,
		Store: d.ApprovalRequestStore, HintVerifier: d.IDTokenHintVerifier,
		AuthzDetailTypeRepo: d.AuthzDetailTypeRepo, Notifier: d.Notifier,
		ApprovalURL: strings.TrimSuffix(support.RequestIssuer(c, d.Issuer), "/") + "/account/approvals",
		Emit:        d.Emit,
	}, approvalusecases.StartApprovalInput{
		ClientID: authed.ID, LoginHint: c.Request().PostFormValue("login_hint"),
		IDTokenHint: c.Request().PostFormValue("id_token_hint"), Scope: c.Request().PostFormValue("scope"),
		AuthorizationDetailsRaw: c.Request().PostFormValue("authorization_details"),
		BindingMessage:          c.Request().PostFormValue("binding_message"), RequestedExpiry: requestedExpiry,
	}, time.Now().UTC())
	if err != nil {
		return writeOAuthError(c, err)
	}
	return c.JSON(http.StatusOK, result)
}

type accountApprovalResponse struct {
	ScopeHints    map[string]*permissionImpactResponse `json:"scope_hints,omitempty"`
	DetailImpacts map[string]*permissionImpactResponse `json:"detail_impacts,omitempty"`
	ToolName      string                               `json:"tool_name,omitempty"`
	ToolImpact    *permissionImpactResponse            `json:"tool_impact,omitempty"`
	ID            string                               `json:"id"`
	ClientID      string                               `json:"client_id"`
	ClientName    string                               `json:"client_name"`
	AgentName     string                               `json:"agent_name,omitempty"`
	// ResourceServerName は評価で起票した登録の表示名である (REQ-OAUTH2-043)。
	ResourceServerName   string                     `json:"resource_server_name,omitempty"`
	Scopes               []string                   `json:"scopes"`
	AuthorizationDetails []spec.AuthorizationDetail `json:"authorization_details,omitempty"`
	BindingMessage       *string                    `json:"binding_message,omitempty"`
	RequestedAt          time.Time                  `json:"requested_at"`
	ExpiresAt            time.Time                  `json:"expires_at"`
}

func (d Deps) handleListMyApprovalRequests(c *echo.Context) error {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return err
	}
	if authn == nil || authn.AuthenticationPending {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "An authenticated session is required.")
	}
	records, err := approvalusecases.ListPendingApprovals(c.Request().Context(), d.ApprovalRequestStore, authn.UserID, time.Now().UTC())
	if err != nil {
		return err
	}
	clientIDs := make([]string, len(records))
	for i, rec := range records {
		clientIDs[i] = rec.ClientID
	}
	names := map[string]string{}
	if d.ClientDisplayNameResolver != nil {
		names = d.ClientDisplayNameResolver.ResolveAll(c.Request().Context(), support.RequestTenantID(c), clientIDs)
	}
	response := make([]accountApprovalResponse, 0, len(records))
	scopeHints := d.scopeHints(c, "")
	for _, rec := range records {
		clientName := names[rec.ClientID]
		if clientName == "" {
			clientName = rec.ClientID
		}
		agentName := ""
		if rec.AgentID != nil && d.AgentRepo != nil {
			if agent, findErr := d.AgentRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), *rec.AgentID); findErr != nil {
				return findErr
			} else if agent != nil {
				agentName = agent.Name
			}
		}
		resourceServerName := ""
		var toolImpact *permissionImpactResponse
		if rec.ResourceServerID != nil && d.McpResourceServerRepo != nil {
			server, findErr := d.McpResourceServerRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), *rec.ResourceServerID)
			if findErr != nil {
				return findErr
			}
			if server != nil {
				resourceServerName = server.Name
				if rule, ok := server.ToolRuleFor(rec.ToolName); ok && rec.ToolID != "" && rule.Tool.ID == rec.ToolID && rule.Tool.Impact.Validate() == nil {
					toolImpact = toPermissionImpactResponse(rule.Tool.Impact)
				}
			}
		}
		response = append(response, accountApprovalResponse{
			ScopeHints: scopeHints, DetailImpacts: d.detailImpacts(c, rec.AuthorizationDetails), ToolName: rec.ToolName, ToolImpact: toolImpact,
			ID: rec.ID, ClientID: rec.ClientID, ClientName: clientName, AgentName: agentName, ResourceServerName: resourceServerName,
			Scopes: append([]string{}, rec.Scopes...), AuthorizationDetails: append([]spec.AuthorizationDetail(nil), rec.AuthorizationDetails...),
			BindingMessage: rec.BindingMessage, RequestedAt: rec.RequestedAt, ExpiresAt: rec.ExpiresAt,
		})
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"approval_requests": response})
}

type accountApprovalDecisionRequest struct {
	Decision string `json:"decision"`
}

func (d Deps) handleDecideMyApprovalRequest(c *echo.Context) error {
	r := contract.DecideMyApprovalRequest{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return err
	}
	if authn == nil || authn.AuthenticationPending {
		return r.Status401(c, contract.Problem("authentication_required", "An authenticated session is required."))
	}
	if !mfadomain.StepUpSatisfied(authn, time.Now().UTC()) {
		return contract.RefuseStepUp(c, r)
	}
	var input accountApprovalDecisionRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	if input.Decision != "approve" && input.Decision != "deny" {
		return r.Status400(c, contract.Problem("invalid_request", "decision must be approve or deny"))
	}
	err = approvalusecases.DecideApproval(c.Request().Context(), d.ApprovalRequestStore, d.Emit, authn.UserID, c.Param("id"), input.Decision == "approve", time.Now().UTC())
	if body, ok := approvalRejected(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := approvalRefused(err); ok {
		return r.Status403(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// approvalRefused は、承認要求が本人のものでなければ、その本文を返す。
func approvalRefused(err error) (contract.Body, bool) {
	if oauthErr, ok := errors.AsType[*oauthusecases.OAuthError](err); ok && oauthErr.Code == "access_denied" {
		return contract.Problem(oauthErr.Code, oauthErr.Description), true
	}
	return contract.Body{}, false
}

// approvalRejected は、承認要求の状態か入力で決定できなければ、その本文を返す。
func approvalRejected(err error) (contract.Body, bool) {
	if oauthErr, ok := errors.AsType[*oauthusecases.OAuthError](err); ok && oauthErr.Code != "access_denied" {
		return contract.Problem(oauthErr.Code, oauthErr.Description), true
	}
	return contract.Body{}, false
}

func optionalInt(raw string) (int, bool, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, false, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false, err
	}
	return value, true, nil
}
