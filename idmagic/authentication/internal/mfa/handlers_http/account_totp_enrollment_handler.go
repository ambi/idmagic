// /api/account/v1/mfa/totp/* — エンドユーザー自身の TOTP の self-service 登録・解除。
// 登録は確認コード、解除は有効な TOTP コードによる所持証明に加え、
// 解除は step-up 再認証 を要求する。
package handlers_http

import (
	"errors"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type totpEnrollmentStartResponse struct {
	Secret      string `json:"secret"`
	OTPAuthURI  string `json:"otpauth_uri"`
	AccountName string `json:"account_name"`
	Issuer      string `json:"issuer"`
}

type totpEnrollmentConfirmRequest struct {
	Secret string `json:"secret"`
	Code   string `json:"code"`
}

type mfaFactorRemoveRequest struct {
	Code string `json:"code"`
}

func accountMfaDeps(d httpdeps.Deps) mfausecases.AccountMfaDeps {
	return mfausecases.AccountMfaDeps{
		UserRepo: d.UserRepo, MfaFactorRepo: d.MfaFactorRepo, TrustedDevices: d.TrustedDeviceRevoker(),
		Emit: d.Emit, Issuer: d.Issuer,
	}
}

func HandleStartTotpEnrollment(d httpdeps.Deps, c *echo.Context) error {
	r := contract.StartTotpEnrollment{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, err := httpdeps.RequireAuthenticatedSub(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	start, err := mfausecases.StartTOTPEnrollment(c.Request().Context(), accountMfaDeps(d), sub)
	switch {
	case errors.Is(err, mfausecases.ErrMfaAlreadyEnrolled):
		return r.Status409(c, httpdeps.ProblemMfaAlreadyEnrolled)
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(totpEnrollmentStartResponse{
		Secret: start.Secret, OTPAuthURI: start.OTPAuthURI,
		AccountName: start.AccountName, Issuer: start.Issuer,
	}))
}

func HandleConfirmTotpEnrollment(d httpdeps.Deps, c *echo.Context) error {
	r := contract.ConfirmTotpEnrollment{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// TOTP factor の確定は認証強度を変更する高 sensitivity 操作。
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	var input totpEnrollmentConfirmRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	err = mfausecases.ConfirmTOTPEnrollment(c.Request().Context(), accountMfaDeps(d),
		mfausecases.ConfirmTOTPEnrollmentInput{
			Sub: sub, Secret: input.Secret, Code: input.Code, Now: clock.Now(),
		})
	switch {
	case errors.Is(err, mfausecases.ErrMfaAlreadyEnrolled):
		return r.Status409(c, httpdeps.ProblemMfaAlreadyEnrolled)
	case errors.Is(err, mfausecases.ErrInvalidTOTPCode):
		return r.Status400(c, httpdeps.ProblemInvalidTOTP)
	case errors.Is(err, mfausecases.ErrInvalidTOTPSecret):
		return r.Status400(c, httpdeps.ProblemInvalidTOTPSecret)
	case err != nil:
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func HandleRemoveTotpFactor(d httpdeps.Deps, c *echo.Context) error {
	r := contract.RemoveTotpFactor{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// MFA factor の解除は高 sensitivity 操作。step-up 再認証を要求する。
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	var input mfaFactorRemoveRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	err = d.CredentialAttempts().Attempt(c.Request().Context(), sessionports.LoginThrottleSecondFactor, sub, func() (bool, error) {
		err := mfausecases.RemoveTOTPFactor(c.Request().Context(), accountMfaDeps(d),
			mfausecases.RemoveTOTPFactorInput{Sub: sub, Code: input.Code, Now: clock.Now()})
		return err == nil, err
	})
	if throttled, ok := errors.AsType[*authusecases.AttemptsThrottledError](err); ok {
		return support.WriteRateLimited(c, throttled.RetryAfterSeconds)
	}
	switch {
	case errors.Is(err, mfausecases.ErrMfaNotEnrolled):
		return r.Status404(c, httpdeps.ProblemMfaNotEnrolled)
	case errors.Is(err, mfausecases.ErrInvalidTOTPCode):
		return r.Status400(c, httpdeps.ProblemInvalidTOTP)
	case err != nil:
		return err
	}
	return r.Status204(c, contract.NoContent())
}
