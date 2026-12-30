package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// reencryptionSweepWorld は本番と同じ組み立てに、移行対象を一つ足し、三つのテナントを置く。
// tenant-2-limited は active_jobs の上限が 1 件なので、二つ目の移行対象で上限に達する。
// テナントは ID の順に処理されるので、上限に達したテナントの後にも tenant-3 が続く。
type reencryptionSweepWorld struct {
	deps *bootstrap.Dependencies
}

func newReencryptionSweepWorld(t *testing.T) (*reencryptionSweepWorld, launch) {
	t.Helper()
	w := &reencryptionSweepWorld{}
	in := launch{
		loader: bootstrap.NewConfigLoader(testEnv(t)),
		assemble: func(ctx context.Context, cfg bootstrap.SharedConfig) (*bootstrap.Dependencies, error) {
			deps, err := bootstrap.Assemble(ctx, cfg)
			if err != nil {
				return nil, err
			}
			keepOpenUntilCleanup(t, deps)
			w.deps = deps
			now := time.Now().UTC()
			for _, id := range []string{rows.ID("tenant-1"), rows.ID("tenant-2-limited"), rows.ID("tenant-3")} {
				tenant := &tenancydomain.Tenant{ID: id, Realm: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
				if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, tenant); err != nil {
					t.Fatal(err)
				}
			}
			one := 1
			if err := deps.Tenancy.QuotaRepo.SetQuota(ctx, rows.ID("tenant-2-limited"), &tenancydomain.TenantQuota{ActiveJobs: &one}); err != nil {
				t.Fatal(err)
			}
			deps.DataKeys.Migrators.Register("fixture", stubFieldMigrator{})
			return deps, nil
		},
	}
	return w, in
}

// queuedMigrators は、tenantID の取り消されていない再暗号化のジョブの移行対象を返す。
// 上限で拒まれた投入は、取り消したジョブとして残る。
func (w *reencryptionSweepWorld) queuedMigrators(t *testing.T, tenantID string) []string {
	t.Helper()
	jobs, err := w.deps.Jobs.Repo.ListByTenantAndKinds(context.Background(), tenantID, []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil {
		t.Fatal(err)
	}
	migrators := []string{}
	for _, job := range jobs {
		if job.Status == jobsdomain.StatusCanceled {
			continue
		}
		var params struct {
			Migrator string `json:"migrator"`
		}
		if err := json.Unmarshal(job.Params, &params); err != nil {
			t.Fatal(err)
		}
		migrators = append(migrators, params.Migrator)
	}
	slices.Sort(migrators)
	return migrators
}

// ジョブの重複の排除と上限の判定は datakeys と jobs のテストが確かめる。ここでは、運用者が起動する
// バッチが、すべてのテナントとすべての移行対象の組へジョブを投入し、上限に達したテナントを飛ばして
// ほかのテナントを続け、成功で終わることを確かめる。
func TestDataKeyReencryptionSweepEnqueuesEveryTenantAndMigratorPastQuota(t *testing.T) {
	w, in := newReencryptionSweepWorld(t)
	if err := run(t.Context(), []string{"data-key-reencryption-sweep"}, in); err != nil {
		t.Fatalf("sweep = %v, want success even when a tenant is over its active_jobs quota", err)
	}

	all := []string{"fixture", "http_idempotency_response", "identity_provider_client_secret", "mfa_totp_secret"}
	for _, tenantID := range []string{rows.ID("tenant-1"), rows.ID("tenant-3")} {
		if got := w.queuedMigrators(t, tenantID); !slices.Equal(got, all) {
			t.Errorf("%s queued migrators = %v, want %v", tenantID, got, all)
		}
	}
	if got := w.queuedMigrators(t, rows.ID("tenant-2-limited")); len(got) != 1 {
		t.Errorf("limited queued migrators = %v, want only the one under the active_jobs quota", got)
	}
}
