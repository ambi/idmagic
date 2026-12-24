package handlers_http_test

// 承認 API の認証、宛先、提示の証明、流量制限、入力の検証を OAuth2 の HTTP 経路で確かめる。

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	ratememory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	approvedToolName = "execute"
	otherResourceURI = "https://mcp.other.example/"
)

// approvedToken は /bc-authorize で起票し、本人の承認を記録し、CIBA で交換したトークンを返す。
// 判断の入口そのものは REQ-OAUTH2-043 のテストが通す。
func (f *resourceAccessFixture) approvedToken(t *testing.T) string {
	t.Helper()
	details, err := json.Marshal([]map[string]any{{
		"type": oauthdomain.ApprovedOperationDetailType, "locations": []string{resourceAccessURI}, "actions": []string{spec.RelationMcpInvoke},
		"identifier": approvedToolName, "fields": map[string]any{"amount": 100, "currency": "JPY"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	status, body := f.post(t, "bc-authorize", resourceAccessClientID, url.Values{
		"login_hint": {"user"}, "scope": {"openid tools:read mcp.read mcp.write mcp.destructive"}, "authorization_details": {string(details)},
	})
	authReqID, _ := body["auth_req_id"].(string)
	if status != http.StatusOK || authReqID == "" {
		t.Fatalf("bc-authorize status=%d body=%v", status, body)
	}
	ctx := f.RealmContext(t, "default")
	rec, err := f.approvals.FindByAuthReqIDHash(ctx, oauthdomain.HashAuthReqID(authReqID))
	if err != nil || rec == nil {
		t.Fatalf("approval: %v %v", rec, err)
	}
	if decided, err := f.approvals.Decide(ctx, rec.ID, stackUserID, spec.ApprovalEventApprove, time.Now().UTC()); err != nil || decided == nil {
		t.Fatalf("decide: %v %v", decided, err)
	}
	status, body = f.post(t, "token", resourceAccessClientID, url.Values{"grant_type": {"urn:openid:params:grant-type:ciba"}, "auth_req_id": {authReqID}})
	token, _ := body["access_token"].(string)
	if status != http.StatusOK || token == "" {
		t.Fatalf("ciba exchange status=%d body=%v", status, body)
	}
	return token
}

// userToken は、subject が委任した利用者のトークンである。発行の経路はここで確かめる振る舞いと無関係なので、
// 製品の署名器で直接発行し、発行の絞り込みを済ませたものとして段階のスコープを載せる。
func (f *resourceAccessFixture) userToken(t *testing.T, subject string) string {
	t.Helper()
	ctx := f.RealmContext(t, "default")
	client, err := f.Clients.FindByID(ctx, tenancydomain.DefaultTenantID, resourceAccessClientID)
	if err != nil || client == nil {
		t.Fatalf("client: %v %v", client, err)
	}
	token, _, err := f.Signer.SignAccessToken(ctx, oauthports.AccessTokenInput{
		Client: client, Sub: subject, Scopes: []string{"tools:read", spec.ScopeMcpRead, spec.ScopeMcpWrite, spec.ScopeMcpDestructive},
		Audiences: []string{resourceAccessURI}, TierScopesNarrowed: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (f *resourceAccessFixture) requireDPoP(t *testing.T) {
	t.Helper()
	f.changeResource(t, func(server *oauthdomain.McpResourceServer) { server.DPoPRequired = new(true) })
}

func approvedForm(token, key string) url.Values {
	return url.Values{
		"token": {token}, "resource": {resourceAccessURI}, "resource_type": {spec.ResourceTypeMcpOperation},
		"resource_id": {approvedToolName}, "relation": {spec.RelationMcpInvoke},
		"operation_key": {key}, "operation_parameters": {`{"amount":100,"currency":"JPY"}`},
	}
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
	f := newResourceAccessFixture(t, limiter)
	token := f.approvedToken(t)
	for range 2 {
		if w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, approvedForm(token, "first")); w.Code != http.StatusOK || body["decision"] != true {
			t.Fatalf("within budget: %d %v", w.Code, body)
		}
	}
	eventsBefore := len(f.Events.All())
	w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, approvedForm(token, "first"))
	if w.Code != http.StatusTooManyRequests || body["error"] != "rate_limited" || body["retry_after_seconds"] != float64(60) ||
		w.Header().Get("Retry-After") != "60" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("over budget: status=%d headers=%v body=%v", w.Code, w.Header(), body)
	}
	if got := len(f.Events.All()); got != eventsBefore {
		t.Fatalf("events: %d -> %d", eventsBefore, got)
	}
	limiter.now = limiter.now.Add(60*time.Second - time.Nanosecond)
	w, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, approvedForm(token, "first"))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" || body["retry_after_seconds"] != float64(1) {
		t.Fatalf("before window boundary: %d %v", w.Code, body)
	}
	limiter.now = limiter.now.Add(time.Nanosecond)
	if w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, approvedForm(token, "first")); w.Code != http.StatusOK || body["decision"] != true {
		t.Fatalf("window recovery: %d %v", w.Code, body)
	}
}

//spec:covers REQ-OAUTH2-062: 入力不正と認証失敗は予算を消費せず、不許可の評価は消費し、提示トークンや資源では予算を分けない
func TestResourceAccessRateLimitCountsOnlyAuthenticatedValidRequests(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(2))
	token := f.approvedToken(t)
	if w, _ := f.evaluate(t, evaluatorClientID, "wrong", evalForm(token)); w.Code != http.StatusUnauthorized {
		t.Fatalf("認証失敗: %d", w.Code)
	}
	if w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, url.Values{"token": {token}}); w.Code != http.StatusBadRequest {
		t.Fatalf("入力不正: %d", w.Code)
	}
	if w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(token)); w.Code != http.StatusOK || body["decision"] != true {
		t.Fatalf("許可: %d %v", w.Code, body)
	}
	denied := evalForm("invalid-token")
	if w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, denied); w.Code != http.StatusOK || body["decision"] != false {
		t.Fatalf("不許可: %d %v", w.Code, body)
	}
	other := evalForm("another-presented-token")
	other.Set("resource_id", "d3")
	if w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, other, func(r *http.Request) {
		r.RemoteAddr = "203.0.113.10:1234"
		r.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
	}); w.Code != http.StatusTooManyRequests {
		t.Fatalf("別トークンと資源: %d", w.Code)
	}
	// 同じ認証情報でも、別テナントの予算は独立する。登録がなくても超過の 429 にはならない。
	f.addSecretClient(t, tenancydomain.DefaultTenantID, "another-gatewayClient", evaluatorClientSecret)
	if w, _ := f.evaluate(t, "another-gatewayClient", evaluatorClientSecret, evalForm(token)); w.Code != http.StatusForbidden {
		t.Fatalf("別クライアント: %d %s", w.Code, w.Body.String())
	}
	f.addSecretClient(t, stackOtherRealm, evaluatorClientID, evaluatorClientSecret)
	if w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(token), func(r *http.Request) { r.URL.Path = "/realms/acme/resource-access/approval" }); w.Code != http.StatusForbidden {
		t.Fatalf("別テナント: %d %s", w.Code, w.Body.String())
	}
}

