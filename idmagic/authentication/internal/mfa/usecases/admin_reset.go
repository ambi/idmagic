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
	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var ErrAuthenticatorResetNotAllowed = errors.New("authenticator reset is not allowed")

// reenrollmentBypassTTL is the lifetime of the enrollment bypass that
// ResetUserAuthenticators auto-issues when a reset leaves the target user
// with no second factor. It reuses IssueMfaEnrollmentBypass's [1m, 1h] bound.
const reenrollmentBypassTTL = time.Hour

// AuthenticatorResetDeps は、認証器のリセットの依存である。
// reset は factor 削除後に IssueMfaEnrollmentBypass をそのまま再利用するため
// MfaEnrollmentDeps を埋め込む。
type AuthenticatorResetDeps struct {
	MfaEnrollmentDeps
	// FactorChanges は、要素の削除を、mfa_enrolled と記憶済みの端末の失効と一緒に確定する。
	FactorChanges mfaports.FactorChangeStore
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

	// 管理者が認証器をリセットした以上、それ以前に成立した第二要素の証明も古くなる。
	change, err := deps.FactorChanges.ApplyFactorChange(ctx, mfaports.FactorChange{
		UserID: userID, Write: mfaports.ResetAuthenticators{Targets: targets}, Reason: spec.TrustedDeviceAdminRevoke, Now: now,
	})
	if err != nil {
		return nil, err
	}
	if change == nil {
		return nil, ErrAuthenticatorResetNotAllowed
	}

	result := &AuthenticatorResetResult{MfaEnrolled: change.User.MfaEnrolled}
	if !change.User.MfaEnrolled {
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
	if err := trusteddeviceusecases.EmitRevoked(trusteddeviceusecases.EmitWithoutError(deps.Emit), change.RevokedDevices, now); err != nil {
		return nil, err
	}
	return result, nil
}
