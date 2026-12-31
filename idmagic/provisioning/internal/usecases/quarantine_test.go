package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
)

type quarantineTaskRepository struct {
	provisioningports.ProvisioningTaskRepository
	suspendError error
	resyncs      int
}

func (r *quarantineTaskRepository) Suspend(ctx context.Context, tenantID, taskID, jobID string) (bool, error) {
	if r.suspendError != nil {
		return false, r.suspendError
	}
	return r.ProvisioningTaskRepository.Suspend(ctx, tenantID, taskID, jobID)
}

func (r *quarantineTaskRepository) StartFullResync(ctx context.Context, resync *provisioningdomain.FullResync, tasks []*provisioningdomain.ProvisioningTask) (int, error) {
	r.resyncs++
	return r.ProvisioningTaskRepository.StartFullResync(ctx, resync, tasks)
}

//spec:covers REQ-PROVISIONING-020: 隔離中は操作と主体の種類にかかわらず、資格情報を使うクライアントの構築前に実行を止める。
func TestExecuteTask_QuarantineStopsEveryOperationBeforeClient(t *testing.T) {
	for _, operation := range []provisioningdomain.ProvisioningOperation{provisioningdomain.OperationCreate, provisioningdomain.OperationUpdate, provisioningdomain.OperationDeactivate, provisioningdomain.OperationDelete, provisioningdomain.OperationMembershipAdd, provisioningdomain.OperationMembershipRemove} {
		t.Run(string(operation), func(t *testing.T) {
			ctx := t.Context()
			deps, connections, tasks, _ := newExecuteTaskDeps(t, &fakeTargetClient{}, &fakeAttributeSource{exists: true})
			task := setupConnectionAndTask(t, connections, tasks, operation)
			if operation == provisioningdomain.OperationMembershipAdd || operation == provisioningdomain.OperationMembershipRemove {
				groupTask := *task
				groupTask.ID, groupTask.SourceType = rows.ID("group-task"), provisioningdomain.SourceTypeGroup
				if _, err := tasks.Save(ctx, &groupTask); err != nil {
					t.Fatal(err)
				}
				task = &groupTask
			}
			conn, err := connections.Find(ctx, testTenantID, task.ConnectionID)
			if err != nil {
				t.Fatal(err)
			}
			if err := conn.Quarantine("unavailable", clock.Now()); err != nil {
				t.Fatal(err)
			}
			if err := testing_connections.Put(ctx, connections, conn); err != nil {
				t.Fatal(err)
			}
			built := false
			deps.NewTargetClient = func(*provisioningdomain.ProvisioningConnection, string) (provisioningports.ProvisioningTargetClient, error) {
				built = true
				return &fakeTargetClient{}, nil
			}
			event, execErr := provisioningusecases.ExecuteTask(ctx, deps, testTenantID, task.ID, clock.Now())
			stored, err := tasks.Find(ctx, testTenantID, task.ID)
			if err != nil || execErr == nil || event != nil || built || stored.Status != provisioningdomain.TaskInFlight {
				t.Fatalf("event=%v error=%v built=%v task=%+v read=%v; want stopped before client construction", event, execErr, built, stored, err)
			}
		})
	}
}

//spec:covers REQ-PROVISIONING-012, REQ-PROVISIONING-013: 隔離は対象の列挙より先に拒否され、空のフル同期、タスクと完了イベントを作らない。
func TestManualSynchronization_QuarantineCreatesNothing(t *testing.T) {
	ctx := t.Context()
	deps, connections, tasks := newAdminDeps(t)
	conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
	if err := conn.Quarantine("unavailable", clock.Now()); err != nil {
		t.Fatal(err)
	}
	if err := connections.Register(ctx, conn, "secret"); err != nil {
		t.Fatal(err)
	}
	recorder := &eventRecorder{}
	deps.Emit = recorder.emit
	repository := &quarantineTaskRepository{ProvisioningTaskRepository: tasks}
	deps.TaskRepo = repository
	if _, err := provisioningusecases.StartFullResync(ctx, deps, testTenantID, rows.ID("app-1"), clock.Now()); !errors.Is(err, provisioningusecases.ErrConnectionQuarantined) {
		t.Fatalf("resync error=%v; want quarantine before reading subjects", err)
	}
	if _, err := provisioningusecases.ProvisionOnDemand(ctx, deps, testTenantID, rows.ID("app-1"), provisioningdomain.SourceTypeUser, rows.ID("user-1"), clock.Now()); !errors.Is(err, provisioningusecases.ErrConnectionQuarantined) {
		t.Fatalf("on-demand error=%v; want quarantine", err)
	}
	stored, err := tasks.ListByConnection(ctx, testTenantID, rows.ID("app-1"), nil, 10)
	if err != nil || len(stored) != 0 || len(recorder.events) != 0 || repository.resyncs != 0 {
		t.Fatalf("tasks=%v resyncs=%d events=%v error=%v; want no synchronization effects", stored, repository.resyncs, recorder.types(), err)
	}
}

//spec:covers REQ-PROVISIONING-020: 保留の保存に失敗した場合はジョブへ失敗を返し、タスクを成功にも配信不能にもしない。
func TestProvisioningTaskHandler_QuarantineSaveFailureIsReturned(t *testing.T) {
	ctx := t.Context()
	client := &fakeTargetClient{}
	deps, connections, tasks := newJobHandlerDeps(t, client, &fakeAttributeSource{exists: true})
	task := setupConnectionAndTask(t, connections, tasks, provisioningdomain.OperationDelete)
	conn, err := connections.Find(ctx, testTenantID, task.ConnectionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Quarantine("unavailable", clock.Now()); err != nil {
		t.Fatal(err)
	}
	if err := testing_connections.Put(ctx, connections, conn); err != nil {
		t.Fatal(err)
	}
	saveError := errors.New("storage unavailable")
	deps.TaskRepo = &quarantineTaskRepository{ProvisioningTaskRepository: tasks, suspendError: saveError}
	if _, err := provisioningusecases.ProvisioningTaskHandler(deps)(ctx, newTestJob(t, task.ID, testJobMaxAttempts)); !errors.Is(err, saveError) {
		t.Fatalf("handler error=%v; want suspension save error", err)
	}
	stored, err := tasks.Find(ctx, testTenantID, task.ID)
	if err != nil || stored.Status != provisioningdomain.TaskInFlight || client.deleteCalls != 0 {
		t.Fatalf("task=%+v calls=%d error=%v; want untouched in_flight", stored, client.deleteCalls, err)
	}
}
