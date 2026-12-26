package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	ratelimitmemory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
)

var limitNow = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

// recordingLimiter は数えた上限の窓を順に記録し、計数の有無と順序を観測する。
type recordingLimiter struct {
	*ratelimitmemory.RateLimiter
	mu      sync.Mutex
	windows []int
	err     error
}

func newRecordingLimiter() *recordingLimiter {
	return &recordingLimiter{RateLimiter: ratelimitmemory.NewRateLimiter(nil)}
}

func (l *recordingLimiter) AllowWithin(ctx context.Context, policyID, key string, config rlports.RateLimitPolicyConfig, now time.Time) (rlports.RateLimitResult, error) {
	l.mu.Lock()
	l.windows = append(l.windows, config.WindowSeconds)
	l.mu.Unlock()
	if l.err != nil {
		return rlports.RateLimitResult{}, l.err
	}
	return l.RateLimiter.AllowWithin(ctx, policyID, key, config, now)
}

// limitedRequest は、マネージド型の Gateway が上限を渡した評価である (REQ-OAUTH2-092)。
func limitedRequest(limits ...rules.Limit) ResourceAccessRequest {
	in := evalRequest()
	in.GatewayRule = gatewayRule(rules.Allow)
	in.Limits = limits
	return in
}

func limitAgentToken(agentID string) *oauthports.IntrospectionResult {
	token := evalAgentToken()
	token.AgentID = agentID
	return token
}

func evaluateLimited(
	t *testing.T, limiter rlports.RateLimiter, token *oauthports.IntrospectionResult, in ResourceAccessRequest, now time.Time,
) (ResourceAccessDecision, *oauthdomain.ResourceAccessEvaluated) {
	t.Helper()
	var event *oauthdomain.ResourceAccessEvaluated
	decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
		Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: token}, Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}},
		Limiter: limiter,
		Emit:    func(recorded spec.DomainEvent) { event, _ = recorded.(*oauthdomain.ResourceAccessEvaluated) },
	}, in, now)
	if err != nil {
		t.Fatal(err)
	}
	return decision, event
}

var byAgent = []rules.LimitUnit{rules.LimitByAgent}

//spec:covers REQ-OAUTH2-092: 上限の値、その次、窓の後の境界と、単位ごとに別の回数を持つこと
func TestResourceAccessLimitBoundaryAndUnits(t *testing.T) {
	agentLimit := rules.Limit{By: byAgent, MaxRequests: 2, WindowSeconds: 60}
	limiter := newRecordingLimiter()
	a1, a2 := limitAgentToken("a1"), limitAgentToken("a2")
	for i := range 2 {
		if decision, _ := evaluateLimited(t, limiter, a1, limitedRequest(agentLimit), limitNow); !decision.Permitted {
			t.Fatalf("%d 回目: %+v", i+1, decision)
		}
	}
	decision, event := evaluateLimited(t, limiter, a1, limitedRequest(agentLimit), limitNow.Add(59*time.Second))
	if decision.Permitted || !slices.Equal(decision.Reasons, []string{oauthdomain.ReasonLimitExceeded}) || decision.Scope != "" {
		t.Fatalf("超過: %+v", decision)
	}
	if !slices.Equal(event.ExceededLimitBy, agentLimit.By) || event.ExceededLimitWindowSeconds != 60 || event.AgentID != "a1" {
		t.Fatalf("超過の監査: %+v", event)
	}
	if decision, _ := evaluateLimited(t, limiter, a2, limitedRequest(agentLimit), limitNow); !decision.Permitted {
		t.Fatalf("別の Agent は別の回数を持つ: %+v", decision)
	}
	if decision, _ := evaluateLimited(t, limiter, a1, limitedRequest(agentLimit), limitNow.Add(60*time.Second)); !decision.Permitted {
		t.Fatalf("窓の後: %+v", decision)
	}

	whole := rules.Limit{MaxRequests: 1, WindowSeconds: 60}
	limiter = newRecordingLimiter()
	if decision, _ := evaluateLimited(t, limiter, a1, limitedRequest(whole), limitNow); !decision.Permitted {
		t.Fatalf("全体 1 回目: %+v", decision)
	}
	if decision, _ := evaluateLimited(t, limiter, a2, limitedRequest(whole), limitNow); decision.Permitted {
		t.Fatalf("by を省いた上限は Agent をまたいで共有する: %+v", decision)
	}
	other := limitedRequest(whole)
	other.ResourceID = "d2"
	if decision, _ := evaluateLimited(t, limiter, a1, other, limitNow); !decision.Permitted {
		t.Fatalf("別の操作は別の回数を持つ: %+v", decision)
	}
}

