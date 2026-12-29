package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/resilience"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// RunnerConfig holds the tunables for a worker's poll loop, plus the
// Lane it claims. Zero values fall back to the defaults (see
// withDefaults); Lane has no default and must be a valid domain.ExecutionLane
// (NewRunner panics otherwise, a startup-time programmer error).
type RunnerConfig struct {
	WorkerID      string
	Lane          jobsdomain.ExecutionLane
	PollInterval  time.Duration
	Concurrency   int
	LeaseDuration time.Duration
	BackoffBase   time.Duration
	BackoffCap    time.Duration
}

func (c RunnerConfig) withDefaults() RunnerConfig {
	if c.PollInterval <= 0 {
		c.PollInterval = 2 * time.Second
	}
	if c.Concurrency <= 0 {
		c.Concurrency = 4
	}
	if c.LeaseDuration <= 0 {
		c.LeaseDuration = 5 * time.Minute
	}
	if c.BackoffBase <= 0 {
		c.BackoffBase = jobsdomain.DefaultBackoffBase
	}
	if c.BackoffCap <= 0 {
		c.BackoffCap = jobsdomain.DefaultBackoffCap
	}
	return c
}

// RunnerDeps are the dependencies for Runner.
type RunnerDeps struct {
	Repo     jobsports.JobRepository
	Handlers *HandlerRegistry
	Emit     func(spec.DomainEvent)
	// Now returns the current time; defaults to clock.Now() when nil.
	// Tests inject a fixed/controllable clock.
	Now func() time.Time
	// RandomDelay は 0 以上上限以下の待ち時間を返す。並行呼び出し可能な関数を渡す。
	// nil なら resilience.RandomDelay を使う。
	RandomDelay func(time.Duration) time.Duration
	// Metrics records lane-scoped observability signals. Nil is
	// valid and records nothing.
	Metrics JobsMetrics
	// QuotaRepo frees the tenant's active_jobs Hard Quota slot when a Job
	// reaches a terminal state. The increment side lives in
	// Enqueue. nil skips enforcement (wiring gaps in tests/tools); production
	// bootstrap always sets it.
	QuotaRepo tenantports.QuotaRepository
}

// decrementActiveJobsQuota frees one active_jobs quota slot for tenantID.
// nil QuotaRepo is a no-op; a decrement failure is logged, not propagated,
// since the Job's own terminal state transition has already committed by the
// time this runs (mirrors this package's existing "log, don't fail an
// already-committed step" treatment of side-channel errors).
func decrementActiveJobsQuota(ctx context.Context, quotaRepo tenantports.QuotaRepository, tenantID string) {
	if quotaRepo == nil {
		return
	}
	if err := quotaRepo.Decrement(ctx, tenantID, tenancydomain.ResourceActiveJobs, 1); err != nil {
		logging.Error(ctx, "quota: failed to decrement active_jobs on a terminal job", "error", err, "tenant_id", tenantID)
	}
}

// Runner is the worker pool: it polls JobRepository for claimable
// Jobs, executes up to Concurrency of them at once, heartbeats in-flight
// leases, and applies retry-with-backoff or dead-letter on failure.
type Runner struct {
	cfg  RunnerConfig
	deps RunnerDeps
	sem  chan struct{}
	wg   sync.WaitGroup
}

// NewRunner panics if cfg.Lane is not a valid domain.ExecutionLane: a Runner
// with no lane, or an unrecognized one, can never claim anything and is a
// worker misconfiguration caught at startup, matching
// HandlerRegistry.Register's panic-on-invalid-JobKind precedent.
func NewRunner(cfg RunnerConfig, deps RunnerDeps) *Runner {
	if !cfg.Lane.Valid() {
		panic(fmt.Sprintf("jobs: cannot start Runner with invalid ExecutionLane %q", cfg.Lane))
	}
	cfg = cfg.withDefaults()
	if deps.Now == nil {
		deps.Now = clock.Now
	}
	if deps.RandomDelay == nil {
		deps.RandomDelay = resilience.RandomDelay
	}
	return &Runner{cfg: cfg, deps: deps, sem: make(chan struct{}, cfg.Concurrency)}
}

// Run polls until ctx is canceled, then stops claiming new Jobs and blocks
// until all in-flight executions finish. This is the drain half of
// the caller (cmd/idmagic-worker) decides how long to wait for Run to return
// before giving up and letting the process exit, at which point any
// still-unfinished Job's lease expires naturally and another worker reclaims
// it (JobLeaseExclusivity survives a hard kill).
func (rn *Runner) Run(ctx context.Context) error {
	ticker := time.NewTicker(rn.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			rn.wg.Wait()
			return ctx.Err()
		case <-ticker.C:
			rn.poll(ctx)
		}
	}
}

