package usecases_test

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
)

//spec:covers REQ-WORKLOADIDENTITY-008: 信頼設定を削除できなければ配下の関連付けも残し、イベントも発行せず、やり直しで両方が消えること。
func TestTrustBundleIsDeletedTogetherWithItsBindings(t *testing.T) {
	deps := newAdminBindingDeps(t)
	events := 0
	ctx, now := withTenant(rows.ID("tenant-a")), clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps.AdminWorkloadIdentityDeps, validRegisterInput(), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workloadusecases.CreateAgentWorkloadBinding(ctx, deps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
		SubjectPattern: "spiffe://example.org/ns/prod/sa/*", AgentID: seedActiveAgent(ctx, t, deps.AgentRepo, rows.ID("tenant-a")),
	}, now); err != nil {
		t.Fatal(err)
	}
	deps.Emit = func(spec.DomainEvent) { events++ }
	assertPresent := func(want bool) {
		t.Helper()
		kept, err := deps.TrustBundleRepo.FindByID(ctx, rows.ID("tenant-a"), bundle.ID)
		if err != nil {
			t.Fatal(err)
		}
		bindings, err := deps.BindingRepo.ListByTrustBundle(ctx, rows.ID("tenant-a"), bundle.ID)
		if err != nil {
			t.Fatal(err)
		}
		if (kept != nil) != want || (len(bindings) == 1) != want || (events == 0) != want {
			t.Fatalf("bundle=%v bindings=%d events=%d、残っているべきか=%v", kept != nil, len(bindings), events, want)
		}
	}

	restore := rows.RefuseWrites(t, rows.Isolated(t), "DELETE", "workload_trust_bundles")
	if err := workloadusecases.DeleteWorkloadTrustBundle(ctx, deps.AdminWorkloadIdentityDeps, bundle.ID, now); err == nil {
		t.Fatal("信頼設定を消せないのに削除が成功した")
	}
	assertPresent(true)
	restore()
	if err := workloadusecases.DeleteWorkloadTrustBundle(ctx, deps.AdminWorkloadIdentityDeps, bundle.ID, now); err != nil {
		t.Fatalf("やり直した削除: %v", err)
	}
	assertPresent(false)
}
