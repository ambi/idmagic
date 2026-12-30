package testing_contract

import (
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
)

type BindingMappingFixture struct {
	Repository                                                                  workloadports.AgentWorkloadBindingRepository
	TenantA, TenantB, BundleID, BindingID, OtherID, AgentID, ReplacementAgentID string
	Now                                                                         time.Time
}

func RunBindingMapping(t *testing.T, f BindingMappingFixture) {
	t.Helper()
	ctx := t.Context()
	original := &workloaddomain.AgentWorkloadBinding{ID: f.BindingID, TenantID: f.TenantA, TrustBundleID: f.BundleID, SubjectPattern: "old", AgentID: f.AgentID, Status: workloaddomain.AgentWorkloadBindingStatusEnabled, CreatedAt: f.Now}
	if err := f.Repository.Create(ctx, original); err != nil {
		t.Fatal(err)
	}
	create := func(b *workloaddomain.AgentWorkloadBinding) error { return f.Repository.Create(ctx, b) }
	load := func() (*workloaddomain.AgentWorkloadBinding, error) {
		return f.Repository.FindByID(ctx, f.TenantA, f.BindingID)
	}
	update := func(b *workloaddomain.AgentWorkloadBinding) error {
		_, err := f.Repository.Update(ctx, f.TenantA, f.BindingID, func(current *workloaddomain.AgentWorkloadBinding) (bool, error) {
			*current = *b
			return true, nil
		})
		return err
	}
	testing_invariants.RequireRejected(t, *original, create, load)
	testing_invariants.RequireRejected(t, *original, update, load)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Repository.Update(ctx, f.TenantA, f.BindingID, func(*workloaddomain.AgentWorkloadBinding) (bool, error) { during(); return true, nil })
		return err
	})
	recreated := *original
	recreated.SubjectPattern, recreated.AgentID = "recreated", f.ReplacementAgentID
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, create, load)
	updated, err := f.Repository.UpdateMapping(ctx, f.TenantA, f.BindingID, new("new-*"), new(f.ReplacementAgentID), f.Now.Add(time.Minute))
	if err != nil || updated == nil || updated.SubjectPattern != "new-*" || updated.AgentID != f.ReplacementAgentID {
		t.Fatalf("updated=(%+v,%v)", updated, err)
	}
	// 状態の変更は最新の対応付けに当たり、対応付けを巻き戻さない。
	original.Status, original.DisabledAt = workloaddomain.AgentWorkloadBindingStatusDisabled, &f.Now
	if changed, err := f.Repository.Update(ctx, f.TenantA, f.BindingID, func(current *workloaddomain.AgentWorkloadBinding) (bool, error) {
		current.Status, current.DisabledAt = original.Status, original.DisabledAt
		return true, nil
	}); err != nil || changed == nil {
		t.Fatalf("Update = (%+v, %v)", changed, err)
	}
	saved, err := f.Repository.FindByID(ctx, f.TenantA, f.BindingID)
	if err != nil || saved.SubjectPattern != "new-*" || saved.AgentID != f.ReplacementAgentID || saved.Status != workloaddomain.AgentWorkloadBindingStatusDisabled {
		t.Fatalf("lifecycle overwrote mapping=(%+v,%v)", saved, err)
	}
	updated, err = f.Repository.UpdateMapping(ctx, f.TenantA, f.BindingID, new("final-*"), new(f.AgentID), f.Now.Add(2*time.Minute))
	if err != nil || updated.Status != workloaddomain.AgentWorkloadBindingStatusDisabled || updated.DisabledAt == nil || !updated.CreatedAt.Equal(f.Now) {
		t.Fatalf("mapping overwrote lifecycle=(%+v,%v)", updated, err)
	}
	// 部分更新で省いた項目は、保存先の最新値を保つ。
	if _, err := f.Repository.UpdateMapping(ctx, f.TenantA, f.BindingID, nil, new(f.ReplacementAgentID), f.Now); err != nil {
		t.Fatal(err)
	}
	partial, err := f.Repository.UpdateMapping(ctx, f.TenantA, f.BindingID, new("final-*"), nil, f.Now)
	if err != nil || partial.AgentID != f.ReplacementAgentID || partial.SubjectPattern != "final-*" {
		t.Fatalf("partial update=(%+v,%v)", partial, err)
	}
	other := *original
	other.ID = f.OtherID
	other.SubjectPattern = "reserved"
	if err := f.Repository.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Repository.UpdateMapping(ctx, f.TenantA, f.BindingID, new("reserved"), new(f.AgentID), f.Now); !errors.Is(err, workloadports.ErrBindingPatternConflict) {
		t.Fatalf("duplicate=%v", err)
	}
	if got, err := f.Repository.UpdateMapping(ctx, f.TenantB, f.BindingID, new("foreign"), new(f.AgentID), f.Now); err != nil || got != nil {
		t.Fatalf("foreign=(%+v,%v)", got, err)
	}
	saved, err = f.Repository.FindByID(ctx, f.TenantA, f.BindingID)
	if err != nil || saved.SubjectPattern != "final-*" {
		t.Fatalf("refusal changed mapping=(%+v,%v)", saved, err)
	}
	if err := f.Repository.Delete(ctx, f.TenantA, f.BindingID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Repository.UpdateMapping(ctx, f.TenantA, f.BindingID, new("revived"), new(f.AgentID), f.Now); err != nil || got != nil {
		t.Fatalf("deleted=(%+v,%v)", got, err)
	}
}
