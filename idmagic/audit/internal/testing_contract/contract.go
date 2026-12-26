// Package testing_contract defines the shared audit-event persistence contract.
package testing_contract

import (
	"context"
	"testing"
	"time"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type Fixture struct {
	Repository auditports.AuditEventRepository
	TenantA    string
	TenantB    string
	Now        time.Time
}

type NewFixture func(t *testing.T) Fixture

func newID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	first := &auditports.AuditEventRecord{ID: newID(t), TenantID: f.TenantA, Type: "user.created", OccurredAt: f.Now, Payload: map[string]any{"user": "alice"}}
	second := &auditports.AuditEventRecord{
		ID: newID(t), TenantID: f.TenantA, Type: "user.disabled", OccurredAt: f.Now.Add(time.Minute),
		Payload: map[string]any{"user": "alice"}, SearchAttributes: map[string][]string{"outcome": {"alice-blocked"}},
	}
	other := &auditports.AuditEventRecord{
		ID: newID(t), TenantID: f.TenantB, Type: "user.created", OccurredAt: f.Now.Add(2 * time.Minute),
		SearchAttributes: map[string][]string{"outcome": {"alice-created"}},
	}
	for _, event := range []*auditports.AuditEventRecord{first, second, other} {
		if err := f.Repository.Append(ctx, event); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	got, err := f.Repository.FindByID(ctx, first.ID)
	if err != nil || got == nil || got.Type != first.Type {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	list, err := f.Repository.List(ctx, auditports.AuditEventQuery{TenantID: f.TenantA, Limit: 10})
	if err != nil || len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("tenant list = (%+v, %v), want newest first and isolated", list, err)
	}
	count, err := f.Repository.Count(ctx, auditports.AuditEventQuery{TenantID: f.TenantA})
	if err != nil || count != 2 {
		t.Fatalf("tenant count = (%d, %v), want 2", count, err)
	}
	if err := f.Repository.Append(ctx, first); err != nil {
		t.Fatalf("duplicate Append: %v", err)
	}
	count, err = f.Repository.Count(ctx, auditports.AuditEventQuery{TenantID: f.TenantA})
	if err != nil || count != 2 {
		t.Fatalf("duplicate append changed count = (%d, %v)", count, err)
	}
	checkFreeText(t, f, second.ID)
	runLatestByAttribute(ctx, t, f)
	runDeleteOlderThan(ctx, t, f)
}

//spec:covers REQ-AUDIT-001, REQ-AUDIT-004: q はテナント内の検索属性の部分一致で行を選び、同じ条件で総件数を数える。
func checkFreeText(t *testing.T, f Fixture, wantID string) {
	t.Helper()
	ctx := t.Context()
	query := auditports.AuditEventQuery{TenantID: f.TenantA, Q: "ALICE", Limit: 10}
	events, err := f.Repository.List(ctx, query)
	if err != nil || len(events) != 1 || events[0].ID != wantID {
		t.Fatalf("List with q = (%+v, %v), want only %s", events, err, wantID)
	}
	if count, err := f.Repository.Count(ctx, query); err != nil || count != 1 {
		t.Fatalf("Count with q = (%d, %v), want 1", count, err)
	}
}

type eventPurger interface {
	DeleteOlderThan(ctx context.Context, cutoff auditports.RetentionCutoff) (int64, error)
}

// runDeleteOlderThan は、保持期間の掃引の削除が、種類別の境界を持つ種類をデフォルトの境界で
// 消さず、どちらの境界でも外側だけを全テナントから消すことを確かめる（REQ-AUDIT-013）。
// 種類別の境界をデフォルトより古くし、デフォルトの削除が種類別の種類を除外し損ねる故障を区別する。
// 種別名は実行ごとに変え、同じ DB を使うほかのテストの記録に触れない。
func runDeleteOlderThan(ctx context.Context, t *testing.T, f Fixture) {
	t.Helper()
	purger, ok := f.Repository.(eventPurger)
	if !ok {
		t.Fatalf("%T does not implement DeleteOlderThan", f.Repository)
	}
	day := 24 * time.Hour
	typed, other := "RetentionContractTyped-"+newID(t), "RetentionContractOther-"+newID(t)
	cases := []struct {
		tenantID string
		typ      string
		age      time.Duration
		kept     bool
	}{
		{f.TenantA, typed, 700 * day, true},
		{f.TenantA, typed, 1100 * day, false},
		{f.TenantA, other, 400 * day, true},
		{f.TenantA, other, 600 * day, false},
		{f.TenantB, other, 600 * day, false},
	}
	ids := make([]string, len(cases))
	for i, c := range cases {
		ids[i] = newID(t)
		if err := f.Repository.Append(ctx, &auditports.AuditEventRecord{
			ID: ids[i], TenantID: c.tenantID, Type: c.typ, OccurredAt: f.Now.Add(-c.age),
			Payload: map[string]any{"tenantId": c.tenantID}, SearchAttributes: map[string][]string{"event.type": {c.typ}},
		}); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	if _, err := purger.DeleteOlderThan(ctx, auditports.RetentionCutoff{
		Default: f.Now.Add(-500 * day),
		ByType:  map[string]time.Time{typed: f.Now.Add(-1000 * day)},
	}); err != nil {
		t.Fatalf("DeleteOlderThan: %v", err)
	}
	for i, c := range cases {
		got, err := f.Repository.FindByID(ctx, ids[i])
		if err != nil {
			t.Fatalf("FindByID: %v", err)
		}
		if kept := got != nil; kept != c.kept {
			t.Errorf("%s in %s aged %v: kept=%v, want %v", c.typ, c.tenantID, c.age, kept, c.kept)
		}
	}
}

// runLatestByAttribute は、属性の値ごとの最新の発生時刻が、名指した種別だけから、テナントの中で、
// 発生時刻の最大として決まることを確かめる。追記の順序と発生時刻の順序をわざと逆にする。
func runLatestByAttribute(ctx context.Context, t *testing.T, f Fixture) {
	t.Helper()
	agentA, agentB, agentC := newID(t), newID(t), newID(t)
	record := func(tenantID, eventType, agentID string, offset time.Duration) {
		t.Helper()
		rec := &auditports.AuditEventRecord{
			ID: newID(t), TenantID: tenantID, Type: eventType, OccurredAt: f.Now.Add(offset),
			Payload: map[string]any{"agentId": agentID}, SearchAttributes: map[string][]string{"agent.id": {agentID}, "client.id": {"client-of-" + agentID}},
		}
		if err := f.Repository.Append(ctx, rec); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	record(f.TenantA, "AccessTokenIssued", agentA, 10*time.Minute)
	record(f.TenantA, "AccessTokenIssued", agentA, 5*time.Minute)
	record(f.TenantA, "TokenExchanged", agentA, 20*time.Minute)
	record(f.TenantA, "AgentDisabled", agentA, 30*time.Minute) // 名指していない種別は数えない
	record(f.TenantB, "AccessTokenIssued", agentB, 40*time.Minute)
	record(f.TenantA, "AgentRegistered", agentC, 50*time.Minute)

	latest, err := f.Repository.LatestByAttribute(ctx, f.TenantA, "agent.id", []string{agentA, agentB, agentC}, []string{"AccessTokenIssued", "TokenExchanged"})
	if err != nil {
		t.Fatalf("LatestByAttribute: %v", err)
	}
	if got := latest[agentA]; !got.Equal(f.Now.Add(20 * time.Minute)) {
		t.Errorf("agentA latest = %s, want %s", got, f.Now.Add(20*time.Minute))
	}
	if _, ok := latest[agentB]; ok {
		t.Error("別のテナントの記録が数えられた")
	}
	if _, ok := latest[agentC]; ok {
		t.Error("名指していない種別だけの Agent が結果に含まれた")
	}

	// 値の照合は名指した属性に限る。
	byClient, err := f.Repository.LatestByAttribute(ctx, f.TenantA, "client.id", []string{"client-of-" + agentA, agentA}, []string{"AccessTokenIssued"})
	if err != nil {
		t.Fatalf("LatestByAttribute(client.id): %v", err)
	}
	if got := byClient["client-of-"+agentA]; len(byClient) != 1 || !got.Equal(f.Now.Add(10*time.Minute)) {
		t.Errorf("client latest = %v, want only %s", byClient, f.Now.Add(10*time.Minute))
	}
}
