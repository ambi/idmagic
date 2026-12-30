package usecases

// Job のライフサイクルを状態遷移表から予測し、worker の実行役と管理者の取り消しで観測した結果と比べる。

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobspg "github.com/ambi/idmagic/idmagic/jobs/internal/db_postgres"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

//spec:covers REQ-JOBS-013: JobLifecycle の表のすべてのセルと乱数の操作列で、取得、報告、取り消しの結果、状態、イベントが表の予測と一致すること。
func TestJobLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/JobLifecycle.statemachine.json", Seed: 11201,
		New: func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newJobSubject(t) },
	}.Check(t)
}

type jobSubject struct {
	db     sharedpg.DB
	repo   *jobspg.JobRepository
	runner *Runner
	now    time.Time
	id     string

	mu     sync.Mutex
	events []string
}

func newJobSubject(t *testing.T) *jobSubject {
	t.Helper()
	s := &jobSubject{db: rows.DB(t), now: pgtest.Now()}
	s.repo = &jobspg.JobRepository{Pool: s.db}
	handlers := NewHandlerRegistry()
	// 取得したジョブは、テストの終わりまで実行中のままにする。報告は表の操作として別に起こす。
	finished := make(chan struct{})
	handlers.Register(jobsdomain.KindNoopEcho, func(context.Context, *jobsdomain.Job) (json.RawMessage, error) {
		<-finished
		return nil, nil
	})
	s.runner = NewRunner(
		RunnerConfig{WorkerID: "worker-1", Lane: jobsdomain.LaneDefault, LeaseDuration: time.Hour, Concurrency: 64},
		RunnerDeps{Repo: s.repo, Handlers: handlers, Emit: s.record, Now: func() time.Time { return s.now }},
	)
	t.Cleanup(func() {
		close(finished)
		s.runner.wg.Wait()
	})
	return s
}

// record は表の語彙のイベントだけを残す。JobFailed は再試行を残す失敗でも発行するので、
// 失敗を確定したものだけを表の JobFailed とする。
func (s *jobSubject) record(event spec.DomainEvent) {
	if failed, ok := event.(*jobsdomain.JobFailed); ok && !failed.Terminal {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event.EventType())
}

func (s *jobSubject) Seed(t *testing.T, state string) {
	t.Helper()
	ctx := t.Context()
	job, _, err := s.repo.Enqueue(ctx, jobsports.EnqueueInput{
		TenantID: rows.ID("tenant-a"), Kind: jobsdomain.KindNoopEcho, Lane: jobsdomain.LaneDefault,
		Params: json.RawMessage(`{}`), MaxAttempts: 3, RunAt: s.now, Now: s.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.id = job.ID
	if state == string(jobsdomain.StatusRunning) || state == string(jobsdomain.StatusSucceeded) || state == string(jobsdomain.StatusFailed) {
		if claimed, err := s.repo.ClaimBatch(ctx, "worker-1", jobsdomain.LaneDefault, 1, time.Hour, s.now); err != nil || len(claimed) != 1 {
			t.Fatalf("ClaimBatch = (%v, %v)", claimed, err)
		}
	}
	switch jobsdomain.JobStatus(state) {
	case jobsdomain.StatusQueued, jobsdomain.StatusRunning:
	case jobsdomain.StatusSucceeded:
		_, err = s.repo.Complete(ctx, s.id, "worker-1", json.RawMessage(`{}`), s.now)
	case jobsdomain.StatusFailed:
		_, err = s.repo.Fail(ctx, s.id, "worker-1", jobsports.FailOutcome{NextStatus: jobsdomain.StatusFailed, Error: "failed"}, s.now)
	case jobsdomain.StatusCanceled:
		_, err = s.repo.Cancel(ctx, s.id, s.now)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// jobConditions は、表の条件を今のジョブに成り立たせる更新である。
var jobConditions = map[string]string{
	"`run_at` に達した":    "UPDATE jobs SET run_at = $2 WHERE id = $1",
	"`run_at` の前":      "UPDATE jobs SET run_at = $2::timestamptz + interval '1 hour' WHERE id = $1",
	"リースの期限を過ぎた":       "UPDATE jobs SET lease_expires_at = $2::timestamptz - interval '1 minute' WHERE id = $1",
	"リースの期限の前":         "UPDATE jobs SET lease_expires_at = $2::timestamptz + interval '1 hour' WHERE id = $1",
	"`attempts` が上限未満": "UPDATE jobs SET max_attempts = attempts + 1, updated_at = $2 WHERE id = $1",
	"`attempts` が上限":   "UPDATE jobs SET max_attempts = attempts, updated_at = $2 WHERE id = $1",
}

func (s *jobSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	ctx := t.Context()
	if condition := cell.Outcome.Condition; condition != "" {
		statement, ok := jobConditions[condition]
		if !ok {
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", condition)
		}
		if _, err := s.db.Exec(ctx, statement, s.id, s.now); err != nil {
			t.Fatal(err)
		}
	}
	s.mu.Lock()
	s.events = nil
	s.mu.Unlock()
	refusal := ""
	job := s.job(t)
	_, span := tracing.StartJobRun(ctx, string(job.Kind), string(job.Lane), job.Attempts, "")
	defer span.End(nil)
	switch cell.Operation {
	case "取得":
		s.runner.poll(ctx)
	case "成功の報告":
		s.runner.complete(ctx, span, job, json.RawMessage(`{}`))
	case "失敗の報告":
		s.runner.fail(ctx, span, job, errors.New("handler failed"))
	case "取り消し":
		canceler := NewCanceler(s.repo, tenancy.NewPostgresModule(s.db).QuotaRepo, s.record)
		_, err := CancelJobForAdmin(ctx, AdminJobDeps{Repo: s.repo, Canceler: canceler}, s.id, TenantScope{TenantID: job.TenantID}, s.now)
		if errors.Is(err, jobsports.ErrJobAlreadyTerminal) {
			refusal = "409 job_not_cancelable"
		} else if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return testing_statematrix.Observation{State: string(s.job(t).Status), Refusal: refusal, Events: s.events}
}

func (s *jobSubject) job(t *testing.T) *jobsdomain.Job {
	t.Helper()
	job, err := s.repo.Get(t.Context(), s.id)
	if err != nil {
		t.Fatal(err)
	}
	return job
}
