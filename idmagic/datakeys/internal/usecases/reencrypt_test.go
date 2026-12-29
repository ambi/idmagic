package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	jobsmodule "github.com/ambi/idmagic/idmagic/jobs"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"

	"github.com/ambi/idmagic/idmagic/datakeys/internal/db_postgres"
	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	datakeysports "github.com/ambi/idmagic/idmagic/datakeys/internal/ports"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// fakeReencryptMigrator lets tests script ReencryptBatch's return sequence
// and PendingCount's answer, and observe how many batches actually ran.
type fakeReencryptMigrator struct {
	batchReturns []int
	calls        int
	pending      int
	excluded     []int32
}

func (f *fakeReencryptMigrator) ReencryptBatch(ctx context.Context, tenantID string, activeVersion, batchSize int, excludedVersions []int32) (int, error) {
	f.excluded = slices.Clone(excludedVersions)
	idx := f.calls
	f.calls++
	if idx < len(f.batchReturns) {
		return f.batchReturns[idx], nil
	}
	return 0, nil
}

//spec:covers REQ-DATAKEYS-010: 指定したテナントの disabled と destroyed だけを除外し、retiring を移行対象に残す。
func TestReencryptTenantFieldExcludesOnlyUnavailableVersions(t *testing.T) {
	repo := newReencryptTestRepo(t)
	ctx, now := context.Background(), time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	for range 3 {
		if _, _, err := repo.Rotate(ctx, rows.ID("tenant-a"), []byte("wrapped"), "master", now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Disable(ctx, rows.ID("tenant-a"), 1, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Destroy(ctx, rows.ID("tenant-a"), 2, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Bootstrap(ctx, rows.ID(rows.ID("tenant-b")), []byte("wrapped"), "master", now); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, _, err := repo.Rotate(ctx, rows.ID(rows.ID("tenant-b")), []byte("wrapped"), "master", now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Disable(ctx, rows.ID(rows.ID("tenant-b")), 3, now); err != nil {
		t.Fatal(err)
	}
	migrators := NewMigratorRegistry()
	migrator := &fakeReencryptMigrator{pending: 2}
	migrators.Register("fixture", migrator)
	if _, _, err := ReencryptTenantField(ctx, ReencryptDeps{Repository: repo, Migrators: migrators}, rows.ID("tenant-a"), "fixture"); err != nil {
		t.Fatal(err)
	}
	slices.Sort(migrator.excluded)
	if !slices.Equal(migrator.excluded, []int32{1, 2}) {
		t.Fatalf("excluded=%v, want [1 2]", migrator.excluded)
	}
}

type unavailableReencryptionKeyRepository struct {
	datakeysports.DataKeyRepository
}

func (r unavailableReencryptionKeyRepository) ListAll(context.Context, string) ([]*datakeysdomain.TenantDataEncryptionKey, error) {
	return nil, errors.New("key states unavailable")
}

//spec:covers REQ-DATAKEYS-010: 鍵の状態を取得できない場合は一行も移行せず失敗する。
func TestReencryptTenantFieldFailsWhenKeyStatesCannotBeRead(t *testing.T) {
	migrators := NewMigratorRegistry()
	migrator := &fakeReencryptMigrator{batchReturns: []int{1}}
	migrators.Register("fixture", migrator)
	_, _, err := ReencryptTenantField(context.Background(), ReencryptDeps{
		Repository: unavailableReencryptionKeyRepository{newReencryptTestRepo(t)}, Migrators: migrators,
	}, rows.ID("tenant-a"), "fixture")
	if err == nil || migrator.calls != 0 {
		t.Fatalf("err=%v batches=%d, want error and no batches", err, migrator.calls)
	}
}

func (f *fakeReencryptMigrator) PendingCount(ctx context.Context, tenantID string, activeVersion int) (int, error) {
	return f.pending, nil
}

// newReencryptTestRepo bootstraps a DataKeyRepository with rows.ID("tenant-a")'s
// first DataEncryptionKey active, the tenant every test in this file uses.
func newReencryptTestRepo(t *testing.T) datakeysports.DataKeyRepository {
	t.Helper()
	repo := &db_postgres.DataKeyRepository{Pool: rows.DB(t)}
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatalf("NewMasterKeyProvider failed: %v", err)
	}
	crypto := envelope_crypto.NewTinkEnvelopeCrypto(master)
	if _, err := BootstrapTenantDataKey(context.Background(), Deps{Repository: repo, Crypto: crypto}, rows.ID("tenant-a"), time.Now().UTC()); err != nil {
		t.Fatalf("bootstrap tenant data key: %v", err)
	}
	return repo
}

func TestReencryptTenantField_MigratesAllInOneRunWhenUnderCap(t *testing.T) {
	repo := newReencryptTestRepo(t)
	migrators := NewMigratorRegistry()
	migrator := &fakeReencryptMigrator{batchReturns: []int{3}, pending: 0}
	migrators.Register("mfa_totp_secret", migrator)

	migrated, remaining, err := ReencryptTenantField(context.Background(), ReencryptDeps{Repository: repo, Migrators: migrators}, rows.ID("tenant-a"), "mfa_totp_secret")
	if err != nil {
		t.Fatalf("ReencryptTenantField failed: %v", err)
	}
	if migrated != 3 || remaining != 0 {
		t.Fatalf("migrated=%d remaining=%d, want 3 0", migrated, remaining)
	}
	if migrator.calls != 1 {
		t.Fatalf("expected exactly 1 ReencryptBatch call (fewer than a full batch), got %d", migrator.calls)
	}
}

// TestReencryptTenantField_StopsAtMaxBatchesPerRunAndReportsRemaining covers
// the lane-fairness cap: a tenant with more pending rows than
// ReencryptMaxBatchesPerRun*ReencryptBatchSize is not migrated to completion
// in one call; ReencryptionHandler is responsible for the continuation.
func TestReencryptTenantField_StopsAtMaxBatchesPerRunAndReportsRemaining(t *testing.T) {
	repo := newReencryptTestRepo(t)
	migrators := NewMigratorRegistry()
	full := make([]int, ReencryptMaxBatchesPerRun+5)
	for i := range full {
		full[i] = ReencryptBatchSize
	}
	migrator := &fakeReencryptMigrator{batchReturns: full, pending: 999}
	migrators.Register("mfa_totp_secret", migrator)

	migrated, remaining, err := ReencryptTenantField(context.Background(), ReencryptDeps{Repository: repo, Migrators: migrators}, rows.ID("tenant-a"), "mfa_totp_secret")
	if err != nil {
		t.Fatalf("ReencryptTenantField failed: %v", err)
	}
	if migrator.calls != ReencryptMaxBatchesPerRun {
		t.Fatalf("expected exactly %d ReencryptBatch calls, got %d", ReencryptMaxBatchesPerRun, migrator.calls)
	}
	if want := ReencryptMaxBatchesPerRun * ReencryptBatchSize; migrated != want {
		t.Fatalf("migrated = %d, want %d", migrated, want)
	}
	if remaining != 999 {
		t.Fatalf("remaining = %d, want 999", remaining)
	}
}

func TestReencryptTenantField_UnregisteredMigratorReturnsError(t *testing.T) {
	repo := newReencryptTestRepo(t)
	_, _, err := ReencryptTenantField(context.Background(), ReencryptDeps{Repository: repo, Migrators: NewMigratorRegistry()}, rows.ID("tenant-a"), "unregistered")
	if !errors.Is(err, ErrFieldMigratorNotRegistered) {
		t.Fatalf("expected ErrFieldMigratorNotRegistered, got %v", err)
	}
}

func TestReencryptionHandler_ReturnsResultJSONWithoutEnqueueingWhenDone(t *testing.T) {
	repo := newReencryptTestRepo(t)
	migrators := NewMigratorRegistry()
	migrators.Register("mfa_totp_secret", &fakeReencryptMigrator{batchReturns: []int{2}, pending: 0})
	jobRepo := jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo

	handler := ReencryptionHandler(ReencryptDeps{Repository: repo, Migrators: migrators, Jobs: testEnqueuer(t, jobRepo)})
	params, err := json.Marshal(ReencryptParams{TenantID: rows.ID("tenant-a"), Migrator: "mfa_totp_secret"})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	result, err := handler(context.Background(), &jobsdomain.Job{TenantID: rows.ID("tenant-a"), Kind: jobsdomain.KindDataKeyReencryption, Params: params})
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}
	var got ReencryptResult
	if err := json.Unmarshal(result, &got); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	if got.Migrated != 2 || got.Remaining != 0 {
		t.Fatalf("result = %+v, want {2 0}", got)
	}

	jobs, err := jobRepo.ListByTenantAndKinds(context.Background(), rows.ID("tenant-a"), []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil {
		t.Fatalf("ListByTenantAndKinds: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("expected no continuation job enqueued when fully migrated, got %d", len(jobs))
	}
}

// 両テナントに鍵を用意し、拒否が鍵の不在ではなくテナントの食い違いから来ることを確かめる。
//
//spec:covers EX-JOBS-006-02: Job のテナントと異なるテナントを指す params を渡された再暗号化ハンドラーは、操作を拒否してどちらのテナントの行も再暗号化しない。
func TestReencryptionHandler_RefusesParamsNamingAnotherTenant(t *testing.T) {
	repo := newReencryptTestRepo(t)
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BootstrapTenantDataKey(context.Background(), Deps{Repository: repo, Crypto: envelope_crypto.NewTinkEnvelopeCrypto(master)}, rows.ID(rows.ID("tenant-b")), time.Now().UTC()); err != nil {
		t.Fatalf("bootstrap tenant-b data key: %v", err)
	}
	migrators := NewMigratorRegistry()
	migrator := &fakeReencryptMigrator{batchReturns: []int{2}}
	migrators.Register("mfa_totp_secret", migrator)
	jobRepo := jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo
	handler := ReencryptionHandler(ReencryptDeps{Repository: repo, Migrators: migrators, Jobs: testEnqueuer(t, jobRepo)})

	params, err := json.Marshal(ReencryptParams{TenantID: rows.ID(rows.ID("tenant-b")), Migrator: "mfa_totp_secret"})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if _, err := handler(context.Background(), &jobsdomain.Job{TenantID: rows.ID("tenant-a"), Kind: jobsdomain.KindDataKeyReencryption, Params: params}); err == nil {
		t.Fatal("handler accepted params naming another tenant")
	}
	if migrator.calls != 0 {
		t.Fatalf("ReencryptBatch ran %d times, want none", migrator.calls)
	}
	for _, tenantID := range []string{rows.ID("tenant-a"), rows.ID(rows.ID("tenant-b"))} {
		jobs, err := jobRepo.ListByTenantAndKinds(context.Background(), tenantID, []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs) != 0 {
			t.Fatalf("a refused run enqueued %d continuation jobs for %s", len(jobs), tenantID)
		}
	}
}

//spec:covers REQ-DATAKEYS-010: 移行が進んで未移行が残る場合は続きのジョブを投入する。
func TestReencryptionHandler_ReenqueuesContinuationWhenRemaining(t *testing.T) {
	repo := newReencryptTestRepo(t)
	migrators := NewMigratorRegistry()
	migrators.Register("mfa_totp_secret", &fakeReencryptMigrator{batchReturns: []int{2}, pending: 500})
	jobRepo := jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo

	handler := ReencryptionHandler(ReencryptDeps{Repository: repo, Migrators: migrators, Jobs: testEnqueuer(t, jobRepo)})
	params, err := json.Marshal(ReencryptParams{TenantID: rows.ID("tenant-a"), Migrator: "mfa_totp_secret"})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if _, err := handler(context.Background(), &jobsdomain.Job{TenantID: rows.ID("tenant-a"), Kind: jobsdomain.KindDataKeyReencryption, Params: params}); err != nil {
		t.Fatalf("handler failed: %v", err)
	}

	jobs, err := jobRepo.ListByTenantAndKinds(context.Background(), rows.ID("tenant-a"), []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil {
		t.Fatalf("ListByTenantAndKinds: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 continuation job enqueued, got %d", len(jobs))
	}
	if jobs[0].DedupKey == nil || *jobs[0].DedupKey != ReencryptionDedupKey(rows.ID("tenant-a"), "mfa_totp_secret") {
		t.Fatalf("continuation job DedupKey = %v, want %q", jobs[0].DedupKey, ReencryptionDedupKey(rows.ID("tenant-a"), "mfa_totp_secret"))
	}
}

//spec:covers REQ-DATAKEYS-010: 未移行だけが残り、移行がない実行は続きのジョブを投入しない。
func TestReencryptionHandlerDoesNotReenqueueWithoutProgress(t *testing.T) {
	repo := newReencryptTestRepo(t)
	migrators := NewMigratorRegistry()
	migrators.Register("fixture", &fakeReencryptMigrator{pending: 1})
	jobRepo := jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo
	handler := ReencryptionHandler(ReencryptDeps{Repository: repo, Migrators: migrators, Jobs: testEnqueuer(t, jobRepo)})
	result, err := handler(context.Background(), &jobsdomain.Job{
		TenantID: rows.ID("tenant-a"), Params: json.RawMessage(`{"tenant_id":"` + rows.ID("tenant-a") + `","migrator":"fixture"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var counts ReencryptResult
	if err := json.Unmarshal(result, &counts); err != nil {
		t.Fatal(err)
	}
	if counts.Migrated != 0 || counts.Remaining != 1 {
		t.Fatalf("result=%s, want migrated=0 remaining=1", result)
	}
	jobs, err := jobRepo.ListByTenantAndKinds(context.Background(), rows.ID("tenant-a"), []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("continuation jobs=%d err=%v, want 0", len(jobs), err)
	}
}

//spec:covers REQ-JOBS-002: 再暗号化のジョブを新しく作った投入は JobEnqueued を一件発行し、重複排除で既存のジョブを返した投入は発行しない。
func TestEnqueueReencryptionJobEmitsJobEnqueued(t *testing.T) {
	jobRepo := jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo
	var events []spec.DomainEvent
	jobs := jobsmodule.NewEnqueuer(jobRepo, tenancy.NewQuotaRepository(rows.Isolated(t)), func(event spec.DomainEvent) { events = append(events, event) })
	now := time.Now().UTC()
	for range 2 {
		if err := EnqueueReencryptionJob(context.Background(), jobs, rows.ID("tenant-a"), "mfa_totp_secret", now); err != nil {
			t.Fatalf("EnqueueReencryptionJob: %v", err)
		}
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want one JobEnqueued", events)
	}
	enqueued, ok := events[0].(*jobsdomain.JobEnqueued)
	if !ok || enqueued.TenantID != rows.ID("tenant-a") || enqueued.Kind != jobsdomain.KindDataKeyReencryption {
		t.Fatalf("event = %+v, want JobEnqueued for tenant-a %s", events[0], jobsdomain.KindDataKeyReencryption)
	}
}

//spec:covers REQ-TENANCY-013: active_jobs の上限に達したテナントでは再暗号化のジョブの投入を QuotaExceededError で拒否し、使用量を変えない。
func TestEnqueueReencryptionJobRespectsActiveJobsQuota(t *testing.T) {
	ctx := context.Background()
	quotas := tenancy.NewQuotaRepository(rows.Isolated(t))
	limit := 0
	if err := quotas.SetQuota(ctx, rows.ID("tenant-a"), &tenancydomain.TenantQuota{ActiveJobs: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	jobs := jobsmodule.NewEnqueuer(jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo, quotas, func(spec.DomainEvent) {})

	err := EnqueueReencryptionJob(ctx, jobs, rows.ID("tenant-a"), "mfa_totp_secret", time.Now().UTC())
	var exceeded *tenancydomain.QuotaExceededError
	if !errors.As(err, &exceeded) || exceeded.Resource != tenancydomain.ResourceActiveJobs {
		t.Fatalf("EnqueueReencryptionJob error = %v, want QuotaExceededError for active_jobs", err)
	}
	usage, err := quotas.GetUsage(ctx, rows.ID("tenant-a"))
	if err != nil {
		t.Fatalf("GetUsage: %v", err)
	}
	if usage.ActiveJobs != 0 {
		t.Fatalf("usage.ActiveJobs = %d, want 0", usage.ActiveJobs)
	}
}

func TestEnqueueReencryptionJob_DedupsRepeatedCalls(t *testing.T) {
	jobRepo := jobsmodule.NewPostgresModule(rows.Isolated(t)).Repo
	enqueue := testEnqueuer(t, jobRepo)
	now := time.Now().UTC()
	if err := EnqueueReencryptionJob(context.Background(), enqueue, rows.ID("tenant-a"), "mfa_totp_secret", now); err != nil {
		t.Fatalf("first EnqueueReencryptionJob failed: %v", err)
	}
	if err := EnqueueReencryptionJob(context.Background(), enqueue, rows.ID("tenant-a"), "mfa_totp_secret", now); err != nil {
		t.Fatalf("second EnqueueReencryptionJob failed: %v", err)
	}

	jobs, err := jobRepo.ListByTenantAndKinds(context.Background(), rows.ID("tenant-a"), []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil {
		t.Fatalf("ListByTenantAndKinds: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected dedup to collapse repeated enqueues into 1 job, got %d", len(jobs))
	}
}

// testEnqueuer は、repo へジョブを作り、上限のないクォータで数え、イベントを捨てる投入器を返す。
func testEnqueuer(t *testing.T, repo jobsports.JobRepository) jobsports.Enqueuer {
	t.Helper()
	return jobsmodule.NewEnqueuer(repo, tenancy.NewQuotaRepository(rows.Isolated(t)), func(spec.DomainEvent) {})
}
