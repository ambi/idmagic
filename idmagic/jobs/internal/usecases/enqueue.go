package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// EnqueueDeps are the dependencies for Enqueue.
type EnqueueDeps struct {
	Repo jobsports.JobRepository
	Emit func(spec.DomainEvent)
	// QuotaRepo enforces the tenant's Hard Quota on active_jobs. nil skips enforcement (wiring gaps in tests/tools);
	// production bootstrap always sets it.
	QuotaRepo tenantports.QuotaRepository
}

// enqueuer は ports.Enqueuer を Enqueue で実装する。
type enqueuer struct{ deps EnqueueDeps }

// NewEnqueuer は、repo へジョブを作り、quotas で active_jobs を確認し、emit で JobEnqueued を発行する投入器を返す。
// 三つとも REQ-JOBS-002 と REQ-TENANCY-013 が投入のたびに求める作用なので、どれかが nil なら
// 組み立ての誤りとして panic する。
func NewEnqueuer(repo jobsports.JobRepository, quotas tenantports.QuotaRepository, emit func(spec.DomainEvent)) jobsports.Enqueuer {
	if repo == nil || quotas == nil || emit == nil {
		panic("jobs: NewEnqueuer requires a job repository, a quota repository, and an event sink")
	}
	return enqueuer{deps: EnqueueDeps{Repo: repo, QuotaRepo: quotas, Emit: emit}}
}

func (e enqueuer) Enqueue(ctx context.Context, input jobsports.EnqueueInput, now time.Time) (*jobsdomain.Job, error) {
	return Enqueue(ctx, e.deps, input, now)
}

// Enqueue validates input and inserts a new Job (EnqueueJob,
// docs/modules/jobs/). It rejects unregistered JobKinds, applies
// domain.DefaultMaxAttempts when input.MaxAttempts is unset, defaults RunAt to
// now when unset, and emits JobEnqueued only when a new Job was actually
// created (not on a JobHandlerIdempotency dedup hit).
func Enqueue(ctx context.Context, deps EnqueueDeps, input jobsports.EnqueueInput, now time.Time) (enqueued *jobsdomain.Job, err error) {
	lane, ok := jobsdomain.LaneFor(input.Kind)
	if !ok {
		return nil, fmt.Errorf("jobs: invalid job kind %q", input.Kind)
	}
	input.Lane = lane
	if now.IsZero() {
		now = clock.Now()
	}
	if input.MaxAttempts <= 0 {
		input.MaxAttempts = jobsdomain.DefaultMaxAttempts
	}
	if input.RunAt.IsZero() {
		input.RunAt = now
	}
	input.Now = now
	ctx, span, traceParent := tracing.StartJobEnqueue(ctx, string(input.Kind), string(lane))
	defer func() { span.End(err) }()
	input.TraceParent = traceParent

	// Enqueue runs before the quota check (not after) because whether this
	// call actually creates a new Job is a JobHandlerIdempotency dedup
	// decision only the repository can make: a dedup hit must never consume
	// quota. A genuinely new Job that then fails the check is immediately
	// Canceled below so it doesn't linger as a counted-but-rejected row.
	job, created, err := deps.Repo.Enqueue(ctx, input)
	if err != nil {
		return nil, err
	}
	if !created {
		return job, nil
	}
	if deps.QuotaRepo != nil {
		quotaErr := deps.QuotaRepo.CheckAndIncrement(ctx, input.TenantID, tenancydomain.ResourceActiveJobs, 1)
		if qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](quotaErr); ok {
			emit(deps.Emit, &tenancydomain.QuotaExceeded{At: now, TenantID: input.TenantID, Resource: qErr.Resource, HardLimit: true})
			if _, cancelErr := deps.Repo.Cancel(ctx, job.ID, now); cancelErr != nil {
				logging.Error(ctx, "quota: failed to cancel job rejected by active_jobs quota", "error", cancelErr, "job_id", job.ID)
			}
		}
		if quotaErr != nil {
			return nil, quotaErr
		}
	}
	emit(deps.Emit, &jobsdomain.JobEnqueued{At: now, JobID: job.ID, TenantID: job.TenantID, Kind: job.Kind})
	return job, nil
}
