package usecases

import (
	"errors"
	"testing"
	"time"

	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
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
