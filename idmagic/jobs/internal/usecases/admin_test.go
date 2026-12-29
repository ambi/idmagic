package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobspg "github.com/ambi/idmagic/idmagic/jobs/internal/db_postgres"
	jobsusecases "github.com/ambi/idmagic/idmagic/jobs/internal/usecases"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// seedAdminJobs は tenant-a に 3 件、tenant-b に 1 件の Job を作る。作成時刻を
// ずらして並び順とキーセットの継続を確かめられるようにする。
func seedAdminJobs(t *testing.T) (*jobspg.JobRepository, time.Time) {
	t.Helper()
	repo := newJobRepository(t)
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	seed := []struct {
		tenant string
		kind   jobsdomain.JobKind
		offset time.Duration
	}{
		{tenantA, jobsdomain.KindNoopEcho, 0},
		{tenantA, jobsdomain.KindUserImportApply, time.Minute},
		{tenantA, jobsdomain.KindNoopEcho, 2 * time.Minute},
		{tenantB, jobsdomain.KindNoopEcho, 3 * time.Minute},
	}
	for _, s := range seed {
		if _, _, err := repo.Enqueue(context.Background(), jobsports.EnqueueInput{
			TenantID: s.tenant, Kind: s.kind, Lane: mustLane(t, s.kind),
			Params: json.RawMessage(`{"secret":"do-not-surface"}`), MaxAttempts: 3,
			RunAt: base.Add(s.offset), Now: base.Add(s.offset),
		}); err != nil {
			t.Fatalf("seed enqueue: %v", err)
		}
	}
	return repo, base
}

func mustLane(t *testing.T, kind jobsdomain.JobKind) jobsdomain.ExecutionLane {
	t.Helper()
	lane, ok := jobsdomain.LaneFor(kind)
	if !ok {
		t.Fatalf("no lane registered for %q", kind)
	}
	return lane
}

//spec:covers REQ-JOBS-012: 一覧は自テナントに閉じ、他テナントの Job は結果にも件数にも現れない。
func TestListJobsForAdmin_StaysInsideTheTenant(t *testing.T) {
	repo, _ := seedAdminJobs(t)

	jobs, err := jobsusecases.ListJobsForAdmin(context.Background(), jobsusecases.AdminJobDeps{Repo: repo},
		jobsusecases.ListJobsInput{Scope: jobsusecases.TenantScope{TenantID: tenantA}})
	if err != nil {
		t.Fatalf("ListJobsForAdmin() error = %v", err)
	}
	if len(jobs) != 3 {
		t.Fatalf("got %d jobs, want 3", len(jobs))
	}
	for _, j := range jobs {
		if j.TenantID != tenantA {
			t.Fatalf("job %s belongs to %q, want tenant-a only", j.ID, j.TenantID)
		}
	}
	// 新しい順。
	for i := 1; i < len(jobs); i++ {
		if jobs[i-1].CreatedAt.Before(jobs[i].CreatedAt) {
			t.Fatalf("jobs are not newest-first: %v then %v", jobs[i-1].CreatedAt, jobs[i].CreatedAt)
		}
	}
}

//spec:covers REQ-JOBS-012: system_admin が制御面テナントから明示したときだけ全テナントを見る。
func TestListJobsForAdmin_AllTenantsRequiresAnAuthorizedScope(t *testing.T) {
	repo, _ := seedAdminJobs(t)

	jobs, err := jobsusecases.ListJobsForAdmin(context.Background(), jobsusecases.AdminJobDeps{Repo: repo},
		jobsusecases.ListJobsInput{Scope: jobsusecases.TenantScope{AllTenants: true}})
	if err != nil {
		t.Fatalf("ListJobsForAdmin() error = %v", err)
	}
	if len(jobs) != 4 {
		t.Fatalf("got %d jobs across tenants, want 4", len(jobs))
	}

	// テナントも横断も指定しない範囲は、既定で全件を返さずに拒否する。
	if _, err := jobsusecases.ListJobsForAdmin(context.Background(), jobsusecases.AdminJobDeps{Repo: repo},
		jobsusecases.ListJobsInput{}); err == nil {
		t.Fatal("an unscoped listing must be refused, not defaulted to every tenant")
	}
}

