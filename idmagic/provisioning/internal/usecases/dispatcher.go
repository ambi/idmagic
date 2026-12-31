package usecases

import (
	"context"
	"errors"
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// Enqueuer は pending のタスクを永続化するジョブとして投入する。
// dedupKey はタスクの冪等キーを基にし、保留後の再投入では前のジョブを区別する。
type Enqueuer interface {
	EnqueueProvisioningTask(ctx context.Context, tenantID, dedupKey, taskID string) (jobID string, err error)
}

// JobAttacher は、投入したジョブをタスクへ関連付ける。
type JobAttacher interface {
	AttachJob(ctx context.Context, tenantID, taskID, jobID string, previousJobID *string) (attached bool, err error)
}

// DispatchTransaction は、run が受け取る投入と関連付けを一つのトランザクションで確定する。
// run がエラーを返すと、ジョブと active_jobs の加算を残さずに同じエラーを返す。投入のイベントは確定の後に発行する。
type DispatchTransaction func(ctx context.Context, run func(Enqueuer, JobAttacher) error) error

// errAttachedElsewhere は、別の worker が先にタスクを変えたので、自身の投入を巻き戻すことを表す。
var errAttachedElsewhere = errors.New("provisioning: the task was attached by another worker")

// DispatcherDeps are DispatchPendingTasks's dependencies.
type DispatcherDeps struct {
	TaskRepo       provisioningports.ProvisioningTaskRepository
	ConnectionRepo provisioningports.ProvisioningConnectionRepository
	InTransaction  DispatchTransaction
	// Emit は関連付けに成功したプロビジョニングタスクの ProvisioningTaskStarted を発行する。
	Emit func(spec.DomainEvent)
}

// DispatchPendingTasks は有効かつ隔離されていない接続の pending を上限までジョブへ関連付ける。
// 関連付けは pending と走査時の job_id の一致を条件にし、成功した側だけがジョブを残して
// ProvisioningTaskStarted を発行する。
// 隔離中または無効の接続のタスクはページを進めて読み飛ばす。
//
// 関連付けの前に、now の時点で期限に達した ScheduledDeprovision を pending の delete
// プロビジョニングタスクへ変える。猶予期間つきの削除も、ほかのプロビジョニングタスクと同じ経路で下流へ届く。
func DispatchPendingTasks(ctx context.Context, deps DispatcherDeps, limit int, now time.Time) (dispatched int, err error) {
	if err := materializeDueDeprovisions(ctx, deps.TaskRepo, limit, now); err != nil {
		return 0, err
	}
	var afterCreatedAt time.Time
	var afterID string
	for dispatched < limit {
		tasks, err := deps.TaskRepo.ListUnenqueued(ctx, afterCreatedAt, afterID, limit-dispatched)
		if err != nil {
			return dispatched, err
		}
		if len(tasks) == 0 {
			break
		}
		for _, d := range tasks {
			afterCreatedAt, afterID = d.CreatedAt, d.ID
			conn, err := deps.ConnectionRepo.Find(ctx, d.TenantID, d.ConnectionID)
			if err != nil {
				return dispatched, err
			}
			if conn == nil || !conn.CanProvision() {
				continue
			}
			started, err := dispatchTask(ctx, deps, d, now)
			if err != nil {
				return dispatched, err
			}
			if started {
				dispatched++
			}
		}
	}
	return dispatched, nil
}

// dispatchTask は、task のジョブを投入して関連付け、確定した後に ProvisioningTaskStarted を発行する。
func dispatchTask(ctx context.Context, deps DispatcherDeps, task *provisioningdomain.ProvisioningTask, now time.Time) (bool, error) {
	var started *provisioningdomain.ProvisioningTaskStarted
	err := deps.InTransaction(ctx, func(jobs Enqueuer, tasks JobAttacher) error {
		jobID, err := jobs.EnqueueProvisioningTask(ctx, task.TenantID, task.DispatchKey(), task.ID)
		if err != nil {
			return err
		}
		if started, err = attachJob(ctx, tasks, task, jobID, now); err != nil {
			return err
		}
		if started == nil {
			return errAttachedElsewhere
		}
		return nil
	})
	if errors.Is(err, errAttachedElsewhere) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	emit(deps.Emit, started)
	return true, nil
}

// attachJob は、task を読んだ時点から変わっていなければ jobID を関連付け、発行すべき ProvisioningTaskStarted を返す。
// ディスパッチャーと、関連付けられずに残っていたジョブの両方が使う。先に関連付けられていれば nil を返す。
func attachJob(ctx context.Context, tasks JobAttacher, task *provisioningdomain.ProvisioningTask, jobID string, now time.Time) (*provisioningdomain.ProvisioningTaskStarted, error) {
	attached, err := tasks.AttachJob(ctx, task.TenantID, task.ID, jobID, task.JobID)
	if err != nil || !attached {
		return nil, err
	}
	return &provisioningdomain.ProvisioningTaskStarted{
		At: now.UTC(), TenantID: task.TenantID, ConnectionID: task.ConnectionID, TaskID: task.ID, JobID: jobID,
	}, nil
}

// materializeDueDeprovisions は期限に達した予約をプロビジョニングタスクへ変える。取消と競合した予約は
// MaterializeDeprovision が false を返すので、プロビジョニングタスクを作らずに読み飛ばす。
func materializeDueDeprovisions(ctx context.Context, repo provisioningports.ProvisioningTaskRepository, limit int, now time.Time) error {
	due, err := repo.ListDueDeprovisions(ctx, now, limit)
	if err != nil {
		return err
	}
	for _, reservation := range due {
		id, err := spec.NewUUIDv4()
		if err != nil {
			return err
		}
		if _, err := repo.MaterializeDeprovision(ctx, reservation, reservation.Task(id, now)); err != nil {
			return err
		}
	}
	return nil
}
