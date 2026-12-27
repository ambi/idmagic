package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/observability/testing_tracing"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const remoteParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

// enqueueEcho は、本番と同じ投入器で noop_echo のジョブを保存する。
// 投入の権限は対象ではないので、ジョブを投入する管理操作を省く。
func (s *workerStack) enqueueEcho(ctx context.Context, t *testing.T, params string) *jobsdomain.Job {
	t.Helper()
	enqueuer := jobs.NewEnqueuer(s.deps.Jobs.Repo, s.deps.Tenancy.QuotaRepo, func(spec.DomainEvent) {})
	job, err := enqueuer.Enqueue(ctx, jobsports.EnqueueInput{
		TenantID: s.tenantID, Kind: jobsdomain.KindNoopEcho, Params: json.RawMessage(params), MaxAttempts: 2,
	}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func (s *workerStack) waitForSuccess(t *testing.T, jobID string) {
	t.Helper()
	var got *jobsdomain.Job
	eventually(t, 20*time.Second, func() bool {
		var err error
		got, err = s.deps.Jobs.Repo.Get(s.tenantCtx, jobID)
		return err == nil && got.Status == jobsdomain.StatusSucceeded
	}, func() string { return "the job did not succeed" })
}

// runUntilSuccess は、handlers だけを持つ Runner を、jobID が成功するまで動かし、実行中のジョブを終えて止める。
// データベースはほかのテストと共有するので、先に残っているジョブを取り除く。
func (s *workerStack) runUntilSuccess(t *testing.T, handlers *jobs.HandlerRegistry, jobID string) {
	t.Helper()
	if _, err := s.db.Exec(t.Context(), `UPDATE jobs SET status = 'canceled' WHERE id <> $1 AND status IN ('queued', 'running')`, jobID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runner := jobs.NewRunner(jobs.RunnerConfig{
		WorkerID: "tracing-worker", Lane: jobsdomain.LaneDefault, PollInterval: 10 * time.Millisecond, Concurrency: 1,
		BackoffBase: time.Millisecond, BackoffCap: time.Millisecond,
	}, jobs.RunnerDeps{Repo: s.deps.Jobs.Repo, Handlers: handlers, QuotaRepo: s.deps.Tenancy.QuotaRepo})
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	s.waitForSuccess(t, jobID)
	cancel()
	<-done
}

// 投入する組み立てと実行する組み立てを分け、PostgreSQL のジョブだけを介してつなぐ。
//
//spec:covers REQ-SYSTEM-039: リモート親から投入と PostgreSQL までが一つのトレースになり、別の worker の実行と再試行が投入へ link する。
//spec:covers REQ-SYSTEM-040: ジョブのパラメーター、テナントの識別子、ハンドラーのエラーの本文をスパンに含めない。
func TestJobRunsLinkToTheEnqueueStoredInPostgres(t *testing.T) {
	recorder := testing_tracing.Start(t)
	producer, consumer := newWorkerStack(t, nil), newWorkerStack(t, nil)

	requestCtx := otel.GetTextMapPropagator().Extract(producer.tenantCtx, propagation.MapCarrier{"traceparent": remoteParent})
	requestCtx, request := tracing.StartChild(requestCtx, trace.SpanKindServer, "POST /import")
	job := producer.enqueueEcho(requestCtx, t, `{"value":"secret-param"}`)
	request.End(nil)

	attempts := 0
	handlers := jobs.NewHandlerRegistry()
	handlers.Register(jobsdomain.KindNoopEcho, func(ctx context.Context, job *jobsdomain.Job) (json.RawMessage, error) {
		attempts++
		if attempts == 1 {
			return nil, errors.New("secret-handler-error")
		}
		_, err := consumer.deps.Tenancy.TenantRepo.FindByID(ctx, job.TenantID)
		return job.Params, err
	})
	consumer.runUntilSuccess(t, handlers, job.ID)

	server := recorder.One(t, "POST /import")
	enqueue := recorder.One(t, "enqueue noop_echo")
	insert := recorder.One(t, "postgresql InsertJob")
	if server.SpanContext().TraceID().String() != "0af7651916cd43dd8448eb211c80319c" ||
		enqueue.Parent().SpanID() != server.SpanContext().SpanID() || insert.Parent().SpanID() != enqueue.SpanContext().SpanID() {
		t.Errorf("request, enqueue and insert are not one chain:\n%s", recorder.Dump())
	}
	runs := recorder.Named("process noop_echo")
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want 2:\n%s", len(runs), recorder.Dump())
	}
	for i, want := range []struct{ outcome, retry string }{{"retried", "0"}, {"succeeded", "1"}} {
		run := runs[i]
		if run.Parent().IsValid() || run.SpanContext().TraceID() == server.SpanContext().TraceID() {
			t.Errorf("run %d continues the request trace", i)
		}
		if links := run.Links(); len(links) != 1 || links[0].SpanContext.SpanID() != enqueue.SpanContext().SpanID() ||
			links[0].SpanContext.TraceID() != enqueue.SpanContext().TraceID() {
			t.Errorf("run %d links = %v", i, links)
		}
		if got := testing_tracing.Attribute(run, "job.outcome"); got != want.outcome {
			t.Errorf("run %d outcome = %q, want %q", i, got, want.outcome)
		}
		if got := testing_tracing.Attribute(run, "job.retry_attempt"); got != want.retry {
			t.Errorf("run %d retry = %q, want %q", i, got, want.retry)
		}
	}
	if complete := recorder.One(t, "postgresql CompleteJob"); complete.Parent().SpanID() != runs[1].SpanContext().SpanID() {
		t.Error("completing the job is not part of its run")
	}
	if polls := recorder.Named("postgresql ClaimJobs"); len(polls) != 0 {
		t.Errorf("idle polling recorded %d spans", len(polls))
	}
	dump := recorder.Dump()
	for _, forbidden := range []string{"secret", producer.tenantID, job.ID} {
		if strings.Contains(dump, forbidden) {
			t.Errorf("spans contain %q", forbidden)
		}
	}
}

//spec:covers REQ-SYSTEM-040: 保存された文脈が壊れていても、ジョブは成功する。
func TestJobWithABrokenTraceParentStillSucceeds(t *testing.T) {
	recorder := testing_tracing.Start(t)
	stack := newWorkerStack(t, nil)
	job := stack.enqueueEcho(stack.tenantCtx, t, `{}`)
	if _, err := stack.db.Exec(t.Context(), `UPDATE jobs SET trace_parent = 'broken' WHERE id = $1`, job.ID); err != nil {
		t.Fatal(err)
	}
	handlers := jobs.NewHandlerRegistry()
	handlers.Register(jobsdomain.KindNoopEcho, jobs.NoopEchoHandler)
	stack.runUntilSuccess(t, handlers, job.ID)
	if links := recorder.One(t, "process noop_echo").Links(); len(links) != 0 {
		t.Errorf("links = %v", links)
	}
}

// runWorkerUntil は、正式な入口の RunWorker を起動し、ready の後に SIGTERM で止める。
func runWorkerUntil(t *testing.T, observability string, ready func()) {
	t.Helper()
	env := cleartexttest.StaticEnv(t)
	env["PERSISTENCE"], env["DATABASE_URL"] = "postgres", pgtest.Require(t).Config().ConnString()
	env["KEY_PROVIDER"], env["ADDR"] = "local", "127.0.0.1:0"
	env["OBSERVABILITY"], env["JOB_POLL_INTERVAL"] = observability, "10ms"
	for key, value := range env {
		t.Setenv(key, value)
	}
	done := make(chan error, 1)
	go func() { done <- RunWorker() }()
	ready()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the worker did not stop")
	}
}

//spec:covers REQ-SYSTEM-039: 正式な worker は otel のときだけスパンを送り、終了時に残りを送信し、定期処理を独立したトレースにする。
func TestRunWorkerExportsSpansOnlyWithOtel(t *testing.T) {
	stack := newWorkerStack(t, nil)
	for _, observability := range []string{"noop", "otel"} {
		t.Run(observability, func(t *testing.T) {
			collector := testing_tracing.StartCollector(t)
			job := stack.enqueueEcho(stack.tenantCtx, t, `{}`)
			const traceParent = "00-11111111111111111111111111111111-2222222222222222-01"
			if _, err := stack.db.Exec(t.Context(), `UPDATE jobs SET trace_parent = $2 WHERE id = $1`, job.ID, traceParent); err != nil {
				t.Fatal(err)
			}
			runWorkerUntil(t, observability, func() { stack.waitForSuccess(t, job.ID) })
			if observability == "noop" {
				if spans := collector.Named(""); len(spans) != 0 {
					t.Fatalf("noop exported:\n%s", collector.Dump())
				}
				return
			}
			runs := collector.Named("process noop_echo")
			if len(runs) != 1 || runs[0].Service != "idmagic-worker" || !slices.Equal(runs[0].LinkedSpanIDs(), []string{"2222222222222222"}) {
				t.Fatalf("runs:\n%s", collector.Dump())
			}
			sweeps := collector.Named("worker ephemeral-sweep")
			if len(sweeps) == 0 || len(sweeps[0].GetParentSpanId()) != 0 || len(collector.ChildrenOf(sweeps[0])) == 0 {
				t.Errorf("the ephemeral sweep is not a trace with PostgreSQL children:\n%s", hex.EncodeToString(runs[0].GetTraceId()))
			}
		})
	}
}

//spec:covers REQ-SYSTEM-040: コレクターへ接続できなくても、ジョブは成功し、worker は正常に終わる。
func TestRunWorkerWithoutACollectorStillRunsJobs(t *testing.T) {
	stack := newWorkerStack(t, nil)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	// 送信の再試行を短く打ち切り、終了時の送信の期限まで待たない。
	t.Setenv("OTEL_BSP_EXPORT_TIMEOUT", "200")
	t.Setenv("OTEL_BSP_SCHEDULE_DELAY", "10")
	job := stack.enqueueEcho(stack.tenantCtx, t, `{}`)
	runWorkerUntil(t, "otel", func() { stack.waitForSuccess(t, job.ID) })
}
