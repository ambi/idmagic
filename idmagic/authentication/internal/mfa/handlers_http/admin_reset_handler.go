package handlers_http

import (
	"errors"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"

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
		RevokeUserAccess:  d.RevokeUserAccess,
	}
}

func HandleResetUserAuthenticators(d httpdeps.Deps, c *echo.Context) error {
	r := contract.ResetUserAuthenticators{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input resetAuthenticatorsRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	result, err := mfausecases.ResetUserAuthenticators(
		c.Request().Context(), authenticatorResetDeps(d), actor.ID, c.Param("sub"), input.Targets, clock.Now(),
	)
	if body, ok := resetNotAllowed(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{
		"mfa_enrolled":          result.MfaEnrolled,
		"reenrollment_required": result.ReenrollmentRequired,
		"bypass":                toMfaEnrollmentBypassResponse(result.Bypass),
	}))
}

// resetNotAllowed は、対象の利用者の認証器を初期化できなければ、その本文を返す。
func resetNotAllowed(err error) (contract.Body, bool) {
	if errors.Is(err, mfausecases.ErrAuthenticatorResetNotAllowed) {
		return contract.Problem("authenticator_reset_not_allowed", "The authenticator reset cannot be performed."), true
	}
	return contract.Body{}, false
}