//spec:covers REQ-OAUTH2-062, REQ-OAUTH2-063: 超過で止めた要求の DPoP 証明は次の窓で一度だけ使える
func TestResourceAccessRateLimitDoesNotConsumeDPoPProof(t *testing.T) {
	t.Parallel()
	limiter := newResourceAccessLimiter(1)
	f := newResourceAccessFixture(t, limiter)
	f.requireDPoP(t)
	key, jwk, _ := tpDPoPKey(t)
	now := time.Now().UTC()
	token := f.resourceToken(t, resourceAccessURI, func(r *http.Request) {
		r.Header.Set("DPoP", tpDPoPProof(t, key, jwk, tpDPoPProofInput{
			htm: http.MethodPost,
			htu: stackIssuer + "/realms/default/token", jti: "rate-limit-issue", iat: now,
		}))
	})
	if w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm("invalid")); w.Code != http.StatusOK {
		t.Fatalf("予算の消費: %d", w.Code)
	}
	form := evalForm(token)
	sum := sha256.Sum256([]byte(token))
	htu := resourceAccessURI + "documents/d1"
	form.Set("dpop_proof", tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: htu, jti: "rate-limited-proof", ath: base64.RawURLEncoding.EncodeToString(sum[:]), iat: now}))
	form.Set("htm", http.MethodPost)
	form.Set("htu", htu)
	before := len(f.Events.All())
	if w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form); w.Code != http.StatusTooManyRequests {
		t.Fatalf("超過: %d", w.Code)
	}
	if len(f.Events.All()) != before {
		t.Fatal("超過した評価がイベントを発行した")
	}
	limiter.now = limiter.now.Add(time.Minute)
	if w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form); w.Code != http.StatusOK {
		t.Fatalf("未消費の証明: %d %v", w.Code, body)
	} else {
		requireReason(t, body, oauthdomain.ReasonApprovalRequired)
	}
	limiter.now = limiter.now.Add(time.Minute)
	_, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form)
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
			f := newResourceAccessFixture(t, limiter)
			token := f.resourceToken(t, resourceAccessURI)
			before := len(f.Events.All())
			w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(token))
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
			if len(f.Events.All()) != before {
				t.Fatal("流量制限の障害時に承認のイベントが発行された")
			}
		})
	}
}

