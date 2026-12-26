package domain_test

import (
	"testing"
	"time"

	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

func userRiskRule(minimum policydomain.SignInRiskLevel, passwordChange, block bool) policydomain.SignInRule {
	strength := policydomain.RequiredAuthnPassword
	if passwordChange {
		strength = policydomain.RequiredAuthnMfa
	}
	return policydomain.SignInRule{
		RuleID: "user-risk", Name: "user risk", Enabled: true,
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: strength},
		Condition:     policydomain.AccessCondition{MinUserRisk: &minimum},
		BlockAccess:   block, RequirePasswordChange: passwordChange,
	}
}

func evaluatedUserRisk(level policydomain.SignInRiskLevel) policydomain.UserRisk {
	return policydomain.UserRisk{Level: level, Evaluated: true}
}

//spec:covers REQ-APPLICATION-009: 利用者のリスクの規則は最小の水準以上でだけ評価し、第二要素の前は追加認証を、後はパスワードの変更を求める。
//spec:covers REQ-APPLICATION-009: 利用者のリスクを読めないとき、変更を求める規則も拒否の規則も、条件を満たしたものとして拒否する。
func TestUserRiskRuleDecisions(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	change, block := userRiskRule(policydomain.SignInRiskMedium, true, false), userRiskRule(policydomain.SignInRiskMedium, false, true)
	medium := policydomain.SignInRiskMedium
	both := change
	both.Condition.MinSignInRisk = &medium
	none, high := policydomain.SignInRiskNone, policydomain.SignInRiskHigh
	for _, test := range []struct {
		name     string
		rules    []policydomain.SignInRule
		signIn   policydomain.SignInRiskLevel
		userRisk policydomain.UserRisk
		amr      []string
		want     policydomain.PolicyDecision
	}{
		{"below the minimum", []policydomain.SignInRule{change, block}, none, evaluatedUserRisk(policydomain.SignInRiskLow), []string{"pwd"}, policydomain.PolicyAllow},
		{"before the second factor", []policydomain.SignInRule{change}, none, evaluatedUserRisk(medium), []string{"pwd"}, policydomain.PolicyStepUpRequired},
		{"a remembered device is not a second factor", []policydomain.SignInRule{change}, none, evaluatedUserRisk(high), []string{"pwd", "tdev"}, policydomain.PolicyStepUpRequired},
		{"after the second factor", []policydomain.SignInRule{change}, none, evaluatedUserRisk(high), []string{"pwd", "otp"}, policydomain.PolicyPasswordChangeRequired},
		{"block wins over the change", []policydomain.SignInRule{change, block}, none, evaluatedUserRisk(high), []string{"pwd", "otp"}, policydomain.PolicyDeny},
		{"unknown risk with a change", []policydomain.SignInRule{change}, none, policydomain.UserRisk{}, []string{"pwd", "otp"}, policydomain.PolicyDeny},
		{"unknown risk with a block", []policydomain.SignInRule{block}, none, policydomain.UserRisk{}, []string{"pwd", "otp"}, policydomain.PolicyDeny},
		{"both conditions, only the user is risky", []policydomain.SignInRule{both}, none, evaluatedUserRisk(high), []string{"pwd", "otp"}, policydomain.PolicyAllow},
		{"both conditions, only the sign-in is risky", []policydomain.SignInRule{both}, high, evaluatedUserRisk(none), []string{"pwd", "otp"}, policydomain.PolicyAllow},
		{"both conditions hold", []policydomain.SignInRule{both}, high, evaluatedUserRisk(high), []string{"pwd", "otp"}, policydomain.PolicyPasswordChangeRequired},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := policydomain.EvaluateSignInRules(test.rules, riskyAuthn(test.signIn, test.amr...), test.userRisk, "", now)
			if got.Decision != test.want {
				t.Fatalf("decision = %s (%s), want %s", got.Decision, got.Reason, test.want)
			}
			if got.TrustedDeviceAllowed || got.EnrollmentAllowed {
				t.Fatalf("evaluation = %+v, want neither trusted device nor enrollment", got)
			}
		})
	}
	disabled := change
	disabled.Enabled = false
	if policydomain.ReadsUserRisk([]policydomain.SignInRule{disabled, riskRule(medium, policydomain.RequiredAuthnMfa, false)}) ||
		!policydomain.ReadsUserRisk([]policydomain.SignInRule{disabled, change}) {
		t.Fatal("ReadsUserRisk must report only enabled rules on the user risk")
	}
}
