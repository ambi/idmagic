package usecases_test

// プロビジョニングのタスクのライフサイクルを状態遷移表から予測し、投入、試行、保留、再試行の結果と比べる。

import (
	"errors"
	"testing"
	"uuid"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers REQ-PROVISIONING-006: ProvisioningTaskLifecycle の表のすべてのセルと乱数の操作列で、投入、試行、保留、再試行の結果、状態、イベントが表の予測と一致すること。
func TestProvisioningTaskLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/ProvisioningTaskLifecycle.statemachine.json", Seed: 11206,
		Event: func(cell testing_statematrix.Cell) string {
			switch cell.Operation {
			case "試行の成功":
				// 対象のタスクは User を作る。
				return "UserProvisioned"
			case "隔離による保留", "無効化による保留":
				return cell.Operation
			}
			return ""
		},
		Silent: []string{"隔離による保留", "無効化による保留", "管理者による再試行"},
		New:    func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newProvisioningTaskSubject(t) },
	}.Check(t)
}

type provisioningTaskSubject struct {
	deps        provisioningusecases.JobHandlerDeps
	client      *fakeTargetClient
	connections provisioningports.ProvisioningConnectionRepository
	tasks       provisioningports.ProvisioningTaskRepository
	task        *provisioningdomain.ProvisioningTask
	// jobID は、最後にタスクへ関連付けたジョブである。
	jobID    string
	recorder eventRecorder
}

func newProvisioningTaskSubject(t *testing.T) *provisioningTaskSubject {
	t.Helper()
	s := &provisioningTaskSubject{client: &fakeTargetClient{createUserID: "remote-1"}, jobID: uuid.NewV4().String()}
	s.deps, s.connections, s.tasks = newJobHandlerDeps(t, s.client, &fakeAttributeSource{
		attrs: map[string]any{"preferred_username": "alice"}, exists: true,
	})
	s.deps.Emit = s.recorder.emit
	if err := s.connections.Register(t.Context(), activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers), "secret"); err != nil {
		t.Fatal(err)
	}
	return s
}

// seedNew は、まだ投入していない pending のタスクを置く。
func (s *provisioningTaskSubject) seedNew(t *testing.T) {
	t.Helper()
	now := clock.Now()
	s.task = &provisioningdomain.ProvisioningTask{
		ID: rows.ID("task-1"), TenantID: testTenantID, ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser,
		SourceID: rows.ID("user-1"), SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskPending,
		CreatedAt: now, UpdatedAt: now,
	}
	if _, err := s.tasks.Save(t.Context(), s.task); err != nil {
		t.Fatal(err)
	}
}

func (s *provisioningTaskSubject) Seed(t *testing.T, state string) {
	t.Helper()
	ctx := t.Context()
	s.seedNew(t)
	status := provisioningdomain.ProvisioningTaskStatus(state)
	// 投入済みのジョブを持つ保留として置く。
	if attached, err := s.tasks.AttachJob(ctx, testTenantID, s.task.ID, s.jobID, nil); err != nil || !attached {
		t.Fatalf("AttachJob = (%v, %v)", attached, err)
	}
	switch status {
	case provisioningdomain.TaskPending:
		if suspended, err := s.tasks.Suspend(ctx, testTenantID, s.task.ID, s.jobID); err != nil || !suspended {
			t.Fatalf("Suspend = (%v, %v)", suspended, err)
		}
	case provisioningdomain.TaskInFlight:
	case provisioningdomain.TaskSucceeded, provisioningdomain.TaskDeadLetter:
		if changed, err := s.tasks.UpdateStatus(ctx, testTenantID, s.task.ID, status, nil); err != nil || !changed {
			t.Fatalf("UpdateStatus = (%v, %v)", changed, err)
		}
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *provisioningTaskSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	ctx := t.Context()
	connection := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
	attempts, failure := 1, error(nil)
	refusal := ""
	s.recorder.events = nil
	run := func() {
		t.Helper()
		if err := testing_connections.Put(ctx, s.connections, connection); err != nil {
			t.Fatal(err)
		}
		s.client.createUserErr = failure
		job := newTestJob(t, s.task.ID, attempts)
		job.ID = s.jobID
		if _, err := provisioningusecases.ProvisioningTaskHandler(s.deps)(ctx, job); err != nil && !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	switch cell.Outcome.Condition {
	case "", "隔離中または無効なら何もしない", "一時的な失敗で、試行が上限未満":
	case "試行が上限に達したか、必須の属性を解決できない":
		attempts = testJobMaxAttempts
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	switch cell.Operation {
	case "ディスパッチ":
		next := uuid.NewV4().String()
		if err := testing_connections.Put(ctx, s.connections, connection); err != nil {
			t.Fatal(err)
		}
		dispatched, err := provisioningusecases.DispatchPendingTasks(ctx, provisioningusecases.DispatcherDeps{
			TaskRepo: s.tasks, ConnectionRepo: s.connections, InTransaction: committedSeparately(s.tasks, &fakeEnqueuer{nextJob: next}), Emit: s.recorder.emit,
		}, 10, clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		if dispatched > 0 {
			s.jobID = next
		}
	case "試行の成功":
		run()
	case "試行の失敗":
		failure = someRetryableErr()
		run()
	case "管理者による再試行":
		_, err := provisioningusecases.RetryTask(ctx, provisioningusecases.AdminDeps{ConnectionRepo: s.connections, TaskRepo: s.tasks}, testTenantID, rows.ID("app-1"), s.task.ID)
		if errors.Is(err, provisioningusecases.ErrTaskNotRetryable) {
			refusal = "409 provisioning_conflict"
		} else if err != nil {
			t.Fatal(err)
		}
	case "隔離による保留":
		if err := connection.Quarantine("unavailable", clock.Now()); err != nil {
			t.Fatal(err)
		}
		run()
	case "無効化による保留":
		connection.Status = provisioningdomain.ConnectionDisabled
		run()
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	stored, err := s.tasks.Find(ctx, testTenantID, s.task.ID)
	if err != nil || stored == nil {
		t.Fatalf("Find = (%v, %v)", stored, err)
	}
	return testing_statematrix.Observation{State: string(stored.Status), Refusal: refusal, Events: s.recorder.types()}
}
