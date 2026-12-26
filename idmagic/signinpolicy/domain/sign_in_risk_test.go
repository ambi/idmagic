package domain_test

import (
	"testing"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

func riskRule(minimum policydomain.SignInRiskLevel, strength policydomain.RequiredAuthnStrength, block bool) policydomain.SignInRule {
	return policydomain.SignInRule{
		RuleID: "risk", Name: "risk", Enabled: true,
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: strength},
		Condition:     policydomain.AccessCondition{MinSignInRisk: &minimum},
		BlockAccess:   block,
	}
}

func riskyAuthn(level policydomain.SignInRiskLevel, amr ...string) *authdomain.AuthenticationContext {
	acr := authdomain.DeriveACR(amr)
	return &authdomain.AuthenticationContext{
		UserID: "alice", AuthTime: 1, AMR: amr, ACR: acr,
		SignInRiskLevel: level, SignInRiskEvaluated: true,
	}
}

//spec:covers REQ-APPLICATION-009: リスクが規則の最小の水準より低い間は規則を評価せず、以上なら評価する。
func TestRiskRuleAppliesOnlyAtOrAboveItsMinimumLevel(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name     string
		level    policydomain.SignInRiskLevel
		decision policydomain.PolicyDecision
	}{
		{name: "none", level: policydomain.SignInRiskNone, decision: policydomain.PolicyAllow},
		{name: "low", level: policydomain.SignInRiskLow, decision: policydomain.PolicyAllow},
		{name: "medium", level: policydomain.SignInRiskMedium, decision: policydomain.PolicyStepUpRequired},
		{name: "high", level: policydomain.SignInRiskHigh, decision: policydomain.PolicyStepUpRequired},
	} {
		t.Run(test.name, func(t *testing.T) {
			policy := &policydomain.AppSignInPolicy{Rules: []policydomain.SignInRule{
				riskRule(policydomain.SignInRiskMedium, policydomain.RequiredAuthnMfa, false),
			}}
			got := policydomain.EvaluateSignInPolicy(policy, riskyAuthn(test.level, "pwd"), policydomain.UserRisk{}, "", now)
			if got.Decision != test.decision {
				t.Fatalf("decision = %s, want %s", got.Decision, test.decision)
			}
		})
	}
}

//spec:covers REQ-APPLICATION-009: リスクを評価していない認証では、リスクの規則を条件を満たしたものとして評価する。
func TestRiskRuleAppliesWhenTheRiskWasNotEvaluated(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	policy := &policydomain.AppSignInPolicy{Rules: []policydomain.SignInRule{
		riskRule(policydomain.SignInRiskHigh, policydomain.RequiredAuthnPassword, true),
	}}
	authn := &authdomain.AuthenticationContext{UserID: "alice", AuthTime: 1, AMR: []string{"pwd"}}
	if got := policydomain.EvaluateSignInPolicy(policy, authn, policydomain.UserRisk{}, "", now); got.Decision != policydomain.PolicyDeny {
		t.Fatalf("decision = %s, want deny", got.Decision)
	}
}

//spec:covers REQ-APPLICATION-009: block_access の規則はステップアップの機会を与えずに拒否し、MFA の成立でも解除されない。
func TestBlockingRiskRuleDeniesEvenAfterMFA(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	policy := &policydomain.AppSignInPolicy{Rules: []policydomain.SignInRule{
		{RuleID: "mfa", Name: "mfa", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}},
		riskRule(policydomain.SignInRiskHigh, policydomain.RequiredAuthnPassword, true),
	}}
	for _, authn := range []*authdomain.AuthenticationContext{
		riskyAuthn(policydomain.SignInRiskHigh, "pwd"),
		riskyAuthn(policydomain.SignInRiskHigh, "pwd", "otp"),
	} {
		if got := policydomain.EvaluateSignInPolicy(policy, authn, policydomain.UserRisk{}, "", now); got.Decision != policydomain.PolicyDeny {
			t.Fatalf("amr=%v decision = %s, want deny", authn.AMR, got.Decision)
		}
	}
}

