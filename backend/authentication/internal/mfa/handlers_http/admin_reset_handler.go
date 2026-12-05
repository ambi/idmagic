package handlers_http

import (
	"errors"
	"net/http"
	"time"

	httpdeps "github.com/ambi/idmagic/backend/authentication/internal/deps_http"
	mfausecases "github.com/ambi/idmagic/backend/authentication/internal/mfa/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type resetAuthenticatorsRequest struct {
	Targets []spec.AuthenticatorResetTarget `json:"targets"`
}

func authenticatorResetDeps(d httpdeps.Deps) mfausecases.AuthenticatorResetDeps {
	return mfausecases.AuthenticatorResetDeps{
		MfaEnrollmentDeps: mfaEnrollmentDeps(d),
		RecoveryCodeRepo:  d.RecoveryCodeRepo,
		TrustedDevices:    d.TrustedDeviceRevoker(),
	}
}

func HandleResetUserAuthenticators(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input resetAuthenticatorsRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	result, err := mfausecases.ResetUserAuthenticators(
		c.Request().Context(), authenticatorResetDeps(d), actor.ID, c.Param("sub"), input.Targets, time.Now().UTC(),
	)
	if err != nil {
		return writeAuthenticatorResetError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"mfa_enrolled":          result.MfaEnrolled,
		"reenrollment_required": result.ReenrollmentRequired,
		"bypass":                toMfaEnrollmentBypassResponse(result.Bypass),
	})
}

func writeAuthenticatorResetError(c *echo.Context, err error) error {
	if errors.Is(err, mfausecases.ErrAuthenticatorResetNotAllowed) {
		return support.WriteProblem(c, http.StatusUnprocessableEntity, "authenticator_reset_not_allowed", "The authenticator reset cannot be performed.")
	}
	return err
}
