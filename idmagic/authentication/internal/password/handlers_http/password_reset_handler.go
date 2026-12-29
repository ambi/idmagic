package handlers_http

import (
	"errors"
	"net/http"
	"strings"
	"time"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	passwordusecases "github.com/ambi/idmagic/idmagic/authentication/internal/password/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type forgotPasswordAPIRequest struct {
	Email string `json:"email"`
}

type resetPasswordAPIRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func HandlePasswordResetContext(d httpdeps.Deps, c *echo.Context) error {
	csrf, err := d.EnsureCSRFCookie(c)
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]string{"csrf_token": csrf})
}

func HandleForgotPasswordAPI(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	var input forgotPasswordAPIRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	clientIP := c.RealIP()
	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "password_reset", strings.ToLower(input.Email)+"|"+clientIP); err != nil {
		return err
	} else if blocked {
		return nil
	}
	ttl := time.Duration(passwordusecases.PasswordResetTokenTTLSeconds) * time.Second
	if err := passwordusecases.RequestPasswordReset(
		c.Request().Context(),
		passwordusecases.RequestPasswordResetDeps{
			UserRepo: d.UserRepo, TokenStore: d.PasswordResetTokenStore,
			Notifier: d.Notifier, Emit: d.Emit,
			Issuer: support.RequestIssuer(c, d.Issuer), TokenTTL: ttl,
		},
		passwordusecases.RequestPasswordResetInput{Email: input.Email, Now: clock.Now()},
	); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

func HandleResetPasswordAPI(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	var input resetPasswordAPIRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if strings.TrimSpace(input.Token) == "" || input.NewPassword == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "A token and a new password are required.")
	}
	snap := passwordusecases.ResolveTenantPolicy(c.Request().Context())
	_, err := passwordusecases.ResetPasswordWithToken(
		c.Request().Context(),
		passwordusecases.ResetPasswordWithTokenDeps{
			UserRepo: d.UserRepo, TokenStore: d.PasswordResetTokenStore,
			PasswordDelegation: d.PasswordDelegation,
			PasswordHasher:     d.PasswordHasher, PasswordHistoryRepo: d.PasswordHistoryRepo,
			BreachedPasswordChecker: d.BreachedPasswordChecker,
			TrustedDevices:          d.TrustedDeviceRevoker(),
			UserRisk:                d.UserRiskDeps(),
			Emit:                    d.Emit, Policy: snap,
		},
		passwordusecases.ResetPasswordWithTokenInput{
			Token: input.Token, NewPassword: input.NewPassword, Now: clock.Now(),
		},
	)
	switch {
	case errors.Is(err, passwordports.ErrPasswordDelegated):
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Change the password in the source directory.")
	case err == nil:
		return support.NoStoreJSON(c, http.StatusOK, map[string]string{"status": "ok"})
	case errors.Is(err, passwordusecases.ErrInvalidResetToken):
		return support.WriteProblem(c, http.StatusGone, "invalid_reset_token", "The reset link is invalid or expired.")
	case errors.Is(err, passwordusecases.ErrPasswordReused):
		return support.WriteProblem(c, http.StatusUnprocessableEntity, "password_reuse", "A recently used password cannot be reused.")
	default:
		if policyErr, ok := errors.AsType[*passwordusecases.PasswordPolicyError](err); ok {
			return writePasswordPolicyProblem(c, policyErr)
		}
		return err
	}
}
