package handlers_http

import (
	"time"

	mfadomain "github.com/ambi/idmagic/backend/authentication/mfa/domain"
)

// mfaEnrollmentBypassResponse は管理者が発行した MFA 登録の猶予の外部形である。
type mfaEnrollmentBypassResponse struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	UserID     string     `json:"user_id"`
	IssuedBy   string     `json:"issued_by"`
	IssuedAt   time.Time  `json:"issued_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	ExpiredAt  *time.Time `json:"expired_at,omitempty"`
}

func toMfaEnrollmentBypassResponse(b *mfadomain.MfaEnrollmentBypass) *mfaEnrollmentBypassResponse {
	if b == nil {
		return nil
	}
	return &mfaEnrollmentBypassResponse{
		ID: b.ID, TenantID: b.TenantID, UserID: b.UserID, IssuedBy: b.IssuedBy, IssuedAt: b.IssuedAt,
		ExpiresAt: b.ExpiresAt, ConsumedAt: b.ConsumedAt, RevokedAt: b.RevokedAt, ExpiredAt: b.ExpiredAt,
	}
}
