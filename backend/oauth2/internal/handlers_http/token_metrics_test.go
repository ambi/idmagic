package handlers_http_test

// 主要ユースケース追跡: REQ-OAUTH2-026。
//
// トークン発行の計数が、計測の部品を単体で呼んだときだけでなく、トークンエンドポイントの
// 判断の地点から記録されることを確かめる。

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type tokenIssuanceCall struct{ grantType, outcome string }

// tokenMetricsSpy は、トークン発行の計数だけを記録する support.Metrics である。
type tokenMetricsSpy struct {
	mu        sync.Mutex
	issuances []tokenIssuanceCall
}

func (*tokenMetricsSpy) BeginHTTPRequest(string, string) func(int) { return func(int) {} }
func (*tokenMetricsSpy) RecordLoginOutcome(string, string, string) {}
func (*tokenMetricsSpy) RecordLoginThrottle(string, string)        {}
func (*tokenMetricsSpy) RecordEndpointRateLimit(string, string)    {}
func (*tokenMetricsSpy) RecordQuotaExceeded(string)                {}
func (*tokenMetricsSpy) RecordAdmissionDecision(string, string)    {}
func (*tokenMetricsSpy) RecordAdmissionInFlight(int64)             {}
func (s *tokenMetricsSpy) RecordTokenIssuance(grantType, outcome string, _ time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.issuances = append(s.issuances, tokenIssuanceCall{grantType, outcome})
}

func (s *tokenMetricsSpy) recorded() []tokenIssuanceCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]tokenIssuanceCall(nil), s.issuances...)
}

func TestTokenMetricsRecordSuccessfulClientCredentialsGrant(t *testing.T) {
	t.Parallel()
	spy := &tokenMetricsSpy{}
	f := newTokenServer(t, func(d *serverDeps) { d.Metrics = spy })

	form := url.Values{
		"client_id": {"client-conf"}, "client_secret": {"secret-conf"},
		"grant_type": {"client_credentials"}, "scope": {"openid"},
	}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	f.e.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
	}

	if got := spy.recorded(); len(got) != 1 || got[0] != (tokenIssuanceCall{"client_credentials", "success"}) {
		t.Fatalf("tokenIssuances = %+v, want exactly one client_credentials/success", got)
	}
}