func evalForm(token string) url.Values {
	return approvedForm(token, "operation")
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
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	token, _, err := f.Signer.SignAccessToken(f.RealmContext(t, stackOtherRealm), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: resourceAccessClientID}, Sub: resourceAccessClientID,
		Scopes: []string{"tools:read"}, Audiences: []string{resourceAccessURI}, AgentID: resourceAccessAgentID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(token))
	requireReason(t, body, oauthdomain.ReasonTokenRejected)
}

//spec:covers REQ-OAUTH2-062: 応答の再利用の禁止、許可の内容、申告した主体を使わないこと
//verify:operation ApproveResourceAccess: 許可と不許可の本文、no-store、拒否の状態コード
func TestEvaluateResourceAccessContract(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	token, _, err := f.Signer.SignAccessToken(f.RealmContext(t, "default"), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: resourceAccessClientID}, Sub: resourceAccessClientID,
		Audiences: []string{resourceAccessURI}, AgentID: resourceAccessAgentID,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 必要なスコープを持たないトークンが別の主体を名乗っても、判定は変わらない。
	claimed := evalForm(token)
	claimed.Set("subject", "agent:A1")
	claimed.Set("actor", "agent:A1")
	recorder, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, claimed)
	if recorder.Code != http.StatusOK || body["decision"] != false {
		t.Fatalf("申告した主体: status=%d body=%v", recorder.Code, body)
	}
	if body["scope"] != nil {
		t.Fatalf("不許可でクレームを返した: %v", body)
	}

	permitted := f.approvedToken(t)
	recorder, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(permitted))
	if recorder.Code != http.StatusOK || body["decision"] != true || body["approved_operation"] == nil {
		t.Fatalf("許可: status=%d body=%v", recorder.Code, body)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control=%q", got)
	}

	if recorder, _ := f.evaluate(t, evaluatorClientID, "wrong", evalForm(permitted)); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("認証の失敗: status=%d", recorder.Code)
	}
	if recorder, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, url.Values{"token": {permitted}}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("欠落: status=%d", recorder.Code)
	}
	unknownRule := evalForm(permitted)
	unknownRule.Set("relation", "owner")
	if w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, unknownRule); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid operation: %d", w.Code)
	}
}

func TestRemovedResourceEvaluationRoutesAreNotExposed(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	token := f.approvedToken(t)
	for _, path := range []string{"/resource-access/evaluate", "/resource-access/tools"} {
		w, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, approvedForm(token, "unused"), func(r *http.Request) {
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
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	f.saveResource(t, "mcp-other", otherResourceURI, nil)
	other := f.resourceToken(t, otherResourceURI)
	_, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(other))
	requireReason(t, body, oauthdomain.ReasonTokenRejected)

	token := f.resourceToken(t, resourceAccessURI)
	f.addSecretClient(t, tenancydomain.DefaultTenantID, "rs-unbound", "unbound-secret")
	if recorder, _ := f.evaluate(t, "rs-unbound", "unbound-secret", evalForm(token)); recorder.Code != http.StatusForbidden {
		t.Fatalf("未束縛: status=%d", recorder.Code)
	}

	f.changeResource(t, func(server *oauthdomain.McpResourceServer) { server.State = oauthdomain.McpResourceServerDisabled })
	if recorder, _ := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(token)); recorder.Code != http.StatusForbidden {
		t.Fatalf("Disabled: status=%d", recorder.Code)
	}
}

