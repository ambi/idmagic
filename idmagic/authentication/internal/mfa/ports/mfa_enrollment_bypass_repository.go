package ports

import (
	"context"
	"time"

	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
)

type MfaEnrollmentBypassRepository interface {
	// Issue は、利用者の終わっていない許可を閉じ、新しい許可を保存する変更を一緒に確定する。
	// 閉じた許可があれば返す。発行の時刻に期限が過ぎていれば ExpiredAt、まだ使えれば RevokedAt を持つ。
	Issue(ctx context.Context, bypass *mfadomain.MfaEnrollmentBypass) (closed *mfadomain.MfaEnrollmentBypass, err error)
	FindActive(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error)
	ConsumeActive(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error)
	RevokeActive(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error)
	ExpireOpen(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error)
}
