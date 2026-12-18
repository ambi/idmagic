package rules

import (
	"testing"
	"time"
)

//spec:covers REQ-OAUTH2-123: 保存した規則の変更が次の評価から効くこと
func TestCacheFollowsTheRuleContent(t *testing.T) {
	var cache Cache
	deny := map[string]ToolRule{"pay": {DenyWhen: "arguments.amount > 10"}}
	first, err := cache.Get(deny)
	if err != nil {
		t.Fatal(err)
	}
	again, err := cache.Get(map[string]ToolRule{"pay": {DenyWhen: "arguments.amount > 10"}})
	if err != nil || again != first {
		t.Fatalf("同じ内容で作り直した: %v", err)
	}
	changed, err := cache.Get(map[string]ToolRule{"pay": {DenyWhen: "arguments.amount > 100"}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(0, 0)
	if got := changed.Evaluate("pay", `{"amount":50}`, now).Outcome; got != Allow {
		t.Fatalf("変更後の規則を使わない: %s", got)
	}
	if got := first.Evaluate("pay", `{"amount":50}`, now).Outcome; got != Deny {
		t.Fatalf("変更前の規則: %s", got)
	}
	if _, err := cache.Get(map[string]ToolRule{"pay": {DenyWhen: "arguments."}}); err == nil {
		t.Fatal("不正な規則を受け付けた")
	}
}