// DPoP に束縛したトークンは、証明なし、別の鍵、再利用、resource の外の htu で不許可になる。
//
//spec:covers REQ-OAUTH2-063: 証明の欠落、鍵の不一致、再利用、htu の範囲、正しい証明の許可
func TestEvaluateRequiresSenderProof(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	f.requireDPoP(t)
	key, jwk, _ := tpDPoPKey(t)
	otherKey, otherJWK, _ := tpDPoPKey(t)
	now := time.Now().UTC()
	endpoint := stackIssuer + "/realms/default/token"
	token := f.resourceToken(t, resourceAccessURI, func(request *http.Request) {
		request.Header.Set("DPoP", tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: endpoint, jti: "issue", iat: now}))
	})
	sum := sha256.Sum256([]byte(token))
	ath := base64.RawURLEncoding.EncodeToString(sum[:])
	htu := resourceAccessURI + "documents/d1"
	withProof := func(proof, target string) url.Values {
		form := evalForm(token)
		form.Set("dpop_proof", proof)
		form.Set("htm", http.MethodPost)
		form.Set("htu", target)
		return form
	}

	_, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, evalForm(token))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)

	wrongKey := tpDPoPProof(t, otherKey, otherJWK, tpDPoPProofInput{htm: http.MethodPost, htu: htu, jti: "wrong-key", ath: ath, iat: now})
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, withProof(wrongKey, htu))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)

	outside := "https://evil.example/documents/d1"
	outsideProof := tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: outside, jti: "outside", ath: ath, iat: now})
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, withProof(outsideProof, outside))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)

	proof := tpDPoPProof(t, key, jwk, tpDPoPProofInput{htm: http.MethodPost, htu: htu, jti: "good", ath: ath, iat: now})
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, withProof(proof, htu))
	requireReason(t, body, oauthdomain.ReasonApprovalRequired)
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, withProof(proof, htu))
	requireReason(t, body, oauthdomain.ReasonSenderProofInvalid)
}

func (l *resourceAccessClock) AllowWithin(ctx context.Context, policy, key string, _ rlports.RateLimitPolicyConfig, now time.Time) (rlports.RateLimitResult, error) {
	return l.Allow(ctx, policy, key, now)
}

// routeLimitsOpen は経路ごとの予算を通し、規則の上限だけを実物のカウンターで数える。
type routeLimitsOpen struct{ *ratememory.RateLimiter }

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
	t.Parallel()
	f := newResourceAccessFixture(t, routeLimitsOpen{ratememory.NewRateLimiter(nil)})
	token := f.resourceToken(t, resourceAccessURI)
	form := approvedForm(token, "key")
	form.Set("gateway_rule", `{"version":"`+strings.Repeat("a", 64)+`","outcome":"allow","limits":[{"max_requests":1,"window_seconds":60}]}`)
	response, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form)
	if response.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
		t.Fatalf("status=%d body=%v", response.Code, body)
	}
}

// 計数を読めば失敗するカウンターでも許可が続くので、評価の入口は上限の回数を読み書きしない。
//
//spec:covers REQ-OAUTH2-062: 評価の入口で評価するとき、上限の回数を読み書きしないこと
func TestEvaluateNeverCountsGatewayLimits(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, failingLimitCounter{})
	token := f.approvedToken(t)
	for i := range 3 {
		if _, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, approvedForm(token, "key")); body["decision"] != true {
			t.Fatalf("%d 回目: %v", i+1, body)
		}
	}
}

