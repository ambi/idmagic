package domain

import (
	"testing"
	"time"
)

//spec:covers REQ-MCPGATEWAY-040: 台の上限はテナントの空きによらず拒み、拒んだ要求は空きを減らさず、窓が終われば再び受け付ける
func TestAdmission(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	gateway := NewSlots(2)
	tenant := func(limit, requests int) Admission {
		return Admission{Gateway: gateway, Tenant: NewSlots(limit), Requests: &RequestWindow{Max: requests, Window: time.Minute}, PublicPath: "docs"}
	}
	a, b := tenant(1, 2), tenant(2, 100)
	first, refusal, _ := a.Admit(now)
	if refusal != Admitted {
		t.Fatalf("一つ目: %s", refusal)
	}
	if _, refusal, _ := a.Admit(now); refusal != RefusedTenantBusy {
		t.Fatalf("テナントの上限: %s", refusal)
	}
	second, refusal, _ := b.Admit(now)
	if refusal != Admitted {
		t.Fatalf("別のテナント: %s", refusal)
	}
	if _, refusal, _ := b.Admit(now); refusal != RefusedGatewayBusy {
		t.Fatalf("台の上限: %s", refusal)
	}
	first()
	second()

	again, refusal, _ := a.Admit(now.Add(time.Second))
	if refusal != Admitted {
		t.Fatalf("空いた後: %s", refusal)
	}
	again()
	for range 3 {
		if _, refusal, retryAfter := a.Admit(now.Add(30 * time.Second)); refusal != RefusedTooManyRequests || retryAfter != 30 {
			t.Fatalf("窓の超過: %s %d", refusal, retryAfter)
		}
	}
	if release, refusal, _ := a.Admit(now.Add(time.Minute)); refusal != Admitted {
		t.Fatalf("次の窓: %s", refusal)
	} else {
		release()
	}
}
