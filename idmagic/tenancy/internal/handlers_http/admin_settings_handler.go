package handlers_http

import (
	"net/http"
	"slices"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/notification/template"
	tenancyusecases "github.com/ambi/idmagic/idmagic/tenancy/internal/usecases"

	"github.com/labstack/echo/v5"
)

// requireTenantAdmin は actor.tenant_id を権限境界として、admin / system_admin の
// いずれかが actor.tenant_id に居る場合にだけ通す。AdminSettings* permissions の
// allow_when と一致する。
func (d Deps) requireTenantAdmin(c *echo.Context) (*support.Principal, error) {
	actor, err := d.ResolveAdminActor(c)
	if err != nil {
		return nil, err
	}
	if actor.TenantID != support.RequestTenantID(c) {
		return nil, support.ErrAdminAccessDenied
	}
	if !slices.Contains(actor.Roles, "admin") && !slices.Contains(actor.Roles, "system_admin") {
		return nil, support.ErrAdminAccessDenied
	}
	return actor, nil
}

type AdminSettingsResponse struct {
	TenantID               string                          `json:"tenant_id"`
	Realm                  string                          `json:"realm"`
	DisplayName            string                          `json:"display_name"`
	PasswordPolicyOverride *passwordPolicyOverrideResponse `json:"password_policy_override,omitempty"`
	PasswordPolicyDefaults passwordPolicyDefaults          `json:"password_policy_defaults"`
	// MaxDelegationDepth はテナント上書き (未設定なら省略)、MaxDelegationDepthDefault は
	// 上書きが無いときに適用される値であり、同時に上書きが超えられない上限でもある。
	// 管理 UI が具体数字を示し、超過を送る前に弾けるよう両方返す。
	MaxDelegationDepth        *int `json:"max_delegation_depth,omitempty"`
	MaxDelegationDepthDefault int  `json:"max_delegation_depth_default"`
	// TrustedDeviceMaxAgeSeconds はテナントが明示した信頼済みデバイスの有効期間 (未設定なら
	// 省略 = 機能無効)、Ceiling は設定できる上限。管理 UI が具体数字を示し、超過を送る前に
	// 弾けるよう両方返す。
	TrustedDeviceMaxAgeSeconds        *int `json:"trusted_device_max_age_seconds,omitempty"`
	TrustedDeviceMaxAgeSecondsCeiling int  `json:"trusted_device_max_age_seconds_ceiling"`
	// DefaultLocale は通知の locale 解決の第 2 段。空文字列はシステム既定を使う意味。
	// SupportedLocales はカタログが同梱翻訳を持つ locale で、UI の選択肢になる
	// (決定 7)。
	DefaultLocale    string               `json:"default_locale,omitempty"`
	SupportedLocales []string             `json:"supported_locales"`
	Quota            *tenantQuotaResponse `json:"quota,omitempty"`
	Usage            *tenantUsageResponse `json:"usage,omitempty"`
}

type passwordPolicyDefaults struct {
	MinLength    int `json:"min_length"`
	MaxLength    int `json:"max_length"`
	HistoryDepth int `json:"history_depth"`
	// MaxAgeDays is 0 when expiry is off, which is the product default.
	MaxAgeDays int `json:"max_age_days"`
}

type adminSettingsUpdateRequest struct {
	DisplayName            *string                               `json:"display_name,omitempty"`
	PasswordPolicyOverride *tenancydomain.PasswordPolicyOverride `json:"password_policy_override,omitempty"`
	// MaxDelegationDepth は省略で現状維持、0 で上書き解除。
	MaxDelegationDepth *int `json:"max_delegation_depth,omitempty"`
	// TrustedDeviceMaxAgeSeconds は省略で現状維持、0 で機能無効へ戻す。
	TrustedDeviceMaxAgeSeconds *int `json:"trusted_device_max_age_seconds,omitempty"`
	// DefaultLocale は省略で現状維持、空文字列でシステム既定へ戻す。
	DefaultLocale *string `json:"default_locale,omitempty"`
}

func (d Deps) handleGetAdminSettings(c *echo.Context) error {
	actor, err := d.requireTenantAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenant, err := d.TenantRepo.FindByID(c.Request().Context(), actor.TenantID)
	if err != nil {
		return err
	}
	if tenant == nil {
		return support.WriteProblem(c, http.StatusNotFound, "tenant_not_found", "The tenant does not exist.")
	}
	if d.QuotaRepo != nil {
		if q, err := d.QuotaRepo.GetQuota(c.Request().Context(), tenant.ID); err == nil {
			tenant.Quota = q
		}
		if u, err := d.QuotaRepo.GetUsage(c.Request().Context(), tenant.ID); err == nil {
			tenant.Usage = u
		}
	}
	resp := d.toAdminSettingsResponse(tenant)
	return support.ETagJSON(c, http.StatusOK, resp)
}

