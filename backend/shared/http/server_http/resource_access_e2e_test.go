package server_http_test

// 承認 API の認証、宛先、提示の証明、流量制限を製品の HTTP 経路で確かめる。

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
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

func (f *resourceAccessFixture) resourceToken(t *testing.T, clientID, resource string, mutate func(*http.Request)) string {
	t.Helper()
	// 段階のスコープは発行時に主体の現在の割当へ絞られる (REQ-OAUTH2-124)。割当のない主体には tools:read だけが残る。
	values := url.Values{"grant_type": {"client_credentials"}, "scope": {"tools:read mcp.read mcp.write mcp.destructive"}, "resource": {resource}}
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

func (f *resourceAccessFixture) evaluate(t *testing.T, clientID, secret string, values url.Values, mutate ...func(*http.Request)) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default/resource-access/approval", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(clientID, secret)
	for _, change := range mutate {
		change(request)
	}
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

//spec:covers REQ-OAUTH2-062: 上限までの許可、429 の本文と再試行指示、超過後の評価と業務作用の不実行
//verify:operation ApproveResourceAccess: 429 の本文、no-store と Retry-After、窓の上限と復帰
func TestApprovalRateLimitAndWindowRecovery(t *testing.T) {
	t.Parallel()
	limiter := newResourceAccessLimiter(2)
	f := newApprovedOperationFixtureWithLimiter(t, limiter)
	token := f.approvedToken(t)
	for range 2 {
		if w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, approvedForm(token, "first", approvedParameters)); w.Code != http.StatusOK || body["decision"] != true {
			t.Fatalf("within budget: %d %v", w.Code, body)
		}
	}
	eventsBefore := len(f.s.Events.All())
	w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, approvedForm(token, "first", approvedParameters))
	if w.Code != http.StatusTooManyRequests || body["error"] != "rate_limited" || body["retry_after_seconds"] != float64(60) ||
		w.Header().Get("Retry-After") != "60" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("over budget: status=%d headers=%v body=%v", w.Code, w.Header(), body)
	}
	if got := len(f.s.Events.All()); got != eventsBefore {
		t.Fatalf("events: %d -> %d", eventsBefore, got)
	}
	limiter.now = limiter.now.Add(60*time.Second - time.Nanosecond)
	w, body = f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, approvedForm(token, "first", approvedParameters))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" || body["retry_after_seconds"] != float64(1) {
		t.Fatalf("before window boundary: %d %v", w.Code, body)
	}
	limiter.now = limiter.now.Add(time.Nanosecond)
	if w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, approvedForm(token, "first", approvedParameters)); w.Code != http.StatusOK || body["decision"] != true {
		t.Fatalf("window recovery: %d %v", w.Code, body)
	}
}

//spec:covers REQ-OAUTH2-062: 入力不正と認証失敗は予算を消費せず、不許可の評価は消費し、提示トークンや資源では予算を分けない
func TestResourceAccessRateLimitCountsOnlyAuthenticatedValidRequests(t *testing.T) {
	t.Parallel()
	f := newApprovedOperationFixtureWithLimiter(t, newResourceAccessLimiter(2))
	token := f.approvedToken(t)
	if w, _ := f.evaluate(t, evalResourceServerClient, "wrong", evalForm(token)); w.Code != http.StatusUnauthorized {
		t.Fatalf("認証失敗: %d", w.Code)
	}
	if w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, url.Values{"token": {token}}); w.Code != http.StatusBadRequest {
		t.Fatalf("入力不正: %d", w.Code)
	}
	if w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(token)); w.Code != http.StatusOK || body["decision"] != true {
		t.Fatalf("許可: %d %v", w.Code, body)
	}
	denied := evalForm("invalid-token")
	if w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, denied); w.Code != http.StatusOK || body["decision"] != false {
		t.Fatalf("不許可: %d %v", w.Code, body)
	}
	other := evalForm("another-presented-token")
	other.Set("resource_id", "d3")
	if w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, other, func(r *http.Request) {
		r.RemoteAddr = "203.0.113.10:1234"
		r.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
	}); w.Code != http.StatusTooManyRequests {
		t.Fatalf("別トークンと資源: %d", w.Code)
	}
	// 同じ認証情報でも、別テナントの予算は独立する。登録がなくても超過の 429 にはならない。
	now := time.Now().UTC()
	hash := oauthdomain.HashClientSecret(evalResourceServerSecret)
	if err := f.s.Clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "another-gatewayClient", ClientType: spec.ClientConfidential,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, ClientSecretHash: &hash, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if w, _ := f.evaluate(t, "another-gatewayClient", evalResourceServerSecret, evalForm(token)); w.Code != http.StatusForbidden {
		t.Fatalf("別クライアント: %d %s", w.Code, w.Body.String())
	}
	if err := f.s.Clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: stack.OtherRealm, ClientID: evalResourceServerClient,
		ClientType: spec.ClientConfidential, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		ClientSecretHash: &hash, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(token), func(r *http.Request) { r.URL.Path = "/realms/acme/resource-access/approval" }); w.Code != http.StatusForbidden {
		t.Fatalf("別テナント: %d %s", w.Code, w.Body.String())
	}
}