func (rn *Runner) poll(ctx context.Context) {
	available := cap(rn.sem) - len(rn.sem)
	if available <= 0 {
		return
	}
	now := rn.deps.Now()
	claimed, err := rn.deps.Repo.ClaimBatch(ctx, rn.cfg.WorkerID, rn.cfg.Lane, available, rn.cfg.LeaseDuration, now)
	if err != nil {
		logging.Warn(ctx, "jobs: claim batch failed", "error", err)
		return
	}
	for _, job := range claimed {
		emit(rn.deps.Emit, &jobsdomain.JobStarted{
			At: now, JobID: job.ID, TenantID: job.TenantID,
			WorkerID: rn.cfg.WorkerID, Attempt: job.Attempts,
		})
		if latency := now.Sub(job.RunAt); latency > 0 {
			rn.jobsMetrics().RecordJobClaimLatency(rn.cfg.Lane, latency)
		}
		rn.sem <- struct{}{}
		rn.wg.Add(1)
		// Deliberately context.Background() inside execute, not ctx:
		// in-flight work must not be aborted the moment drain begins. See
		// Run's doc comment for how the process eventually gives up.
		go func(job *jobsdomain.Job) { //nolint:gosec,contextcheck // G118: detached on purpose so drain doesn't abort in-flight jobs
			defer rn.wg.Done()
			defer func() { <-rn.sem }()
			rn.execute(context.Background(), job)
		}(job)
	}
}

func (rn *Runner) execute(ctx context.Context, job *jobsdomain.Job) {
	// ハンドラーの実行コンテキストは Job のテナントに固定する。worker はすべての
	// テナントの Job を実行するので、Job ごとに固定しなければハンドラーはどのテナントの範囲で
	// 動くかを決められず、テナントを読んだ時点で tenantports.TenantID が panic する。
	ctx = tenantports.WithTenantID(ctx, job.TenantID)
	ctx, span := tracing.StartJobRun(ctx, string(job.Kind), string(job.Lane), job.Attempts, job.TraceParent)
	defer span.End(nil)
	execCtx, cancelExecution := context.WithCancelCause(ctx)
	defer cancelExecution(nil)
	go rn.heartbeatLoop(execCtx, job, cancelExecution)

	handler, err := rn.deps.Handlers.Lookup(job.Kind)
	if err != nil {
		rn.fail(execCtx, span, job, err)
		return
	}
	// 実行時間は取得待ちの時間と別に測る。滞留が長いのか処理が重いのかは、
	// 片方だけを見ても区別できない。
	startedAt := rn.deps.Now()
	result, err := handler(execCtx, job)
	elapsed := rn.deps.Now().Sub(startedAt)
	if errors.Is(context.Cause(execCtx), jobsports.ErrJobLeaseLost) {
		// Job はもうこの worker のものではない。取り消しなら終端に、リースの失効なら
		// 別の worker の手にあるので、完了も失敗も報告しない。
		span.SetJobOutcome("lease_lost")
		return
	}
	if err != nil {
		rn.jobsMetrics().RecordJobDuration(rn.cfg.Lane, "failed", elapsed)
		rn.fail(execCtx, span, job, err)
		return
	}
	rn.jobsMetrics().RecordJobDuration(rn.cfg.Lane, "succeeded", elapsed)
	rn.complete(execCtx, span, job, result)
}

// heartbeatLoop はリースを延長し続ける。リースを失ったと分かったら（取り消し、
// またはリースの失効）、abandon でハンドラーの実行コンテキストを取り消して中断させる。
func (rn *Runner) heartbeatLoop(ctx context.Context, job *jobsdomain.Job, abandon context.CancelCauseFunc) {
	interval := rn.cfg.LeaseDuration / 3
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := rn.deps.Repo.Heartbeat(ctx, job.ID, rn.cfg.WorkerID, rn.cfg.LeaseDuration, rn.deps.Now()); err != nil {
				logging.Warn(ctx, "jobs: heartbeat failed, lease likely lost", "job_id", job.ID, "error", err)
				if errors.Is(err, jobsports.ErrJobLeaseLost) {
					abandon(err)
				}
				return
			}
		}
	}
}

