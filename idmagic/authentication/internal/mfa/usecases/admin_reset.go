package usecases

// 管理者による認証器リセット (第 2 層)。管理者は対象 factor を
// 削除するだけで、代わりの factor を登録することはできない (なりすまし面を作らない
// ため)。TOTP / WebAuthn の両方が無くなった場合だけ、既存の管理者承認 enrollment
// bypass (IssueMfaEnrollmentBypass と同じ機構) を自動発行し、次回ログインを
// fail-closed な enrollment-required flow へ接続する。

import (
	"context"
	"errors"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	recoveryports "github.com/ambi/idmagic/idmagic/authentication/recovery/ports"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var ErrAuthenticatorResetNotAllowed = errors.New("authenticator reset is not allowed")

// reenrollmentBypassTTL is the lifetime of the enrollment bypass that
// ResetUserAuthenticators auto-issues when a reset leaves the target user
// with no second factor. It reuses IssueMfaEnrollmentBypass's [1m, 1h] bound.
const reenrollmentBypassTTL = time.Hour

// AuthenticatorResetDeps は MfaEnrollmentDeps に recovery code repository を足した
// もの。reset は factor 削除後に IssueMfaEnrollmentBypass をそのまま再利用するため
// MfaEnrollmentDeps を埋め込む。
type AuthenticatorResetDeps struct {
	MfaEnrollmentDeps
	RecoveryCodeRepo recoveryports.RecoveryCodeRepository
	// TrustedDevices はリセットの後に記憶済みの端末をすべて失効させる (REQ-AUTHENTICATION-028)。必須。
	TrustedDevices trusteddeviceports.UserDeviceRevoker
	// RevokeUserAccess は、認証器を消す前に発行済みのトークンを失効させる (REQ-SHAREDSIGNALS-012)。
	RevokeUserAccess sessionports.RevokeUserAccess
}

type AuthenticatorResetResult struct {
	MfaEnrolled          bool
	ReenrollmentRequired bool
	Bypass               *mfadomain.MfaEnrollmentBypass
}

func ResetUserAuthenticators(
	ctx context.Context,
	deps AuthenticatorResetDeps,
	actorID, userID string,
	targets []spec.AuthenticatorResetTarget,
	now time.Time,
) (*AuthenticatorResetResult, error) {
	if err := trusteddeviceusecases.RequireRevoker(deps.TrustedDevices); err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, ErrAuthenticatorResetNotAllowed
	}
	for _, target := range targets {
		if !target.Valid() {
			return nil, ErrAuthenticatorResetNotAllowed
		}
	}
	user, err := deps.UserRepo.FindBySub(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantports.TenantID(ctx) || !user.IsActive() {
		return nil, ErrAuthenticatorResetNotAllowed
	}

	now = authusecases.NormalizedNow(now)
	if err := deps.RevokeUserAccess.Revoke(ctx, sessionports.UserAccessEnd{
		TenantID: user.TenantID, UserID: userID, ActorUserID: actorID, Reason: spec.SessionEndMfaChange, At: now,
	}); err != nil {
		return nil, err
	}

	emitMfaEnrollmentEvent(deps.Emit, &authdomain.AuthenticatorResetRequested{
		At: now, TenantID: user.TenantID, ActorUserID: actorID, UserID: userID, Targets: targets,
	})

	for _, target := range targets {
		switch target {
		case spec.AuthenticatorResetTotp:
			if err := deps.MfaFactorRepo.Delete(ctx, userID, spec.MfaFactorTOTP); err != nil {
				return nil, err
			}
		case spec.AuthenticatorResetWebauthn:
			if deps.WebAuthnCredentialRepo == nil {
				continue
			}
			if err := deps.WebAuthnCredentialRepo.DeleteAllForSub(ctx, userID); err != nil {
				return nil, err
			}
		case spec.AuthenticatorResetRecoveryCode:
			if deps.RecoveryCodeRepo == nil {
				continue
			}
			if err := deps.RecoveryCodeRepo.DeleteAllForSub(ctx, userID); err != nil {
				return nil, err
			}
		}
	}

	if err := authusecases.SyncMfaEnrolled(ctx, deps.UserRepo, deps.MfaFactorRepo, deps.WebAuthnCredentialRepo, user, now); err != nil {
		return nil, err
	}

	result := &AuthenticatorResetResult{MfaEnrolled: user.MfaEnrolled}
	if !user.MfaEnrolled {
		bypass, err := IssueMfaEnrollmentBypass(ctx, deps.MfaEnrollmentDeps, actorID, userID, reenrollmentBypassTTL, now)
		if err != nil && !errors.Is(err, ErrMfaEnrollmentAlreadyComplete) {
			return nil, err
		}
		if bypass != nil {
			result.ReenrollmentRequired = true
			result.Bypass = bypass
		}
	}

	emitMfaEnrollmentEvent(deps.Emit, &authdomain.AuthenticatorResetCompleted{
		At: now, TenantID: user.TenantID, ActorUserID: actorID, UserID: userID,
		Targets: targets, MfaEnrolled: result.MfaEnrolled, ReenrollmentRequired: result.ReenrollmentRequired,
	})
	// 管理者が認証器をリセットした以上、それ以前に成立した第二要素の証明も古くなる。
	if err := trusteddeviceusecases.RevokeOnCredentialChange(
		ctx, deps.TrustedDevices, trusteddeviceusecases.EmitWithoutError(deps.Emit),
		user.TenantID, userID, spec.TrustedDeviceAdminRevoke, now,
	); err != nil {
		return nil, err
	}
	return result, nil
}
