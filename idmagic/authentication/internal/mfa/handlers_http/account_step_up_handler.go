// /api/account/v1/step-up — 高 sensitivity な self-service 操作のための step-up 再認証。
// start は利用可能な factor を返し、complete は password / TOTP を
// 検証して session に step_up_at を刻む。sensitive ハンドラは httpdeps.RequireStepUpSub /
// httpdeps.RequireStepUpSession を前段ゲートに使い、recency 窓を外れていれば
// 403 step_up_required。
package handlers_http

import (
	"encoding/json"
	"errors"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	recoveryusecases "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	webauthnhttp "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/handlers_http"
	webauthnusecases "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/usecases"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type StepUpStartResponse struct {
	Methods []string `json:"methods"`
}

type stepUpCompleteRequest struct {
	Method    string          `json:"method"`
	Password  string          `json:"password"`
	Code      string          `json:"code"`
	Assertion json.RawMessage `json:"assertion,omitempty"`
}

func stepUpDeps(d httpdeps.Deps, c *echo.Context) mfausecases.StepUpDeps {
	return mfausecases.StepUpDeps{
		UserRepo:         d.UserRepo,
		PasswordHasher:   d.PasswordHasher,
		MfaFactorRepo:    d.MfaFactorRepo,
		WebAuthn:         webauthnhttp.WebAuthnAccountDeps(d, c),
		RecoveryCodeRepo: d.RecoveryCodeRepo,
		SessionManager:   d.SessionManager,
		Emit:             d.Emit,
	}
}

// HandleStepUpWebAuthnChallenge は step-up 再認証用の WebAuthn assertion challenge を発行する。
// challenge は現在の認証済み session id をキーに保存し、complete で method=webauthn として検証する。
func HandleStepUpWebAuthnChallenge(d httpdeps.Deps, c *echo.Context) error {
	r := contract.StartStepUpWebAuthnChallenge{}
	if webauthnhttp.ResolveRPForRequest(c, d.Deps, d.WebAuthnRP) == nil {
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	authn, err := httpdeps.RequireAuthenticatedAuthn(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	assertion, err := webauthnusecases.BeginWebAuthnAssertion(c.Request().Context(), webauthnhttp.WebAuthnAccountDeps(d, c), authn.SessionID, authn.UserID)
	switch {
	case errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured):
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	case errors.Is(err, webauthnusecases.ErrWebAuthnNoCredential):
		return r.Status404(c, contract.Problem("webauthn_not_enrolled", "No passkey is enrolled."))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(assertion))
}

func HandleStartStepUp(d httpdeps.Deps, c *echo.Context) error {
	r := contract.StartStepUpAuthentication{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	authn, err := httpdeps.RequireAuthenticatedAuthn(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	methods, err := mfausecases.StepUpStart(c.Request().Context(), stepUpDeps(d, c), authn.UserID, authn.SessionID)
	if err != nil {
		return err
	}
	out := make([]string, len(methods))
	for i, m := range methods {
		out[i] = string(m)
	}
	return r.Status200(c, contract.JSON(StepUpStartResponse{Methods: out}))
}

func HandleCompleteStepUp(d httpdeps.Deps, c *echo.Context) error {
	r := contract.CompleteStepUpAuthentication{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	authn, err := httpdeps.RequireAuthenticatedAuthn(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	var input stepUpCompleteRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	complete := func() (bool, error) {
		err := mfausecases.CompleteStepUp(c.Request().Context(), stepUpDeps(d, c), mfausecases.CompleteStepUpInput{
			Sub:       authn.UserID,
			SessionID: authn.SessionID,
			Method:    mfausecases.StepUpMethod(input.Method),
			Password:  input.Password,
			Code:      input.Code,
			Assertion: []byte(input.Assertion),
			Now:       clock.Now(),
		})
		return err == nil, err
	}
	if kind, guessable := stepUpThrottleKind(mfausecases.StepUpMethod(input.Method)); guessable {
		err = d.CredentialAttempts().Attempt(c.Request().Context(), kind, authn.UserID, complete)
	} else {
		_, err = complete()
	}
	if throttled, ok := errors.AsType[*authusecases.AttemptsThrottledError](err); ok {
		return support.WriteRateLimited(c, throttled.RetryAfterSeconds)
	}
	switch {
	case errors.Is(err, mfausecases.ErrStepUpFailed):
		return r.Status403(c, contract.Problem("step_up_failed", "Reauthentication failed. Check the input."))
	case errors.Is(err, mfausecases.ErrStepUpUnsupportedMethod):
		return r.Status400(c, contract.Problem("invalid_request", "This reauthentication method is unavailable."))
	case errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured):
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	case errors.Is(err, webauthnusecases.ErrWebAuthnChallengeMissing):
		return r.Status400(c, httpdeps.ProblemWebAuthnChallengeExpired)
	case errors.Is(err, webauthnusecases.ErrWebAuthnVerification):
		return r.Status400(c, httpdeps.ProblemInvalidWebAuthn)
	case errors.Is(err, recoveryusecases.ErrRecoveryCodeInvalid):
		return r.Status400(c, httpdeps.ProblemInvalidRecoveryCode)
	case err != nil:
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// stepUpThrottleKind は、推測で突破できる手段の試行の種類を返す。WebAuthn は数えない (REQ-AUTHENTICATION-060)。
func stepUpThrottleKind(method mfausecases.StepUpMethod) (sessionports.LoginThrottleKind, bool) {
	switch method {
	case mfausecases.StepUpMethodPassword:
		return sessionports.LoginThrottleReauthentication, true
	case mfausecases.StepUpMethodTOTP, mfausecases.StepUpMethodRecoveryCode:
		return sessionports.LoginThrottleSecondFactor, true
	default:
		return "", false
	}
}