func (d Deps) handleUpdateAdminSettings(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateAdminSettings{}
	actor, err := d.requireTenantAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input adminSettingsUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	var quota *tenancydomain.TenantQuota
	var usage *tenancydomain.TenantUsage
	if d.QuotaRepo != nil {
		quota, _ = d.QuotaRepo.GetQuota(c.Request().Context(), actor.TenantID)
		usage, _ = d.QuotaRepo.GetUsage(c.Request().Context(), actor.TenantID)
	}
	view := func(current *tenancydomain.Tenant) AdminSettingsResponse {
		response := d.toAdminSettingsResponse(current)
		response.Quota, response.Usage = toTenantQuotaResponse(quota), toTenantUsageResponse(usage)
		return response
	}
	now := clock.Now()
	tenant, err := tenancyusecases.Update(
		c.Request().Context(), d.TenantRepo, actor.TenantID,
		tenancyusecases.UpdateInput{
			CheckCurrent: func(current *tenancydomain.Tenant) error {
				tag, err := support.EntityTag(view(current))
				if err != nil {
					return err
				}
				return condition.Match(tag, true)
			},
			DisplayName:                input.DisplayName,
			PasswordPolicyOverride:     input.PasswordPolicyOverride,
			MaxDelegationDepth:         input.MaxDelegationDepth,
			TrustedDeviceMaxAgeSeconds: input.TrustedDeviceMaxAgeSeconds,
			DefaultLocale:              input.DefaultLocale,
		},
		d.tenantPolicyFloor(),
		now,
	)
	if invalid, ok := invalidTenantRequest(err); ok {
		return r.Status400(c, invalid)
	}
	if weaker, ok := d.policyOverrideWeaker(err); ok {
		return r.Status422(c, weaker)
	}
	if err != nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&tenancydomain.TenantUpdated{
			At: now, ActorUserID: actor.ID, TenantID: tenant.ID,
			ChangedFields: adminSettingsChangedFields(input),
		})
	}
	return r.Status200(c, contract.ETagJSON(view(tenant)))
}

func (d Deps) toAdminSettingsResponse(t *tenancydomain.Tenant) AdminSettingsResponse {
	floor := d.tenantPolicyFloor()
	response := AdminSettingsResponse{
		TenantID:               t.ID,
		Realm:                  t.Realm,
		DisplayName:            t.DisplayName,
		PasswordPolicyOverride: toPasswordPolicyOverrideResponse(t.PasswordPolicyOverride),
		PasswordPolicyDefaults: passwordPolicyDefaults{
			MinLength:    floor.MinLength,
			MaxLength:    floor.MaxLength,
			HistoryDepth: floor.HistoryDepth,
			MaxAgeDays:   tenancydomain.PasswordPolicyMaxAgeDays,
		},
		MaxDelegationDepth:                t.MaxDelegationDepth,
		MaxDelegationDepthDefault:         tenancydomain.DefaultMaxDelegationDepth,
		TrustedDeviceMaxAgeSeconds:        t.TrustedDeviceMaxAgeSeconds,
		TrustedDeviceMaxAgeSecondsCeiling: tenancydomain.TrustedDeviceMaxAgeCeilingSeconds,
		SupportedLocales:                  template.SupportedLocales(),
		Quota:                             toTenantQuotaResponse(t.Quota),
		Usage:                             toTenantUsageResponse(t.Usage),
	}
	if t.DefaultLocale != nil {
		response.DefaultLocale = *t.DefaultLocale
	}
	return response
}

func adminSettingsChangedFields(input adminSettingsUpdateRequest) []string {
	fields := []string{}
	if input.DisplayName != nil {
		fields = append(fields, "display_name")
	}
	if input.PasswordPolicyOverride != nil {
		fields = append(fields, "password_policy_override")
	}
	if input.MaxDelegationDepth != nil {
		fields = append(fields, "max_delegation_depth")
	}
	if input.TrustedDeviceMaxAgeSeconds != nil {
		fields = append(fields, "trusted_device_max_age_seconds")
	}
	if input.DefaultLocale != nil {
		fields = append(fields, "default_locale")
	}
	return fields
}
