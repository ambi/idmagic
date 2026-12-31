package usecases

import (
	"context"
	"errors"
	"time"

	passworddomain "github.com/ambi/idmagic/idmagic/authentication/password/domain"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"

	userriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/usecases"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

var (
	ErrCurrentPasswordMismatch = errors.New("current password does not match")
	ErrPasswordReused          = errors.New("new password matches a recent password")
)

// ErrUserNotFound は feature 横断で共有する context ルートの error。
var ErrUserNotFound = authusecases.ErrUserNotFound

type ChangePasswordInput struct {
	Sub             string
	CurrentPassword string
	NewPassword     string
	Now             time.Time
	// SecondFactorVerified は、記憶済みの端末ではない実際の第二要素が成立したセッションかを表す。
	// 利用者のリスクは、これが true の変更だけが解消する (REQ-AUTHENTICATION-053)。
	SecondFactorVerified bool
}

type ChangePasswordDeps struct {
	UserRepo            userports.UserRepository
	PasswordDelegation  passwordports.PasswordDelegation
	PasswordHasher      passwordports.PasswordHasher
	PasswordHistoryRepo passwordports.PasswordHistoryRepository
	// Changes は、新しいパスワードと、それより前のトークンの失効を一緒に確定する。
	Changes                 passwordports.PasswordChangeStore
	BreachedPasswordChecker passwordports.BreachedPasswordChecker
	// TrustedDevices は変更の後に記憶済みの端末をすべて失効させる (REQ-AUTHENTICATION-028)。必須。
	TrustedDevices trusteddeviceports.UserDeviceRevoker
	UserRisk       userriskusecases.Deps
	Emit           func(spec.DomainEvent) error
	HistoryDepth   int                    // Deprecated: use Policy 指定。後方互換のためのフォールバック。
	Policy         PasswordPolicySnapshot // テナント解決済みのしきい値。ゼロ値は global default。
}

func ChangePassword(ctx context.Context, deps ChangePasswordDeps, in ChangePasswordInput) (*userdomain.User, error) {
	if err := trusteddeviceusecases.RequireRevoker(deps.TrustedDevices); err != nil {
		return nil, err
	}
	if deps.PasswordDelegation == nil {
		return changePassword(ctx, deps, in)
	}
	var result *userdomain.User
	err := deps.PasswordDelegation.WithLocalPasswordWrite(ctx, in.Sub, func() error {
		var err error
		result, err = changePassword(ctx, deps, in)
		return err
	})
	return result, err
}

func changePassword(ctx context.Context, deps ChangePasswordDeps, in ChangePasswordInput) (*userdomain.User, error) {
	user, err := deps.UserRepo.FindBySub(ctx, in.Sub)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	ok, err := deps.PasswordHasher.Verify(in.CurrentPassword, user.PasswordHash)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrCurrentPasswordMismatch
	}

	snap := resolveSnapshot(deps.Policy, deps.HistoryDepth)
	result := passworddomain.ValidateNewPassword(in.NewPassword, snap, passwordIdentifiers(user)...)
	if !result.OK {
		return nil, &PasswordPolicyError{Violations: result.Violations}
	}
	// The same validation stages as reset-password: when the paths differ in
	// strength, the weaker one becomes the effective policy.
	if deps.BreachedPasswordChecker != nil &&
		deps.BreachedPasswordChecker.IsBreached(ctx, in.NewPassword) {
		return nil, &PasswordPolicyError{Violations: []PasswordPolicyViolation{ViolationBreached}}
	}

	depth := snap.HistoryDepth
	recent, err := deps.PasswordHistoryRepo.Recent(ctx, user.ID, depth)
	if err != nil {
		return nil, err
	}
	for _, entry := range recent {
		matched, err := deps.PasswordHasher.Verify(in.NewPassword, entry.Encoded)
		if err != nil {
			return nil, err
		}
		if matched {
			return nil, ErrPasswordReused
		}
	}
	matched, err := deps.PasswordHasher.Verify(in.NewPassword, user.PasswordHash)
	if err != nil {
		return nil, err
	}
	if matched {
		return nil, ErrPasswordReused
	}

	now := in.Now.UTC()
	if now.IsZero() {
		now = clock.Now()
	}
	encoded, err := deps.PasswordHasher.Hash(in.NewPassword)
	if err != nil {
		return nil, err
	}

	// 本人がパスワードを変更したので update_password の強制アクションは自動解除する。
	clearedUpdatePassword := false
	updated, err := deps.Changes.ApplyChange(ctx, passwordports.PasswordChange{
		UserID: user.ID, Now: now, PasswordEncoded: encoded,
		Apply: func(latest *userdomain.User) (bool, error) {
			clearedUpdatePassword = applyNewPassword(latest, encoded, now)
			return true, nil
		},
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrUserNotFound
	}
	if deps.Emit != nil {
		if err := deps.Emit(&authdomain.PasswordChanged{At: now, TenantID: user.TenantID, UserID: user.ID}); err != nil {
			return nil, err
		}
		if clearedUpdatePassword {
			// 自動解除なので ActorUserID は本人 (system 操作ではなく能動的解除)。
			if err := deps.Emit(&idmdomain.UserRequiredActionCleared{
				At: now, TenantID: user.TenantID, ActorUserID: user.ID, TargetUserID: user.ID,
				Action: string(idmdomain.RequiredActionUpdatePassword),
			}); err != nil {
				return nil, err
			}
		}
	}
	// パスワードが変わった以上、それ以前に成立した第二要素の証明も同時に古くなる。
	if err := trusteddeviceusecases.RevokeOnCredentialChange(
		ctx, deps.TrustedDevices, deps.Emit, user.TenantID, user.ID, spec.TrustedDevicePasswordChange, now,
	); err != nil {
		return nil, err
	}
	if in.SecondFactorVerified {
		if err := deps.UserRisk.Clear(ctx, user.TenantID, user.ID, user.ID, userriskusecases.RemediatedByPasswordChange, now); err != nil {
			return nil, err
		}
	}
	return updated, nil
}