//spec:covers REQ-OAUTH2-092: 回数は規則の版によらず、版の変更で数え直さないこと
func TestResourceAccessLimitSurvivesRuleVersionChange(t *testing.T) {
	limit := rules.Limit{By: byAgent, MaxRequests: 1, WindowSeconds: 60}
	limiter := newRecordingLimiter()
	if decision, _ := evaluateLimited(t, limiter, limitAgentToken("a1"), limitedRequest(limit), limitNow); !decision.Permitted {
		t.Fatalf("1 回目: %+v", decision)
	}
	changed := limitedRequest(limit)
	changed.GatewayRule.Version = strings.Repeat("cd", 32)
	if decision, _ := evaluateLimited(t, limiter, limitAgentToken("a1"), changed, limitNow); decision.Permitted {
		t.Fatalf("版の変更で数え直した: %+v", decision)
	}
}

//spec:covers REQ-OAUTH2-092: 単位の値がない評価にその上限を適用しないこと
func TestResourceAccessLimitSkipsUnitWithoutValue(t *testing.T) {
	userLimit := rules.Limit{By: []rules.LimitUnit{rules.LimitByUser}, MaxRequests: 1, WindowSeconds: 60}
	limiter := newRecordingLimiter()
	for range 3 {
		if decision, _ := evaluateLimited(t, limiter, limitAgentToken("a1"), limitedRequest(userLimit), limitNow); !decision.Permitted {
			t.Fatalf("主体が Agent のトークンに user の上限を適用した: %+v", decision)
		}
	}
	if len(limiter.windows) != 0 {
		t.Fatalf("適用しない上限を数えた: %v", limiter.windows)
	}
}

// 他の理由の不許可の後に同じ Agent の予算が残っていれば、計数が論理積の最後にあると言える。
//
//spec:covers REQ-OAUTH2-092: ほかの理由で不許可の評価は上限の回数を数えないこと
func TestResourceAccessLimitCountsOnlyOtherwisePermitted(t *testing.T) {
	limit := rules.Limit{By: byAgent, MaxRequests: 1, WindowSeconds: 60}
	limiter := newRecordingLimiter()
	inactive := limitAgentToken("a1")
	inactive.Active = false
	denied := limitedRequest(limit)
	denied.GatewayRule.Outcome = rules.Deny
	for name, attempt := range map[string]struct {
		in        ResourceAccessRequest
		token     *oauthports.IntrospectionResult
		relations accessports.RelationDecision
		reason    string
	}{
		"トークン": {limitedRequest(limit), inactive, accessports.RelationDecision{Permitted: true}, oauthdomain.ReasonTokenRejected},
		"割当":   {limitedRequest(limit), limitAgentToken("a1"), accessports.RelationDecision{Reasons: []string{reasonOperationAssignmentRequired}}, reasonOperationAssignmentRequired},
		"規則":   {denied, limitAgentToken("a1"), accessports.RelationDecision{Permitted: true}, oauthdomain.ReasonConditionDenied},
	} {
		decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
			Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: attempt.token}, Relations: &evalRelations{decision: attempt.relations}, Limiter: limiter,
		}, attempt.in, limitNow)
		if err != nil || decision.Permitted || !slices.Equal(decision.Reasons, []string{attempt.reason}) {
			t.Fatalf("%s: %+v %v", name, decision, err)
		}
	}
	if len(limiter.windows) != 0 {
		t.Fatalf("不許可の評価を数えた: %v", limiter.windows)
	}
	if decision, _ := evaluateLimited(t, limiter, limitAgentToken("a1"), limitedRequest(limit), limitNow); !decision.Permitted {
		t.Fatalf("予算が残っていない: %+v", decision)
	}
}

