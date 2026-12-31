package usecases_test

// ディスパッチャーがジョブを投入してからタスクへ関連付けるまでの間に、別の worker がそのジョブを始める場合を確かめる。

import (
	"context"
	"reflect"
	"testing"
	"uuid"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

// earlyEnqueuer は、投入したジョブを、投入した側へ ID を返す前に実行する。
type earlyEnqueuer struct {
	t        *testing.T
	deps     provisioningusecases.JobHandlerDeps
	jobID    string
	attempts int
	jobErr   error
}

func (e *earlyEnqueuer) EnqueueProvisioningTask(ctx context.Context, _, dedupKey, taskID string) (string, error) {
	job := newTestJob(e.t, taskID, e.attempts)
	job.ID, job.DedupKey = e.jobID, &dedupKey
	_, e.jobErr = provisioningusecases.ProvisioningTaskHandler(e.deps)(ctx, job)
	return e.jobID, nil
}

//spec:covers REQ-PROVISIONING-017, REQ-PROVISIONING-020: 関連付けより先に始まったジョブは、自身を関連付けてから実行する。成功、一時的な失敗、断念、無効による保留のどれでも、ディスパッチャーの遅れた関連付けはタスクを変えず、ProvisioningTaskStarted は一度だけ発行される。
func TestJobStartedBeforeTheDispatcherAttachesItStartsTheTaskItself(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failure  error
		attempts int
		disabled bool
		status   provisioningdomain.ProvisioningTaskStatus
		events   []string
	}{
		{"成功", nil, 1, false, provisioningdomain.TaskSucceeded, []string{"ProvisioningTaskStarted", "UserProvisioned"}},
		{"一時的な失敗", someRetryableErr(), 1, false, provisioningdomain.TaskInFlight, []string{"ProvisioningTaskStarted"}},
		// テストの接続は、一度の断念で隔離される。
		{"最後の試行の失敗", someRetryableErr(), testJobMaxAttempts, false, provisioningdomain.TaskDeadLetter, []string{"ProvisioningTaskStarted", "UserProvisioningFailed", "ConnectionQuarantined"}},
		{"接続の無効化", nil, 1, true, provisioningdomain.TaskPending, []string{"ProvisioningTaskStarted"}},
	} {
		for _, resumed := range []bool{false, true} {
			name := tc.name + "/初回の投入"
			if resumed {
				name = tc.name + "/保留後の再投入"
			}
			t.Run(name, func(t *testing.T) {
				ctx := t.Context()
				s := newProvisioningTaskSubject(t)
				s.Seed(t, string(provisioningdomain.TaskPending))
				if !resumed {
					// 管理者の再試行と同じく、job_id のない pending に戻す。
					if attached, err := s.tasks.AttachJob(ctx, testTenantID, s.task.ID, s.jobID, &s.jobID); err != nil || !attached {
						t.Fatalf("AttachJob = (%v, %v)", attached, err)
					}
					if changed, err := s.tasks.UpdateStatus(ctx, testTenantID, s.task.ID, provisioningdomain.TaskDeadLetter, nil); err != nil || !changed {
						t.Fatalf("UpdateStatus = (%v, %v)", changed, err)
					}
					if _, err := provisioningusecases.RetryTask(ctx, provisioningusecases.AdminDeps{ConnectionRepo: s.connections, TaskRepo: s.tasks}, testTenantID, rows.ID("app-1"), s.task.ID); err != nil {
						t.Fatal(err)
					}
				}
				s.client.createUserErr = tc.failure
				enqueuer := &earlyEnqueuer{t: t, deps: s.deps, jobID: uuid.NewV4().String(), attempts: tc.attempts}
				if tc.disabled {
					// 接続は、ディスパッチャーが読んでからジョブが始まるまでの間に無効になる。
					enqueuer.deps.ExecuteTaskDeps.ConnectionRepo = &disablingConnections{ProvisioningConnectionRepository: s.connections, t: t}
				}
				if _, err := provisioningusecases.DispatchPendingTasks(ctx, provisioningusecases.DispatcherDeps{
					TaskRepo: s.tasks, ConnectionRepo: s.connections, Enqueuer: enqueuer, Emit: s.recorder.emit,
				}, 1, clock.Now()); err != nil {
					t.Fatal(err)
				}
				if (enqueuer.jobErr != nil) != (tc.failure != nil) {
					t.Fatalf("job error = %v, downstream error = %v", enqueuer.jobErr, tc.failure)
				}
				stored, err := s.tasks.Find(ctx, testTenantID, s.task.ID)
				if err != nil || stored.Status != tc.status || stored.JobID == nil || *stored.JobID != enqueuer.jobID {
					t.Fatalf("task = %+v, err = %v, want %s attached to %s", stored, err, tc.status, enqueuer.jobID)
				}
				if got := s.recorder.types(); !reflect.DeepEqual(got, tc.events) {
					t.Fatalf("events = %v, want %v", got, tc.events)
				}
			})
		}
	}
}

// disablingConnections は、ジョブが接続を読む直前に、その接続を無効にする。
type disablingConnections struct {
	provisioningports.ProvisioningConnectionRepository
	t *testing.T
}

func (r *disablingConnections) Find(ctx context.Context, tenantID, applicationID string) (*provisioningdomain.ProvisioningConnection, error) {
	connection, err := r.ProvisioningConnectionRepository.Find(ctx, tenantID, applicationID)
	if err != nil {
		return nil, err
	}
	connection.Status = provisioningdomain.ConnectionDisabled
	if err := testing_connections.Put(ctx, r.ProvisioningConnectionRepository, connection); err != nil {
		r.t.Fatal(err)
	}
	return connection, nil
}

//spec:covers REQ-PROVISIONING-020: 保留のままのタスクに対して、保留の前のジョブや別の投入のジョブが再び始まっても、下流へ送らず、タスクを変えず、イベントを発行しない。
func TestStaleJobDoesNotStartAPendingTask(t *testing.T) {
	for _, tc := range []struct {
		name  string
		jobID func(s *provisioningTaskSubject) string
		key   func(s *provisioningTaskSubject) *string
	}{
		{"保留したジョブ", func(s *provisioningTaskSubject) string { return s.jobID }, func(s *provisioningTaskSubject) *string { return new(s.task.IdempotencyKey()) }},
		{"さらに前のジョブ", func(*provisioningTaskSubject) string { return uuid.NewV4().String() }, func(s *provisioningTaskSubject) *string { return new(s.task.IdempotencyKey()) }},
		{"重複排除キーのないジョブ", func(*provisioningTaskSubject) string { return uuid.NewV4().String() }, func(*provisioningTaskSubject) *string { return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s := newProvisioningTaskSubject(t)
			s.Seed(t, string(provisioningdomain.TaskPending))
			job := newTestJob(t, s.task.ID, 1)
			job.ID, job.DedupKey = tc.jobID(s), tc.key(s)
			if _, err := provisioningusecases.ProvisioningTaskHandler(s.deps)(ctx, job); err != nil {
				t.Fatal(err)
			}
			stored, err := s.tasks.Find(ctx, testTenantID, s.task.ID)
			if err != nil || stored.Status != provisioningdomain.TaskPending || stored.JobID == nil || *stored.JobID != s.jobID || len(s.recorder.events) != 0 {
				t.Fatalf("task = %+v, err = %v, events = %v, want it held for %s", stored, err, s.recorder.types(), s.jobID)
			}
		})
	}
}
