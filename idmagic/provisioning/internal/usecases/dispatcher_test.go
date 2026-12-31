package usecases_test

// 主要ユースケース追跡: REQ-PROVISIONING-006。

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"

	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
)

type fakeEnqueuer struct {
	calls   []struct{ tenantID, dedupKey, taskID string }
	nextJob string
	err     error
}

// committedSeparately は、投入と関連付けをすぐに確定し、巻き戻さない。走査と関連付けの条件だけを確かめるテストと、
// 投入と関連付けを別々に確定する旧バージョンの worker を再現するテストが使う。
func committedSeparately(tasks provisioningports.ProvisioningTaskRepository, enqueuer provisioningusecases.Enqueuer) provisioningusecases.DispatchTransaction {
	return func(_ context.Context, run func(provisioningusecases.Enqueuer, provisioningusecases.JobAttacher) error) error {
		return run(enqueuer, tasks)
	}
}

func dispatcherConnections(t *testing.T) provisioningports.ProvisioningConnectionRepository {
	t.Helper()
	repo := stores(t).ConnectionRepo
	for _, id := range []string{rows.ID("app-1"), rows.ID("app-2")} {
		if found, err := repo.Find(t.Context(), testTenantID, id); err != nil {
			t.Fatal(err)
		} else if found != nil {
			continue
		}
		if err := repo.Register(t.Context(), activeConnection(id, provisioningdomain.ScopeAllUsers), "secret"); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

//spec:covers REQ-PROVISIONING-017: 隔離した接続のタスクが先頭のページを埋めても、正常な接続を走査して上限まで投入し、隔離したタスクは pending のまま残す。
func TestDispatchPendingTasks_SkipsQuarantineWithoutStarvingHealthyTasks(t *testing.T) {
	ctx := t.Context()
	connections := dispatcherConnections(t)
	conn, err := connections.Find(ctx, testTenantID, rows.ID("app-1"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	if err := conn.Quarantine("unavailable", now); err != nil {
		t.Fatal(err)
	}
	if err := testing_connections.Put(ctx, connections, conn); err != nil {
		t.Fatal(err)
	}
	dispatcherConnections(t)
	tasks := stores(t).TaskRepo
	for index, id := range []string{rows.ID("held-1"), rows.ID("held-2"), rows.ID("healthy")} {
		connectionID := rows.ID("app-1")
		if id == rows.ID("healthy") {
			connectionID = rows.ID("app-2")
		}
		_, err := tasks.Save(ctx, &provisioningdomain.ProvisioningTask{
			ID: id, TenantID: testTenantID, ConnectionID: connectionID, SourceType: provisioningdomain.SourceTypeUser,
			SourceID: id, SourceVersion: 1, Operation: provisioningdomain.OperationDelete, Status: provisioningdomain.TaskPending,
			CreatedAt: now.Add(time.Duration(index) * time.Microsecond), UpdatedAt: now,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	enqueuer := &fakeEnqueuer{nextJob: rows.ID("job-healthy")}
	recorder := &eventRecorder{}
	deps := provisioningusecases.DispatcherDeps{ConnectionRepo: connections, TaskRepo: tasks, InTransaction: committedSeparately(tasks, enqueuer), Emit: recorder.emit}
	count, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 1, now)
	if err != nil || count != 1 || len(enqueuer.calls) != 1 || enqueuer.calls[0].taskID != rows.ID("healthy") {
		t.Fatalf("count=%d calls=%v error=%v; want healthy task despite held pages", count, enqueuer.calls, err)
	}
	for _, id := range []string{rows.ID("held-1"), rows.ID("held-2")} {
		stored, err := tasks.Find(ctx, testTenantID, id)
		if err != nil || stored.Status != provisioningdomain.TaskPending || stored.JobID != nil {
			t.Fatalf("held task=%+v error=%v", stored, err)
		}
	}
	if got := recorder.types(); len(got) != 1 || got[0] != "ProvisioningTaskStarted" {
		t.Fatalf("events=%v; want only the healthy task's start", got)
	}
}

//spec:covers REQ-PROVISIONING-020: 初回の走査から遅れた関連付けは、別の worker が保留したタスクを古いジョブの in_flight に戻さない。
func TestDispatchPendingTasks_DelayedAttachDoesNotReviveSuspendedJob(t *testing.T) {
	ctx := t.Context()
	dispatcherConnections(t)
	tasks := stores(t).TaskRepo
	now := clock.Now()
	if _, err := tasks.Save(ctx, &provisioningdomain.ProvisioningTask{
		ID: rows.ID("held"), TenantID: testTenantID, ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser,
		SourceID: rows.ID("user"), SourceVersion: 1, Operation: provisioningdomain.OperationDelete, Status: provisioningdomain.TaskPending, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	enqueuer := racingEnqueuer{attach: func() {
		if changed, err := tasks.AttachJob(ctx, testTenantID, rows.ID("held"), rows.ID("job-1"), nil); err != nil || !changed {
			t.Fatalf("first attach=%v error=%v", changed, err)
		}
		if changed, err := tasks.Suspend(ctx, testTenantID, rows.ID("held"), rows.ID("job-1")); err != nil || !changed {
			t.Fatalf("suspend=%v error=%v", changed, err)
		}
	}}
	deps := provisioningusecases.DispatcherDeps{ConnectionRepo: dispatcherConnections(t), TaskRepo: tasks, InTransaction: committedSeparately(tasks, enqueuer)}
	if count, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 1, now); err != nil || count != 0 {
		t.Fatalf("delayed attach count=%d error=%v; want no reattachment", count, err)
	}
	stored, err := tasks.Find(ctx, testTenantID, rows.ID("held"))
	if err != nil || stored.Status != provisioningdomain.TaskPending || stored.JobID == nil || *stored.JobID != rows.ID("job-1") {
		t.Fatalf("held task=%+v error=%v", stored, err)
	}
}

func TestDispatchPendingTasks_HonorsLimitAcrossQuarantinePages(t *testing.T) {
	ctx := t.Context()
	connections := dispatcherConnections(t)
	conn, err := connections.Find(ctx, testTenantID, rows.ID("app-1"))
	if err != nil {
		t.Fatal(err)
	}
	now := clock.Now()
	if err := conn.Quarantine("unavailable", now); err != nil {
		t.Fatal(err)
	}
	if err := testing_connections.Put(ctx, connections, conn); err != nil {
		t.Fatal(err)
	}
	dispatcherConnections(t)
	tasks := stores(t).TaskRepo
	for index, id := range []string{rows.ID("healthy-first"), rows.ID("held"), rows.ID("healthy-second"), rows.ID("healthy-extra")} {
		connectionID := rows.ID("app-2")
		if id == rows.ID("held") {
			connectionID = rows.ID("app-1")
		}
		if _, err := tasks.Save(ctx, &provisioningdomain.ProvisioningTask{
			ID: id, TenantID: testTenantID, ConnectionID: connectionID, SourceType: provisioningdomain.SourceTypeUser, SourceID: id,
			SourceVersion: 1, Operation: provisioningdomain.OperationDelete, Status: provisioningdomain.TaskPending, CreatedAt: now.Add(time.Duration(index) * time.Microsecond), UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	enqueuer := &fakeEnqueuer{nextJob: "job"}
	count, err := provisioningusecases.DispatchPendingTasks(ctx, provisioningusecases.DispatcherDeps{ConnectionRepo: connections, TaskRepo: tasks, InTransaction: committedSeparately(tasks, enqueuer)}, 2, now)
	if err != nil || count != 2 || len(enqueuer.calls) != 2 {
		t.Fatalf("dispatched=%d calls=%v error=%v; want exactly two healthy tasks", count, enqueuer.calls, err)
	}
	extra, err := tasks.Find(ctx, testTenantID, rows.ID("healthy-extra"))
	if err != nil || extra.Status != provisioningdomain.TaskPending || extra.JobID != nil {
		t.Fatalf("extra task=%+v error=%v; want left pending for the next batch", extra, err)
	}
}

func (f *fakeEnqueuer) EnqueueProvisioningTask(_ context.Context, tenantID, dedupKey, taskID string) (string, error) {
	f.calls = append(f.calls, struct{ tenantID, dedupKey, taskID string }{tenantID, dedupKey, taskID})
	if f.err != nil {
		return "", f.err
	}
	return f.nextJob, nil
}

func TestDispatchPendingTasks_AttachesJobToEachUnenqueuedTask(t *testing.T) {
	dispatcherConnections(t)
	taskRepo := stores(t).TaskRepo
	ctx := context.Background()
	d := &provisioningdomain.ProvisioningTask{ID: rows.ID("task-1"), TenantID: rows.ID("tenant-a"), ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"), SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskPending, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}
	if _, err := taskRepo.Save(ctx, d); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	enqueuer := &fakeEnqueuer{nextJob: rows.ID("job-1")}
	dispatched, err := provisioningusecases.DispatchPendingTasks(ctx, provisioningusecases.DispatcherDeps{ConnectionRepo: dispatcherConnections(t), TaskRepo: taskRepo, InTransaction: committedSeparately(taskRepo, enqueuer)}, 10, clock.Now())
	if err != nil {
		t.Fatalf("DispatchPendingTasks() error = %v", err)
	}
	if dispatched != 1 {
		t.Errorf("DispatchPendingTasks() dispatched = %d, want 1", dispatched)
	}
	if len(enqueuer.calls) != 1 || enqueuer.calls[0].taskID != rows.ID("task-1") || enqueuer.calls[0].dedupKey != d.IdempotencyKey() {
		t.Errorf("enqueuer.calls = %+v, want a single call for task-1 with dedupKey %q", enqueuer.calls, d.IdempotencyKey())
	}
	found, _ := taskRepo.Find(ctx, rows.ID("tenant-a"), rows.ID("task-1"))
	if found.JobID == nil || *found.JobID != rows.ID("job-1") {
		t.Errorf("task.JobID = %v, want job-1", found.JobID)
	}
}

func TestDispatchPendingTasks_SkipsAlreadyAttached(t *testing.T) {
	dispatcherConnections(t)
	taskRepo := stores(t).TaskRepo
	ctx := context.Background()
	d := &provisioningdomain.ProvisioningTask{ID: rows.ID("task-1"), TenantID: rows.ID("tenant-a"), ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"), SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskPending, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}
	_, _ = taskRepo.Save(ctx, d)
	_, _ = taskRepo.AttachJob(ctx, rows.ID("tenant-a"), rows.ID("task-1"), rows.ID("job-existing"), nil)

	enqueuer := &fakeEnqueuer{nextJob: rows.ID("job-new")}
	dispatched, err := provisioningusecases.DispatchPendingTasks(ctx, provisioningusecases.DispatcherDeps{ConnectionRepo: dispatcherConnections(t), TaskRepo: taskRepo, InTransaction: committedSeparately(taskRepo, enqueuer)}, 10, clock.Now())
	if err != nil {
		t.Fatalf("DispatchPendingTasks() error = %v", err)
	}
	if dispatched != 0 || len(enqueuer.calls) != 0 {
		t.Errorf("DispatchPendingTasks() dispatched = %d, calls = %d, want 0 (already attached, not in ListUnenqueued)", dispatched, len(enqueuer.calls))
	}
}

//spec:covers EX-PROVISIONING-017-01: 未関連付けの pending プロビジョニングタスクを再走査してジョブを関連付け、プロビジョニングタスクを in_flight にして ProvisioningTaskStarted を発行する。
func TestDispatchPendingTasks_StartsTheTaskAndEmitsStartedAfterAttaching(t *testing.T) {
	dispatcherConnections(t)
	taskRepo := stores(t).TaskRepo
	ctx := context.Background()
	d := &provisioningdomain.ProvisioningTask{ID: rows.ID("task-1"), TenantID: rows.ID("tenant-a"), ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"), SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskPending, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}
	if _, err := taskRepo.Save(ctx, d); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	recorder := &eventRecorder{}
	deps := provisioningusecases.DispatcherDeps{ConnectionRepo: dispatcherConnections(t), TaskRepo: taskRepo, InTransaction: committedSeparately(taskRepo, &fakeEnqueuer{nextJob: rows.ID("job-1")}), Emit: recorder.emit}

	if _, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 10, clock.Now()); err != nil {
		t.Fatalf("DispatchPendingTasks() error = %v", err)
	}
	found, _ := taskRepo.Find(ctx, rows.ID("tenant-a"), rows.ID("task-1"))
	started, ok := onlyEvent[*provisioningdomain.ProvisioningTaskStarted](t, recorder)
	if !ok || found.Status != provisioningdomain.TaskInFlight ||
		started.TaskID != rows.ID("task-1") || started.JobID != rows.ID("job-1") || started.ConnectionID != rows.ID("app-1") || started.TenantID != rows.ID("tenant-a") {
		t.Fatalf("after dispatch: status = %v, event = %+v; want in_flight and one Started for task-1/job-1", found.Status, started)
	}
}

// 別の worker が同じプロビジョニングタスクへ先にジョブを関連付けた場合、関連付けに負けた側は発行しない。
func TestDispatchPendingTasks_EmitsNothingWhenAnotherWorkerAttachedFirst(t *testing.T) {
	dispatcherConnections(t)
	taskRepo := stores(t).TaskRepo
	ctx := context.Background()
	d := &provisioningdomain.ProvisioningTask{ID: rows.ID("task-1"), TenantID: rows.ID("tenant-a"), ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"), SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskPending, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}
	if _, err := taskRepo.Save(ctx, d); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	recorder := &eventRecorder{}
	racing := racingEnqueuer{attach: func() { _, _ = taskRepo.AttachJob(ctx, rows.ID("tenant-a"), rows.ID("task-1"), rows.ID("job-1"), nil) }}
	deps := provisioningusecases.DispatcherDeps{ConnectionRepo: dispatcherConnections(t), TaskRepo: taskRepo, InTransaction: committedSeparately(taskRepo, racing), Emit: recorder.emit}

	if _, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 10, clock.Now()); err != nil {
		t.Fatalf("DispatchPendingTasks() error = %v", err)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("events = %v, want none from the worker that lost the attach", recorder.types())
	}
}

// racingEnqueuer は投入の間に別の worker の関連付けを割り込ませる。
type racingEnqueuer struct{ attach func() }

func (r racingEnqueuer) EnqueueProvisioningTask(context.Context, string, string, string) (string, error) {
	r.attach()
	return rows.ID("job-1"), nil
}

//spec:covers EX-PROVISIONING-006-01: 予約は期限の直前にはプロビジョニングタスクへ変わらず、期限に達した周期処理で delete のプロビジョニングタスクになってジョブへ関連付けられ、以後の周期処理では重複しない。
func TestDispatchPendingTasks_MaterializesAScheduledDeprovisionOnlyOnceDue(t *testing.T) {
	dispatcherConnections(t)
	taskRepo := stores(t).TaskRepo
	ctx := context.Background()
	deletedAt := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	reservation := provisioningdomain.NewScheduledDeprovision(rows.ID("reservation-1"), rows.ID("tenant-a"), rows.ID("app-1"), rows.ID("user-1"), 42, deletedAt, 7)
	if _, err := taskRepo.ScheduleDeprovision(ctx, reservation); err != nil {
		t.Fatalf("ScheduleDeprovision() error = %v", err)
	}
	other := provisioningdomain.NewScheduledDeprovision(rows.ID("reservation-2"), rows.ID("tenant-a"), rows.ID("app-2"), rows.ID("user-1"), 42, deletedAt, 7)
	if _, err := taskRepo.ScheduleDeprovision(ctx, other); err != nil {
		t.Fatalf("ScheduleDeprovision(other) error = %v", err)
	}
	enqueuer := &fakeEnqueuer{nextJob: rows.ID("job-1")}
	deps := provisioningusecases.DispatcherDeps{ConnectionRepo: dispatcherConnections(t), TaskRepo: taskRepo, InTransaction: committedSeparately(taskRepo, enqueuer)}

	if _, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 10, reservation.DueAt.Add(-time.Second)); err != nil {
		t.Fatalf("DispatchPendingTasks(before due) error = %v", err)
	}
	if tasks, _ := taskRepo.ListByConnection(ctx, rows.ID("tenant-a"), rows.ID("app-1"), nil, 10); len(tasks) != 0 || len(enqueuer.calls) != 0 {
		t.Fatalf("before due: tasks = %+v, enqueues = %+v; want neither", tasks, enqueuer.calls)
	}

	if _, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 10, reservation.DueAt); err != nil {
		t.Fatalf("DispatchPendingTasks(at due) error = %v", err)
	}
	tasks, _ := taskRepo.ListByConnection(ctx, rows.ID("tenant-a"), rows.ID("app-1"), nil, 10)
	if len(tasks) != 1 {
		t.Fatalf("at due: tasks = %+v, want one", tasks)
	}
	d := tasks[0]
	if d.Operation != provisioningdomain.OperationDelete || d.SourceID != rows.ID("user-1") || d.SourceVersion != 42 || d.Status != provisioningdomain.TaskInFlight {
		t.Errorf("materialized task = %+v, want an in-flight delete of user-1 at version 42", d)
	}
	if others, _ := taskRepo.ListByConnection(ctx, rows.ID("tenant-a"), rows.ID("app-2"), nil, 10); len(others) != 1 {
		t.Errorf("at due: tasks on app-2 = %+v, want every due reservation materialized in one pass", others)
	}
	if len(enqueuer.calls) != 2 {
		t.Errorf("enqueuer.calls = %+v, want one call per materialized task", enqueuer.calls)
	}

	if _, err := provisioningusecases.DispatchPendingTasks(ctx, deps, 10, reservation.DueAt.Add(time.Hour)); err != nil {
		t.Fatalf("DispatchPendingTasks(after due) error = %v", err)
	}
	if tasks, _ := taskRepo.ListByConnection(ctx, rows.ID("tenant-a"), rows.ID("app-1"), nil, 10); len(tasks) != 1 || len(enqueuer.calls) != 2 {
		t.Errorf("after due: tasks = %d, enqueues = %d; want the one task only", len(tasks), len(enqueuer.calls))
	}
}