//spec:covers REQ-JOBS-012: 状態・種別・レーンで絞り込める。
func TestListJobsForAdmin_Filters(t *testing.T) {
	repo, _ := seedAdminJobs(t)
	ctx := context.Background()
	deps := jobsusecases.AdminJobDeps{Repo: repo}

	byKind, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{
		Scope: jobsusecases.TenantScope{TenantID: tenantA},
		Kinds: []jobsdomain.JobKind{jobsdomain.KindUserImportApply},
	})
	if err != nil {
		t.Fatalf("ListJobsForAdmin() error = %v", err)
	}
	if len(byKind) != 1 || byKind[0].Kind != jobsdomain.KindUserImportApply {
		t.Fatalf("kind filter returned %#v", byKind)
	}

	byStatus, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{
		Scope:    jobsusecases.TenantScope{TenantID: tenantA},
		Statuses: []jobsdomain.JobStatus{jobsdomain.StatusSucceeded},
	})
	if err != nil {
		t.Fatalf("ListJobsForAdmin() error = %v", err)
	}
	if len(byStatus) != 0 {
		t.Fatalf("status filter returned %d jobs, want 0", len(byStatus))
	}

	byLane, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{
		Scope: jobsusecases.TenantScope{TenantID: tenantA},
		Lane:  jobsdomain.LaneBulk,
	})
	if err != nil {
		t.Fatalf("ListJobsForAdmin() error = %v", err)
	}
	if len(byLane) != 1 || byLane[0].Lane != jobsdomain.LaneBulk {
		t.Fatalf("lane filter returned %#v", byLane)
	}
}

//spec:covers REQ-JOBS-012: キーセットの基準点はページを継いで重複も欠落も生まず、前のページは基準点より新しい側を新しい順のまま返す。
func TestListJobsForAdmin_KeysetContinuesBothWays(t *testing.T) {
	repo, _ := seedAdminJobs(t)
	ctx := context.Background()
	deps := jobsusecases.AdminJobDeps{Repo: repo}
	scope := jobsusecases.TenantScope{TenantID: tenantA}

	// Limit は先読み込みの値 (表示件数 + 1) として渡す。
	first, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{Scope: scope, Limit: 3})
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first) != 3 {
		t.Fatalf("first page = %d jobs, want 2 + lookahead", len(first))
	}
	boundary := first[1]

	second, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{
		Scope: scope, Limit: 3,
		BoundaryCreatedAt: boundary.CreatedAt, BoundaryID: boundary.ID,
	})
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second) != 1 {
		t.Fatalf("second page = %d jobs, want 1", len(second))
	}
	seen := map[string]bool{}
	for _, j := range append(append([]*jobsdomain.Job{}, first[:2]...), second...) {
		if seen[j.ID] {
			t.Fatalf("job %s appeared on both pages", j.ID)
		}
		seen[j.ID] = true
	}

	// 前のページは、次のページの先頭を基準点に、基準点より新しい側を新しい順で返す。
	previous, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{
		Scope: scope, Limit: 3, Backward: true,
		BoundaryCreatedAt: second[0].CreatedAt, BoundaryID: second[0].ID,
	})
	if err != nil {
		t.Fatalf("previous page: %v", err)
	}
	if len(previous) != 2 {
		t.Fatalf("previous page = %d jobs, want 2", len(previous))
	}
	for i, j := range previous {
		if j.ID != first[i].ID {
			t.Fatalf("previous page row %d = %s, want %s", i, j.ID, first[i].ID)
		}
	}
}

