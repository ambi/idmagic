package handlers_http

import (
	"net/http"
	"strings"
	"time"

	consentusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

type consentAPIRequest struct {
	Action string `json:"action"`
}

func (d Deps) handleConsentAPI(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	req, err := d.transactionRequest(c)
	if err != nil {
		return writeTransactionError(c, err)
	}
	if req.State != spec.AuthFlowConsentPending {
		return support.WriteProblem(c, http.StatusUnauthorized, "transaction_unavailable", "The authorization transaction is not awaiting consent.")
	}
	authn, _ := d.ResolveAuthentication(c)
	if authn == nil || authn.AuthenticationPending || req.UserID == nil || authn.UserID != *req.UserID {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "The authentication session does not match.")
	}
	var input consentAPIRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	if input.Action != "allow" {
		if err := d.RequestStore.UpdateState(ctx, req.ID, spec.AuthFlowRejected); err != nil {
			return err
		}
		return d.writeBrowserAuthorizationResponse(c, req.ID, authorizationErrorResponse(req, support.RequestIssuer(c, d.Issuer), "access_denied", ""))
	}

	if d.ConsentRepo != nil {
		if _, err := consentusecases.GrantConsent(ctx, d.ConsentDeps(), support.RequestTenantID(c), consentusecases.ConsentGrant{
			UserID: authn.UserID, ClientID: req.ClientID,
			Scopes: strings.Fields(req.Scope), AuthorizationDetails: req.AuthorizationDetails,
		}, clock.Now()); err != nil {
			return err
		}
	}
	if err := d.RequestStore.UpdateState(ctx, req.ID, spec.AuthFlowConsented); err != nil {
		return err
	}
	next, err := d.issueCode(ctx, c, req, authn, time.Unix(authn.AuthTime, 0))
	if err != nil {
		return err
	}
	return d.writeAuthorizationNext(c, req.ID, next)
}
