// /api/account/v1/mfa/webauthn/* — エンドユーザー自身の WebAuthn / Passkey の self-service
// 登録・解除。登録は attestation 検証 (RP ID / origin / challenge) を所持
// 証明とし、解除は step-up 再認証 を要求する。
package handlers_http

import (
	"encoding/json"
	"errors"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	webauthnusecases "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type webAuthnRegistrationFinishRequest struct {
	Attestation json.RawMessage `json:"attestation"`
	Label       *string         `json:"label,omitempty"`
}

type webAuthnCredentialRemoveRequest struct {
	CredentialID string `json:"credential_id"`
}

// WebAuthnAccountDeps は webauthn ceremony use case の依存を組み立てる。webauthn 自身の
// handler に加え、mfa の step-up ハンドラからも package 境界を越えて呼ばれる。
func WebAuthnAccountDeps(d httpdeps.Deps, c *echo.Context) webauthnusecases.WebAuthnDeps {
	return webauthnusecases.WebAuthnDeps{
		RP:             ResolveRPForRequest(c, d.Deps, d.WebAuthnRP),
		UserRepo:       d.UserRepo,
		CredentialRepo: d.WebAuthnCredentialRepo,
		MfaFactorRepo:  d.MfaFactorRepo,
		SessionStore:   d.WebAuthnSessionStore,
		TrustedDevices: d.TrustedDeviceRevoker(),
		Emit:           d.Emit,
	}
}

func HandleStartWebAuthnRegistration(d httpdeps.Deps, c *echo.Context) error {
	r := contract.StartWebAuthnRegistration{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// 盗んだセッションで攻撃者の資格情報を足せないよう、解除と同じ再認証を求める (REQ-AUTHENTICATION-038)。
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	creation, err := webauthnusecases.StartWebAuthnRegistration(c.Request().Context(), WebAuthnAccountDeps(d, c), sub)
	switch {
	case errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured):
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(creation))
}

func HandleFinishWebAuthnRegistration(d httpdeps.Deps, c *echo.Context) error {
	r := contract.FinishWebAuthnRegistration{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// 盗んだセッションで攻撃者の資格情報を足せないよう、解除と同じ再認証を求める (REQ-AUTHENTICATION-038)。
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	var input webAuthnRegistrationFinishRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	err = webauthnusecases.FinishWebAuthnRegistration(
		c.Request().Context(), WebAuthnAccountDeps(d, c), sub, []byte(input.Attestation), input.Label, clock.Now(),
	)
	switch {
	case errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured):
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	case errors.Is(err, webauthnusecases.ErrWebAuthnChallengeMissing):
		return r.Status400(c, httpdeps.ProblemWebAuthnChallengeExpired)
	case errors.Is(err, webauthnusecases.ErrWebAuthnVerification):
		return r.Status400(c, httpdeps.ProblemInvalidWebAuthn)
	case err != nil:
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func HandleRemoveWebAuthnCredential(d httpdeps.Deps, c *echo.Context) error {
	r := contract.RemoveWebAuthnCredential{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// Passkey の解除は高 sensitivity 操作。step-up 再認証を要求する。
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	if d.WebAuthnCredentialRepo == nil {
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	}
	var input webAuthnCredentialRemoveRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	err = webauthnusecases.RemoveWebAuthnCredential(
		c.Request().Context(), WebAuthnAccountDeps(d, c), sub, input.CredentialID, clock.Now(),
	)
	switch {
	case errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured):
		return r.Status503(c, httpdeps.ProblemWebAuthnUnavailable)
	case errors.Is(err, webauthnusecases.ErrWebAuthnCredentialNotFound):
		return r.Status404(c, httpdeps.ProblemWebAuthnNotFound)
	case err != nil:
		return err
	}
	return r.Status204(c, contract.NoContent())
}