//spec:covers REQ-OAUTH2-092: 宣言の順序によらず狭い単位と短い窓から数え、超えた上限で止めること
func TestResourceAccessLimitOrderProtectsSharedBudget(t *testing.T) {
	in := limitedRequest(
		rules.Limit{MaxRequests: 100, WindowSeconds: 30},
		rules.Limit{By: byAgent, MaxRequests: 100, WindowSeconds: 3600},
		rules.Limit{By: byAgent, MaxRequests: 1, WindowSeconds: 10},
	)
	limiter := newRecordingLimiter()
	if decision, _ := evaluateLimited(t, limiter, limitAgentToken("a1"), in, limitNow); !decision.Permitted {
		t.Fatalf("許可: %+v", decision)
	}
	if want := []int{10, 3600, 30}; !slices.Equal(limiter.windows, want) {
		t.Fatalf("順序: got %v want %v", limiter.windows, want)
	}
	limiter.windows = nil
	decision, event := evaluateLimited(t, limiter, limitAgentToken("a1"), in, limitNow)
	if decision.Permitted || event.ExceededLimitWindowSeconds != 10 || !slices.Equal(limiter.windows, []int{10}) {
		t.Fatalf("超えた上限で止まらない: %+v %+v %v", decision, event, limiter.windows)
	}
}

//spec:covers REQ-OAUTH2-092: 上限の回数を読み書きできないか未配線の評価を許可しないこと
func TestResourceAccessLimitFailsClosed(t *testing.T) {
	in := limitedRequest(rules.Limit{MaxRequests: 5, WindowSeconds: 60})
	broken := newRecordingLimiter()
	broken.err = errors.New("counter unavailable")
	for name, limiter := range map[string]rlports.RateLimiter{"障害": broken, "未配線": nil} {
		decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
			Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: limitAgentToken("a1")},
			Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Limiter: limiter,
		}, in, limitNow)
		if err == nil || decision.Permitted {
			t.Fatalf("%s: %+v %v", name, decision, err)
		}
	}
	if decision, _ := evaluateLimited(t, broken, limitAgentToken("a1"), limitedRequest(), limitNow); !decision.Permitted {
		t.Fatalf("上限のない規則が計数を読んだ: %+v", decision)
	}
}

//spec:covers REQ-OAUTH2-092: 並行した評価の許可の合計が上限と等しいこと
func TestResourceAccessLimitConcurrentEvaluations(t *testing.T) {
	const limit, attempts = 7, 64
	servers := evalServer(t)
	limiter := newRecordingLimiter()
	permitted := make(chan bool, attempts)
	var wg sync.WaitGroup
	for range attempts {
		wg.Go(func() {
			decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
				Servers: servers, Gateways: evalGateway(t, ""), Tokens: evalTokens{result: limitAgentToken("a1")},
				Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Limiter: limiter,
			}, limitedRequest(rules.Limit{By: byAgent, MaxRequests: limit, WindowSeconds: 60}), limitNow)
			if err != nil {
				t.Error(err)
			}
			permitted <- decision.Permitted
		})
	}
	wg.Wait()
	close(permitted)
	count := 0
	for ok := range permitted {
		if ok {
			count++
		}
	}
	if count != limit {
		t.Fatalf("許可 %d, 上限 %d", count, limit)
	}
}

