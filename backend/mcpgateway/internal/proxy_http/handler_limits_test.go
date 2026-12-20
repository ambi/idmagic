package proxy_http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/mcpgateway/internal/approval_http"
	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// limitedRules は send に利用者ごとの上限を持つ規則である。
func limitedRules(t *testing.T) *rules.Set {
	t.Helper()
	set, err := rules.New(map[string]rules.ToolRule{"send": {
		Impact: rules.ImpactIrreversible,
		Limits: []rules.Limit{{By: []rules.LimitUnit{rules.LimitByUser}, MaxRequests: 2, WindowSeconds: 3600}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func limitedHarness(t *testing.T, change func(*Options)) *harness {
	t.Helper()
	h := newHarness(t, accepted, func(options *Options) {
		options.Rules = limitedRules(t)
		if change != nil {
			change(options)
		}
	})
	h.tokens.principal = mcpgatewaydomain.Principal{Subject: "u1"}
	return h
}

// lastAudit は最後の監査記録である。
func lastAudit(t *testing.T, h *harness) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(h.auditLog()), "\n")
	line := map[string]any{}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &line); err != nil {
		t.Fatal(err)
	}
	return line
}

//spec:covers REQ-MCPGATEWAY-021: 評価が許可した呼び出しを上限まで転送し、超えた呼び出しを 403 で拒否して上限を応答に含めないこと
func TestLimitStopsCallsTheEvaluationPermitted(t *testing.T) {
	h := limitedHarness(t, nil)
	for i := range 2 {
		if response, body := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusOK || h.calls.Load() != int32(i+1) {
			t.Fatalf("%d 回目: status=%d body=%v upstream=%d", i+1, response.StatusCode, body, h.calls.Load())
		}
	}
	response, body := do(t, toolRequest(t, h.gateway.URL, "send"))
	if response.StatusCode != http.StatusForbidden || errorCode(body) != codeForbidden || h.calls.Load() != 2 {
		t.Fatalf("三回目: status=%d body=%v upstream=%d", response.StatusCode, body, h.calls.Load())
	}
	if raw, err := json.Marshal(body); err != nil || strings.Contains(string(raw), "3600") || response.Header.Get("Retry-After") != "" {
		t.Fatalf("応答が上限を語る: %s %v", raw, response.Header)
	}
	line := lastAudit(t, h)
	if line["outcome"] != outcomeDenied || line["reasons"].([]any)[0] != "limit_exceeded" ||
		line["exceeded_limit_window_seconds"] != float64(3600) || line["exceeded_limit_by"].([]any)[0] != "user" {
		t.Fatalf("監査: %v", line)
	}
	if strings.Contains(h.auditLog(), `"u1"`) {
		t.Fatal("監査に単位の値がある")
	}
	// 別の利用者は別の回数を持つ。
	h.tokens.principal = mcpgatewaydomain.Principal{Subject: "u2"}
	if response, _ := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusOK || h.calls.Load() != 3 {
		t.Fatalf("別の利用者: status=%d upstream=%d", response.StatusCode, h.calls.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-021: 評価が不許可にした呼び出しと評価できなかった呼び出しは数えないこと
func TestLimitIgnoresCallsTheEvaluationRefused(t *testing.T) {
	h := limitedHarness(t, requireLimitedApproval(t))
	permitted := h.evaluator.result
	h.evaluator.result = approval_http.Result{Available: true, Reasons: []string{"no_relation"}}
	for range 3 {
		if response, _ := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusForbidden {
			t.Fatalf("不許可: status=%d", response.StatusCode)
		}
	}
	h.evaluator.result = approval_http.Result{}
	if response, _ := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("評価不能: status=%d", response.StatusCode)
	}
	h.evaluator.result = permitted
	for i := range 2 {
		if response, _ := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusOK {
			t.Fatalf("許可の %d 回目が予算を失っていた: status=%d", i+1, response.StatusCode)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-021, REQ-MCPGATEWAY-020: 評価を呼ばない構成でも、手元の判定が許可した呼び出しを数えること
func TestLimitAppliesWithoutEvaluation(t *testing.T) {
	h := limitedHarness(t, func(options *Options) { options.Approver = nil })
	for range 2 {
		do(t, toolRequest(t, h.gateway.URL, "send"))
	}
	if response, _ := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusForbidden || h.calls.Load() != 2 {
		t.Fatalf("三回目: status=%d upstream=%d", response.StatusCode, h.calls.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-021, REQ-MCPGATEWAY-007: Envoy の判定の入口は超えた呼び出しを許可の 200 にしないこと
func TestLimitIsEnforcedBehindEnvoy(t *testing.T) {
	h := limitedHarness(t, envoyMode)
	for range 2 {
		if response, _ := do(t, envoyCheck(t, h.gateway.URL, "send")); response.StatusCode != http.StatusOK {
			t.Fatalf("許可: status=%d", response.StatusCode)
		}
	}
	if response, body := do(t, envoyCheck(t, h.gateway.URL, "send")); response.StatusCode != http.StatusForbidden || errorCode(body) != codeForbidden {
		t.Fatalf("三回目: status=%d body=%v", response.StatusCode, body)
	}
}

//spec:covers REQ-MCPGATEWAY-021: 承認の使用が許可された呼び出しでも、超えれば上流へ送らず、承認を監査に残すこと
func TestLimitRefusesApprovedCallsOverTheLimit(t *testing.T) {
	h := limitedHarness(t, requireLimitedApproval(t))
	h.evaluator.result = approval_http.Result{Available: true, Permitted: true, ApprovedOperation: &approval_http.ApprovedOperationUse{
		ApprovalRequestID: "approval-1", OperationDigest: strings.Repeat("d", 64),
	}}
	for range 2 {
		do(t, toolRequest(t, h.gateway.URL, "send"))
	}
	if response, _ := do(t, toolRequest(t, h.gateway.URL, "send")); response.StatusCode != http.StatusForbidden || h.calls.Load() != 2 {
		t.Fatalf("三回目: status=%d upstream=%d", response.StatusCode, h.calls.Load())
	}
	if line := lastAudit(t, h); line["approval_request_id"] != "approval-1" || line["outcome"] != outcomeDenied {
		t.Fatalf("監査: %v", line)
	}
}

func requireLimitedApproval(t *testing.T) func(*Options) {
	t.Helper()
	return func(options *Options) {
		toolRules := options.Rules.Tools()
		rule := toolRules["send"]
		rule.RequireApproval = true
		toolRules["send"] = rule
		set, err := rules.New(toolRules)
		if err != nil {
			t.Fatal(err)
		}
		options.Rules = set
	}
}

func TestNewHandlerRequiresALimitCounter(t *testing.T) {
	if _, err := NewHandler(Options{Tokens: &stubVerifier{}}); err == nil {
		t.Fatal("Limits のない構成を受け入れた")
	}
}
