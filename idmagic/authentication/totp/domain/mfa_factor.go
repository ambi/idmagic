package domain

import (
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type MfaFactor struct {
	UserID     string             `json:"user_id"`
	Type       spec.MfaFactorType `json:"type"`
	Secret     *string            `json:"secret,omitempty"`
	Label      *string            `json:"label,omitempty"`
	CreatedAt  time.Time          `json:"created_at"`
	LastUsedAt *time.Time         `json:"last_used_at,omitempty"`
	// LastUsedStep は最後に受け付けた TOTP の時間ステップ。これ以前のステップのコードは
	// 受け付けない (REQ-AUTHENTICATION-059)。
	LastUsedStep *int64 `json:"last_used_step,omitempty"`
}

func (m MfaFactor) Validate() error {
	return spec.All(
		spec.Required("UserID", m.UserID),
		spec.Required("Type", m.Type, spec.Must(spec.MfaFactorType.Valid, "mfa factor type is not in enum")),
		spec.Required("CreatedAt", m.CreatedAt),
		spec.Condition(m.Type != spec.MfaFactorTOTP || m.Secret != nil && *m.Secret != "",
			"totp factor requires secret"),
	)
}