func (rn *Runner) complete(ctx context.Context, span tracing.Span, job *jobsdomain.Job, result json.RawMessage) {
	now := rn.deps.Now()
	updated, err := rn.deps.Repo.Complete(ctx, job.ID, rn.cfg.WorkerID, result, now)
	if err != nil {
		if !errors.Is(err, jobsports.ErrJobLeaseLost) {
			logging.Warn(ctx, "jobs: complete failed", "job_id", job.ID, "error", err)
		}
		recordUnsettled(span, err)
		return
	}
	span.SetJobOutcome("succeeded")
	decrementActiveJobsQuota(ctx, rn.deps.QuotaRepo, updated.TenantID)
	emit(rn.deps.Emit, &jobsdomain.JobSucceeded{At: now, JobID: updated.ID, TenantID: updated.TenantID})
	rn.jobsMetrics().RecordJobOutcome(rn.cfg.Lane, "succeeded")
	rn.deps.Handlers.notifySettlement(ctx, updated)
}

// recordUnsettled は、結果を保存できなかった実行を記録する。リースを失った実行は別の worker が引き継ぐ。
func recordUnsettled(span tracing.Span, err error) {
	if errors.Is(err, jobsports.ErrJobLeaseLost) {
		span.SetJobOutcome("lease_lost")
		return
	}
	span.SetJobOutcome("unsettled")
	span.Fail(tracing.ErrorClass(err))
}

// fail decides retry vs. dead-letter (JobDeadLetterOnMaxAttempts) from the
// Job's Attempts as of the claim that is failing, computes backoff via
// domain.NextRetryRunAt when retrying, and emits JobFailed (always) plus
// JobRetried (only when a retry was scheduled).
func (rn *Runner) fail(ctx context.Context, span tracing.Span, job *jobsdomain.Job, handlerErr error) {
	now := rn.deps.Now()
	terminal := job.Attempts >= job.MaxAttempts
	outcome := jobsports.FailOutcome{Error: handlerErr.Error()}
	if terminal {
		outcome.NextStatus = jobsdomain.StatusFailed
	} else {
		outcome.NextStatus = jobsdomain.StatusQueued
		outcome.RunAt = jobsdomain.NextRetryRunAt(now, job.Attempts, rn.cfg.BackoffBase, rn.cfg.BackoffCap, rn.deps.RandomDelay)
	}

	updated, err := rn.deps.Repo.Fail(ctx, job.ID, rn.cfg.WorkerID, outcome, now)
	if err != nil {
		if !errors.Is(err, jobsports.ErrJobLeaseLost) {
			logging.Warn(ctx, "jobs: fail failed", "job_id", job.ID, "error", err)
		}
		recordUnsettled(span, err)
		return
	}
	span.Fail(tracing.ErrorClass(handlerErr))
	if terminal {
		span.SetJobOutcome("dead_lettered")
	} else {
		span.SetJobOutcome("retried")
	}

	if terminal {
		decrementActiveJobsQuota(ctx, rn.deps.QuotaRepo, updated.TenantID)
		// 配信不能の確定は運用者が最初に探すものなので、構造化ログにも残す。
		// tenant_id と job_id は調査の入口として必要だが、ラベルの基数が問題に
		// なるメトリクスの側には決して載せない (docs/design/observability/README.md)。
		// ハンドラーのエラー文は載せない。中身は投入側が決めるので、個人情報が
		// 混ざっていないことをここから主張できない。監査の JobFailed が持つ。
		logging.Warn(ctx, "jobs: job dead-lettered",
			"job_id", updated.ID, "tenant_id", updated.TenantID,
			"kind", string(updated.Kind), "lane", string(rn.cfg.Lane),
			"attempts", updated.Attempts, "max_attempts", updated.MaxAttempts)
	}
	emit(rn.deps.Emit, &jobsdomain.JobFailed{
		At: now, JobID: updated.ID, TenantID: updated.TenantID,
		Attempt: job.Attempts, Terminal: terminal, Error: handlerErr.Error(),
	})
	if !terminal {
		emit(rn.deps.Emit, &jobsdomain.JobRetried{
			At: now, JobID: updated.ID, TenantID: updated.TenantID,
			Attempt: job.Attempts, NextRunAt: outcome.RunAt,
		})
		rn.jobsMetrics().RecordJobRetry(rn.cfg.Lane)
	} else {
		rn.jobsMetrics().RecordJobOutcome(rn.cfg.Lane, "failed")
	}
	rn.deps.Handlers.notifySettlement(ctx, updated)
}