//spec:covers REQ-JOBS-012: 他テナントの Job は id を知っていても存在しないものとして扱う。
func TestGetJobForAdmin_HidesOtherTenants(t *testing.T) {
	repo, _ := seedAdminJobs(t)
	ctx := context.Background()
	deps := jobsusecases.AdminJobDeps{Repo: repo}

	all, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{Scope: jobsusecases.TenantScope{AllTenants: true}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var foreign *jobsdomain.Job
	for _, j := range all {
		if j.TenantID == tenantB {
			foreign = j
		}
	}
	if foreign == nil {
		t.Fatal("seed did not create a tenant-b job")
	}

	if _, err := jobsusecases.GetJobForAdmin(ctx, deps, foreign.ID, jobsusecases.TenantScope{TenantID: tenantA}); !errors.Is(err, jobsports.ErrJobNotFound) {
		t.Fatalf("cross-tenant read: err = %v, want ErrJobNotFound", err)
	}
	if _, err := jobsusecases.GetJobForAdmin(ctx, deps, foreign.ID, jobsusecases.TenantScope{AllTenants: true}); err != nil {
		t.Fatalf("cross-tenant read as system_admin: %v", err)
	}
}

//spec:covers REQ-JOBS-013: 終端に達していない Job だけを取り消せ、JobCanceled が発行される。
func TestCancelJobForAdmin(t *testing.T) {
	repo, base := seedAdminJobs(t)
	ctx := context.Background()
	var emitted []spec.DomainEvent
	deps := adminCancelDeps(t, repo, func(e spec.DomainEvent) { emitted = append(emitted, e) })

	jobs, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{Scope: jobsusecases.TenantScope{TenantID: tenantA}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	target := jobs[0]

	canceled, err := jobsusecases.CancelJobForAdmin(ctx, deps, target.ID, jobsusecases.TenantScope{TenantID: tenantA}, base)
	if err != nil {
		t.Fatalf("CancelJobForAdmin() error = %v", err)
	}
	if canceled.Status != jobsdomain.StatusCanceled {
		t.Fatalf("status = %q, want canceled", canceled.Status)
	}
	if len(emitted) != 1 {
		t.Fatalf("emitted %d events, want 1", len(emitted))
	}
	if _, ok := emitted[0].(*jobsdomain.JobCanceled); !ok {
		t.Fatalf("emitted %T, want *domain.JobCanceled", emitted[0])
	}

	// 終端に達した Job の取り消しは、成功として黙認せず拒否する。
	if _, err := jobsusecases.CancelJobForAdmin(ctx, deps, target.ID, jobsusecases.TenantScope{TenantID: tenantA}, base); !errors.Is(err, jobsports.ErrJobAlreadyTerminal) {
		t.Fatalf("cancelling a terminal job: err = %v, want ErrJobAlreadyTerminal", err)
	}
}

// adminCancelDeps は取り消しまで行える管理の依存を作る。emit が nil なら発行を捨てる。
func adminCancelDeps(t *testing.T, repo jobsports.JobRepository, emit func(spec.DomainEvent)) jobsusecases.AdminJobDeps {
	t.Helper()
	deps, _ := adminCancelDepsWithQuotas(t, repo, emit)
	return deps
}

func adminCancelDepsWithQuotas(t *testing.T, repo jobsports.JobRepository, emit func(spec.DomainEvent)) (jobsusecases.AdminJobDeps, tenantports.QuotaRepository) {
	t.Helper()
	if emit == nil {
		emit = func(spec.DomainEvent) {}
	}
	quotas := tenancy.NewQuotaRepository(rows.DB(t))
	return jobsusecases.AdminJobDeps{Repo: repo, Canceler: jobsusecases.NewCanceler(repo, quotas, emit)}, quotas
}

// 取り消しが減算を飛ばすと、取り消した Job の枠が戻らず、テナントは上限に達した後で
// 投入できなくなる。拒否した取り消しまで枠を戻すと、実行中の Job の数より使用量が少なくなる。
//
//spec:covers REQ-JOBS-013: 取り消しを受理すると active_jobs の使用量を一つ減らし、終端の Job の取り消しは使用量を変えない。
func TestCancelJobForAdmin_ReleasesTheActiveJobsQuota(t *testing.T) {
	repo := newJobRepository(t)
	var emitted []spec.DomainEvent
	deps, quotas := adminCancelDepsWithQuotas(t, repo, func(e spec.DomainEvent) { emitted = append(emitted, e) })
	enqueuer := jobsusecases.NewEnqueuer(repo, quotas, func(spec.DomainEvent) {})
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	enqueue := func() *jobsdomain.Job {
		t.Helper()
		job, err := enqueuer.Enqueue(ctx, jobsports.EnqueueInput{TenantID: tenantA, Kind: jobsdomain.KindNoopEcho, Params: json.RawMessage(`{}`)}, now)
		if err != nil {
			t.Fatal(err)
		}
		return job
	}
	target := enqueue()
	// 拒否が使用量を変えないことを、0 で止まる減算と区別するために、もう一件の枠を残す。
	enqueue()
	assertActiveJobs := func(want int) {
		t.Helper()
		usage, err := quotas.GetUsage(ctx, tenantA)
		if err != nil {
			t.Fatal(err)
		}
		if usage.ActiveJobs != want {
			t.Fatalf("active_jobs usage = %d, want %d", usage.ActiveJobs, want)
		}
	}
	assertActiveJobs(2)

	if _, err := jobsusecases.CancelJobForAdmin(ctx, deps, target.ID, jobsusecases.TenantScope{TenantID: tenantA}, now); err != nil {
		t.Fatal(err)
	}
	assertActiveJobs(1)
	if len(emitted) != 1 {
		t.Fatalf("emitted %d events, want exactly JobCanceled", len(emitted))
	}

	if _, err := jobsusecases.CancelJobForAdmin(ctx, deps, target.ID, jobsusecases.TenantScope{TenantID: tenantA}, now); !errors.Is(err, jobsports.ErrJobAlreadyTerminal) {
		t.Fatalf("second cancel err = %v, want ErrJobAlreadyTerminal", err)
	}
	assertActiveJobs(1)
	if len(emitted) != 1 {
		t.Fatalf("a refused cancel emitted %d more events", len(emitted)-1)
	}
}

// 取り消しは active_jobs の減算と JobCanceled の発行を省けないよう、三つの依存のどれかが欠けた組み立てを拒否する。
func TestNewCancelerRejectsAMissingDependency(t *testing.T) {
	repo := newJobRepository(t)
	quotas := tenancy.NewQuotaRepository(rows.DB(t))
	emit := func(spec.DomainEvent) {}
	for name, build := range map[string]func(){
		"保存先がない":   func() { jobsusecases.NewCanceler(nil, quotas, emit) },
		"クォータがない":  func() { jobsusecases.NewCanceler(repo, nil, emit) },
		"発行の関数がない": func() { jobsusecases.NewCanceler(repo, quotas, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("NewCanceler accepted a missing dependency, want a panic")
				}
			}()
			build()
		})
	}
}

