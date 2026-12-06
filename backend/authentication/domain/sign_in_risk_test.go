package domain_test

import (
	"slices"
	"testing"

	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
)

//spec:covers REQ-AUTHENTICATION-046: 信号の表の水準の最大を取り、端末とネットワークがそろえば medium に上げ、見慣れた性質のない User では unfamiliar_* を出さず、失敗の回数は閾値の両側で判定する。
func TestAssessSignInRisk(t *testing.T) {
	familiar := authdomain.SignInRiskInput{HasFamiliarHistory: true, DeviceFamiliar: true, NetworkFamiliar: true}
	with := func(change func(*authdomain.SignInRiskInput)) authdomain.SignInRiskInput {
		in := familiar
		change(&in)
		return in
	}
	for _, test := range []struct {
		name    string
		input   authdomain.SignInRiskInput
		level   policydomain.SignInRiskLevel
		signals []string
	}{
		{name: "見慣れた端末とネットワーク", input: familiar, level: policydomain.SignInRiskNone},
		{
			name: "見慣れない端末", input: with(func(in *authdomain.SignInRiskInput) { in.DeviceFamiliar = false }),
			level: policydomain.SignInRiskLow, signals: []string{"unfamiliar_device"},
		},
		{
			name: "見慣れないネットワーク", input: with(func(in *authdomain.SignInRiskInput) { in.NetworkFamiliar = false }),
			level: policydomain.SignInRiskLow, signals: []string{"unfamiliar_network"},
		},
		{
			name: "端末とネットワークがそろう", input: with(func(in *authdomain.SignInRiskInput) { in.DeviceFamiliar, in.NetworkFamiliar = false, false }),
			level: policydomain.SignInRiskMedium, signals: []string{"unfamiliar_device", "unfamiliar_network"},
		},
		{
			name: "学習の対象", input: authdomain.SignInRiskInput{},
			level: policydomain.SignInRiskNone,
		},
		{
			name: "アカウントの失敗 4 回", input: with(func(in *authdomain.SignInRiskInput) { in.AccountRecentFailures = 4 }),
			level: policydomain.SignInRiskNone,
		},
		{
			name: "アカウントの失敗 5 回", input: with(func(in *authdomain.SignInRiskInput) { in.AccountRecentFailures = 5 }),
			level: policydomain.SignInRiskMedium, signals: []string{"account_failure_burst"},
		},
		{
			name: "IP の失敗 9 回", input: with(func(in *authdomain.SignInRiskInput) { in.IPRecentFailures = 9 }),
			level: policydomain.SignInRiskNone,
		},
		{
			name: "IP の失敗 10 回", input: with(func(in *authdomain.SignInRiskInput) { in.IPRecentFailures = 10 }),
			level: policydomain.SignInRiskHigh, signals: []string{"ip_failure_burst"},
		},
		{
			name: "学習の対象でも失敗の集中は働く", input: authdomain.SignInRiskInput{IPRecentFailures: 10, AccountRecentFailures: 5},
			level: policydomain.SignInRiskHigh, signals: []string{"account_failure_burst", "ip_failure_burst"},
		},
		{
			name: "最大を取る", input: with(func(in *authdomain.SignInRiskInput) { in.DeviceFamiliar, in.AccountRecentFailures = false, 5 }),
			level: policydomain.SignInRiskMedium, signals: []string{"unfamiliar_device", "account_failure_burst"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := authdomain.AssessSignInRisk(test.input)
			if got.Level != test.level {
				t.Fatalf("level = %s, want %s", got.Level, test.level)
			}
			if !slices.Equal(got.Signals, test.signals) {
				t.Fatalf("signals = %v, want %v", got.Signals, test.signals)
			}
		})
	}
}

func TestNetworkPrefix(t *testing.T) {
	for _, test := range []struct {
		ip, want string
		ok       bool
	}{
		{ip: "203.0.113.77", want: "203.0.113.0/24", ok: true},
		{ip: "::ffff:203.0.113.77", want: "203.0.113.0/24", ok: true},
		{ip: "2001:db8:1234:5678::1", want: "2001:db8:1234::/48", ok: true},
		{ip: " 203.0.113.77 ", want: "203.0.113.0/24", ok: true},
		{ip: "", ok: false},
		{ip: "not-an-ip", ok: false},
		{ip: "fe80::1%eth0", ok: false},
	} {
		got, ok := authdomain.NetworkPrefix(test.ip)
		if ok != test.ok || got != test.want {
			t.Fatalf("NetworkPrefix(%q) = %q, %v; want %q, %v", test.ip, got, ok, test.want, test.ok)
		}
	}
}
