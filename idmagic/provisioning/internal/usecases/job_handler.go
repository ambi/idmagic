package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// KindProvisioningTask is the Jobs.JobKind for one ProvisioningTask
// execution attempt (docs/modules/provisioning/ §配送・信頼性). Registered
// via jobsdomain.RegisterKind (caller-owned kind, §5 direction) rather
// than a hardcoded Jobs constant. Lane is default: a SCIM task
// does not carry the low-latency requirement backchannel_logout_delivery has.
const KindProvisioningTask jobsdomain.JobKind = "provisioning_task"

func init() {
	jobsdomain.RegisterKind(KindProvisioningTask, jobsdomain.LaneDefault)
}

// JobHandlerDeps are ProvisioningTaskHandler's dependencies.
type JobHandlerDeps struct {
	ExecuteTaskDeps ExecuteTaskDeps
	ConnectionRepo  provisioningports.ProvisioningConnectionRepository
	TaskRepo        provisioningports.ProvisioningTaskRepository
	// Now returns the current time; defaults to clock.Now() when nil.
	Now func() time.Time
	// Emit は先に始まったジョブの関連付け、プロビジョニングタスクの終端遷移、接続の隔離を、それぞれの保存の後に発行する。
	Emit func(spec.DomainEvent)
	// Notifier は接続を隔離したときに notification_email へメールを送る。nil なら送らない。
	Notifier notificationports.Notifier
}

type provisioningTaskParams struct {
	TaskID string `json:"task_id"`
}

// ProvisioningTaskHandler adapts ExecuteTask to the Jobs handler
// signature. On success it resets the connection's consecutive failure streak
// and then emits the task's transition event, so a reset that fails and is
// retried by Jobs emits on the retry instead of twice.
// On failure it inspects job.Attempts vs job.MaxAttempts (mirroring
// idmagic/jobs/usecases.Runner.fail's own terminal check, since the handler
// itself is not otherwise told terminality): a non-terminal failure leaves
// ProvisioningTask.status untouched (in_flight, per
// states.ProvisioningTaskLifecycle — Jobs owns the retry loop); a terminal
// failure marks the task dead_letter, emits UserProvisioningFailed, and
// increments the connection's consecutive failure count, quarantining the
// connection once it reaches QuarantineAfterConsecutiveFailure. The handler
// returns the original error on a downstream failure so Jobs' own Runner records
// JobFailed/JobRetried.
//
// A required attribute mapping that cannot be resolved is terminal on any
// attempt (fail-closed): retrying cannot produce the missing value. The task
// is settled as dead_letter and the handler returns nil so Jobs does not retry
// it. It does not count toward quarantine, which measures the downstream's
// health, not one User's missing attribute.
//
// プロビジョニングタスクを succeeded または dead_letter として保存した後、それが属するフル同期の完了を判定する。
// 隔離中または無効ならタスクを pending に戻してからジョブだけを完了し、成功と失敗の記録を行わない。
// 関連付けられずに残っていたジョブは、自身を関連付けてから実行する。
// 保留済みか別のジョブへ関連付けたタスクの古いジョブは、保存も送信も行わず終了する。
// 接続の削除で消えたタスクも正常終了し、Jobs の再試行と接続の失敗数には数えない。
func ProvisioningTaskHandler(deps JobHandlerDeps) jobsports.Handler {
	now := deps.Now
	if now == nil {
		now = clock.Now
	}
	return func(ctx context.Context, job *jobsdomain.Job) (json.RawMessage, error) {
		var params provisioningTaskParams
		if err := json.Unmarshal(job.Params, &params); err != nil {
			return nil, err
		}
		task, err := deps.TaskRepo.Find(ctx, job.TenantID, params.TaskID)
		if err != nil {
			return nil, err
		}
		if task != nil && task.Status == provisioningdomain.TaskPending && job.DedupKey != nil && *job.DedupKey == task.DispatchKey() {
			// 投入と関連付けを別々に確定する旧バージョンの worker が残したジョブである。ここで終えると、
			// 後から完了済みのジョブが関連付けられ、タスクが in_flight のまま残ることがある。
			// 関連付けに負けても、読み直せば勝った側のジョブが分かる。
			started, err := attachJob(ctx, deps.TaskRepo, task, job.ID, now())
			if err != nil {
				return nil, err
			}
			if started != nil {
				emit(deps.Emit, started)
			}
			if task, err = deps.TaskRepo.Find(ctx, job.TenantID, params.TaskID); err != nil {
				return nil, err
			}
		}
		if task == nil || task.Status == provisioningdomain.TaskPending || (task.JobID != nil && *task.JobID != job.ID) {
			return nil, nil
		}
		event, execErr := ExecuteTask(ctx, deps.ExecuteTaskDeps, job.TenantID, params.TaskID, now())
		if errors.Is(execErr, ErrTaskNotFound) {
			// 最初の検索と実行側の検索の間に接続の連鎖削除が確定する場合もある。
			return nil, nil
		}
		if errors.Is(execErr, ErrConnectionQuarantined) || errors.Is(execErr, ErrConnectionDisabled) {
			_, err := deps.TaskRepo.Suspend(ctx, job.TenantID, params.TaskID, job.ID)
			return nil, err
		}
		if execErr == nil {
			if err := resetConsecutiveFailures(ctx, deps, job.TenantID, params.TaskID); err != nil {
				return nil, err
			}
			if event != nil {
				emit(deps.Emit, event)
			}
			// 終端済みのプロビジョニングタスクを再実行したときも判定するので、前回の判定の失敗はここで回収される。
			return nil, settleFullResyncOfTask(ctx, deps, job.TenantID, params.TaskID, now())
		}
		failsClosed := errors.Is(execErr, provisioningports.ErrRequiredAttributeUnresolved)
		if !failsClosed && job.Attempts < job.MaxAttempts {
			return nil, execErr // non-terminal: Jobs will retry, task stays in_flight
		}
		task, err = deadLetter(ctx, deps, job.TenantID, params.TaskID, execErr.Error(), now())
		if err != nil || task == nil {
			return nil, err
		}
		if err := settleFullResyncOfTask(ctx, deps, job.TenantID, params.TaskID, now()); err != nil {
			return nil, err
		}
		if failsClosed {
			return nil, nil
		}
		if err := recordConsecutiveFailure(ctx, deps, job.TenantID, task.ConnectionID, execErr.Error(), now()); err != nil {
			return nil, err
		}
		return nil, execErr
	}
}

