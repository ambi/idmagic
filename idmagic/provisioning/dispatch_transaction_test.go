package provisioning_test

// ジョブの投入とタスクへの関連付けが一つのトランザクションで確定することを、PostgreSQL と実物の Jobs で確かめる。

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	jobsmodule "github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/provisioning"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

type dispatchRun struct {
	t      *testing.T
	h      *e2eHarness
	module provisioning.Module
	jobs   jobsports.JobRepository
	quotas tenantports.QuotaRepository
	task   *provisioningdomain.ProvisioningTask
	// afterEnqueue は、ジョブを投入してからタスクへ関連付けるまでの間に、トランザクションの外で動く。
	afterEnqueue func() error

	mu     sync.Mutex
	events []string
}

func newDispatchRun(t *testing.T) *dispatchRun {
	t.Helper()
	db := rows.Isolated(t)
	h := newE2EHarness(t)
	now := clock.Now()
	r := &dispatchRun{
		t: t, h: h, module: provisioning.NewPostgresModule(db), jobs: jobsmodule.NewPostgresModule(db).Repo,
		quotas: tenancy.NewQuotaRepository(db), afterEnqueue: func() error { return nil },
		task: &provisioningdomain.ProvisioningTask{
			ID: rows.ID("dispatch-task"), TenantID: h.tenantID, ConnectionID: h.connectionID,
			SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("dispatch-user"), SourceVersion: 1,
			Operation: provisioningdomain.OperationDelete, Status: provisioningdomain.TaskPending, CreatedAt: now, UpdatedAt: now,
		},
	}
	if created, err := r.module.TaskRepo.Save(t.Context(), r.task); err != nil || !created {
		t.Fatalf("save task = %v, %v", created, err)
	}
	return r
}

func (r *dispatchRun) emit(event spec.DomainEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event.EventType())
}

type hookedEnqueuer struct {
	jobsports.Enqueuer
	after func() error
}

func (e hookedEnqueuer) Enqueue(ctx context.Context, input jobsports.EnqueueInput, now time.Time) (*jobsdomain.Job, error) {
	job, err := e.Enqueuer.Enqueue(ctx, input, now)
	if err != nil {
		return nil, err
	}
	return job, e.after()
}

func (r *dispatchRun) dispatch(ctx context.Context) (int, error) {
	return r.module.Dispatcher(provisioning.DispatchJobs{
		QuotasInTx: tenancy.QuotaRepositoryInTx,
		EnqueuerInTx: func(tx pgx.Tx, quotas tenantports.QuotaRepository, emit func(spec.DomainEvent)) jobsports.Enqueuer {
			return hookedEnqueuer{Enqueuer: jobsmodule.NewEnqueuerInTx(tx, quotas, emit), after: r.afterEnqueue}
		},
	}, r.emit)(ctx, 10, clock.Now())
}

func (r *dispatchRun) claim() []*jobsdomain.Job {
	r.t.Helper()
	claimed, err := r.jobs.ClaimBatch(testing_tenant.Default(context.Background()), "worker", jobsdomain.LaneDefault, 10, time.Minute, clock.Now())
	if err != nil {
		r.t.Fatal(err)
	}
	return claimed
}

func (r *dispatchRun) stored() *provisioningdomain.ProvisioningTask {
	r.t.Helper()
	task, err := r.module.TaskRepo.Find(context.Background(), r.task.TenantID, r.task.ID)
	if err != nil || task == nil {
		r.t.Fatalf("find task = %v, %v", task, err)
	}
	return task
}

