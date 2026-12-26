package usecases

import (
	"time"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// RuleView は、サインインポリシーの規則の外部形である。Application と Agent の管理 API が同じ形で返す。
// 保存の入力と同じ項目をすべて持ち、読んだ値をそのまま保存しても規則は変わらない。
type RuleView struct {
	RuleID             string             `json:"rule_id"`
	Name               string             `json:"name"`
	Enabled            bool               `json:"enabled"`
	RequiredAuthn      RequiredAuthnView  `json:"required_authn"`
	Condition          ConditionView      `json:"condition"`
	MfaEnrollment      *MfaEnrollmentView `json:"mfa_enrollment,omitempty"`
	AllowTrustedDevice *bool              `json:"allow_trusted_device,omitempty"`
	BlockAccess        bool               `json:"block_access,omitempty"`

	RequirePasswordChange bool `json:"require_password_change,omitempty"`
}

type RequiredAuthnView struct {
	Strength policydomain.RequiredAuthnStrength `json:"strength"`
}

type ConditionView struct {
	NetworkAllowCIDRs   []string                      `json:"network_allow_cidrs,omitempty"`
	ReauthMaxAgeSeconds *int                          `json:"reauth_max_age_seconds,omitempty"`
	MinSignInRisk       *policydomain.SignInRiskLevel `json:"min_sign_in_risk,omitempty"`
	MinUserRisk         *policydomain.SignInRiskLevel `json:"min_user_risk,omitempty"`
}

type MfaEnrollmentView struct {
	EnforcementStartAt *time.Time `json:"enforcement_start_at,omitempty"`
	GracePeriodSeconds *int       `json:"grace_period_seconds,omitempty"`
	AllowAdminBypass   bool       `json:"allow_admin_bypass"`
}

// RuleViews は規則の並びを外部形にする。規則がなくても空の配列を返す。
func RuleViews(rules []policydomain.SignInRule) []RuleView {
	out := make([]RuleView, len(rules))
	for i, rule := range rules {
		out[i] = RuleView{
			RuleID: rule.RuleID, Name: rule.Name, Enabled: rule.Enabled,
			RequiredAuthn: RequiredAuthnView{Strength: rule.RequiredAuthn.Strength},
			Condition: ConditionView{
				NetworkAllowCIDRs:   rule.Condition.NetworkAllowCIDRs,
				ReauthMaxAgeSeconds: rule.Condition.ReauthMaxAgeSeconds,
				MinSignInRisk:       rule.Condition.MinSignInRisk,
				MinUserRisk:         rule.Condition.MinUserRisk,
			},
			AllowTrustedDevice: rule.AllowTrustedDevice, BlockAccess: rule.BlockAccess,
			RequirePasswordChange: rule.RequirePasswordChange,
		}
		if m := rule.MfaEnrollment; m != nil {
			out[i].MfaEnrollment = &MfaEnrollmentView{
				EnforcementStartAt: m.EnforcementStartAt, GracePeriodSeconds: m.GracePeriodSeconds, AllowAdminBypass: m.AllowAdminBypass,
			}
		}
	}
	return out
}