//spec:covers REQ-OAUTH2-062, REQ-OAUTH2-063: 超過で止めた要求の DPoP 証明は次の窓で一度だけ使える
func TestResourceAccessRateLimitDoesNotConsumeDPoPProof(t *testing.T) {
	t.Parallel()
	limiter := newResourceAccessLimiter(1)
	f := newApprovedOperationFixtureWithLimiter(t, limiter)
	f.requireResourceDPoP(t)
	key, jwk, _ := tpDPoPKey(t)
	now := time.Now().UTC()
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, func(r *http.Request) {
		r.Header.Set("DPoP", tpDPoPProof(t, key, jwk, tpDPoPProofInput{
			htm: http.MethodPost,
			htu: stack.Issuer + "/realms/default/token", jti: "rate-limit-issue", iat: now,
		}))
	})
	if w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm("invalid")); w.Code != http.StatusOK {
		t.Fatalf("予算の消費: %d", w.Code)
	}
	form := evalForm(token)
	sum := sha256.Sum256([]byte(token))
	htu := agentRevocationResource + "documents/d1"
	form.Set("dpop_proof", tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: htu, jti: "rate-limited-proof", ath: base64.RawURLEncoding.EncodeToString(sum[:]), iat: now}))
	form.Set("htm", http.MethodPost)
	form.Set("htu", htu)
	before := len(f.s.Events.All())
	if w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form); w.Code != http.StatusTooManyRequests {
		t.Fatalf("超過: %d", w.Code)
	}
	if len(f.s.Events.All()) != before {
		t.Fatal("超過した評価がイベントを発行した")
	}
	limiter.now = limiter.now.Add(time.Minute)
	if w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form); w.Code != http.StatusOK {
		t.Fatalf("未消費の証明: %d %v", w.Code, body)
	} else {
		requireReason(t, body, oauthdomain.ReasonApprovalRequired)
	}
	limiter.now = limiter.now.Add(time.Minute)
	_, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, form)
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)
}

//spec:covers REQ-OAUTH2-062: カウンターの障害と未配線で業務処理と評価イベントを起こさない
//verify:operation ApproveResourceAccess: カウンター障害時の 429 と未配線時の 503 のエラー本文
func TestResourceAccessRateLimitUnavailableStopsEvaluation(t *testing.T) {
	t.Parallel()
	for _, unavailable := range []bool{false, true} {
		t.Run(fmt.Sprint(unavailable), func(t *testing.T) {
			var limiter rlports.RateLimiter
			if unavailable {
				clock := newResourceAccessLimiter(2)
				clock.unavailable = true
				limiter = clock
			}
			f := newResourceAccessFixtureWithLimiter(t, limiter, "A1")
			token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
			before := len(f.s.Events.All())
			w, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(token))
			want, code := http.StatusServiceUnavailable, "temporarily_unavailable"
			if unavailable {
				want, code = http.StatusTooManyRequests, "rate_limited"
			}
			if w.Code != want || body["error"] != code {
				t.Fatalf("評価不能: status=%d body=%v", w.Code, body)
			}
			if unavailable && (w.Header().Get("Retry-After") != "30" || body["retry_after_seconds"] != float64(30)) {
				t.Fatalf("障害時の再試行指示: headers=%v body=%v", w.Header(), body)
			}
			if len(f.s.Events.All()) != before {
				t.Fatal("流量制限の障害時に承認のイベントが発行された")
			}
		})
	}
}

