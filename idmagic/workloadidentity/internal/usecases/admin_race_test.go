package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
)

// once は、割り込ませる操作を一度だけ実行する。
type once struct{ commit func() }

func (o *once) fire() {
	if commit := o.commit; commit != nil {
		o.commit = nil
		commit()
	}
}

// bundleChangedAfterLoad は、操作が信頼設定を読んだ直後に、別の操作を一度だけ確定させる。
type bundleChangedAfterLoad struct {
	workloadports.WorkloadTrustBundleRepository
	once
}

func (r *bundleChangedAfterLoad) FindByID(ctx context.Context, tenantID, id string) (*workloaddomain.WorkloadTrustBundle, error) {
	bundle, err := r.WorkloadTrustBundleRepository.FindByID(ctx, tenantID, id)
	r.fire()
	return bundle, err
}

// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
func (r *bundleChangedAfterLoad) Update(ctx context.Context, tenantID, id string, change workloadports.TrustBundleChange) (*workloaddomain.WorkloadTrustBundle, error) {
	r.fire()
	return r.WorkloadTrustBundleRepository.Update(ctx, tenantID, id, change)
}

// bindingChangedAfterLoad は、操作が対応付けを読んだ直後に、別の操作を一度だけ確定させる。
type bindingChangedAfterLoad struct {
	workloadports.AgentWorkloadBindingRepository
	once
}

func (r *bindingChangedAfterLoad) FindByID(ctx context.Context, tenantID, id string) (*workloaddomain.AgentWorkloadBinding, error) {
	binding, err := r.AgentWorkloadBindingRepository.FindByID(ctx, tenantID, id)
	r.fire()
	return binding, err
}

func (r *bindingChangedAfterLoad) Update(ctx context.Context, tenantID, id string, change workloadports.BindingChange) (*workloaddomain.AgentWorkloadBinding, error) {
	r.fire()
	return r.AgentWorkloadBindingRepository.Update(ctx, tenantID, id, change)
}

// 信頼設定を変える操作は、読んでから保存するまでに確定した別の操作の結果を保つ。
//
//spec:covers REQ-WORKLOADIDENTITY-008: 信頼設定の更新と状態の変更が、同時に確定した無効化、設定の変更、削除を取り消さないこと。
func TestTrustBundleOperationsKeepAConcurrentChange(t *testing.T) {
	ctx, now := withTenant(rows.ID("tenant-a")), clock.Now()
	type operation = func(workloadusecases.AdminWorkloadIdentityDeps, string) error
	rename := func(name string) operation {
		return func(deps workloadusecases.AdminWorkloadIdentityDeps, id string) error {
			_, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, id, workloadusecases.UpdateWorkloadTrustBundleInput{Name: &name}, now)
			return err
		}
	}
	audiences := func(deps workloadusecases.AdminWorkloadIdentityDeps, id string) error {
		_, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, id, workloadusecases.UpdateWorkloadTrustBundleInput{AcceptedAudiences: []string{"changed"}}, now)
		return err
	}
	disable := func(deps workloadusecases.AdminWorkloadIdentityDeps, id string) error {
		_, err := workloadusecases.DisableWorkloadTrustBundle(ctx, deps, id, now)
		return err
	}
	remove := func(deps workloadusecases.AdminWorkloadIdentityDeps, id string) error {
		return workloadusecases.DeleteWorkloadTrustBundle(ctx, deps, id, now)
	}
	const enabled, disabled = workloaddomain.WorkloadTrustBundleStatusEnabled, workloaddomain.WorkloadTrustBundleStatusDisabled
	for name, tc := range map[string]struct {
		operation, concurrent  operation
		wantErr                error
		wantName, wantAudience string
		wantStatus             workloaddomain.WorkloadTrustBundleStatus
	}{
		"更新と無効化":     {rename("renamed"), disable, nil, "renamed", "https://idmagic.example/token", disabled},
		"更新と別の項目の更新": {rename("renamed"), audiences, nil, "renamed", "changed", enabled},
		"無効化と更新":     {disable, rename("renamed"), nil, "renamed", "https://idmagic.example/token", disabled},
		"更新と削除":      {rename("renamed"), remove, workloadusecases.ErrTrustBundleNotFound, "", "", ""},
		"無効化と削除":     {disable, remove, workloadusecases.ErrTrustBundleNotFound, "", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			deps := newAdminDeps(t)
			bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
			if err != nil {
				t.Fatal(err)
			}
			racing := deps
			racing.TrustBundleRepo = &bundleChangedAfterLoad{deps.TrustBundleRepo, once{func() {
				if err := tc.concurrent(deps, bundle.ID); err != nil {
					t.Fatal(err)
				}
			}}}
			if err := tc.operation(racing, bundle.ID); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			got, err := deps.TrustBundleRepo.FindByID(ctx, bundle.TenantID, bundle.ID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantName == "" {
				if got != nil {
					t.Fatalf("削除した信頼設定が作り直された: %+v", got)
				}
				return
			}
			if got == nil || got.Name != tc.wantName || got.Status != tc.wantStatus || got.AcceptedAudiences[0] != tc.wantAudience {
				t.Fatalf("stored = %+v, want name=%q status=%q audience=%q", got, tc.wantName, tc.wantStatus, tc.wantAudience)
			}
		})
	}
}

