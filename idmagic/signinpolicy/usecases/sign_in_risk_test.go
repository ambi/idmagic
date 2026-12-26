package usecases

import (
	"errors"
	"testing"
	"time"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

func riskPolicyRule(id string, minimum policydomain.SignInRiskLevel, block bool) policydomain.SignInRule {
	return policydomain.SignInRule{
		RuleID: id, Name: "Risk", Enabled: true,
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		Condition:     policydomain.AccessCondition{MinSignInRisk: &minimum},
		BlockAccess:   block,
	}
}

//spec:covers REQ-APPLICATION-009: min_sign_in_risk のない block_access、条件にできない水準、リスクの規則の登録の猶予を拒否する。
func TestValidateSignInPolicyRulesRejectsInvalidRiskRules(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	start := now.Add(time.Hour)
	grace := 900
	none := policydomain.SignInRiskNone
	unknown := policydomain.SignInRiskLevel("critical")
	withEnrollment := riskPolicyRule("e", policydomain.SignInRiskLow, false)
	withEnrollment.MfaEnrollment = &policydomain.MfaEnrollmentPolicy{EnforcementStartAt: &start, GracePeriodSeconds: &grace}
	for name, rule := range map[string]policydomain.SignInRule{
		"block without risk": {RuleID: "b", Name: "b", Enabled: true, BlockAccess: true},
		"none level":         {RuleID: "n", Name: "n", Enabled: true, Condition: policydomain.AccessCondition{MinSignInRisk: &none}},
		"unknown level":      {RuleID: "u", Name: "u", Enabled: true, Condition: policydomain.AccessCondition{MinSignInRisk: &unknown}},
		"enrollment on risk": withEnrollment,
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateSignInPolicyRulesAt([]policydomain.SignInRule{rule}, now); !errors.Is(err, ErrInvalidSignInPolicy) {
				t.Fatalf("err = %v, want ErrInvalidSignInPolicy", err)
			}
		})
	}
	valid := []policydomain.SignInRule{mfaRule("base"), riskPolicyRule("risk", policydomain.SignInRiskHigh, true)}
	if err := ValidateSignInPolicyRulesAt(valid, now); err != nil {
		t.Fatalf("valid risk rule: %v", err)
	}
}

//spec:covers REQ-APPLICATION-010: リスクの規則を外す、最小の水準を上げる、ブロックを MFA に変えるアプリのポリシーをデフォルトより弱いとする。
func TestAppPolicyWeakerThanDefaultComparesRiskRules(t *testing.T) {
	def := &policydomain.TenantDefaultSignInPolicy{Rules: []policydomain.SignInRule{
		passwordRule("base"),
		riskPolicyRule("mfa-medium", policydomain.SignInRiskMedium, false),
		riskPolicyRule("block-high", policydomain.SignInRiskHigh, true),
	}}
	app := func(rules ...policydomain.SignInRule) *policydomain.AppSignInPolicy {
		return &policydomain.AppSignInPolicy{Rules: append([]policydomain.SignInRule{passwordRule("app-base")}, rules...)}
	}
	for name, test := range map[string]struct {
		policy *policydomain.AppSignInPolicy
		weaker bool
	}{
		"same":                   {app(riskPolicyRule("a", policydomain.SignInRiskMedium, false), riskPolicyRule("b", policydomain.SignInRiskHigh, true)), false},
		"stricter":               {app(riskPolicyRule("a", policydomain.SignInRiskLow, true)), false},
		"no risk rules":          {app(), true},
		"raised minimum":         {app(riskPolicyRule("a", policydomain.SignInRiskHigh, false), riskPolicyRule("b", policydomain.SignInRiskHigh, true)), true},
		"block changed into mfa": {app(riskPolicyRule("a", policydomain.SignInRiskMedium, false)), true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := AppPolicyWeakerThanDefault(def, test.policy); got != test.weaker {
				t.Fatalf("weaker = %v, want %v", got, test.weaker)
			}
		})
	}
}

func userRiskPolicyRule(minimum policydomain.SignInRiskLevel, passwordChange, block bool) policydomain.SignInRule {
	return policydomain.SignInRule{
		RuleID: "user-risk", Name: "User risk", Enabled: true,
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		Condition:     policydomain.AccessCondition{MinUserRisk: &minimum},
		BlockAccess:   block, RequirePasswordChange: passwordChange,
	}
}

