package rules

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var evaluatedAt = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

func mustSet(t *testing.T, tools map[string]ToolRule) *Set {
	t.Helper()
	set, err := New(tools)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return set
}

//spec:covers REQ-MCPGATEWAY-017: 拒否を優先し、承認要求、評価不能、許可を表のとおりに分ける
func TestEvaluateFollowsTheOutcomeTable(t *testing.T) {
	set := mustSet(t, map[string]ToolRule{
		"send_payment": {
			DenyWhen:            "arguments.amount > 100000.0",
			RequireApprovalWhen: "arguments.amount > 10000.0",
			Limits:              []Limit{{By: []LimitUnit{LimitByUser}, MaxRequests: 10, WindowSeconds: 3600}},
		},
		"delete_repository": {RequireApproval: true},
		"after_hours":       {DenyWhen: `now > timestamp("2026-12-17T08:00:00Z") && tool == "after_hours"`},
	})
	cases := []struct {
		name      string
		tool      string
		arguments string
		want      Outcome
	}{
		{"below both thresholds", "send_payment", `{"amount":50}`, Allow},
		{"approval threshold", "send_payment", `{"amount":50000}`, RequireApproval},
		{"deny wins over approval", "send_payment", `{"amount":200000}`, Deny},
		{"missing argument is indeterminate", "send_payment", `{}`, Indeterminate},
		{"wrong type is indeterminate", "send_payment", `{"amount":"many"}`, Indeterminate},
		{"always approval", "delete_repository", `{}`, RequireApproval},
		{"reads tool and now", "after_hours", ``, Deny},
		{"tool without rule", "read_document", `{"x":1}`, Allow},
		{"number a float64 would round", "send_payment", `{"amount":12345678901234567}`, Indeterminate},
		{"not an object", "send_payment", `[1]`, Indeterminate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := set.Evaluate(tc.tool, tc.arguments, evaluatedAt)
			if got.Outcome != tc.want {
				t.Fatalf("outcome = %q, want %q", got.Outcome, tc.want)
			}
			if got.Version != set.Version() {
				t.Fatalf("result version = %q, want the set version %q", got.Version, set.Version())
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-017: 規則のないツールと上限だけの規則は許可し、結果に上限を添えない
func TestEvaluateLeavesLimitsOutOfTheResult(t *testing.T) {
	limit := Limit{By: []LimitUnit{LimitByUser}, MaxRequests: 10, WindowSeconds: 3600}
	set := mustSet(t, map[string]ToolRule{"send_payment": {Limits: []Limit{limit}}})
	got := set.Evaluate("send_payment", `{}`, evaluatedAt)
	if raw, err := json.Marshal(got); got.Outcome != Allow || err != nil || strings.Contains(string(raw), "limits") {
		t.Fatalf("send_payment = %s", raw)
	}
	if got := set.Evaluate("read_document", `{}`, evaluatedAt); got.Outcome != Allow {
		t.Fatalf("read_document = %+v", got)
	}
	var empty *Set
	if got := empty.Evaluate("read_document", `{}`, evaluatedAt); got.Outcome != Allow || got.Version != Empty().Version() {
		t.Fatalf("nil set = %+v", got)
	}
}

//spec:covers REQ-MCPGATEWAY-017: 費用の上限を超える式は評価不能になり、許可へ倒れない
func TestEvaluateStopsCostlyExpressions(t *testing.T) {
	set := mustSet(t, map[string]ToolRule{"scan": {DenyWhen: "arguments.items.all(x, x.matches('^(a+)+$'))"}})
	items := make([]string, 2000)
	for i := range items {
		items[i] = `"aaaaaaaaaaaaaaaaaaaaaaaa"`
	}
	got := set.Evaluate("scan", `{"items":[`+strings.Join(items, ",")+`]}`, evaluatedAt)
	if got.Outcome != Indeterminate {
		t.Fatalf("outcome = %q, want indeterminate", got.Outcome)
	}
}

//spec:covers REQ-MCPGATEWAY-016: 検証を通らない規則を受け付けない
func TestNewRejectsInvalidRules(t *testing.T) {
	limit := func(by ...LimitUnit) Limit { return Limit{By: by, MaxRequests: 1, WindowSeconds: 60} }
	cases := map[string]map[string]ToolRule{
		"empty tool name":         {"": {RequireApproval: true}},
		"long tool name":          {strings.Repeat("t", 129): {RequireApproval: true}},
		"rule with nothing":       {"t": {}},
		"does not compile":        {"t": {DenyWhen: "arguments.amount >"}},
		"not boolean":             {"t": {DenyWhen: "arguments.amount"}},
		"reads token":             {"t": {DenyWhen: `token.principal_type == "agent"`}},
		"nested comprehension":    {"t": {DenyWhen: "arguments.a.all(x, arguments.b.all(y, x == y))"}},
		"too long":                {"t": {DenyWhen: "true || " + strings.Repeat("true || ", 128) + "true"}},
		"approval twice":          {"t": {RequireApproval: true, RequireApprovalWhen: "true"}},
		"nine limits":             {"t": {Limits: []Limit{limit(), {MaxRequests: 1, WindowSeconds: 2}, {MaxRequests: 1, WindowSeconds: 3}, {MaxRequests: 1, WindowSeconds: 4}, {MaxRequests: 1, WindowSeconds: 5}, {MaxRequests: 1, WindowSeconds: 6}, {MaxRequests: 1, WindowSeconds: 7}, {MaxRequests: 1, WindowSeconds: 8}, {MaxRequests: 1, WindowSeconds: 9}}}},
		"resource unit":           {"t": {Limits: []Limit{limit("resource")}}},
		"repeated unit":           {"t": {Limits: []Limit{limit(LimitByUser, LimitByUser)}}},
		"zero max":                {"t": {Limits: []Limit{{MaxRequests: 0, WindowSeconds: 60}}}},
		"too many max":            {"t": {Limits: []Limit{{MaxRequests: 1_000_000_001, WindowSeconds: 60}}}},
		"zero window":             {"t": {Limits: []Limit{{MaxRequests: 1, WindowSeconds: 0}}}},
		"window over thirty days": {"t": {Limits: []Limit{{MaxRequests: 1, WindowSeconds: 2_592_001}}}},
		"same units and window":   {"t": {Limits: []Limit{limit(LimitByUser, LimitByAgent), limit(LimitByAgent, LimitByUser)}}},
	}
	for name, tools := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(tools); err == nil {
				t.Fatal("New accepted an invalid rule")
			} else if name != "empty tool name" && !strings.Contains(err.Error(), "t") {
				t.Fatalf("error %q does not name the tool", err)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-016: 版は書き方によらず内容から決まり、内容が変われば変わる
func TestVersionDependsOnlyOnTheMeaning(t *testing.T) {
	a := mustSet(t, map[string]ToolRule{
		"pay":    {DenyWhen: "arguments.amount > 1.0", Limits: []Limit{{By: []LimitUnit{LimitByUser, LimitByAgent}, MaxRequests: 1, WindowSeconds: 60}}},
		"delete": {RequireApproval: true, Limits: []Limit{}},
	})
	b := mustSet(t, map[string]ToolRule{
		"delete": {RequireApproval: true},
		"pay":    {DenyWhen: "arguments.amount > 1.0", Limits: []Limit{{By: []LimitUnit{LimitByAgent, LimitByUser}, MaxRequests: 1, WindowSeconds: 60}}},
	})
	if a.Version() != b.Version() {
		t.Fatalf("equal rules have versions %s and %s", a.Version(), b.Version())
	}
	if len(a.Version()) != 64 || strings.Trim(a.Version(), "0123456789abcdef") != "" {
		t.Fatalf("version %q is not 64 lowercase hex digits", a.Version())
	}
	c := mustSet(t, map[string]ToolRule{
		"delete": {RequireApproval: true},
		"pay":    {DenyWhen: "arguments.amount > 2.0", Limits: []Limit{{By: []LimitUnit{LimitByAgent, LimitByUser}, MaxRequests: 1, WindowSeconds: 60}}},
	})
	if a.Version() == c.Version() {
		t.Fatal("a changed expression kept the version")
	}
	if Empty().Version() == a.Version() || mustSet(t, nil).Version() != Empty().Version() {
		t.Fatal("the empty set version is not stable")
	}
}

//spec:covers REQ-MCPGATEWAY-016: 上限の検証は評価の入口と共有する
func TestValidateLimitsIsTheSameCheck(t *testing.T) {
	if err := ValidateLimits([]Limit{{By: []LimitUnit{"resource"}, MaxRequests: 1, WindowSeconds: 1}}); err == nil {
		t.Fatal("resource unit accepted")
	}
	if err := ValidateLimits([]Limit{{By: []LimitUnit{LimitByAgent}, MaxRequests: 1, WindowSeconds: 1}}); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-MCPGATEWAY-016: impact だけの規則を受け付け、三値でない impact を拒否し、impact を版に含める。
func TestImpactIsValidatedAndVersioned(t *testing.T) {
	onlyImpact := mustSet(t, map[string]ToolRule{"read_document": {Impact: ImpactNone}})
	if onlyImpact.Impact("read_document") != ImpactNone || onlyImpact.Impact("missing") != "" {
		t.Fatalf("Impact = %q, %q", onlyImpact.Impact("read_document"), onlyImpact.Impact("missing"))
	}
	if _, err := New(map[string]ToolRule{"t": {Impact: "destructive"}}); err == nil {
		t.Fatal("an unknown impact was accepted")
	}
	if _, err := New(map[string]ToolRule{"t": {}}); err == nil {
		t.Fatal("a rule without impact or conditions was accepted")
	}
	changed := mustSet(t, map[string]ToolRule{"read_document": {Impact: ImpactReversible}})
	if onlyImpact.Version() == changed.Version() {
		t.Fatal("the version did not change with the impact")
	}
	var empty *Set
	if empty.Impact("t") != "" {
		t.Fatal("a nil set reported an impact")
	}
}
