package usecases_test

// REQ-OAUTH2-050 の承認側。Supervised な Agent が唯一通れる経路は CIBA
// であり、その承認は「どの Agent を誰が許可したか」を監査へ残す。拒否側は
// idmagic/oauth2/usecases と idmagic/oauth2/internal/token/usecases のテストが持つ。

import (
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvalusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

//spec:covers EX-OAUTH2-050-01: Supervised な Agent が唯一通れる CIBA の承認は、BackchannelAuthApproved に承認の対象となった Agent の id を残す。
func TestApprovalRecordsTheAgentItPermitted(t *testing.T) {
	f := newApprovalFixture(t)
	t0 := time.Now().UTC()

	if _, err := approvalusecases.StartApproval(f.ctx, f.startDeps, approvalusecases.StartApprovalInput{
		ClientID: "agent-app", LoginHint: "alice", Scope: "openid",
	}, t0); err != nil {
		t.Fatal(err)
	}
	records, err := f.store.ListPendingForUser(f.ctx, pgstore.ID("alice-id"), time.Now().UTC())
	if err != nil || len(records) != 1 {
		t.Fatalf("pending records = %d, err = %v", len(records), err)
	}

	var events []spec.DomainEvent
	emit := func(e spec.DomainEvent) { events = append(events, e) }
	if err := approvalusecases.DecideApproval(f.ctx, f.store, emit, pgstore.ID("alice-id"), records[0].ID, true, t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	for _, e := range events {
		approved, ok := e.(*oauthdomain.BackchannelAuthApproved)
		if !ok {
			continue
		}
		if approved.AgentID != pgstore.ID("agent-1") {
			t.Fatalf("agentId = %q, want agent-1 (the approval must name the agent it permitted)", approved.AgentID)
		}
		return
	}
	t.Fatalf("expected BackchannelAuthApproved, got %v", events)
}