// 計数を使用権の前に置くので、超過で承認が失われない。照合を計数の前に置くので、不一致は予算を減らさない。
//
//spec:covers REQ-OAUTH2-092, REQ-OAUTH2-065: 超過で使用権を記録せず、承認の不一致で回数を数えないこと
func TestResourceAccessLimitKeepsApprovalUnclaimed(t *testing.T) {
	limit := rules.Limit{MaxRequests: 1, WindowSeconds: 10}
	approved := func(key, parameters string) ResourceAccessRequest {
		in := approvedRequest(key, parameters)
		in.Limits = []rules.Limit{limit}
		return in
	}
	now := time.Now().UTC()
	store := approvedStore(t, now)
	limiter := newRecordingLimiter()
	evaluate := func(in ResourceAccessRequest, at time.Time) ResourceAccessDecision {
		t.Helper()
		decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
			Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: approvedToken()},
			Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}},
			Approvals: store, Limiter: limiter,
		}, in, at)
		if err != nil {
			t.Fatal(err)
		}
		return decision
	}
	matching := approved("k1", `{"amount":100}`)
	if d := evaluate(approved("k1", `{"amount":999}`), now); !slices.Equal(d.Reasons, []string{oauthdomain.ReasonApprovedOperationMismatch}) {
		t.Fatalf("不一致: %+v", d)
	}
	if len(limiter.windows) != 0 {
		t.Fatalf("不一致を数えた: %v", limiter.windows)
	}

	// 別の操作で予算を使い切ってから、承認した操作を評価する。
	if _, err := limiter.AllowWithin(evalTenantContext(), resourceAccessLimitPolicyID, limitKeyForTest(t, matching, limit), rlports.RateLimitPolicyConfig{MaxRequests: 1, WindowSeconds: 10}, now); err != nil {
		t.Fatal(err)
	}
	if d := evaluate(matching, now); !slices.Equal(d.Reasons, []string{oauthdomain.ReasonLimitExceeded}) {
		t.Fatalf("超過: %+v", d)
	}
	stored, err := store.FindByID(evalTenantContext(), approvedToken().ApprovalRequestID)
	if err != nil || stored == nil || stored.Use != nil {
		t.Fatalf("超過が使用権を記録した: %+v %v", stored, err)
	}

	// 窓の後に、別の鍵でも同じ承認を使える。
	later := evaluate(approved("k2", `{"amount":100}`), now.Add(11*time.Second))
	if !later.Permitted || later.ApprovedOperation == nil || later.ApprovedOperation.Replayed {
		t.Fatalf("窓の後: %+v", later)
	}
	// 記録済みの別の鍵は窓の予算を減らさずに拒否する。
	limiter.windows = nil
	if d := evaluate(approved("k3", `{"amount":100}`), now.Add(11*time.Second)); !slices.Equal(d.Reasons, []string{oauthdomain.ReasonApprovalAlreadyUsed}) || len(limiter.windows) != 0 {
		t.Fatalf("記録済みの別の鍵: %+v %v", d, limiter.windows)
	}
}

// 監査と応答に計数の鍵の材料を増やさない。
//
//spec:covers REQ-OAUTH2-092: 超過の不許可が上限の値を応答へ語らないこと
func TestResourceAccessLimitDecisionCarriesNoLimitValues(t *testing.T) {
	in := limitedRequest(rules.Limit{MaxRequests: 1, WindowSeconds: 77})
	limiter := newRecordingLimiter()
	evaluateLimited(t, limiter, limitAgentToken("a1"), in, limitNow)
	decision, _ := evaluateLimited(t, limiter, limitAgentToken("a1"), in, limitNow)
	if strings.Contains(strings.Join(decision.Reasons, " "), "77") || decision.AuthorizationDetails != nil || decision.DelegationMode != "" {
		t.Fatalf("超過の結果: %+v", decision)
	}
}

func limitKeyForTest(t *testing.T, in ResourceAccessRequest, limit rules.Limit) string {
	t.Helper()
	servers := evalServer(t)
	server, err := servers.FindByResource(evalTenantContext(), evalTenant, evalResource)
	if err != nil || server == nil {
		t.Fatalf("server: %v %v", server, err)
	}
	counted := rules.CountedLimits(in.ResourceID, []rules.Limit{limit}, rules.LimitSubject{})
	if len(counted) != 1 {
		t.Fatal("key")
	}
	return fmt.Sprintf("%q:%q:%s", in.TenantID, server.ID, counted[0].Key)
}
