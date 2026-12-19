package rules

import (
	"slices"
	"testing"
)

func keyOf(t *testing.T, tool string, limit Limit, subject LimitSubject) (string, bool) {
	t.Helper()
	counted := CountedLimits(tool, []Limit{limit}, subject)
	if len(counted) == 0 {
		return "", false
	}
	return counted[0].Key, true
}

//spec:covers REQ-MCPGATEWAY-021: 単位の順序に依らず、値の区切りで衝突しない回数の分け方
func TestCountedLimitKeys(t *testing.T) {
	limit := Limit{By: []LimitUnit{LimitByUser, LimitByAgent}, WindowSeconds: 60}
	reversed := Limit{By: []LimitUnit{LimitByAgent, LimitByUser}, WindowSeconds: 60}
	subject := LimitSubject{AgentID: "a", UserID: "u"}
	got, ok := keyOf(t, "send", limit, subject)
	same, _ := keyOf(t, "send", reversed, subject)
	if !ok || got != same {
		t.Fatalf("順序で変わる: %q %q", got, same)
	}
	first, _ := keyOf(t, "send", limit, LimitSubject{AgentID: `a":user="b`, UserID: "c"})
	second, _ := keyOf(t, "send", limit, LimitSubject{AgentID: "a", UserID: `b":user="c`})
	if first == second {
		t.Fatalf("区切りで衝突した: %q", first)
	}
	if _, ok := keyOf(t, "send", limit, LimitSubject{AgentID: "a"}); ok {
		t.Fatal("値のない単位の上限を適用した")
	}
	if other, _ := keyOf(t, "send", Limit{By: limit.By, WindowSeconds: 61}, subject); other == got {
		t.Fatal("窓の違う上限が回数を共有した")
	}
	if other, _ := keyOf(t, "read", limit, subject); other == got {
		t.Fatal("別のツールが回数を共有した")
	}
	if whole, ok := keyOf(t, "send", Limit{WindowSeconds: 60}, LimitSubject{}); !ok || whole == got {
		t.Fatalf("全体の上限 = %q %v", whole, ok)
	}
}

//spec:covers REQ-MCPGATEWAY-021: 数える順序が宣言に依らないこと
func TestCountedLimitsIgnoreDeclaration(t *testing.T) {
	declared := []Limit{
		{MaxRequests: 1, WindowSeconds: 1},
		{By: []LimitUnit{LimitByUser}, MaxRequests: 1, WindowSeconds: 9},
		{By: []LimitUnit{LimitByAgent}, MaxRequests: 1, WindowSeconds: 9},
		{By: []LimitUnit{LimitByAgent}, MaxRequests: 1, WindowSeconds: 3},
		{By: []LimitUnit{LimitByUser, LimitByAgent}, MaxRequests: 1, WindowSeconds: 99},
	}
	subject := LimitSubject{AgentID: "a", UserID: "u"}
	ordered := CountedLimits("send", declared, subject)
	reversed := slices.Clone(declared)
	slices.Reverse(reversed)
	again := CountedLimits("send", reversed, subject)
	var got []int
	for i := range ordered {
		got = append(got, ordered[i].Limit.WindowSeconds)
		if ordered[i].Key != again[i].Key {
			t.Fatalf("宣言で変わる: %+v %+v", ordered, again)
		}
	}
	if want := []int{99, 3, 9, 9, 1}; !slices.Equal(got, want) || ordered[2].Limit.By[0] != LimitByAgent {
		t.Fatalf("got %v %+v", got, ordered)
	}
}

func TestSetLimitsReturnsTheToolDeclaration(t *testing.T) {
	limit := Limit{By: []LimitUnit{LimitByUser}, MaxRequests: 2, WindowSeconds: 60}
	set, err := New(map[string]ToolRule{"send": {Impact: ImpactIrreversible, Limits: []Limit{limit}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Limits("send"); len(got) != 1 || got[0].MaxRequests != 2 {
		t.Fatalf("Limits = %+v", got)
	}
	if got := set.Limits("other"); got != nil {
		t.Fatalf("規則のないツールの Limits = %+v", got)
	}
	var none *Set
	if got := none.Limits("send"); got != nil {
		t.Fatalf("nil の Limits = %+v", got)
	}
}