//spec:covers REQ-WORKLOADIDENTITY-009: 対応付けの状態の変更が、同時に確定した対応付けの変更と削除を取り消さないこと。
func TestBindingStatusKeepsAConcurrentChange(t *testing.T) {
	ctx, now := withTenant(rows.ID("tenant-a")), clock.Now()
	for name, tc := range map[string]struct {
		concurrent func(workloadusecases.AdminAgentWorkloadBindingDeps, *workloaddomain.AgentWorkloadBinding) error
		wantErr    error
		want       string
	}{
		"対応付けの変更": {func(deps workloadusecases.AdminAgentWorkloadBindingDeps, b *workloaddomain.AgentWorkloadBinding) error {
			_, err := deps.BindingRepo.UpdateMapping(ctx, b.TenantID, b.ID, new("changed-*"), nil, now)
			return err
		}, nil, "changed-*"},
		"削除": {func(deps workloadusecases.AdminAgentWorkloadBindingDeps, b *workloaddomain.AgentWorkloadBinding) error {
			return workloadusecases.DeleteAgentWorkloadBinding(ctx, deps, b.ID, now)
		}, workloadusecases.ErrBindingNotFound, ""},
	} {
		t.Run(name, func(t *testing.T) {
			deps := newAdminBindingDeps(t) //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
			bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps.AdminWorkloadIdentityDeps, validRegisterInput(), now)
			if err != nil {
				t.Fatal(err)
			}
			binding, err := workloadusecases.CreateAgentWorkloadBinding(ctx, deps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
				SubjectPattern: "original-*", AgentID: seedActiveAgent(ctx, t, deps.AgentRepo, bundle.TenantID),
			}, now)
			if err != nil {
				t.Fatal(err)
			}
			racing := deps
			racing.BindingRepo = &bindingChangedAfterLoad{deps.BindingRepo, once{func() {
				if err := tc.concurrent(deps, binding); err != nil {
					t.Fatal(err)
				}
			}}}
			if _, err := workloadusecases.DisableAgentWorkloadBinding(ctx, racing, binding.ID, now.Add(time.Minute)); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			got, err := deps.BindingRepo.FindByID(ctx, binding.TenantID, binding.ID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if got != nil {
					t.Fatalf("削除した対応付けが作り直された: %+v", got)
				}
				return
			}
			if got == nil || got.SubjectPattern != tc.want || got.Status != workloaddomain.AgentWorkloadBindingStatusDisabled {
				t.Fatalf("stored = %+v, want pattern=%q disabled", got, tc.want)
			}
		})
	}
}