//spec:covers REQ-APPLICATION-009: リスクの規則の MFA は記憶済みの端末では満たさず、実際の第二要素だけで満たす。
func TestRiskRuleMFAIsSatisfiedOnlyByARealSecondFactor(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	allow := true
	rule := riskRule(policydomain.SignInRiskLow, policydomain.RequiredAuthnMfa, false)
	rule.AllowTrustedDevice = &allow
	policy := &policydomain.AppSignInPolicy{Rules: []policydomain.SignInRule{rule}}

	trusted := policydomain.EvaluateSignInPolicy(policy, riskyAuthn(policydomain.SignInRiskLow, "pwd", "tdev"), policydomain.UserRisk{}, "", now)
	if trusted.Decision != policydomain.PolicyStepUpRequired {
		t.Fatalf("tdev decision = %s, want step_up_required", trusted.Decision)
	}
	if trusted.TrustedDeviceAllowed || trusted.EnrollmentAllowed {
		t.Fatalf("risk step-up = %+v, want neither trusted device nor enrollment", trusted)
	}
	secondFactor := policydomain.EvaluateSignInPolicy(policy, riskyAuthn(policydomain.SignInRiskLow, "pwd", "otp"), policydomain.UserRisk{}, "", now)
	if secondFactor.Decision != policydomain.PolicyAllow {
		t.Fatalf("otp decision = %s, want allow", secondFactor.Decision)
	}
}

// リスクと無関係な MFA の規則の追加認証は、これまでどおり記憶済みの端末と登録を許す。
func TestNonRiskMFAStepUpKeepsTrustedDeviceAndEnrollment(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	policy := &policydomain.AppSignInPolicy{Rules: []policydomain.SignInRule{
		{RuleID: "mfa", Name: "mfa", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}},
		riskRule(policydomain.SignInRiskHigh, policydomain.RequiredAuthnMfa, false),
	}}
	got := policydomain.EvaluateSignInPolicy(policy, riskyAuthn(policydomain.SignInRiskLow, "pwd"), policydomain.UserRisk{}, "", now)
	if got.Decision != policydomain.PolicyStepUpRequired || !got.TrustedDeviceAllowed || !got.EnrollmentAllowed {
		t.Fatalf("evaluation = %+v, want step-up with trusted device and enrollment", got)
	}
}

// 前の規則が追加認証を求めても、後の規則の拒否を優先する。
func TestDenyTakesPrecedenceOverAnEarlierStepUp(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	policy := &policydomain.AppSignInPolicy{Rules: []policydomain.SignInRule{
		{RuleID: "mfa", Name: "mfa", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}},
		riskRule(policydomain.SignInRiskMedium, policydomain.RequiredAuthnPassword, true),
	}}
	got := policydomain.EvaluateSignInPolicy(policy, riskyAuthn(policydomain.SignInRiskMedium, "pwd"), policydomain.UserRisk{}, "", now)
	if got.Decision != policydomain.PolicyDeny {
		t.Fatalf("decision = %s, want deny", got.Decision)
	}
}

func TestSignInRiskLevelOrder(t *testing.T) {
	levels := []policydomain.SignInRiskLevel{
		policydomain.SignInRiskNone, policydomain.SignInRiskLow, policydomain.SignInRiskMedium, policydomain.SignInRiskHigh,
	}
	for i, level := range levels {
		for j, minimum := range levels {
			if got := level.AtLeast(minimum); got != (i >= j) {
				t.Fatalf("%s.AtLeast(%s) = %v", level, minimum, got)
			}
		}
	}
	if policydomain.SignInRiskLevel("unknown").AtLeast(policydomain.SignInRiskLow) != true {
		t.Fatal("unknown level must be treated as the highest (fail-closed)")
	}
}
