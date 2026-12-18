package domain

import (
	"slices"
	"testing"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

//spec:covers REQ-OAUTH2-062: 単位の順序に依らず、値の区切りで衝突しない回数の分け方
func TestLimitBucket(t *testing.T) {
	limit := rules.Limit{By: []rules.LimitUnit{"user", "agent"}, WindowSeconds: 60}
	reversed := rules.Limit{By: []rules.LimitUnit{"agent", "user"}, WindowSeconds: 60}
	got, ok := LimitBucket(limit, ResourceAccessLimitSubject{AgentID: "a", UserID: "u"})
	same, _ := LimitBucket(reversed, ResourceAccessLimitSubject{AgentID: "a", UserID: "u"})
	if !ok || got != same {
		t.Fatalf("順序で変わる: %q %q", got, same)
	}
	first, _ := LimitBucket(limit, ResourceAccessLimitSubject{AgentID: `a":user="b`, UserID: "c"})
	second, _ := LimitBucket(limit, ResourceAccessLimitSubject{AgentID: "a", UserID: `b":user="c`})
	if first == second {
		t.Fatalf("区切りで衝突した: %q", first)
	}
	if _, ok := LimitBucket(limit, ResourceAccessLimitSubject{AgentID: "a"}); ok {
		t.Fatal("値のない単位の上限を適用した")
	}
	longer := rules.Limit{By: limit.By, WindowSeconds: 61}
	other, _ := LimitBucket(longer, ResourceAccessLimitSubject{AgentID: "a", UserID: "u"})
	if other == got {
		t.Fatal("窓の違う上限が回数を共有した")
	}
}

//spec:covers REQ-OAUTH2-062: 数える順序が宣言に依らないこと
func TestOrderedLimitsIgnoreDeclaration(t *testing.T) {
	declared := []rules.Limit{
		{MaxRequests: 1, WindowSeconds: 1},
		{By: []rules.LimitUnit{"user"}, MaxRequests: 1, WindowSeconds: 9},
		{By: []rules.LimitUnit{"agent"}, MaxRequests: 1, WindowSeconds: 9},
		{By: []rules.LimitUnit{"agent"}, MaxRequests: 1, WindowSeconds: 3},
		{By: []rules.LimitUnit{"user", "agent"}, MaxRequests: 1, WindowSeconds: 99},
	}
	ordered := OrderedLimits(declared)
	reversed := slices.Clone(declared)
	slices.Reverse(reversed)
	again := OrderedLimits(reversed)
	var got []int
	for i := range ordered {
		got = append(got, ordered[i].WindowSeconds)
		if !slices.Equal(ordered[i].By, again[i].By) || ordered[i].WindowSeconds != again[i].WindowSeconds {
			t.Fatalf("宣言で変わる: %+v %+v", ordered, again)
		}
	}
	if want := []int{99, 3, 9, 9, 1}; !slices.Equal(got, want) || ordered[2].By[0] != "agent" {
		t.Fatalf("got %v %+v", got, ordered)
	}
}
