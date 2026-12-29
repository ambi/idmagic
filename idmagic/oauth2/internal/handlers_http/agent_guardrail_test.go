package handlers_http_test

// ガードレールを管理 API で保存し、正式な /token を通して発行の結果を確かめる。

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	ratelimitpostgres "github.com/ambi/idmagic/idmagic/shared/ratelimit/db_postgres"
)

var guardrailPolicyPath = "/api/admin/v1/agents/" + resourceAccessAgentID + "/guardrail-policy"

// guardrailFixture は、管理者の API アクセストークンでガードレールを保存し、Agent のトークンを発行する。
type guardrailFixture struct {
	*resourceAccessFixture
	adminToken string
}

func newGuardrailFixture(t *testing.T) *guardrailFixture {
	t.Helper()
	f := &guardrailFixture{resourceAccessFixture: newResourceAccessFixture(t, routeLimitsOpen{&ratelimitpostgres.RateLimiter{Pool: rows.DB(t)}}, withApiTokens())}
	f.adminToken = f.IssueApiToken(t, apitokendomain.ScopeAgentsWrite, apitokendomain.ScopeAgentsRead)
	return f
}

func (f *guardrailFixture) admin(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var raw bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&raw).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, stackIssuer+"/realms/default"+path, &raw)
	request.Header.Set("Authorization", "Bearer "+f.adminToken)
	request.Header.Set("Content-Type", "application/json")
	recorder, decoded := f.serve(request)
	return recorder.Code, decoded
}

//spec:covers REQ-OAUTH2-073, REQ-OAUTH2-074: 保存したポリシーが正式な /token の発行を止める
func TestAgentGuardrailLimitsIssuanceThroughToken(t *testing.T) {
	f := newGuardrailFixture(t)
	clientID := resourceAccessClientID
	if status, body := f.admin(t, http.MethodPut, guardrailPolicyPath, map[string]any{
		"expected_version":      "",
		"issuance_rate":         map[string]any{"max_issuances": 1, "window_seconds": 3600},
		"max_token_ttl_seconds": 60,
	}); status != http.StatusOK {
		t.Fatalf("save status=%d body=%v", status, body)
	}
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"tools:read"}}
	status, body := f.post(t, "token", clientID, form)
	if status != http.StatusOK || body["expires_in"] != float64(60) {
		t.Fatalf("first status=%d body=%v", status, body)
	}
	status, body = f.post(t, "token", clientID, form)
	if status != http.StatusBadRequest || body["error"] != "access_denied" || body["access_token"] != nil {
		t.Fatalf("second status=%d body=%v", status, body)
	}
}

//spec:covers REQ-OAUTH2-077, EX-OAUTH2-077-01, EX-OAUTH2-077-02: 古いバージョンと別のテナントの Agent の保存を拒否する
//verify:operation GetAdminAgentGuardrailPolicy: 二層の取得と 404
//verify:operation PutAdminAgentGuardrailPolicy: 保存の応答とバージョン、400、404、409
//verify:operation DeleteAdminAgentGuardrailPolicy: 削除の 204 と取得への反映
func TestAdminAgentGuardrailPolicy(t *testing.T) {
	f := newGuardrailFixture(t)
	status, saved := f.admin(t, http.MethodPut, guardrailPolicyPath, map[string]any{"expected_version": "", "require_approval": true})
	if status != http.StatusOK || saved["version"] == "" {
		t.Fatalf("create status=%d body=%v", status, saved)
	}
	if status, body := f.admin(t, http.MethodPut, guardrailPolicyPath, map[string]any{"expected_version": "", "require_approval": false}); status != http.StatusConflict {
		t.Fatalf("stale status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodPut, guardrailPolicyPath, map[string]any{"expected_version": saved["version"], "max_token_ttl_seconds": 0}); status != http.StatusBadRequest {
		t.Fatalf("invalid status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodPut, guardrailPolicyPath, map[string]any{"expected_version": saved["version"]}); status != http.StatusOK {
		t.Fatalf("update status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodGet, guardrailPolicyPath, nil); status != http.StatusOK || body["agent"] == nil || body["tenant_default"] != nil {
		t.Fatalf("get status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodDelete, guardrailPolicyPath, nil); status != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodGet, guardrailPolicyPath, nil); status != http.StatusOK || body["agent"] != nil {
		t.Fatalf("get after delete status=%d body=%v", status, body)
	}
	f.saveAgent(t, stackOtherTenantID, pgstore.ID("other-agent"))
	if status, body := f.admin(t, http.MethodPut, "/api/admin/v1/agents/"+pgstore.ID("other-agent")+"/guardrail-policy", map[string]any{"expected_version": ""}); status != http.StatusNotFound {
		t.Fatalf("other tenant status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodGet, "/api/admin/v1/agents/"+pgstore.ID("other-agent")+"/guardrail-policy", nil); status != http.StatusNotFound {
		t.Fatalf("other tenant get status=%d body=%v", status, body)
	}
}

//spec:covers REQ-OAUTH2-077: agents:read では保存できず、テナントのデフォルトを保存と削除で切り替えられる
//verify:operation GetAdminAgentGuardrailDefault: 既定の取得
//verify:operation PutAdminAgentGuardrailDefault: 既定の保存と 403
//verify:operation DeleteAdminAgentGuardrailDefault: 既定の削除の 204
func TestAdminAgentGuardrailScopesAndTenantDefault(t *testing.T) {
	f := newGuardrailFixture(t)
	admin := f.adminToken
	f.adminToken = f.IssueApiToken(t, apitokendomain.ScopeAgentsRead)
	if status, body := f.admin(t, http.MethodPut, guardrailPolicyPath, map[string]any{"expected_version": ""}); status != http.StatusForbidden {
		t.Fatalf("read-only scope status=%d body=%v", status, body)
	}
	f.adminToken = admin
	if status, body := f.admin(t, http.MethodPut, "/api/admin/v1/agent-guardrail-default", map[string]any{"expected_version": "", "max_token_ttl_seconds": 30}); status != http.StatusOK {
		t.Fatalf("put default status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodGet, "/api/admin/v1/agent-guardrail-default", nil); status != http.StatusOK || body["tenant_default"] == nil {
		t.Fatalf("get default status=%d body=%v", status, body)
	}
	status, body := f.post(t, "token", resourceAccessClientID, url.Values{"grant_type": {"client_credentials"}, "scope": {"tools:read"}})
	if status != http.StatusOK || body["expires_in"] != float64(30) {
		t.Fatalf("tenant default status=%d body=%v", status, body)
	}
	if status, body := f.admin(t, http.MethodDelete, "/api/admin/v1/agent-guardrail-default", nil); status != http.StatusNoContent {
		t.Fatalf("delete default status=%d body=%v", status, body)
	}
	status, body = f.post(t, "token", resourceAccessClientID, url.Values{"grant_type": {"client_credentials"}, "scope": {"tools:read"}})
	if status != http.StatusOK || body["expires_in"] == float64(30) {
		t.Fatalf("after delete status=%d body=%v", status, body)
	}
}
