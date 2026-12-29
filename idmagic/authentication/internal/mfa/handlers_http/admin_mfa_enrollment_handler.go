package handlers_http

import (
	"errors"
	"net/http"
	"time"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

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
	r := contract.IssueMfaEnrollmentBypass{}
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
			return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
		}
		if input.ExpiresInSeconds == 0 {
			input.ExpiresInSeconds = 900
		}
		bypass, err := mfausecases.IssueMfaEnrollmentBypass(
			c.Request().Context(), mfaEnrollmentDeps(d), actor.ID, c.Param("sub"),
			time.Duration(input.ExpiresInSeconds)*time.Second, clock.Now(),
		)
		if body, ok := bypassConflict(err); ok {
			return r.Status409(c, body)
		}
		if body, ok := bypassNotAllowed(err); ok {
			return r.Status422(c, body)
		}
		if err != nil {
			return err
		}
		return r.Status201(c, contract.JSON(map[string]any{"bypass": toMfaEnrollmentBypassResponse(bypass)}))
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
	if err := mfausecases.RevokeMfaEnrollmentBypass(c.Request().Context(), mfaEnrollmentDeps(d), actor.ID, c.Param("sub"), clock.Now()); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// bypassConflict は、対象の利用者が登録を終えていれば、その本文を返す。
func bypassConflict(err error) (contract.Body, bool) {
	if errors.Is(err, mfausecases.ErrMfaEnrollmentAlreadyComplete) {
		return contract.Problem("mfa_already_enrolled", "The target user is already enrolled in MFA."), true
	}
	return contract.Body{}, false
}

// bypassNotAllowed は、対象の利用者へ登録の猶予を発行できなければ、その本文を返す。
func bypassNotAllowed(err error) (contract.Body, bool) {
	if errors.Is(err, mfausecases.ErrMfaEnrollmentNotAllowed) {
		return contract.Problem("mfa_enrollment_not_allowed", "An MFA enrollment bypass cannot be issued."), true
	}
	return contract.Body{}, false
}
