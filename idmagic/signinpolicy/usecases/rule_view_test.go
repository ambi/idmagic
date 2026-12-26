package usecases_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyusecases "github.com/ambi/idmagic/idmagic/signinpolicy/usecases"
)

// 管理 API の応答をそのまま保存しても規則が変わらないように、応答は保存の入力の項目を一つも落とさない。
//
//spec:covers REQ-APPLICATION-009, REQ-OAUTH2-142: 応答の規則は、リスクの条件とアクセスの拒否を含む、保存した規則のすべての項目を持つ。
func TestRuleViewsKeepEveryRuleField(t *testing.T) {
	maxAge, grace, start, risk := 300, 86400, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), policydomain.SignInRiskMedium
	want := []policydomain.SignInRule{{
		RuleID: "rule-1", Name: "every field", Enabled: true,
		RequiredAuthn:      policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		Condition:          policydomain.AccessCondition{NetworkAllowCIDRs: []string{"192.0.2.0/24"}, ReauthMaxAgeSeconds: &maxAge, MinSignInRisk: &risk, MinUserRisk: &risk},
		MfaEnrollment:      &policydomain.MfaEnrollmentPolicy{EnforcementStartAt: &start, GracePeriodSeconds: &grace, AllowAdminBypass: true},
		AllowTrustedDevice: new(true), BlockAccess: true, RequirePasswordChange: true,
	}}
	testing_roundtrip.RequireFullyPopulated(t, want[0])
	raw, err := json.Marshal(policyusecases.RuleViews(want))
	if err != nil {
		t.Fatal(err)
	}
	var got []policydomain.SignInRule
	if err := json.Unmarshal(raw, &got); err != nil || len(got) != 1 {
		t.Fatalf("rules=%+v err=%v", got, err)
	}
	testing_roundtrip.AssertEqual(t, want[0], got[0])
	if empty := policyusecases.RuleViews(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("no rules=%v, want an empty list", empty)
	}
}
