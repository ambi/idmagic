package domain

import (
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
)

//spec:covers REQ-MCPGATEWAY-021: 上限の単位の値をトークンのクレームから導くこと
func TestPrincipalLimitSubject(t *testing.T) {
	cases := map[string]struct {
		principal Principal
		want      rules.LimitSubject
	}{
		"agent":             {Principal{Subject: "client", Type: "agent", AgentID: "a1", AgentChain: []string{"a0"}}, rules.LimitSubject{AgentID: "a1"}},
		"external workload": {Principal{Subject: "opaque", Type: "external_workload"}, rules.LimitSubject{AgentID: "opaque"}},
		"user via agent":    {Principal{Subject: "u1", AgentChain: []string{"a1", "a2"}}, rules.LimitSubject{UserID: "u1", AgentID: "a1"}},
		"user alone":        {Principal{Subject: "u1"}, rules.LimitSubject{UserID: "u1"}},
	}
	for name, c := range cases {
		if got := c.principal.LimitSubject(); got != c.want {
			t.Errorf("%s: %+v、%+v のはず", name, got, c.want)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-021: 上限まで許し、超えた呼び出しを拒み、窓を過ぎれば新しい窓で数える
func TestLimitCounterCountsWithinTheWindow(t *testing.T) {
	var counter LimitCounter
	limit := rules.Limit{By: []rules.LimitUnit{rules.LimitByUser}, MaxRequests: 2, WindowSeconds: 60}
	user := rules.LimitSubject{UserID: "u1"}
	start := time.Unix(1_000_000, 0)
	for i := range 2 {
		if _, exceeded := counter.Exceeded("send", []rules.Limit{limit}, user, start.Add(time.Duration(i)*time.Second)); exceeded {
			t.Fatalf("%d 回目を拒んだ", i+1)
		}
	}
	got, exceeded := counter.Exceeded("send", []rules.Limit{limit}, user, start.Add(59*time.Second))
	if !exceeded || got.WindowSeconds != 60 {
		t.Fatalf("三回目 = %+v %v", got, exceeded)
	}
	if _, exceeded := counter.Exceeded("send", []rules.Limit{limit}, rules.LimitSubject{UserID: "u2"}, start); exceeded {
		t.Fatal("別の利用者が回数を共有した")
	}
	if _, exceeded := counter.Exceeded("send", []rules.Limit{limit}, user, start.Add(60*time.Second)); exceeded {
		t.Fatal("窓を過ぎても拒んだ")
	}
	if _, exceeded := counter.Exceeded("send", []rules.Limit{limit}, rules.LimitSubject{AgentID: "a1"}, start); exceeded {
		t.Fatal("単位の値のない上限を適用した")
	}
}

//spec:covers REQ-MCPGATEWAY-021: 超えた上限で止め、それまでに数えた回数を戻さないこと
func TestLimitCounterStopsAtTheExceededLimit(t *testing.T) {
	var counter LimitCounter
	narrow := rules.Limit{By: []rules.LimitUnit{rules.LimitByAgent}, MaxRequests: 5, WindowSeconds: 60}
	short := rules.Limit{MaxRequests: 1, WindowSeconds: 1}
	long := rules.Limit{MaxRequests: 3, WindowSeconds: 3600}
	declared := []rules.Limit{long, short, narrow}
	agent := rules.LimitSubject{AgentID: "a1"}
	now := time.Unix(2_000_000, 0)
	if _, exceeded := counter.Exceeded("send", declared, agent, now); exceeded {
		t.Fatal("一回目を拒んだ")
	}
	got, exceeded := counter.Exceeded("send", declared, agent, now)
	if !exceeded || got.WindowSeconds != 1 {
		t.Fatalf("二回目 = %+v %v、短い窓で止まるはず", got, exceeded)
	}
	// 二回目は Agent の回数を数え、短い窓で止まったので長い窓を数えていない。
	for i := range 2 {
		if _, exceeded := counter.Exceeded("send", declared, agent, now.Add(time.Duration(i+1)*2*time.Second)); exceeded {
			t.Fatalf("長い窓の %d 回目を拒んだ", i+2)
		}
	}
	got, _ = counter.Exceeded("send", declared, agent, now.Add(10*time.Second))
	if got.WindowSeconds != 3600 {
		t.Fatalf("長い窓の四回目 = %+v", got)
	}
	got, _ = counter.Exceeded("send", declared, agent, now.Add(20*time.Second))
	if got.WindowSeconds != 60 || !slices.Equal(got.By, narrow.By) {
		t.Fatalf("Agent の六回目 = %+v、狭い単位で止まるはず", got)
	}
}

func TestLimitCounterForgetsExpiredWindows(t *testing.T) {
	var counter LimitCounter
	limit := rules.Limit{By: []rules.LimitUnit{rules.LimitByUser}, MaxRequests: 1, WindowSeconds: 1}
	now := time.Unix(3_000_000, 0)
	counter.Exceeded("send", []rules.Limit{limit}, rules.LimitSubject{UserID: "u1"}, now)
	counter.Exceeded("send", []rules.Limit{limit}, rules.LimitSubject{UserID: "u2"}, now.Add(2*time.Minute))
	if got := counter.windowCount(); got != 1 {
		t.Fatalf("保持する組 = %d、窓を過ぎた組を忘れるはず", got)
	}
}
