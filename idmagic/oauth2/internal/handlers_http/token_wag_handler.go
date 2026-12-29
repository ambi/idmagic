package handlers_http

import (
	"net/http"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	tokenusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/token/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/labstack/echo/v5"
)

//status:follow
func (d Deps) handleWAG(c *echo.Context) error {
	request := c.Request()
	tenantID := support.RequestTenantID(c)
	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "token", "wag|"+tenantID+"|"+c.RealIP()); blocked || err != nil {
		return err
	}
	if hasWAGClientCredentials(request) {
		return d.rejectWAGRequest(c, "client_credentials_present", "invalid_request", "Workload authorization grants use no client authentication.")
	}
	if len(request.PostForm["grant_type"]) != 1 || len(request.PostForm["assertion"]) != 1 || len(request.PostForm["scope"]) > 1 ||
		request.PostForm.Has("authorization_details") || request.PostForm.Has("audience") || request.Header.Get("DPoP") != "" {
		return d.rejectWAGRequest(c, "invalid_parameters", "invalid_request", "The workload authorization grant request contains invalid parameters.")
	}
	if len(request.PostForm["resource"]) != 1 {
		return d.rejectWAGRequest(c, "invalid_resource", "invalid_target", "A single MCP resource identifier is required.")
	}
	ctx, cancel := d.OperationContext(request.Context())
	defer cancel()
	out, err := tokenusecases.RedeemWAG(ctx, tokenusecases.RedeemWAGDeps{
		Trust: d.WAGTrust, Servers: d.McpResourceServerRepo, Relations: d.RelationChecker, Issuer: d.TokenIssuer, Emit: d.Emit, Now: clock.Now,
		Agents: tokenusecases.AgentIssuanceDeps{AgentRepo: d.AgentRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, Emit: d.Emit},
		Guardrails: tokenusecases.AgentGuardrailDeps{
			Policies: d.AgentGuardrailPolicies, Limiter: d.RateLimiter, AgentRepo: d.AgentRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo,
			Emit: d.Emit, RequestID: logging.RequestIDFromContext(ctx),
		},
	}, tokenusecases.RedeemWAGInput{
		TenantID: tenantID, Audience: support.RequestIssuer(c, d.Issuer), Assertion: request.PostFormValue("assertion"),
		Resource: request.PostFormValue("resource"), Scope: request.PostFormValue("scope"),
	})
	if err != nil {
		return writeOAuthError(c, err)
	}
	return c.JSON(http.StatusOK, out)
}

func hasWAGClientCredentials(request *http.Request) bool {
	return request.Header.Get("Authorization") != "" || request.Header.Get(clientCertHeader) != "" ||
		request.PostForm.Has("client_id") || request.PostForm.Has("client_secret") ||
		request.PostForm.Has("client_assertion") || request.PostForm.Has("client_assertion_type")
}

//status:follow
func (d Deps) rejectWAGRequest(c *echo.Context, reason, code, description string) error {
	if d.Emit != nil {
		d.Emit(&oauthdomain.WorkloadAuthorizationGrantExchanged{At: clock.Now(), TenantID: support.RequestTenantID(c), Outcome: "denied", Reason: reason})
	}
	return writeOAuthError(c, tokenusecases.NewOAuthError(code, description))
}

func (d Deps) canIntrospectWAG(c *echo.Context, clientID string, audience []string) (bool, error) {
	if len(audience) != 1 || clientID == "" || d.McpResourceServerRepo == nil {
		return false, nil
	}
	ctx, tenantID := c.Request().Context(), support.RequestTenantID(c)
	server, err := d.McpResourceServerRepo.FindByResource(ctx, tenantID, audience[0])
	// MCP サーバーに設定したクライアントだけがトークンを確かめられる (REQ-OAUTH2-143)。
	return server != nil && server.AcceptsClient(clientID), err
}
