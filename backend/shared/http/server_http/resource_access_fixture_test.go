package server_http_test

// 接続先の割当とトークンの発行、承認 API を通す組み立て地点のシナリオが共有するフィクスチャである。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	ratememory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	evalResourceServerClient = "rs-gatewayClient"
	// evalGatewayID と evalUpstreamPath は、Gateway のクライアントを束縛したセルフホスト型の Gateway とその上流である。
	evalGatewayID            = "00000000-0000-4000-8000-0000000000a7"
	evalUpstreamPath         = "agent"
	evalResourceServerSecret = "rs-gatewayClient-secret"
	evalOtherResource        = "https://mcp.other.example/"
)

type resourceAccessFixture struct {
	*agentRevocationFixture
	cookie *http.Cookie
}

func newResourceAccessFixture(t *testing.T, agentIDs ...string) *resourceAccessFixture {
	t.Helper()
	return newResourceAccessFixtureWithLimiter(t, newResourceAccessLimiter(100_000), agentIDs...)
}

func newResourceAccessFixtureWithLimiter(t *testing.T, limiter rlports.RateLimiter, agentIDs ...string) *resourceAccessFixture {
	t.Helper()
	f := &resourceAccessFixture{agentRevocationFixture: newAgentRevocationFixtureWith(t,
		[]stack.Option{stack.WithAuthorizationCodeFlow(), stack.WithAccessControl(), stack.WithRateLimiter(limiter)}, agentIDs...)}
	f.cookie = f.s.AdminSessionCookie(t, "default")
	f.seedEvaluator(t)
	return f
}

// writeAssignments は管理 API で接続先の割当を書き換える。
func (f *resourceAccessFixture) writeAssignments(t *testing.T, body any) {
	t.Helper()
	const path = "/api/admin/v1/mcp-assignments"
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default"+path, strings.NewReader(string(raw)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", stack.Issuer)
	request.Header.Set(support.CSRFHeader, "resource-access-csrf")
	request.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "resource-access-csrf"})
	request.AddCookie(f.cookie)
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	if recorder.Code/100 != 2 {
		t.Fatalf("POST %s status=%d body=%s", path, recorder.Code, recorder.Body.String())
	}
}

// seedEvaluator は Gateway のクライアントを置き、登録の束縛と規則を設定する。
func (f *resourceAccessFixture) seedEvaluator(t *testing.T) {
	t.Helper()
	now := time.Now().UTC()
	secretHash := oauthdomain.HashClientSecret(evalResourceServerSecret)
	if err := f.s.Clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: evalResourceServerClient,
		ClientType: spec.ClientConfidential, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		ClientSecretHash: &secretHash, GrantTypes: []spec.GrantType{spec.GrantClientCredentials},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	server, err := f.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	server.AccessRules = []oauthdomain.ResourceAccessRule{{ResourceType: "document", Relation: "viewer", Scopes: []string{"tools:read"}}}
	if err := f.s.McpResourceServers.Save(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	// Gateway のクライアントは、接続先を中継するセルフホスト型の Gateway の登録から接続先を決める (REQ-OAUTH2-127)。
	if err := f.s.McpGateways.Create(context.Background(), &oauthdomain.McpGateway{
		TenantID: tenancydomain.DefaultTenantID, ID: evalGatewayID, Name: "Evaluator", Hosting: oauthdomain.McpGatewaySelfHosted,
		ClientID: evalResourceServerClient, Upstreams: []oauthdomain.McpGatewayUpstream{{Path: evalUpstreamPath, ResourceServerID: server.ID}},
		Aggregations: []oauthdomain.McpGatewayAggregation{}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *resourceAccessFixture) resourceToken(t *testing.T, clientID string, mutate func(*http.Request)) string {
	t.Helper()
	// 段階のスコープは発行時に主体の現在の割当へ絞られる (REQ-OAUTH2-124)。割当のない主体には tools:read だけが残る。
	values := url.Values{"grant_type": {"client_credentials"}, "scope": {"tools:read mcp.read mcp.write mcp.destructive"}, "resource": {agentRevocationResource}}
	endpoint := stack.Issuer + "/realms/default/token"
	form := f.credentials[clientID].AuthenticateForm(t, values, endpoint)
	request := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if mutate != nil {
		mutate(request)
	}
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	var body struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if recorder.Code != http.StatusOK || body.AccessToken == "" {
		t.Fatalf("token status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	return body.AccessToken
}

func (f *resourceAccessFixture) evaluate(t *testing.T, values url.Values) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default/resource-access/approval", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(evalResourceServerClient, evalResourceServerSecret)
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	body := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	return recorder, body
}

// 時刻を制御し、窓の期限に待たずに到達する。カウンター自体は本物を使う。
type resourceAccessClock struct {
	limiter     rlports.RateLimiter
	now         time.Time
	unavailable bool
}

func newResourceAccessLimiter(maxRequests int) *resourceAccessClock {
	return &resourceAccessClock{limiter: ratememory.NewRateLimiter(rlports.RateLimitConfigs{
		"resource_access":            {MaxRequests: maxRequests, WindowSeconds: 60},
		"token":                      {MaxRequests: 100_000, WindowSeconds: 60},
		"backchannel_authentication": {MaxRequests: 100_000, WindowSeconds: 60},
	}), now: time.Now().UTC()}
}

func (l *resourceAccessClock) Allow(ctx context.Context, policy, key string, _ time.Time) (rlports.RateLimitResult, error) {
	if l.unavailable && policy == "resource_access" {
		return rlports.RateLimitResult{}, errors.New("counter unavailable")
	}
	return l.limiter.Allow(ctx, policy, key, l.now)
}

func requireReason(t *testing.T, body map[string]any, reason string) {
	t.Helper()
	reasons, _ := body["reasons"].([]any)
	if body["decision"] != false || len(reasons) != 1 || reasons[0] != reason {
		t.Fatalf("body=%v, want decision=false reason=%s", body, reason)
	}
}

func (l *resourceAccessClock) AllowWithin(ctx context.Context, policy, key string, _ rlports.RateLimitPolicyConfig, now time.Time) (rlports.RateLimitResult, error) {
	return l.Allow(ctx, policy, key, now)
}

// routeLimitsOpen は経路ごとの予算を通し、規則の上限だけを実物のカウンターで数える。
type routeLimitsOpen struct{ *ratememory.RateLimiter }

func (routeLimitsOpen) Allow(context.Context, string, string, time.Time) (rlports.RateLimitResult, error) {
	return rlports.RateLimitResult{Allowed: true}, nil
}
