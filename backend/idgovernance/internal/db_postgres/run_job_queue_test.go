package db_postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	igpostgres "github.com/ambi/idmagic/backend/idgovernance/internal/db_postgres"
	igdomain "github.com/ambi/idmagic/backend/idgovernance/internal/domain"
	"github.com/ambi/idmagic/backend/idmanagement"
	"github.com/ambi/idmagic/backend/jobs"
	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	"github.com/ambi/idmagic/backend/tenancy"
)

// postgresRunJobQueue は、組み立て地点と同じく、Jobs と使用量を呼び出し側の Tx に結ぶ投入の操作である。
func postgresRunJobQueue(db *pgxpool.Pool) igpostgres.RunJobQueue {
	return igpostgres.RunJobQueue{Pool: db, EnqueuerInTx: enqueuerInTx, Emit: func(spec.DomainEvent) {}}
}

func enqueuerInTx(tx pgx.Tx, emit func(spec.DomainEvent)) jobsports.Enqueuer {
	return jobs.NewEnqueuerInTx(tx, tenancy.QuotaRepositoryInTx(tx), emit)
}

type queuedRun struct {
	tenantID, workflowID, runID string
	input                       jobsports.EnqueueInput
}

// seedQueuedRun は、ジョブのない queued の実行を一つ保存する。
func seedQueuedRun(t *testing.T, db *pgxpool.Pool) queuedRun {
	t.Helper()
	ctx := context.Background()
	tenant := pgfixtures.SeedTenant(t, db)
	now := pgfixtures.TestClock()
	workflowID := pgfixtures.NewUUID(t)
	enabledRevision := int64(1)
	if err := (&igpostgres.LifecycleWorkflowRepository{Pool: db}).Save(ctx, &igdomain.LifecycleWorkflow{
		ID: workflowID, TenantID: tenant.ID, Name: "Workflow " + workflowID[:8], Status: igdomain.LifecycleWorkflowEnabled,
		CurrentRevision: 1, EnabledRevision: &enabledRevision, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed workflow: %v", err)
	}
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	run := &igdomain.WorkflowRun{
		ID: pgfixtures.NewUUID(t), TenantID: tenant.ID, WorkflowID: workflowID, Revision: 1, SourceOccurrenceID: pgfixtures.NewUUID(t),
		TargetUserID: user.ID, TriggerKind: igdomain.WorkflowTriggerUserCreated,
		Actions: []igdomain.WorkflowAction{{Kind: igdomain.WorkflowActionDisableUser}}, Status: igdomain.WorkflowRunQueued, TriggeredAt: now,
	}
	steps := []igdomain.WorkflowStep{{RunID: run.ID, Index: 0, Action: run.Actions[0], Outcome: igdomain.WorkflowStepPending}}
	if created, err := (&igpostgres.LifecycleWorkflowRunRepository{Pool: db}).SaveRun(ctx, run, steps); err != nil || !created {
		t.Fatalf("SaveRun = (%v, %v)", created, err)
	}
	dedup := "lifecycle-workflow-run:" + run.ID
	return queuedRun{tenantID: tenant.ID, workflowID: workflowID, runID: run.ID, input: jobsports.EnqueueInput{
		TenantID: tenant.ID, Kind: jobsdomain.KindNoopEcho, Params: []byte(`{}`), DedupKey: &dedup,
	}}
}

func tenantJobs(t *testing.T, db *pgxpool.Pool, tenantID string) []*jobsdomain.Job {
	t.Helper()
	got, err := jobs.NewPostgresModule(db).Repo.ListByTenantAndKinds(context.Background(), tenantID, []jobsdomain.JobKind{jobsdomain.KindNoopEcho}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func storedRun(t *testing.T, db *pgxpool.Pool, r queuedRun) *igdomain.WorkflowRun {
	t.Helper()
	got, err := (&igpostgres.LifecycleWorkflowRunRepository{Pool: db}).FindRun(context.Background(), r.tenantID, r.runID)
	if err != nil || got == nil {
		t.Fatalf("FindRun = (%+v, %v)", got, err)
	}
	return got
}

// 取り消しの Tx が実行の行を更新して未確定の間に投入を始めると、投入は取り消しの確定を待ち、取り消された実行を見て
// Job を作らない。待ち合わせは、投入がロックを待っていることを pg_stat_activity で確かめてから確定する。
//
//spec:covers EX-IDGOVERNANCE-004-03: 走査の後に取り消しが投入より先に確定すると、PostgreSQL の Tx の確定順のもとで Job はキューに作られず、実行は job_id のない canceled のまま残ること。
func TestRunJobQueueWaitsForAnUncommittedCancelAndEnqueuesNothing(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	r := seedQueuedRun(t, db)

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if canceled, err := igpostgres.New(tx).CancelQueuedLifecycleWorkflowRuns(ctx, igpostgres.CancelQueuedLifecycleWorkflowRunsParams{TenantID: r.tenantID, WorkflowID: r.workflowID}); err != nil || len(canceled) != 1 {
		t.Fatalf("cancel in the open transaction = (%d, %v)", len(canceled), err)
	}
	type result struct {
		attached bool
		err      error
	}
	done := make(chan result, 1)
	go func() {
		attached, err := postgresRunJobQueue(db).EnqueueRunJob(ctx, r.tenantID, r.runID, r.input, pgfixtures.TestClock())
		done <- result{attached, err}
	}()
	waitForBlockedOnRun(t, db)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if got := <-done; got.err != nil || got.attached {
		t.Fatalf("EnqueueRunJob after the cancel committed = (%v, %v), want (false, nil)", got.attached, got.err)
	}
	if got := tenantJobs(t, db, r.tenantID); len(got) != 0 {
		t.Fatalf("jobs = %d, want none for a run canceled first", len(got))
	}
	if got := storedRun(t, db, r); got.Status != igdomain.WorkflowRunCanceled || got.JobID != nil {
		t.Fatalf("run = %+v, want canceled without job_id", got)
	}
}

// 投入が Tx の中で失敗すると、すでに書いた Job と使用量はロールバックし、実行は関連付けのない queued のまま残り、
// JobEnqueued を発行しない。次の投入は Job を一つだけ作って関連付ける。
//
//spec:covers EX-IDGOVERNANCE-004-02: PostgreSQL で投入が確定の前に失敗すると Job が残らず、WorkflowRun は job_id のない queued のまま残り、再走査で重複しない Job を関連付けること。
func TestRunJobQueueRollsBackAFailedEnqueue(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	r := seedQueuedRun(t, db)
	var emitted []spec.DomainEvent
	failing := igpostgres.RunJobQueue{
		Pool: db, Emit: func(event spec.DomainEvent) { emitted = append(emitted, event) },
		EnqueuerInTx: func(tx pgx.Tx, emit func(spec.DomainEvent)) jobsports.Enqueuer {
			return failAfterEnqueue{Enqueuer: enqueuerInTx(tx, emit)}
		},
	}
	if attached, err := failing.EnqueueRunJob(ctx, r.tenantID, r.runID, r.input, pgfixtures.TestClock()); !errors.Is(err, errAfterEnqueue) || attached {
		t.Fatalf("failing EnqueueRunJob = (%v, %v), want the failure", attached, err)
	}
	if got := tenantJobs(t, db, r.tenantID); len(got) != 0 {
		t.Fatalf("jobs after the failed enqueue = %d, want the insert rolled back", len(got))
	}
	if got := storedRun(t, db, r); got.Status != igdomain.WorkflowRunQueued || got.JobID != nil {
		t.Fatalf("run after the failed enqueue = %+v, want queued without job_id", got)
	}
	if len(emitted) != 0 {
		t.Fatalf("events after the failed enqueue = %v, want JobEnqueued discarded", emitted)
	}

	if attached, err := postgresRunJobQueue(db).EnqueueRunJob(ctx, r.tenantID, r.runID, r.input, pgfixtures.TestClock()); err != nil || !attached {
		t.Fatalf("EnqueueRunJob after the failure = (%v, %v), want attached", attached, err)
	}
	got := tenantJobs(t, db, r.tenantID)
	if len(got) != 1 {
		t.Fatalf("jobs after the retry = %d, want one", len(got))
	}
	if run := storedRun(t, db, r); run.JobID == nil || *run.JobID != got[0].ID {
		t.Fatalf("run after the retry = %+v, want job %s", run, got[0].ID)
	}
}

var errAfterEnqueue = errors.New("failure after the job row was written")

// failAfterEnqueue は、Job の行と使用量を書いた後で失敗する投入器である。
type failAfterEnqueue struct{ jobsports.Enqueuer }

func (f failAfterEnqueue) Enqueue(ctx context.Context, input jobsports.EnqueueInput, now time.Time) (*jobsdomain.Job, error) {
	if _, err := f.Enqueuer.Enqueue(ctx, input, now); err != nil {
		return nil, err
	}
	return nil, errAfterEnqueue
}

func waitForBlockedOnRun(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var blocked int
		if err := db.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND query LIKE '%lifecycle_workflow_runs%'`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the enqueue never waited for the uncommitted cancel")
}