//spec:covers REQ-APPLICATION-009: require_password_change は min_user_risk と MFA を持ち拒否しない規則だけに許し、利用者のリスクの規則にも水準と登録の猶予の制約を掛ける。
func TestValidateSignInPolicyRulesRejectsInvalidUserRiskRules(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	start, grace := now.Add(time.Hour), 900
	edited := func(edit func(*policydomain.SignInRule)) policydomain.SignInRule {
		rule := userRiskPolicyRule(policydomain.SignInRiskHigh, true, false)
		edit(&rule)
		return rule
	}
	high, none := policydomain.SignInRiskHigh, policydomain.SignInRiskNone
	for name, rule := range map[string]policydomain.SignInRule{
		"none level": edited(func(r *policydomain.SignInRule) { r.Condition.MinUserRisk = &none }),
		"change without a user risk": edited(func(r *policydomain.SignInRule) {
			r.Condition = policydomain.AccessCondition{MinSignInRisk: &high}
		}),
		"change without MFA": edited(func(r *policydomain.SignInRule) { r.RequiredAuthn.Strength = policydomain.RequiredAuthnPassword }),
		"change and block":   edited(func(r *policydomain.SignInRule) { r.BlockAccess = true }),
		"enrollment": edited(func(r *policydomain.SignInRule) {
			r.MfaEnrollment = &policydomain.MfaEnrollmentPolicy{EnforcementStartAt: &start, GracePeriodSeconds: &grace}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateSignInPolicyRulesAt([]policydomain.SignInRule{rule}, now); !errors.Is(err, ErrInvalidSignInPolicy) {
				t.Fatalf("err = %v, want ErrInvalidSignInPolicy", err)
			}
		})
	}
	valid := []policydomain.SignInRule{
		mfaRule("base"), userRiskPolicyRule(policydomain.SignInRiskMedium, true, false), userRiskPolicyRule(policydomain.SignInRiskHigh, false, true),
	}
	for i := range valid {
		valid[i].RuleID = string(rune('a' + i))
	}
	if err := ValidateSignInPolicyRulesAt(valid, now); err != nil {
		t.Fatalf("valid user risk rules: %v", err)
	}
}

//spec:covers REQ-APPLICATION-010: 利用者のリスクの規則を外す、サインインのリスクの規則に置き換える、パスワードの変更を MFA に変えるアプリのポリシーをデフォルトより弱いとする。
func TestAppPolicyWeakerThanDefaultComparesUserRiskRules(t *testing.T) {
	high := policydomain.SignInRiskHigh
	def := &policydomain.TenantDefaultSignInPolicy{Rules: []policydomain.SignInRule{
		passwordRule("base"), userRiskPolicyRule(policydomain.SignInRiskMedium, true, false),
	}}
	narrowed := userRiskPolicyRule(policydomain.SignInRiskMedium, true, false)
	narrowed.Condition.MinSignInRisk = &high
	for name, test := range map[string]struct {
		rules  []policydomain.SignInRule
		weaker bool
	}{
		"same":                   {[]policydomain.SignInRule{userRiskPolicyRule(policydomain.SignInRiskMedium, true, false)}, false},
		"block instead":          {[]policydomain.SignInRule{userRiskPolicyRule(policydomain.SignInRiskLow, false, true)}, false},
		"removed":                {nil, true},
		"sign-in risk instead":   {[]policydomain.SignInRule{riskPolicyRule("a", policydomain.SignInRiskLow, true)}, true},
		"change turned into MFA": {[]policydomain.SignInRule{userRiskPolicyRule(policydomain.SignInRiskMedium, false, false)}, true},
		"narrowed by both risks": {[]policydomain.SignInRule{narrowed}, true},
	} {
		t.Run(name, func(t *testing.T) {
			app := &policydomain.AppSignInPolicy{Rules: append([]policydomain.SignInRule{passwordRule("app-base")}, test.rules...)}
			if got := AppPolicyWeakerThanDefault(def, app); got != test.weaker {
				t.Fatalf("weaker = %v, want %v", got, test.weaker)
			}
		})
	}
}