// deadLetter settles the task as dead_letter and emits UserProvisioningFailed
// once that status is saved. 別のジョブが先に終端へ進めていれば、何も発行せず nil を返す。
func deadLetter(ctx context.Context, deps JobHandlerDeps, tenantID, taskID, reason string, now time.Time) (*provisioningdomain.ProvisioningTask, error) {
	task, err := deps.TaskRepo.Find(ctx, tenantID, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, ErrTaskNotFound
	}
	settled, err := deps.TaskRepo.UpdateStatus(ctx, tenantID, taskID, provisioningdomain.TaskDeadLetter, &reason)
	if err != nil || !settled {
		return nil, err
	}
	emit(deps.Emit, &provisioningdomain.UserProvisioningFailed{
		At: now, TenantID: tenantID, ConnectionID: task.ConnectionID, TaskID: taskID,
		SourceType: task.SourceType, SourceID: task.SourceID, Error: reason,
	})
	return task, nil
}

func resetConsecutiveFailures(ctx context.Context, deps JobHandlerDeps, tenantID, taskID string) error {
	task, err := deps.TaskRepo.Find(ctx, tenantID, taskID)
	if err != nil || task == nil {
		return err
	}
	conn, err := deps.ConnectionRepo.Find(ctx, tenantID, task.ConnectionID)
	if err != nil || conn == nil {
		return err
	}
	if conn.ConsecutiveFailureCount == 0 {
		return nil
	}
	_, err = deps.ConnectionRepo.Update(ctx, tenantID, task.ConnectionID, func(current *provisioningdomain.ProvisioningConnection) (*string, error) {
		current.ConsecutiveFailureCount = 0
		return nil, nil //nolint:nilnil // 資格情報を変えないことを表す。
	})
	return err
}

// recordConsecutiveFailure counts a terminal failure against the connection and
// quarantines it at the threshold. ConnectionQuarantined is emitted only on the
// failure that moves the connection into quarantine, after that is saved.
func recordConsecutiveFailure(ctx context.Context, deps JobHandlerDeps, tenantID, connectionID, reason string, now time.Time) error {
	quarantined := false
	conn, err := deps.ConnectionRepo.Update(ctx, tenantID, connectionID, func(current *provisioningdomain.ProvisioningConnection) (*string, error) {
		current.ConsecutiveFailureCount++
		if current.ConsecutiveFailureCount < current.QuarantineAfterConsecutiveFailure || current.Health == provisioningdomain.HealthQuarantined {
			return nil, nil //nolint:nilnil // 資格情報を変えないことを表す。
		}
		quarantined = true
		return nil, current.Quarantine(reason, now)
	})
	if err != nil || conn == nil || !quarantined {
		return err
	}
	announceQuarantine(ctx, deps.Emit, deps.Notifier, conn, reason, now)
	return nil
}

// announceQuarantine は、隔離を保存した後で ConnectionQuarantined を発行して notification_email へ知らせる。
// 連続失敗と誤削除ガードの両方の経路が使う。Notifier は fail-open なので、送信の失敗は隔離を取り消さない。
func announceQuarantine(ctx context.Context, emitFn func(spec.DomainEvent), notifier notificationports.Notifier, conn *provisioningdomain.ProvisioningConnection, reason string, now time.Time) {
	emit(emitFn, &provisioningdomain.ConnectionQuarantined{
		At: now, TenantID: conn.TenantID, ApplicationID: conn.ApplicationID, Reason: reason, ConsecutiveFailures: conn.ConsecutiveFailureCount,
	})
	if notification, ok := quarantineNotification(conn); ok && notifier != nil {
		notifier.Notify(ctx, notification)
	}
}

// quarantinedAtLayout は本文に載せる隔離の時刻の書式。受信者のタイムゾーンを知らないので UTC に固定する。
const quarantinedAtLayout = "2006-01-02 15:04 UTC"

// quarantineNotification は隔離した接続の通知を組み立てる。notification_email が未設定か空白だけなら false を返す。
// 宛先は User ではないので受信者の言語は空のままテナントの既定言語に任せ、全キー共通の user_display_name は空にする。
// 渡さないと、それを参照するテナントの上書きが描画に失敗し、通知が届かなくなる。
func quarantineNotification(conn *provisioningdomain.ProvisioningConnection) (notificationports.Notification, bool) {
	if conn.NotificationEmail == nil || strings.TrimSpace(*conn.NotificationEmail) == "" {
		return notificationports.Notification{}, false
	}
	return notificationports.Notification{
		TenantID: conn.TenantID,
		To:       strings.TrimSpace(*conn.NotificationEmail),
		Key:      notificationports.TemplateKeyProvisioningConnectionQuarantined,
		Vars: map[string]string{
			"user_display_name": "",
			"application_id":    conn.ApplicationID,
			"quarantine_reason": *conn.QuarantineReason,
			"quarantined_at":    conn.QuarantinedAt.UTC().Format(quarantinedAtLayout),
		},
	}, true
}
