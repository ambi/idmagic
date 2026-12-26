package handlers_http_test

// 主要ユースケース追跡: REQ-OAUTH2-026。
//
// ログインの結果と試行制限の計数が、計測の部品を単体で呼んだときだけでなく、ログイン API の
// 判断の地点から記録されることを確かめる。ログインは return_to を指定した直接のログインで行う。

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

type loginOutcomeCall struct{ outcome, reasonClass, method string }

type throttleCall struct{ policy, outcome string }

// loginMetricsSpy は、ログインの結果と試行制限の計数を記録する support.Metrics である。
type loginMetricsSpy struct {
	mu       sync.Mutex
	outcomes []loginOutcomeCall
	throttle []throttleCall
}

func (*loginMetricsSpy) BeginHTTPRequest(string, string) func(int)         { return func(int) {} }
func (*loginMetricsSpy) RecordEndpointRateLimit(string, string)            {}
func (*loginMetricsSpy) RecordTokenIssuance(string, string, time.Duration) {}
func (*loginMetricsSpy) RecordQuotaExceeded(string)                        {}
func (*loginMetricsSpy) RecordAdmissionDecision(string, string)            {}
func (*loginMetricsSpy) RecordAdmissionInFlight(int64)                     {}
func (s *loginMetricsSpy) RecordLoginOutcome(outcome, reasonClass, method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes = append(s.outcomes, loginOutcomeCall{outcome, reasonClass, method})
}

func (s *loginMetricsSpy) RecordLoginThrottle(policy, outcome string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.throttle = append(s.throttle, throttleCall{policy, outcome})
}

func (s *loginMetricsSpy) recorded() ([]loginOutcomeCall, []throttleCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]loginOutcomeCall(nil), s.outcomes...), append([]throttleCall(nil), s.throttle...)
}

// newLoginMetricsServer は、アカウント単位の失敗の上限を 2 にした経路を建てる。
// 3 回目の試行で、資格情報を確かめる前に拒否される。
func newLoginMetricsServer(t *testing.T) (*browserLoginServer, *loginMetricsSpy) {
	t.Helper()
	spy := &loginMetricsSpy{}
	server := newBrowserLoginServer(t, browserLoginOptions{accountFailures: 2, metrics: spy})
	return server, spy
}

func TestLoginMetricsRecordSuccessOnce(t *testing.T) {
	t.Parallel()
	server, spy := newLoginMetricsServer(t)

	if response := server.signIn(t, browserLoginPassword, "198.51.100.9", false); response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	if outcomes, _ := spy.recorded(); len(outcomes) != 1 || outcomes[0].outcome != "success" {
		t.Fatalf("loginOutcomes = %+v, want exactly one success", outcomes)
	}
}

func TestLoginMetricsRecordInvalidCredentialsFailure(t *testing.T) {
	t.Parallel()
	server, spy := newLoginMetricsServer(t)

	if response := server.signIn(t, "wrong-password", "198.51.100.9", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s, want 401", response.Code, response.Body.String())
	}
	outcomes, throttle := spy.recorded()
	if len(outcomes) != 1 || outcomes[0] != (loginOutcomeCall{"failure", "invalid_credentials", "password"}) {
		t.Fatalf("loginOutcomes = %+v, want exactly one invalid_credentials failure", outcomes)
	}
	// 接続相手の IP を解決し、アカウントと IP の両方の制限を評価する。
	if len(throttle) != 2 || throttle[0] != (throttleCall{"account", "allowed"}) || throttle[1] != (throttleCall{"ip", "allowed"}) {
		t.Fatalf("throttleCalls = %+v, want account/allowed and ip/allowed evaluations", throttle)
	}
}

func TestLoginMetricsRecordThrottledAfterRepeatedFailures(t *testing.T) {
	t.Parallel()
	server, spy := newLoginMetricsServer(t)

	for range 3 {
		server.signIn(t, "wrong-password", "198.51.100.9", false)
	}

	outcomes, throttle := spy.recorded()
	if got := outcomes[len(outcomes)-1].outcome; got != "throttled" {
		t.Fatalf("final login outcome = %q, want throttled (loginOutcomes=%+v)", got, outcomes)
	}
	foundThrottled := false
	for _, call := range throttle {
		if call == (throttleCall{"account", "throttled"}) {
			foundThrottled = true
		}
	}
	if !foundThrottled {
		t.Fatalf("throttleCalls = %+v, want an account/throttled entry", throttle)
	}
}