func evalForm(token string) url.Values {
	return approvedForm(token, "operation", approvedParameters)
}

func requireReason(t *testing.T, body map[string]any, reason string) {
	t.Helper()
	reasons, _ := body["reasons"].([]any)
	if body["decision"] != false || len(reasons) != 1 || reasons[0] != reason {
		t.Fatalf("body=%v, want decision=false reason=%s", body, reason)
	}
}

//spec:covers REQ-OAUTH2-062: 別のテナントのトークンの拒否
func TestEvaluateRejectsTokenFromAnotherTenant(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, "A1")
	token, _, err := f.s.Signer.SignAccessToken(f.s.RealmContext(t, stack.OtherRealm), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: agentClientID("A1")}, Sub: agentClientID("A1"),
		Scopes: []string{"tools:read"}, Audiences: []string{agentRevocationResource}, AgentID: "A1",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(token))
	requireReason(t, body, oauthdomain.ReasonTokenRejected)
}

//spec:covers REQ-OAUTH2-062: 応答の再利用の禁止、許可の内容、申告した主体を使わないこと
//verify:operation ApproveResourceAccess: 許可と不許可の本文、no-store、拒否の状態コード
func TestEvaluateResourceAccessContract(t *testing.T) {
	t.Parallel()
	f := newApprovedOperationFixture(t)
	token, _, err := f.s.Signer.SignAccessToken(f.s.RealmContext(t, "default"), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: agentClientID("A1")}, Sub: agentClientID("A1"),
		Audiences: []string{agentRevocationResource}, AgentID: "A1",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 必要なスコープを持たないトークンが別の主体を名乗っても、判定は変わらない。
	claimed := evalForm(token)
	claimed.Set("subject", "agent:A1")
	claimed.Set("actor", "agent:A1")
	recorder, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, claimed)
	if recorder.Code != http.StatusOK || body["decision"] != false {
		t.Fatalf("申告した主体: status=%d body=%v", recorder.Code, body)
	}
	if body["scope"] != nil {
		t.Fatalf("不許可でクレームを返した: %v", body)
	}

	permitted := f.approvedToken(t)
	recorder, body = f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(permitted))
	if recorder.Code != http.StatusOK || body["decision"] != true || body["approved_operation"] == nil {
		t.Fatalf("許可: status=%d body=%v", recorder.Code, body)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control=%q", got)
	}

	if recorder, _ := f.evaluate(t, evalResourceServerClient, "wrong", evalForm(permitted)); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("認証の失敗: status=%d", recorder.Code)
	}
	if recorder, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, url.Values{"token": {permitted}}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("欠落: status=%d", recorder.Code)
	}
	unknownRule := evalForm(permitted)
	unknownRule.Set("relation", "owner")
	if w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, unknownRule); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid operation: %d", w.Code)
	}
}

func TestRemovedResourceEvaluationRoutesAreNotExposed(t *testing.T) {
	t.Parallel()
	f := newApprovedOperationFixture(t)
	token := f.approvedToken(t)
	for _, path := range []string{"/resource-access/evaluate", "/resource-access/tools"} {
		w, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, approvedForm(token, "unused", approvedParameters), func(r *http.Request) {
			r.URL.Path = "/realms/default" + path
		})
		if w.Code != http.StatusNotFound {
			t.Fatalf("obsolete path %s returned %d", path, w.Code)
		}
	}
}

