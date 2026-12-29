package handlers_http

import (
	"net/http"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type rotateOIDCClientSecretRequest struct {
	GraceDays *int `json:"grace_days"`
}

func (d Deps) handleRotateOIDCClientSecret(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.RotateApplicationClientSecret{}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		app, err := d.requireApp(c)
		switch {
		case applicationMissing(err):
			return r.Status404(c, problemApplicationNotFound)
		case err != nil:
			return err
		}
		clientID := bindingKeyOf(app, appdomain.ApplicationProtocolOIDC)
		if clientID == "" {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The OIDC binding does not exist.")
		}
		var req rotateOIDCClientSecretRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		graceDays := 7
		if req.GraceDays != nil {
			graceDays = *req.GraceDays
		}
		result, err := d.Clients.RotateSecret(c.Request().Context(), clientports.RotateClientSecretInput{ActorUserID: actor.ID, ClientID: clientID, GraceDays: graceDays, Now: clock.Now()})
		if invalid, ok := invalidClientSecretRequest(err); ok {
			return r.Status400(c, invalid)
		}
		switch {
		case clientSecretLimitExceeded(err):
			return r.Status422(c, problemClientSecretLimitExceeded)
		case applicationMissing(err):
			return r.Status404(c, problemApplicationNotFound)
		case err != nil:
			return err
		}
		return support.NoStoreJSON(c, http.StatusOK, map[string]any{"client_secret": result.ClientSecret, "grace_until": result.GraceUntil, "credentials": secretMetadata(result.Credentials, clock.Now())})
	})
}

type issueOIDCClientSecretRequest struct {
	ExpiresInDays *int `json:"expires_in_days"`
}

func (d Deps) handleIssueOIDCClientSecret(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.IssueApplicationClientSecret{}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		app, err := d.requireApp(c)
		switch {
		case applicationMissing(err):
			return r.Status404(c, problemApplicationNotFound)
		case err != nil:
			return err
		}
		clientID := bindingKeyOf(app, appdomain.ApplicationProtocolOIDC)
		if clientID == "" {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The OIDC binding does not exist.")
		}
		var req issueOIDCClientSecretRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		expiresInDays := 90
		if req.ExpiresInDays != nil {
			expiresInDays = *req.ExpiresInDays
		}
		now := clock.Now()
		result, err := d.Clients.IssueSecret(c.Request().Context(), clientports.IssueClientSecretInput{
			ActorUserID: actor.ID, ClientID: clientID, ExpiresInDays: expiresInDays, Now: now,
		})
		if invalid, ok := invalidClientSecretRequest(err); ok {
			return r.Status400(c, invalid)
		}
		switch {
		case clientSecretLimitExceeded(err):
			return r.Status422(c, problemClientSecretLimitExceeded)
		case applicationMissing(err):
			return r.Status404(c, problemApplicationNotFound)
		case err != nil:
			return err
		}
		return support.NoStoreJSON(c, http.StatusCreated, map[string]any{
			"client_secret": result.ClientSecret,
			"credential":    secretMetadata([]oauthdomain.ClientSecretCredential{result.Credential}, now)[0],
			"credentials":   secretMetadata(result.Credentials, now),
		})
	})
}

func (d Deps) handleRevokeOIDCClientSecret(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.RevokeApplicationClientSecret{}
	app, err := d.requireApp(c)
	switch {
	case applicationMissing(err):
		return r.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	clientID := bindingKeyOf(app, appdomain.ApplicationProtocolOIDC)
	if clientID == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The OIDC binding does not exist.")
	}
	now := clock.Now()
	result, err := d.Clients.RevokeSecret(c.Request().Context(), clientports.RevokeClientSecretInput{
		ActorUserID: actor.ID, ClientID: clientID, CredentialID: c.Param("credential_id"), Now: now,
	})
	if invalid, ok := invalidClientSecretRequest(err); ok {
		return r.Status400(c, invalid)
	}
	switch {
	case applicationMissing(err):
		return r.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"credentials": secretMetadata(result.Credentials, now),
	})
}
