package handlers_http

import (
	"errors"
	"fmt"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenancyusecases "github.com/ambi/idmagic/backend/tenancy/internal/usecases"
)

// テナントの操作が返す Problem Details。どの状態コードで返すかは、そのエラーを返す use case を
// 呼ぶ操作が、宣言した型のメソッドで選ぶ。判定の関数は本文だけを返し、応答を書かない。
var (
	problemTenantNotFound  = contract.Problem("tenant_not_found", "The tenant does not exist.")
	problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")
)

// tenantMissing は、対象のテナントがないことを表すエラーかを判定する。
func tenantMissing(err error) bool {
	return errors.Is(err, tenancyusecases.ErrTenantNotFound)
}

// invalidTenantRequest は、テナントの入力検証の失敗であれば invalid_request の本文を返す。
func invalidTenantRequest(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, tenancyusecases.ErrInvalidTenantID),
		errors.Is(err, tenancyusecases.ErrDisplayNameEmpty),
		errors.Is(err, tenancyusecases.ErrDefaultTenant),
		errors.Is(err, tenancydomain.ErrEndpointStyleUnknown),
		errors.Is(err, tenancydomain.ErrSubdomainStyleNoBase):
		return contract.Problem("invalid_request", err.Error()), true
	case errors.Is(err, tenancyusecases.ErrUnsupportedDefaultLocale):
		return contract.Problem("invalid_request", "The default locale has no bundled translation for notification emails."), true
	}
	return contract.Body{}, false
}

// policyOverrideWeaker は、テナントのポリシーの上書きがシステムの下限より弱ければ、
// 下限を示す policy_override_weaker の本文を返す。
func (d Deps) policyOverrideWeaker(err error) (contract.Body, bool) {
	if !errors.Is(err, tenancyusecases.ErrPolicyOverrideWeaker) {
		return contract.Body{}, false
	}
	floor := d.tenantPolicyFloor()
	message := fmt.Sprintf(
		"A tenant policy override cannot be weaker than the product baseline "+
			"(min_length≥%d / max_length≤%d / history_depth≥%d), "+
			"max_age_days must be between %d and %d when set, "+
			"max_delegation_depth must be between 1 and %d, "+
			"and trusted_device_max_age_seconds must be between 0 and %d",
		floor.MinLength, floor.MaxLength, floor.HistoryDepth,
		tenancyusecases.PasswordMaxAgeDaysFloor, tenancyusecases.PasswordMaxAgeDaysCeiling,
		tenancydomain.DefaultMaxDelegationDepth,
		tenancydomain.TrustedDeviceMaxAgeCeilingSeconds,
	)
	return contract.Problem("policy_override_weaker", message), true
}