// 別の資源宛てのトークン、未束縛のクライアント、無効にした登録を拒否する。
//
//spec:covers REQ-OAUTH2-062: audience の不一致、未束縛のクライアント、Disabled の登録
func TestEvaluateRejectsOtherAudienceAndUnboundClient(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, "A1")
	now := time.Now().UTC()
	if err := f.s.McpResourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		DPoPRequired: new(false), TenantID: tenancydomain.DefaultTenantID, ID: "mcp-other", Resource: evalOtherResource,
		Name: "other", Scopes: []string{"tools:read"}, State: oauthdomain.McpResourceServerActive,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	other := f.resourceToken(t, agentClientID("A1"), evalOtherResource, nil)
	_, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(other))
	requireReason(t, body, oauthdomain.ReasonTokenRejected)

	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, nil)
	secretHash := oauthdomain.HashClientSecret("unbound-secret")
	if err := f.s.Clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "rs-unbound",
		ClientType: spec.ClientConfidential, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		ClientSecretHash: &secretHash, GrantTypes: []spec.GrantType{spec.GrantClientCredentials},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if recorder, _ := f.evaluate(t, "rs-unbound", "unbound-secret", evalForm(token)); recorder.Code != http.StatusForbidden {
		t.Fatalf("未束縛: status=%d", recorder.Code)
	}

	server, _ := f.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	server.State = oauthdomain.McpResourceServerDisabled
	if err := f.s.McpResourceServers.Save(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if recorder, _ := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(token)); recorder.Code != http.StatusForbidden {
		t.Fatalf("Disabled: status=%d", recorder.Code)
	}
}

// DPoP に束縛したトークンは、証明なし、別の鍵、再利用、resource の外の htu で不許可になる。
//
//spec:covers REQ-OAUTH2-063: 証明の欠落、鍵の不一致、再利用、htu の範囲、正しい証明の許可
func TestEvaluateRequiresSenderProof(t *testing.T) {
	t.Parallel()
	f := newApprovedOperationFixture(t)
	f.requireResourceDPoP(t)
	key, jwk, _ := tpDPoPKey(t)
	otherKey, otherJWK, _ := tpDPoPKey(t)
	now := time.Now().UTC()
	endpoint := stack.Issuer + "/realms/default/token"
	token := f.resourceToken(t, agentClientID("A1"), agentRevocationResource, func(request *http.Request) {
		request.Header.Set("DPoP", tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: endpoint, jti: "issue", iat: now}))
	})
	sum := sha256.Sum256([]byte(token))
	ath := base64.RawURLEncoding.EncodeToString(sum[:])
	htu := agentRevocationResource + "documents/d1"
	withProof := func(proof, target string) url.Values {
		form := evalForm(token)
		form.Set("dpop_proof", proof)
		form.Set("htm", http.MethodPost)
		form.Set("htu", target)
		return form
	}

	_, body := f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, evalForm(token))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)

	wrongKey := tpDPoPProof(t, otherKey, otherJWK, tpDPoPProofInput{htm: http.MethodPost, htu: htu, jti: "wrong-key", ath: ath, iat: now})
	_, body = f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, withProof(wrongKey, htu))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)

	outside := "https://evil.example/documents/d1"
	outsideProof := tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: outside, jti: "outside", ath: ath, iat: now})
	_, body = f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, withProof(outsideProof, outside))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)

	proof := tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: htu, jti: "good", ath: ath, iat: now})
	_, body = f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, withProof(proof, htu))
	requireReason(t, body, oauthdomain.ReasonApprovalRequired)
	_, body = f.evaluate(t, evalResourceServerClient, evalResourceServerSecret, withProof(proof, htu))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)
}

func (l *resourceAccessClock) AllowWithin(ctx context.Context, policy, key string, _ rlports.RateLimitPolicyConfig, now time.Time) (rlports.RateLimitResult, error) {
	return l.Allow(ctx, policy, key, now)
}