//spec:covers REQ-OAUTH2-062: Gateway の拒否と評価不能を記録し、申告の不正な形は 400 で拒否する。
func TestApprovalEndpointRejectsGatewayRuleResults(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	token := f.resourceToken(t, resourceAccessURI)
	for name, raw := range map[string]string{
		"valid rule": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"allow"}`,
		"null":       `null`, "malformed": `{`, "unknown field": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"deny","extra":true}`,
		"invalid version": `{"version":"bad","outcome":"deny"}`,
		"invalid outcome": `{"version":"` + strings.Repeat("a", 64) + `","outcome":"maybe"}`,
		"oversized":       `{"version":"` + strings.Repeat("a", 4096) + `","outcome":"deny"}`,
	} {
		t.Run(name, func(t *testing.T) {
			form := approvedForm(token, "key")
			form.Set("gateway_rule", raw)
			response, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form)
			if response.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
				t.Fatalf("status=%d body=%v", response.Code, body)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-062, REQ-OAUTH2-093: PEP の資格情報と他人の承認 ID で他人の承認を起票または消費できない。
func TestApprovalEndpointBindsRequestsToThePresentedSubject(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	ctx := f.RealmContext(t, "default")
	userToken := f.userToken(t, stackUserID)
	otherToken := f.userToken(t, stackAdminUserID)
	form := approvedForm(userToken, "start")
	form.Set("approval_start", "true")
	form.Set("subject", stackAdminUserID)
	w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form)
	if w.Code != http.StatusOK {
		t.Fatalf("start: %d %v", w.Code, body)
	}
	requireReason(t, body, oauthdomain.ReasonApprovalPending)
	started := body["approval_request"].(map[string]any)
	id := started["id"].(string)
	stored, err := f.approvals.FindByID(ctx, id)
	if err != nil || stored == nil || stored.UserID != stackUserID {
		t.Fatalf("approval belongs to the claimed subject: %v %v", stored, err)
	}
	if status, body := f.sessionJSON(t, stackUserID, http.MethodPost, "/api/account/v1/approval-requests/"+id+"/decision", map[string]any{"decision": "approve"}); status != http.StatusNoContent {
		t.Fatalf("approval: %d %v", status, body)
	}
	wrong := approvedForm(otherToken, "other-use")
	wrong.Set("approval_request_id", id)
	wrong.Set("subject", stackUserID)
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, wrong)
	requireReason(t, body, oauthdomain.ReasonApprovalExpired)
	wrong.Set("approval_start", "true")
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, wrong)
	requireReason(t, body, oauthdomain.ReasonApprovalPending)
	otherID := body["approval_request"].(map[string]any)["id"].(string)
	other, err := f.approvals.FindByID(ctx, otherID)
	if err != nil || other == nil || other.UserID != stackAdminUserID || otherID == id {
		t.Fatalf("wrong subject start: %v %v", other, err)
	}
	use := approvedForm(userToken, "use")
	use.Set("approval_request_id", id)
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, use)
	if body["decision"] != true || body["approved_operation"].(map[string]any)["replayed"] != false {
		t.Fatalf("the rightful subject could not consume the approval: %v", body)
	}
	use.Set("operation_key", "repeat")
	_, body = f.evaluate(t, evaluatorClientID, evaluatorClientSecret, use)
	requireReason(t, body, oauthdomain.ReasonApprovalAlreadyUsed)
}

//spec:covers REQ-OAUTH2-093: approval_start の真偽値以外と UUID でない approval_request_id を 400 の invalid_request で拒否すること
func TestEvaluationRejectsMalformedApprovalInputs(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	token := f.userToken(t, stackUserID)
	for name, change := range map[string]func(url.Values){
		"approval_start yes":       func(form url.Values) { form.Set("approval_start", "yes") },
		"approval_start upper":     func(form url.Values) { form.Set("approval_start", "TRUE") },
		"approval_request_id text": func(form url.Values) { form.Set("approval_request_id", "approval-1") },
		"approval_request_id upper": func(form url.Values) {
			form.Set("approval_request_id", "0B6F2C8E-6A59-4F1E-9A0F-3F1D6C2B7A10")
		},
	} {
		form := approvedForm(token, "k")
		change(form)
		w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form)
		if w.Code != http.StatusBadRequest || body["error"] != "invalid_request" {
			t.Errorf("%s: status=%d body=%v", name, w.Code, body)
		}
	}
	form := approvedForm(token, "k")
	form.Set("approval_start", "false")
	form.Set("approval_request_id", "0b6f2c8e-6a59-4f1e-9a0f-3f1d6c2b7a10")
	if w, body := f.evaluate(t, evaluatorClientID, evaluatorClientSecret, form); w.Code != http.StatusOK || body["decision"] != false {
		t.Fatalf("well-formed inputs: status=%d body=%v", w.Code, body)
	}
}

//spec:covers RFC8693-SUBJECT-TOKEN: イントロスペクションの失効判定を通らない subject_token
func TestTokenExchangeRejectsRevokedSubjectToken(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, newResourceAccessLimiter(100_000))
	f.addAgent(t, resourceAccessPeerAgent, resourceAccessPeer)
	subject := f.resourceToken(t, resourceAccessURI)
	exchange := func() (int, map[string]any) {
		return f.post(t, "token", resourceAccessPeer, url.Values{
			"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token": {subject},
			"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "resource": {resourceAccessURI}, "scope": {"tools:read"},
		})
	}
	if status, body := exchange(); status != http.StatusOK {
		t.Fatalf("失効の前の対照: status=%d body=%v", status, body)
	}
	if status, body := f.post(t, "revoke", resourceAccessClientID, url.Values{"token": {subject}, "token_type_hint": {"access_token"}}); status != http.StatusOK {
		t.Fatalf("revoke status=%d body=%v", status, body)
	}
	if status, body := f.post(t, "introspect", resourceAccessPeer, url.Values{"token": {subject}}); status != http.StatusOK || body["active"] != false {
		t.Fatalf("失効させたトークン: status=%d body=%v", status, body)
	}
	if status, body := exchange(); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("status=%d body=%v、want 400 invalid_grant", status, body)
	}
}
