// Package testing_contract defines the shared sign-in policy persistence contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
)

// Fixture の ApplicationID と OtherApplicationID は TenantA のアプリケーション、AgentID と OtherAgentID は TenantA の
// Agent である。TenantB は分離を確かめる別のテナントである。
type Fixture struct {
	Applications       policyports.SignInPolicyRepository
	Defaults           policyports.DefaultSignInPolicyRepository
	Agents             policyports.AgentSignInPolicyRepository
	AgentID            string
	OtherAgentID       string
	TenantA            string
	TenantB            string
	ApplicationID      string
	OtherApplicationID string
	Now                time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"アプリケーション別の往復", applicationRoundTrip},
		{"アプリケーション別のテナント", applicationTenant},
		{"アプリケーション別の更新", applicationUpdate},
		{"テナントのデフォルト", defaults},
		{"Agent 別のポリシー", agents},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// trustedDeviceFalse は充填の検査から外す。nil は true と読むので、欠落を検出できる false で往復させる。
var trustedDeviceFalse = testing_roundtrip.Except("Rules[].AllowTrustedDevice", "nil は true と読むので、欠落を検出できる false で往復させる")

// fullRules は、サインインの評価が読むすべての項目を持つ規則である。保存は規則の組み合わせを
// 検証しないので、往復の検査のために、保存の検証が拒否する組み合わせ (リスクの規則と登録の猶予) も一つの規則に入れる。
func fullRules(f Fixture) []policydomain.SignInRule {
	maxAge, grace, start := 300, 86400, f.Now.Add(time.Hour)
	risk := policydomain.SignInRiskMedium
	return []policydomain.SignInRule{{
		RuleID: "rule-1", Name: "require mfa", Enabled: true,
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		Condition: policydomain.AccessCondition{
			NetworkAllowCIDRs: []string{"192.0.2.0/24"}, ReauthMaxAgeSeconds: &maxAge, MinSignInRisk: &risk, MinUserRisk: &risk,
		},
		MfaEnrollment:      &policydomain.MfaEnrollmentPolicy{EnforcementStartAt: &start, GracePeriodSeconds: &grace, AllowAdminBypass: true},
		AllowTrustedDevice: new(false),
		BlockAccess:        true, RequirePasswordChange: true,
	}}
}