// runLaneDefault は既定レーンの Runner を起動し、止める関数を返す。
func runLaneDefault(t *testing.T, repo jobsports.JobRepository, handlers *jobsusecases.HandlerRegistry, emit func(spec.DomainEvent), lease time.Duration) func() {
	t.Helper()
	runner := jobsusecases.NewRunner(
		jobsusecases.RunnerConfig{WorkerID: "worker-1", Lane: jobsdomain.LaneDefault, PollInterval: 5 * time.Millisecond, LeaseDuration: lease},
		jobsusecases.RunnerDeps{Repo: repo, Handlers: handlers, Emit: emit},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	return func() { cancel(); <-done }
}

//spec:covers EX-JOBS-013-01: queued の Job を取り消すと canceled になって JobCanceled が発行され、その後 `worker` が取得を繰り返してもハンドラーは呼ばれず running にも再試行にも戻らない。
func TestCancelJobForAdmin_AQueuedJobNeverRuns(t *testing.T) {
	repo := newJobRepository(t)
	job := enqueueTestJob(t, repo, jobsdomain.DefaultMaxAttempts)
	var emitted []spec.DomainEvent
	deps := adminCancelDeps(t, repo, func(e spec.DomainEvent) { emitted = append(emitted, e) })
	if _, err := jobsusecases.CancelJobForAdmin(context.Background(), deps, job.ID, jobsusecases.TenantScope{TenantID: tenantA}, pgtest.Now()); err != nil {
		t.Fatalf("CancelJobForAdmin() error = %v", err)
	}
	if len(emitted) != 1 {
		t.Fatalf("emitted %d events, want exactly JobCanceled", len(emitted))
	}
	if _, ok := emitted[0].(*jobsdomain.JobCanceled); !ok {
		t.Fatalf("emitted %T, want *domain.JobCanceled", emitted[0])
	}

	handlers := jobsusecases.NewHandlerRegistry()
	invoked := make(chan struct{}, 1)
	handlers.Register(jobsdomain.KindNoopEcho, func(context.Context, *jobsdomain.Job) (json.RawMessage, error) {
		invoked <- struct{}{}
		return json.RawMessage(`{}`), nil
	})
	rec := &eventRecorder{}
	polls := make(chan struct{}, 2)
	stop := runLaneDefault(t, claimObserver{JobRepository: repo, polls: polls}, handlers, rec.record, time.Minute)
	waitForPoll(t, polls)
	waitForPoll(t, polls)
	stop()

	select {
	case <-invoked:
		t.Fatal("the handler ran a canceled job")
	default:
	}
	if counts := rec.typeCounts(); len(counts) != 0 {
		t.Fatalf("worker emitted %v for a canceled job, want nothing", counts)
	}
	got, err := repo.Get(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != jobsdomain.StatusCanceled || got.Attempts != 0 {
		t.Fatalf("Status = %q Attempts = %d, want canceled and never attempted", got.Status, got.Attempts)
	}
}

// 取り消しはリースを解放するので、実行中の worker の次のハートビートはリースの喪失を
// 知る。ハンドラーがそこで止まらなければ、取り消した Job の副作用を最後まで起こす。
//
//spec:covers EX-JOBS-013-02: running の Job の取り消しは受理され、リースを失ったハンドラーは次のハートビートで実行コンテキストを取り消されて中断し、Job は canceled のまま残る。
func TestCancelJobForAdmin_ARunningJobsHandlerStopsAtItsNextReport(t *testing.T) {
	repo := newJobRepository(t)
	job := enqueueTestJob(t, repo, jobsdomain.DefaultMaxAttempts)
	handlers := jobsusecases.NewHandlerRegistry()
	started := make(chan struct{})
	interrupted := make(chan struct{})
	handlers.Register(jobsdomain.KindNoopEcho, func(ctx context.Context, _ *jobsdomain.Job) (json.RawMessage, error) {
		close(started)
		select {
		case <-ctx.Done():
			close(interrupted)
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
			return json.RawMessage(`{"finished":true}`), nil
		}
	})
	rec := &eventRecorder{}
	metrics := &fakeJobsMetrics{}
	// ハートビートはリース期間の 3 分の 1 ごとに送られる。
	runner := jobsusecases.NewRunner(
		jobsusecases.RunnerConfig{WorkerID: "worker-1", Lane: jobsdomain.LaneDefault, PollInterval: 5 * time.Millisecond, LeaseDuration: 30 * time.Millisecond},
		jobsusecases.RunnerDeps{Repo: repo, Handlers: handlers, Emit: rec.record, Metrics: metrics},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler never started")
	}

	canceled, err := jobsusecases.CancelJobForAdmin(context.Background(), adminCancelDeps(t, repo, nil), job.ID, jobsusecases.TenantScope{TenantID: tenantA}, pgtest.Now())
	if err != nil {
		t.Fatalf("CancelJobForAdmin() on a running job error = %v", err)
	}
	if canceled.Status != jobsdomain.StatusCanceled {
		t.Fatalf("Status = %q, want canceled", canceled.Status)
	}
	select {
	case <-interrupted:
	case <-time.After(time.Second):
		t.Fatal("the handler kept running after its job was canceled")
	}
	// 中断した実行を待ち切ってから、何も報告しなかったことを見る。
	cancel()
	<-done
	if outcomes := metrics.durationOutcomes(); len(outcomes) != 0 {
		t.Fatalf("worker recorded %v for an execution it no longer owned", outcomes)
	}
	got, err := repo.Get(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != jobsdomain.StatusCanceled {
		t.Fatalf("Status after the handler stopped = %q, want canceled", got.Status)
	}
	if counts := rec.typeCounts(); counts["JobSucceeded"] != 0 || counts["JobFailed"] != 0 {
		t.Fatalf("worker recorded an outcome for a canceled job: %v", counts)
	}
}

//spec:covers REQ-JOBS-013: 他テナントの Job は取り消せず、存在しないものとして扱う。
func TestCancelJobForAdmin_HidesOtherTenants(t *testing.T) {
	repo, base := seedAdminJobs(t)
	ctx := context.Background()
	deps := adminCancelDeps(t, repo, nil)

	all, err := jobsusecases.ListJobsForAdmin(ctx, deps, jobsusecases.ListJobsInput{Scope: jobsusecases.TenantScope{AllTenants: true}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var foreign *jobsdomain.Job
	for _, j := range all {
		if j.TenantID == tenantB {
			foreign = j
		}
	}

	if _, err := jobsusecases.CancelJobForAdmin(ctx, deps, foreign.ID, jobsusecases.TenantScope{TenantID: tenantA}, base); !errors.Is(err, jobsports.ErrJobNotFound) {
		t.Fatalf("cross-tenant cancel: err = %v, want ErrJobNotFound", err)
	}
	got, err := repo.Get(ctx, foreign.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != jobsdomain.StatusQueued {
		t.Fatalf("a refused cross-tenant cancel changed the job to %q", got.Status)
	}
}
