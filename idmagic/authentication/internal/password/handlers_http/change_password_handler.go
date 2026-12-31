package handlers_http

import (
	"errors"
	"net/http"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"

	"github.com/labstack/echo/v5"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	passwordusecases "github.com/ambi/idmagic/idmagic/authentication/internal/password/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
)

type changePasswordAPIRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func HandleChangePasswordAPI(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return err
	}
	if authn == nil || authn.AuthenticationPending {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "An authenticated session is required.")
	}
	// パスワード変更は高 sensitivity 操作。step-up 再認証を要求する。
	if !mfadomain.StepUpSatisfied(authn, clock.Now()) {
		return support.WriteStepUpRequired(c)
	}
	var input changePasswordAPIRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if input.CurrentPassword == "" || input.NewPassword == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The current and new passwords are required.")
	}

	if err := ApplyChange(d, c, authn, input.CurrentPassword, input.NewPassword); err != nil {
		return WriteChangeRefused(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// ApplyChange は、要求のテナントのポリシーで authn の利用者のパスワードを変える (REQ-AUTHENTICATION-010)。
func ApplyChange(d httpdeps.Deps, c *echo.Context, authn *authdomain.AuthenticationContext, current, replacement string) error {
	ctx := c.Request().Context()
	return d.CredentialAttempts().Attempt(ctx, sessionports.LoginThrottleReauthentication, authn.UserID, func() (bool, error) {
		_, err := passwordusecases.ChangePassword(ctx, passwordusecases.ChangePasswordDeps{
			UserRepo:                d.UserRepo,
			PasswordDelegation:      d.PasswordDelegation,
			PasswordHasher:          d.PasswordHasher,
			PasswordHistoryRepo:     d.PasswordHistoryRepo,
			Changes:                 d.PasswordChanges,
			BreachedPasswordChecker: d.BreachedPasswordChecker,
			TrustedDevices:          d.TrustedDeviceRevoker(),
			UserRisk:                d.UserRiskDeps(),
			Emit:                    d.LegacyEmit(),
			Policy:                  passwordusecases.ResolveTenantPolicy(ctx),
		}, passwordusecases.ChangePasswordInput{
			Sub:             authn.UserID,
			CurrentPassword: current,
			NewPassword:     replacement,
			Now:             clock.Now(),

			SecondFactorVerified: authn.SecondFactorAuthenticated(),
		})
		// 新しいパスワードだけが拒まれたときも、現在のパスワードは照合に通っている。
		_, policy := errors.AsType[*passwordusecases.PasswordPolicyError](err)
		return err == nil || policy || errors.Is(err, passwordusecases.ErrPasswordReused), err
	})
}

// WriteChangeRefused は、ApplyChange が返した失敗を応答へ写す。
//
//status:follow
func WriteChangeRefused(c *echo.Context, err error) error {
	if throttled, ok := errors.AsType[*authusecases.AttemptsThrottledError](err); ok {
		return support.WriteRateLimited(c, throttled.RetryAfterSeconds)
	}
	switch {
	case errors.Is(err, passwordports.ErrPasswordDelegated):
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Change the password in the source directory.")
	case errors.Is(err, passwordusecases.ErrUserNotFound):
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "The authenticated session is invalid.")
	case errors.Is(err, passwordusecases.ErrCurrentPasswordMismatch):
		return support.WriteProblem(c, http.StatusForbidden, "access_denied", "The current password does not match.")
	case errors.Is(err, passwordusecases.ErrPasswordReused):
		return support.WriteProblem(c, http.StatusUnprocessableEntity, "password_reuse", "The new password cannot reuse a recently used password.")
	default:
		if policyErr, ok := errors.AsType[*passwordusecases.PasswordPolicyError](err); ok {
			return writePasswordPolicyProblem(c, policyErr)
		}
		return err
	}
}
