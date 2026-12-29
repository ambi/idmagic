// /api/account/v1/mfa/recovery-codes/* — backup recovery code の self-service 生成・失効。
// 生成は平文を一度だけ返し、DB には hash のみ保存する。生成・失効はいずれも
// 高 sensitivity 操作として step-up 再認証 を要求する。
package handlers_http

import (
	"time"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	recoveryusecases "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"

	"github.com/labstack/echo/v5"
)

type recoveryCodesGenerateResponse struct {
	Codes       []string  `json:"codes"`
	GeneratedAt time.Time `json:"generated_at"`
}

func recoveryCodesDeps(d httpdeps.Deps) recoveryusecases.RecoveryCodesDeps {
	return recoveryusecases.RecoveryCodesDeps{
		UserRepo: d.UserRepo, RecoveryCodeRepo: d.RecoveryCodeRepo, Hasher: d.PasswordHasher, Emit: d.Emit,
	}
}

func HandleGenerateRecoveryCodes(d httpdeps.Deps, c *echo.Context) error {
	r := contract.GenerateRecoveryCodes{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	if d.RecoveryCodeRepo == nil {
		return r.Status503(c, problemRecoveryUnavailable)
	}
	result, err := recoveryusecases.GenerateRecoveryCodes(c.Request().Context(), recoveryCodesDeps(d), sub, clock.Now())
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(recoveryCodesGenerateResponse{
		Codes: result.Codes, GeneratedAt: result.GeneratedAt,
	}))
}

func HandleRevokeRecoveryCodes(d httpdeps.Deps, c *echo.Context) error {
	r := contract.RevokeRecoveryCodes{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	if d.RecoveryCodeRepo == nil {
		return r.Status503(c, problemRecoveryUnavailable)
	}
	if err := recoveryusecases.RevokeRecoveryCodes(c.Request().Context(), recoveryCodesDeps(d), sub, clock.Now()); err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

var problemRecoveryUnavailable = contract.Problem("recovery_unavailable", "Recovery codes are unavailable.")
