package handlers_http

import (
	"errors"
	"net/http"
	"time"

	httpdeps "github.com/ambi/idmagic/backend/authentication/internal/deps_http"
	mfausecases "github.com/ambi/idmagic/backend/authentication/internal/mfa/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type issueMfaEnrollmentBypassRequest struct {
	ExpiresInSeconds int `json:"expires_in_seconds"`
}

func mfaEnrollmentDeps(d httpdeps.Deps) mfausecases.MfaEnrollmentDeps {
	return mfausecases.MfaEnrollmentDeps{
		UserRepo: d.UserRepo, MfaFactorRepo: d.MfaFactorRepo,
		WebAuthnCredentialRepo: d.WebAuthnCredentialRepo,
		BypassRepo:             d.MfaEnrollmentBypassRepo, Emit: d.Emit,
	}
}

func HandleIssueMfaEnrollmentBypass(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var input issueMfaEnrollmentBypassRequest
		if err := support.DecodeJSON(c.Request(), &input); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		if input.ExpiresInSeconds == 0 {
			input.ExpiresInSeconds = 900
		}
		bypass, err := mfausecases.IssueMfaEnrollmentBypass(
			c.Request().Context(), mfaEnrollmentDeps(d), actor.ID, c.Param("sub"),
			time.Duration(input.ExpiresInSeconds)*time.Second, time.Now().UTC(),
		)
		if err != nil {
			return writeMfaEnrollmentAdminError(c, err)
		}
		return support.NoStoreJSON(c, http.StatusCreated, map[string]any{"bypass": toMfaEnrollmentBypassResponse(bypass)})
	})
}

func HandleRevokeMfaEnrollmentBypass(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if err := mfausecases.RevokeMfaEnrollmentBypass(c.Request().Context(), mfaEnrollmentDeps(d), actor.ID, c.Param("sub"), time.Now().UTC()); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

func writeMfaEnrollmentAdminError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, mfausecases.ErrMfaEnrollmentAlreadyComplete):
		return support.WriteProblem(c, http.StatusConflict, "mfa_already_enrolled", "The target user is already enrolled in MFA.")
	case errors.Is(err, mfausecases.ErrMfaEnrollmentNotAllowed):
		return support.WriteProblem(c, http.StatusUnprocessableEntity, "mfa_enrollment_not_allowed", "An MFA enrollment bypass cannot be issued.")
	default:
		return err
	}
}
