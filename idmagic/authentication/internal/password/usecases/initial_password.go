package usecases

import (
	"context"

	passworddomain "github.com/ambi/idmagic/idmagic/authentication/password/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ValidateInitialPassword は管理者が指定した初回のパスワードを検証する。identifiers は対象の User の識別子である。変更時の履歴照合は行わず、
// ロールの検証より先に呼ぶので、ハッシュの生成もここでは行わない。
func ValidateInitialPassword(ctx context.Context, password string, identifiers ...string) error {
	policy := passworddomain.PolicyForTenant(tenantports.Tenant(ctx))
	result := passworddomain.ValidateNewPassword(password, policy, identifiers...)
	if !result.OK {
		return &passworddomain.PasswordPolicyError{Violations: result.Violations}
	}
	return nil
}