// wantJobs は、テナントのジョブを状態によらず数え、active_jobs の使用量と比べる。
func (r *dispatchRun) wantJobs(want int) {
	r.t.Helper()
	jobs, err := r.jobs.ListByTenantAndKinds(context.Background(), r.task.TenantID, []jobsdomain.JobKind{provisioning.KindProvisioningTask}, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	usage, err := r.quotas.GetUsage(context.Background(), r.task.TenantID)
	if err != nil {
		r.t.Fatal(err)
	}
	if len(jobs) != want || usage.ActiveJobs != want {
		r.t.Fatalf("jobs = %d, active_jobs = %d, want %d", len(jobs), usage.ActiveJobs, want)
	}
}

func (r *dispatchRun) wantEvents(want ...string) {
	r.t.Helper()
	if !reflect.DeepEqual(r.events, want) {
		r.t.Fatalf("events = %v, want %v", r.events, want)
	}
}

func (r *dispatchRun) wantUntouched() {
	r.t.Helper()
	if task := r.stored(); task.Status != provisioningdomain.TaskPending || task.JobID != nil {
		r.t.Fatalf("task = %+v, want it pending without a job", task)
	}
}

//spec:covers REQ-PROVISIONING-017: 投入したジョブは、タスクへの関連付けが確定するまで別の worker から見えず、確定と同時に実行できるようになる。イベントは確定の後に発行する。
func TestDispatchedJobBecomesClaimableTogetherWithItsAttachment(t *testing.T) {
	r := newDispatchRun(t)
	r.afterEnqueue = func() error {
		if early := r.claim(); len(early) != 0 {
			t.Errorf("claimed %d jobs before the attachment was committed", len(early))
		}
		r.wantUntouched()
		r.wantEvents()
		return nil
	}
	if dispatched, err := r.dispatch(t.Context()); err != nil || dispatched != 1 {
		t.Fatalf("dispatched = %d, %v, want 1", dispatched, err)
	}
	r.wantJobs(1)
	r.wantEvents("JobEnqueued", "ProvisioningTaskStarted")
	claimed, task := r.claim(), r.stored()
	if len(claimed) != 1 || task.Status != provisioningdomain.TaskInFlight || task.JobID == nil || *task.JobID != claimed[0].ID {
		t.Fatalf("claimed = %+v, task = %+v, want the attached job", claimed, task)
	}
	if key := claimed[0].DedupKey; key == nil || *key != r.task.IdempotencyKey() {
		t.Fatalf("dedup key = %v, want %s", key, r.task.IdempotencyKey())
	}
}

//spec:covers REQ-PROVISIONING-017: 投入から関連付けの確定までの間に失敗または中断すると、ジョブ、使用量、タスク、イベントのどれも残らず、次の走査で投入し直す。
func TestInterruptedDispatchLeavesNeitherJobNorAttachment(t *testing.T) {
	failure := errors.New("interrupted")
	for name, interrupt := range map[string]func(cancel context.CancelFunc) error{
		"投入の直後の失敗":        func(context.CancelFunc) error { return failure },
		"worker の停止による中断": func(cancel context.CancelFunc) error { cancel(); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			r := newDispatchRun(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			r.afterEnqueue = func() error { return interrupt(cancel) }
			if dispatched, err := r.dispatch(ctx); err == nil || dispatched != 0 {
				t.Fatalf("dispatched = %d, %v, want a failure", dispatched, err)
			}
			r.wantJobs(0)
			r.wantUntouched()
			r.wantEvents()

			r.afterEnqueue = func() error { return nil }
			if dispatched, err := r.dispatch(t.Context()); err != nil || dispatched != 1 {
				t.Fatalf("redispatched = %d, %v, want 1", dispatched, err)
			}
			r.wantJobs(1)
		})
	}
}

//spec:covers REQ-PROVISIONING-017: 走査の後に別の worker が関連付けたタスクには、投入したジョブと使用量を残さず、イベントを発行しない。
func TestDispatcherThatLosesTheAttachmentLeavesNoJob(t *testing.T) {
	r := newDispatchRun(t)
	winner := rows.ID("winner-job")
	r.afterEnqueue = func() error {
		attached, err := r.module.TaskRepo.AttachJob(context.Background(), r.task.TenantID, r.task.ID, winner, nil)
		if err == nil && !attached {
			err = errors.New("the competing attachment was refused")
		}
		return err
	}
	if dispatched, err := r.dispatch(t.Context()); err != nil || dispatched != 0 {
		t.Fatalf("dispatched = %d, %v, want 0", dispatched, err)
	}
	r.wantJobs(0)
	r.wantEvents()
	if task := r.stored(); task.JobID == nil || *task.JobID != winner {
		t.Fatalf("task = %+v, want it attached to the winner", task)
	}
}

//spec:covers REQ-PROVISIONING-017: 複数のディスパッチャーが同時に走査しても、ジョブと ProvisioningTaskStarted は一つだけになる。
func TestConcurrentDispatchersStartATaskOnce(t *testing.T) {
	r := newDispatchRun(t)
	const dispatchers = 4
	// 全員が同じタスクを走査し終えるまで待たせ、投入を競合させる。
	var scanned sync.WaitGroup
	scanned.Add(dispatchers)
	connections := r.module.ConnectionRepo
	r.module.ConnectionRepo = &gatedConnections{ProvisioningConnectionRepository: connections, scanned: &scanned}
	counts, failures := make([]int, dispatchers), make([]error, dispatchers)
	var done sync.WaitGroup
	for i := range dispatchers {
		done.Go(func() { counts[i], failures[i] = r.dispatch(t.Context()) })
	}
	done.Wait()
	total := 0
	for i := range dispatchers {
		if failures[i] != nil {
			t.Fatal(failures[i])
		}
		total += counts[i]
	}
	if total != 1 {
		t.Fatalf("dispatched = %v, want one in total", counts)
	}
	r.wantJobs(1)
	r.wantEvents("JobEnqueued", "ProvisioningTaskStarted")
}

//spec:covers REQ-PROVISIONING-017, REQ-TENANCY-013: active_jobs の上限で拒否された投入はジョブを残さず、タスクを pending のまま保ち、QuotaExceeded だけを発行する。
func TestDispatchRefusedByTheJobQuotaLeavesTheTaskPending(t *testing.T) {
	r := newDispatchRun(t)
	limit := 0
	if err := r.quotas.SetQuota(t.Context(), r.task.TenantID, &tenancydomain.TenantQuota{ActiveJobs: &limit}); err != nil {
		t.Fatal(err)
	}
	_, err := r.dispatch(t.Context())
	if exceeded, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); !ok || exceeded.Resource != tenancydomain.ResourceActiveJobs {
		t.Fatalf("error = %v, want the active_jobs quota", err)
	}
	r.wantJobs(0)
	r.wantUntouched()
	r.wantEvents("QuotaExceeded")
}

