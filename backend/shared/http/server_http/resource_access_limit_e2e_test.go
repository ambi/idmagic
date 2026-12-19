package server_http_test

// 評価の入口が Gateway の上限を受け取らず数えないことを、正式な入口と実物の組み立てで確かめる。
// 上限はゲートウェイが数える (REQ-MCPGATEWAY-021)。マネージド型の数え上げは hosted_mcp_limit_e2e_test.go にある。

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	ratelimitmemory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
)

// routeLimitsOpen は経路ごとの予算を通し、規則の上限だけを実物のカウンターで数える。
type routeLimitsOpen struct{ *ratelimitmemory.RateLimiter }

func (routeLimitsOpen) Allow(context.Context, string, string, time.Time) (rlports.RateLimitResult, error) {
	return rlports.RateLimitResult{Allowed: true}, nil
}

// failingLimitCounter は経路ごとの予算を通し、規則の上限の計数だけを失敗させる。
type failingLimitCounter struct{ routeLimitsOpen }

func (failingLimitCounter) AllowWithin(context.Context, string, string, rlports.RateLimitPolicyConfig, time.Time) (rlports.RateLimitResult, error) {
	return rlports.RateLimitResult{}, errors.New("counter unavailable")
}

//spec:covers REQ-OAUTH2-062: 評価の入口は上限を添えた gateway_rule を 400 で拒否すること
func TestEvaluateRejectsGatewayRuleWithLimits(t *testing.T) {
	f := newApprovedOperationFixtureWithLimiter(t, routeLimitsOpen{ratelimitmemory.NewRateLimiter(nil)})
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	form := gatewayEvaluationForm(token, rules.Allow)
	form.Set("gateway_rule", `{"version":"`+strings.Repeat("a", 64)+`","outcome":"allow","limits":[{"max_requests":1,"window_seconds":60}]}`)
	response, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
	if response.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
		t.Fatalf("status=%d body=%v", response.Code, body)
	}
}

// 計数を読めば失敗するカウンターでも許可が続くので、評価の入口は上限の回数を読み書きしない。
//
//spec:covers REQ-OAUTH2-062: 評価の入口で評価するとき、上限の回数を読み書きしないこと
func TestEvaluateNeverCountsGatewayLimits(t *testing.T) {
	f := newApprovedOperationFixtureWithLimiter(t, failingLimitCounter{})
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	for i := range 3 {
		if _, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, gatewayEvaluationForm(token, rules.Allow)); body["decision"] != true {
			t.Fatalf("%d 回目: %v", i+1, body)
		}
	}
}
