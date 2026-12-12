package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"
)

// stubDelegationPolicy はテナントの委譲深さ上限を固定で返す。err を設定すると
// 解決失敗を模す。
type stubDelegationPolicy struct {
	depth int
	err   error
}

func (s stubDelegationPolicy) MaxDelegationDepth(context.Context, string) (int, error) {
	return s.depth, s.err
}

var errPolicyUnavailable = errors.New("tenant store unavailable")

// actChainOfDepth は深さ n の act チェーンを組み立てる。
func actChainOfDepth(n int) map[string]any {
	if n <= 0 {
		return nil
	}
	act := map[string]any{"sub": "a1"}
	for i := 2; i <= n; i++ {
		act = map[string]any{"sub": "a" + string(rune('0'+i)), "act": act}
	}
	return act
}

func exchangeWithPolicy(
	t *testing.T,
	policy oauthports.DelegationPolicyResolver,
	existingAct map[string]any,
	events *[]spec.DomainEvent,
) (*recordingIssuer, error) {
	t.Helper()
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: "user-1", Scope: "read", Act: existingAct},
	})
	deps.DelegationPolicy = policy
	if events != nil {
		deps.Emit = func(e spec.DomainEvent) { *events = append(*events, e) }
	}
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	return issuer, err
}

// 境界の両側を踏むのは、比較演算子の向きを取り違えた実装を片側だけでは見分けられないためである。
//
//spec:covers REQ-OAUTH2-048, RFC8693-DELEGATION-DEPTH-TENANT, RFC8693-DELEGATION-DEPTH-UNRESOLVED, EX-OAUTH2-048-02, EX-OAUTH2-048-03, EX-OAUTH2-048-04, EX-TENANCY-021-02: テナントの厳しい上書きを交換判定に使い、上限以内は成立し、超過と解決失敗は token を発行せず拒否する。
func TestExchangeTokenHonoursTenantDelegationDepth(t *testing.T) {
	t.Run("a tightened limit rejects a chain the default would allow", func(t *testing.T) {
		// 既存 act の深さ 1 → 交換後は 2。システム既定 (3) なら通るが、上限 1 では拒否。
		var events []spec.DomainEvent
		issuer, err := exchangeWithPolicy(t, stubDelegationPolicy{depth: 1}, actChainOfDepth(1), &events)
		if err == nil {
			t.Fatal("a chain beyond the tenant limit must be rejected")
		}
		if issuer.calls != 0 {
			t.Fatal("a rejected exchange must not issue a token")
		}
		if !hasTokenExchangeRejected(events) {
			t.Fatalf("a refused exchange must record its reason in the audit trail: %v", events)
		}
	})

	t.Run("a chain within the tenant limit still succeeds", func(t *testing.T) {
		issuer, err := exchangeWithPolicy(t, stubDelegationPolicy{depth: 2}, actChainOfDepth(1), nil)
		if err != nil {
			t.Fatalf("ExchangeToken: %v", err)
		}
		if issuer.calls != 1 {
			t.Fatalf("issuer.calls = %d, want 1", issuer.calls)
		}
	})

	t.Run("an unresolvable policy rejects instead of falling back to the default", func(t *testing.T) {
		var events []spec.DomainEvent
		// 深さ 1 はシステム既定なら確実に通る。退避していれば成功してしまう。
		issuer, err := exchangeWithPolicy(t, stubDelegationPolicy{err: errPolicyUnavailable}, nil, &events)
		if err == nil {
			t.Fatal("an unresolvable delegation policy must reject, not fall back to the default")
		}
		if issuer.calls != 0 {
			t.Fatal("a rejected exchange must not issue a token")
		}
		if !hasTokenExchangeRejected(events) {
			t.Fatal("a fail-closed rejection must still be audited")
		}
	})

	t.Run("a resolver that reports more than the system default is clamped", func(t *testing.T) {
		// 保存側が上限を守っていても、評価側でも同じ規則を守る。
		issuer, err := exchangeWithPolicy(t, stubDelegationPolicy{depth: 99}, actChainOfDepth(3), nil)
		if err == nil {
			t.Fatal("a resolver cannot raise the limit above the system default")
		}
		if issuer.calls != 0 {
			t.Fatal("a rejected exchange must not issue a token")
		}
	})

	t.Run("no resolver keeps the product default", func(t *testing.T) {
		issuer, err := exchangeWithPolicy(t, nil, actChainOfDepth(2), nil)
		if err != nil {
			t.Fatalf("ExchangeToken: %v", err)
		}
		if issuer.calls != 1 {
			t.Fatalf("issuer.calls = %d, want 1", issuer.calls)
		}
		if _, err := exchangeWithPolicy(t, nil, actChainOfDepth(3), nil); err == nil {
			t.Fatal("the product default must still bound the chain when no resolver is wired")
		}
	})
}

// hasTokenExchangeRejected は、拒否された交換が監査へ理由を残したかを返す。
func hasTokenExchangeRejected(events []spec.DomainEvent) bool {
	for _, event := range events {
		if _, ok := event.(*oauthdomain.TokenExchangeRejected); ok {
			return true
		}
	}
	return false
}

// 片方だけでは、どの上限で通したのかを後から言えない。
//
//spec:covers REQ-OAUTH2-048, REQ-OAUTH2-049, EX-OAUTH2-048-01: 監査は発行トークンの深さと、判定に適用した上限の双方を残す。
func TestExchangeTokenAuditRecordsDepthLimitAndMode(t *testing.T) {
	var events []spec.DomainEvent
	if _, err := exchangeWithPolicy(t, stubDelegationPolicy{depth: 2}, nil, &events); err != nil {
		t.Fatalf("ExchangeToken: %v", err)
	}
	var exchanged *oauthdomain.TokenExchanged
	for _, event := range events {
		if typed, ok := event.(*oauthdomain.TokenExchanged); ok {
			exchanged = typed
		}
	}
	if exchanged == nil {
		t.Fatal("a successful exchange must emit TokenExchanged")
	}
	if exchanged.DelegationDepth != 1 {
		t.Fatalf("DelegationDepth = %d, want 1", exchanged.DelegationDepth)
	}
	if exchanged.MaxDelegationDepth != 2 {
		t.Fatalf("MaxDelegationDepth = %d, want 2 (the limit actually applied)", exchanged.MaxDelegationDepth)
	}
	// sub は user-1、act は client なので利用者の代理である。
	if exchanged.DelegationMode != oauthdomain.DelegationModeOnBehalfOf {
		t.Fatalf("DelegationMode = %q, want %q", exchanged.DelegationMode, oauthdomain.DelegationModeOnBehalfOf)
	}
}
