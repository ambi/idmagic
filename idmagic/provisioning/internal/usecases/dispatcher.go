package usecases

import (
	"context"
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

// DispatcherDeps are DispatchPendingTasks's dependencies.
type DispatcherDeps struct {
	TaskRepo       provisioningports.ProvisioningTaskRepository
	ConnectionRepo provisioningports.ProvisioningConnectionRepository
	Enqueuer       Enqueuer
	// Emit は関連付けに成功したプロビジョニングタスクの ProvisioningTaskStarted を発行する。
	Emit func(spec.DomainEvent)
}

// DispatchPendingTasks は有効かつ隔離されていない接続の pending を上限までジョブへ関連付ける。
// 関連付けは pending と走査時の job_id の一致を条件にし、成功した側だけが
// ProvisioningTaskStarted を発行する。投入したジョブが先に始まり、自身を関連付けていることもある。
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
			jobID, err := deps.Enqueuer.EnqueueProvisioningTask(ctx, d.TenantID, d.DispatchKey(), d.ID)
			if err != nil {
				return dispatched, err
			}
			attached, err := attachJob(ctx, deps.TaskRepo, deps.Emit, d, jobID, now)
			if err != nil {
				return dispatched, err
			}
			if attached {
				dispatched++
			}
		}
	}
	return dispatched, nil
}

// attachJob は、task を読んだ時点から変わっていなければ jobID を関連付け、ProvisioningTaskStarted を発行する。
// ディスパッチャーと、関連付けより先に始まったジョブの両方が使い、先に関連付けた側だけが発行する。
func attachJob(ctx context.Context, repo provisioningports.ProvisioningTaskRepository, emitFn func(spec.DomainEvent), task *provisioningdomain.ProvisioningTask, jobID string, now time.Time) (bool, error) {
	attached, err := repo.AttachJob(ctx, task.TenantID, task.ID, jobID, task.JobID)
	if err != nil || !attached {
		return false, err
	}
	emit(emitFn, &provisioningdomain.ProvisioningTaskStarted{
		At: now.UTC(), TenantID: task.TenantID, ConnectionID: task.ConnectionID, TaskID: task.ID, JobID: jobID,
	})
	return true, nil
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