//spec:covers REQ-PROVISIONING-017: 投入だけが確定して関連付けられずに残っていたジョブは、次の走査で新しいジョブを作らずに関連付ける。
func TestDispatchAdoptsAJobLeftUnattached(t *testing.T) {
	r := newDispatchRun(t)
	key := r.task.DispatchKey()
	left, err := jobsmodule.NewEnqueuer(r.jobs, r.quotas, func(spec.DomainEvent) {}).Enqueue(t.Context(), jobsports.EnqueueInput{
		TenantID: r.task.TenantID, Kind: provisioning.KindProvisioningTask, DedupKey: &key, Params: []byte(`{"task_id":"` + r.task.ID + `"}`),
	}, clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if dispatched, err := r.dispatch(t.Context()); err != nil || dispatched != 1 {
		t.Fatalf("dispatched = %d, %v, want 1", dispatched, err)
	}
	r.wantJobs(1)
	r.wantEvents("ProvisioningTaskStarted")
	if task := r.stored(); task.JobID == nil || *task.JobID != left.ID {
		t.Fatalf("task = %+v, want it attached to %s", task, left.ID)
	}
}

// gatedConnections は、最初に接続を読んだ全員がそろうまで、投入へ進ませない。
type gatedConnections struct {
	provisioningports.ProvisioningConnectionRepository
	scanned *sync.WaitGroup
}

func (g *gatedConnections) Find(ctx context.Context, tenantID, applicationID string) (*provisioningdomain.ProvisioningConnection, error) {
	connection, err := g.ProvisioningConnectionRepository.Find(ctx, tenantID, applicationID)
	g.scanned.Done()
	g.scanned.Wait()
	return connection, err
}