func getApplication(t *testing.T, f Fixture, tenantID, applicationID string) *policydomain.AppSignInPolicy {
	t.Helper()
	got, err := f.Applications.Get(context.Background(), tenantID, applicationID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return got
}

// applicationRoundTrip は、アプリケーション別のポリシーのすべての規則を読み戻すことを確かめる。サインインの評価は
// 読み出した規則の認証の強さ、条件、MFA の登録の猶予、信頼済みデバイスの扱いで要求を判定する。
//
//spec:covers REQ-APPLICATION-009: アプリケーション別のポリシーの規則の認証の強さ、ネットワークと再認証の条件、MFA の登録の猶予、信頼済みデバイスの扱いをすべて読み戻すこと。
func applicationRoundTrip(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if got := getApplication(t, f, f.TenantA, f.ApplicationID); got != nil {
		t.Fatalf("保存の前の Get = %+v", got)
	}
	policy := &policydomain.AppSignInPolicy{TenantID: f.TenantA, ApplicationID: f.ApplicationID, Rules: fullRules(f), CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second)}
	testing_roundtrip.RequireFullyPopulated(t, *policy, trustedDeviceFalse)
	if err := testing_signinpolicy.PutApplication(ctx, f.Applications, policy); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := getApplication(t, f, f.TenantA, f.ApplicationID)
	if got == nil {
		t.Fatal("保存したポリシーを読めない")
	}
	testing_roundtrip.AssertEqual(t, *policy, *got)
	all, err := f.Applications.ListAll(ctx, f.TenantA)
	if err != nil || len(all) != 1 {
		t.Fatalf("ListAll = (%+v, %v)", all, err)
	}
	testing_roundtrip.AssertEqual(t, *policy, *all[0])
	if err := f.Applications.Delete(ctx, f.TenantA, f.ApplicationID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := getApplication(t, f, f.TenantA, f.ApplicationID); got != nil {
		t.Fatalf("削除の後の Get = %+v", got)
	}
}

// applicationTenant は、別のテナントを指定した参照と削除がポリシーに届かないことを確かめる。
//
//spec:covers REQ-APPLICATION-009: 別のテナントを指定したアプリケーション別のポリシーの取得と一覧はポリシーを返さず、削除はポリシーを消さないこと。
func applicationTenant(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if err := testing_signinpolicy.PutApplication(ctx, f.Applications, &policydomain.AppSignInPolicy{TenantID: f.TenantA, ApplicationID: f.ApplicationID, Rules: fullRules(f), CreatedAt: f.Now, UpdatedAt: f.Now}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := getApplication(t, f, f.TenantB, f.ApplicationID); got != nil {
		t.Fatalf("別のテナントの Get = %+v", got)
	}
	if listed, err := f.Applications.ListAll(ctx, f.TenantB); err != nil || len(listed) != 0 {
		t.Fatalf("別のテナントの ListAll = (%+v, %v)", listed, err)
	}
	if err := f.Applications.Delete(ctx, f.TenantB, f.ApplicationID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got := getApplication(t, f, f.TenantA, f.ApplicationID); got == nil {
		t.Fatal("別のテナントの Delete でポリシーが消えた")
	}
}

var errNoChange = errors.New("contract: no change")

// applicationUpdate は、更新が現在の値に変更を適用して保存し、変更が失敗すれば何も変えず、ほかのアプリケーションの
// ポリシーに触れないことを確かめる。
//
//spec:covers REQ-APPLICATION-009: アプリケーション別のポリシーの更新は現在の値に変更を適用して保存し、変更が失敗すれば何も変えず、ほかのアプリケーションのポリシーに触れないこと。
func applicationUpdate(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	other := &policydomain.AppSignInPolicy{TenantID: f.TenantA, ApplicationID: f.OtherApplicationID, Rules: fullRules(f), CreatedAt: f.Now, UpdatedAt: f.Now}
	if err := testing_signinpolicy.PutApplication(ctx, f.Applications, other); err != nil {
		t.Fatalf("Save other: %v", err)
	}
	updated, err := f.Applications.Update(ctx, f.TenantA, f.ApplicationID, func(current *policydomain.AppSignInPolicy) (*policydomain.AppSignInPolicy, error) {
		if current != nil {
			t.Fatalf("保存の前の Update に現在の値 %+v が渡った", current)
		}
		return &policydomain.AppSignInPolicy{TenantID: f.TenantA, ApplicationID: f.ApplicationID, Rules: fullRules(f), CreatedAt: f.Now, UpdatedAt: f.Now}, nil
	})
	if err != nil || updated == nil || len(updated.Rules) != 1 {
		t.Fatalf("Update = (%+v, %v)", updated, err)
	}
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Applications.Update(ctx, f.TenantA, f.ApplicationID, func(current *policydomain.AppSignInPolicy) (*policydomain.AppSignInPolicy, error) {
			during()
			return current, nil
		})
		return err
	})
	if _, err := f.Applications.Update(ctx, f.TenantA, f.ApplicationID, func(current *policydomain.AppSignInPolicy) (*policydomain.AppSignInPolicy, error) {
		current.Rules = nil
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got := getApplication(t, f, f.TenantA, f.ApplicationID); got == nil || len(got.Rules) != 1 {
		t.Fatalf("失敗した Update の後のポリシー = %+v、変わらないはず", got)
	}
	if got := getApplication(t, f, f.TenantA, f.OtherApplicationID); got == nil {
		t.Fatal("ほかのアプリケーションのポリシーが消えた")
	}
}

// defaults は、テナントのデフォルトのポリシーのすべての規則を読み戻し、別のテナントから引けず、更新が失敗すれば
// 何も変えないことを確かめる。IdMagic 自身の画面とポリシーのないアプリケーションは、このポリシーで判定する。
//
//spec:covers REQ-APPLICATION-010, REQ-APPLICATION-016: テナントのデフォルトのポリシーの規則をすべて読み戻し、別のテナントからは見つからず、更新が失敗すれば何も変えないこと。
func defaults(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if got, err := f.Defaults.Get(ctx, f.TenantA); err != nil || got != nil {
		t.Fatalf("保存の前の Get = (%+v, %v)", got, err)
	}
	policy := &policydomain.TenantDefaultSignInPolicy{TenantID: f.TenantA, Rules: fullRules(f), CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second)}
	testing_roundtrip.RequireFullyPopulated(t, *policy, trustedDeviceFalse)
	if err := testing_signinpolicy.PutDefault(ctx, f.Defaults, policy); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Defaults.Get(ctx, f.TenantA)
	if err != nil || got == nil {
		t.Fatalf("Get = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *policy, *got)
	if leaked, err := f.Defaults.Get(ctx, f.TenantB); err != nil || leaked != nil {
		t.Fatalf("別のテナントの Get = (%+v, %v)", leaked, err)
	}
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Defaults.Update(ctx, f.TenantA, func(current *policydomain.TenantDefaultSignInPolicy) (*policydomain.TenantDefaultSignInPolicy, error) {
			during()
			return current, nil
		})
		return err
	})
	if _, err := f.Defaults.Update(ctx, f.TenantA, func(current *policydomain.TenantDefaultSignInPolicy) (*policydomain.TenantDefaultSignInPolicy, error) {
		current.Rules = nil
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got, err := f.Defaults.Get(ctx, f.TenantA); err != nil || got == nil || len(got.Rules) != 1 {
		t.Fatalf("失敗した Update の後のポリシー = (%+v, %v)", got, err)
	}
}

// agents は、Agent のポリシーのすべての規則を読み戻し、別のテナントとほかの Agent から引けず、更新が失敗すれば何も
// 変えないことを確かめる。空の規則の保存は、テナントのデフォルトに戻す操作である。
//
//spec:covers REQ-OAUTH2-142: Agent のポリシーの規則をすべて読み戻し、別のテナントとほかの Agent からは見つからず、更新が失敗すれば何も変えず、空の規則で置き換えられること。
func agents(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	get := func(tenantID, agentID string) *policydomain.AgentSignInPolicy {
		t.Helper()
		got, err := f.Agents.Get(ctx, tenantID, agentID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		return got
	}
	policy := &policydomain.AgentSignInPolicy{TenantID: f.TenantA, AgentID: f.AgentID, Rules: fullRules(f), CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second)}
	testing_roundtrip.RequireFullyPopulated(t, *policy, trustedDeviceFalse)
	replace := func(next *policydomain.AgentSignInPolicy, wantCurrent bool) {
		t.Helper()
		if _, err := f.Agents.Update(ctx, f.TenantA, f.AgentID, func(current *policydomain.AgentSignInPolicy) (*policydomain.AgentSignInPolicy, error) {
			if (current != nil) != wantCurrent {
				t.Fatalf("Update に渡った現在の値 = %+v", current)
			}
			return next, nil
		}); err != nil {
			t.Fatalf("Update: %v", err)
		}
	}
	replace(policy, false)
	got := get(f.TenantA, f.AgentID)
	if got == nil {
		t.Fatal("保存したポリシーを読めない")
	}
	testing_roundtrip.AssertEqual(t, *policy, *got)
	if leaked, other := get(f.TenantB, f.AgentID), get(f.TenantA, f.OtherAgentID); leaked != nil || other != nil {
		t.Fatalf("別のテナントの Get = %+v、ほかの Agent の Get = %+v", leaked, other)
	}
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Agents.Update(ctx, f.TenantA, f.AgentID, func(current *policydomain.AgentSignInPolicy) (*policydomain.AgentSignInPolicy, error) {
			during()
			return current, nil
		})
		return err
	})
	if _, err := f.Agents.Update(ctx, f.TenantA, f.AgentID, func(current *policydomain.AgentSignInPolicy) (*policydomain.AgentSignInPolicy, error) {
		current.Rules = nil
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got := get(f.TenantA, f.AgentID); got == nil || len(got.Rules) != 1 {
		t.Fatalf("失敗した Update の後のポリシー = %+v", got)
	}
	replace(&policydomain.AgentSignInPolicy{TenantID: f.TenantA, AgentID: f.AgentID, CreatedAt: f.Now, UpdatedAt: f.Now}, true)
	if got := get(f.TenantA, f.AgentID); got == nil || len(got.Rules) != 0 {
		t.Fatalf("空の規則で置き換えた後のポリシー = %+v", got)
	}
}
