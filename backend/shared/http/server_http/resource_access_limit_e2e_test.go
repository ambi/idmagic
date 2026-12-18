package server_http_test

// Gateway が申告した上限を評価の正式な入口と実物のカウンターで確かめる。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	ratelimitmemory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
)

// routeLimitsOpen は経路ごとの予算を通し、規則の上限だけを実物のカウンターで数える。
type routeLimitsOpen struct{ *ratelimitmemory.RateLimiter }

func (routeLimitsOpen) Allow(context.Context, string, string, time.Time) (rlports.RateLimitResult, error) {
	return rlports.RateLimitResult{Allowed: true}, nil
}

func newLimitFixture(t *testing.T) *approvedOperationFixture {
	t.Helper()
	return newApprovedOperationFixtureWithLimiter(t, routeLimitsOpen{ratelimitmemory.NewRateLimiter(nil)})
}

// 上限の値まで許可し、次の評価を理由付きで不許可にして、超えた上限を監査にだけ残す。
//
//spec:covers REQ-OAUTH2-062: Gateway が評価 API に送った上限で、許可と超過を分けて記録すること
func TestEvaluateLimitStopsAgentAtBoundary(t *testing.T) {
	f := newLimitFixture(t)
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	limits := []rules.Limit{{By: []rules.LimitUnit{rules.LimitByAgent}, MaxRequests: 2, WindowSeconds: 3600}}
	form := gatewayEvaluationForm(token, rules.Allow, limits)
	for i := range 2 {
		_, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
		if body["decision"] != true {
			t.Fatalf("%d 回目: %v", i+1, body)
		}
		if event := f.lastEvaluated(t); event.ExceededLimitWindowSeconds != 0 || len(event.ExceededLimitBy) != 0 {
			t.Fatalf("許可の監査に超過がある: %+v", event)
		}
	}
	recorder, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
	requireReason(t, body, oauthdomain.ReasonLimitExceeded)
	if recorder.Code != http.StatusOK || recorder.Header().Get("Retry-After") != "" || strings.Contains(recorder.Body.String(), "3600") {
		t.Fatalf("超過の応答が上限を語る: status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body)
	}
	event := f.lastEvaluated(t)
	if event.Permitted || !slices.Equal(event.ExceededLimitBy, []rules.LimitUnit{rules.LimitByAgent}) || event.ExceededLimitWindowSeconds != 3600 {
		t.Fatalf("超過の監査: %+v", event)
	}
	if raw, err := json.Marshal(event); err != nil || !strings.Contains(string(raw), `"exceededLimitBy":["agent"],"exceededLimitWindowSeconds":3600`) {
		t.Fatalf("送信表現: %s %v", raw, err)
	}

	// 上限の値は次の評価から効く。
	limits[0].MaxRequests = 10
	if _, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, gatewayEvaluationForm(token, rules.Allow, limits)); body["decision"] != true {
		t.Fatalf("差し替えの後: %v", body)
	}
}

//spec:covers REQ-OAUTH2-062: Gateway が申告した不正な上限を拒否すること
func TestEvaluateLimitRejectsInvalidDeclaration(t *testing.T) {
	f := newLimitFixture(t)
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	form := gatewayEvaluationForm(token, rules.Allow, []rules.Limit{{By: []rules.LimitUnit{"tool"}, MaxRequests: 1, WindowSeconds: 1}})
	response, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
	if response.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
		t.Fatalf("status=%d body=%v", response.Code, body)
	}
}

// failingLimitCounter は経路ごとの予算を通し、規則の上限の計数だけを失敗させる。
type failingLimitCounter struct{ routeLimitsOpen }

func (failingLimitCounter) AllowWithin(context.Context, string, string, rlports.RateLimitPolicyConfig, time.Time) (rlports.RateLimitResult, error) {
	return rlports.RateLimitResult{}, errors.New("counter unavailable")
}

//spec:covers REQ-OAUTH2-062: 上限の回数を読み書きできない評価を 503 にして許可しないこと
func TestEvaluateLimitFailsClosedWhenCounterUnavailable(t *testing.T) {
	f := newApprovedOperationFixtureWithLimiter(t, failingLimitCounter{})
	token := f.resourceToken(t, f.clientID, agentRevocationResource, nil)
	if _, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, gatewayEvaluationForm(token, rules.Allow, nil)); body["decision"] != true {
		t.Fatalf("上限のない規則は計数を読まない: %v", body)
	}
	form := gatewayEvaluationForm(token, rules.Allow, []rules.Limit{{MaxRequests: 5, WindowSeconds: 60}})
	recorder, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
	if recorder.Code != http.StatusServiceUnavailable || body["error"] != "temporarily_unavailable" || body["decision"] == true {
		t.Fatalf("status=%d body=%v", recorder.Code, body)
	}
}
