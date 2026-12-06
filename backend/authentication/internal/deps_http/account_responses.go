package deps_http

import (
	"errors"

	mfausecases "github.com/ambi/idmagic/backend/authentication/internal/mfa/usecases"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"

	"github.com/labstack/echo/v5"
)

// RefuseWithoutStepUp は、ステップアップ認証を求める前提判定（RequireStepUpSub など）が返したエラーを拒否する。
// contract.RefuseAccount の拒否に加えて、直近の認証を求める応答を書く。
func RefuseWithoutStepUp(c *echo.Context, err error, r contract.Refusals) error {
	if errors.Is(err, mfausecases.ErrStepUpRequired) {
		return contract.RefuseStepUp(c, r)
	}
	return contract.RefuseAccount(c, err, r)
}

// 本人の API の use case が返すエラーの Problem Details。どの状態コードで返すかは、
// そのエラーを返す use case を呼ぶ操作が、宣言した型のメソッドで選ぶ。
var (
	ProblemSessionNotFound          = contract.Problem("session_not_found", "The session does not exist.")
	ProblemMfaAlreadyEnrolled       = contract.Problem("mfa_already_enrolled", "An authenticator app is already enrolled.")
	ProblemMfaNotEnrolled           = contract.Problem("mfa_not_enrolled", "No authenticator app is enrolled.")
	ProblemInvalidTOTP              = contract.Problem("invalid_totp", "Check the authentication code.")
	ProblemInvalidTOTPSecret        = contract.Problem("invalid_request", "Restart the enrollment process.")
	ProblemWebAuthnUnavailable      = contract.Problem("webauthn_unavailable", "Passkey authentication is unavailable.")
	ProblemWebAuthnChallengeExpired = contract.Problem("webauthn_challenge_expired", "Restart passkey enrollment.")
	ProblemInvalidWebAuthn          = contract.Problem("invalid_webauthn", "Passkey verification failed.")
	ProblemWebAuthnNotFound         = contract.Problem("webauthn_not_found", "The requested passkey was not found.")
	ProblemInvalidRecoveryCode      = contract.Problem("invalid_recovery_code", "Check the recovery code.")
)
