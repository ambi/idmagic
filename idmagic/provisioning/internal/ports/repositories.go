// Package ports defines the Provisioning module's repository
// abstractions (docs/modules/provisioning/). Implementations live in
// idmagic/provisioning/internal/db_postgres.
package ports

import (
	"context"
	"errors"
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
)

// ErrConnectionAlreadyExists is returned by Register when the Application
// already has a ProvisioningConnection (docs/modules/provisioning/
// errors.ProvisioningConnectionAlreadyExistsError, "1 Application 1 connection").
var ErrConnectionAlreadyExists = errors.New("provisioning: connection already exists for this application")

// ErrApplicationNotFound は、接続を登録する Application がテナントに存在しないことを表す。
var ErrApplicationNotFound = errors.New("provisioning: application not found")

// ConnectionChange は最新の接続を書き換える。資格情報を置き換えるときだけ、新しい秘密の値を返す。
type ConnectionChange func(conn *provisioningdomain.ProvisioningConnection) (secret *string, err error)

// ProvisioningConnectionRepository persists ProvisioningConnection aggregates.
// CredentialSecret is a narrow accessor separate from Find: only the provisioning
// engine (T006) may call it to authenticate outbound requests, so admin read
// paths (which use Find) never see the plaintext/opaque secret
// (docs/modules/provisioning/ credential write-only 契約).
type ProvisioningConnectionRepository interface {
	// Register inserts a new connection together with its credential secret.
	// Returns ErrConnectionAlreadyExists if the Application already has one,
	// and ErrApplicationNotFound if the tenant has no such Application.
	Register(ctx context.Context, conn *provisioningdomain.ProvisioningConnection, secret string) error
	// Update は接続を固定して読み直し、change が変えた値を保存して返す。接続がなければ change を呼ばず nil を返す。
	// change が失敗すれば何も変えない。固定を保つ間に呼ぶので、change の中で外部へ通信しない。
	Update(ctx context.Context, tenantID, applicationID string, change ConnectionChange) (*provisioningdomain.ProvisioningConnection, error)
	Find(ctx context.Context, tenantID, applicationID string) (*provisioningdomain.ProvisioningConnection, error)
	// CredentialSecret returns the plaintext/opaque secret for outbound calls.
	CredentialSecret(ctx context.Context, tenantID, applicationID string) (string, error)
	// Delete は接続、資格情報、タスク、リンク、削除予約、フル同期と関連付けを一括削除する。
	// 接続が指定テナントに無ければ無操作とし、保存に失敗した場合はすべての状態を保つ。
	Delete(ctx context.Context, tenantID, applicationID string) error
	ListAll(ctx context.Context, tenantID string) ([]*provisioningdomain.ProvisioningConnection, error)
	// ListTenantsWithActiveConnections は有効な接続を持つテナントを返す。インクリメンタル同期がテナントを越えて接続を巡る入口である。
	ListTenantsWithActiveConnections(ctx context.Context) ([]string, error)
}

// RemoteResourceLinkRepository persists the correlation between an idmagic
// User/Group and its downstream SCIM resource.
type RemoteResourceLinkRepository interface {
	Find(ctx context.Context, connectionID string, sourceType provisioningdomain.ProvisioningSourceType, sourceID string) (*provisioningdomain.RemoteResourceLink, error)
	// Upsert は最初の同期ではリンクを作り、以後は保存済みのものより新しい LastSyncedVersion のリンクだけで置き換える。
	// 古いか同じバージョンのリンクでは何も変えない。
	Upsert(ctx context.Context, link *provisioningdomain.RemoteResourceLink) error
	// ListByConnection は接続の sourceType のリンクを source_id の順に返す。インクリメンタル同期が反映済みの状態として読む。
	ListByConnection(ctx context.Context, tenantID, connectionID string, sourceType provisioningdomain.ProvisioningSourceType) ([]*provisioningdomain.RemoteResourceLink, error)
	// ListByUser は、connectionIDs の接続が持つ User のリンクを、接続の ID をキーにして返す。
	ListByUser(ctx context.Context, tenantID string, connectionIDs []string, userID string) (map[string]*provisioningdomain.RemoteResourceLink, error)
	// Delete はリンクを消す。下流からリソースを削除したあと、リンクなしが「下流に何もない」を表すようにする。
	Delete(ctx context.Context, connectionID string, sourceType provisioningdomain.ProvisioningSourceType, sourceID string) error
}

// ProvisioningTaskRepository persists ProvisioningTask records.
type ProvisioningTaskRepository interface {
	// Save inserts a new task. It returns created=false without error when
	// an existing task already has the same idempotency key
	// (tenant_id, connection_id, source_type, source_id, source_version).
	Save(ctx context.Context, d *provisioningdomain.ProvisioningTask) (created bool, err error)
	Find(ctx context.Context, tenantID, taskID string) (*provisioningdomain.ProvisioningTask, error)
	// ListByConnection lists tasks for a connection, most recent first.
	// status filters to a single status when non-nil.
	ListByConnection(ctx context.Context, tenantID, connectionID string, status *provisioningdomain.ProvisioningTaskStatus, limit int) ([]*provisioningdomain.ProvisioningTask, error)
	// ListPageByConnection returns up to limit tasks for a connection
	// ordered by (created_at, id) descending — matching ListByConnection's
	// pre-existing "most recent first" order, with id as tie-break — status
	// filters to a single status when non-nil. afterCreatedAt/afterID are the
	// keyset continuation cursor; zero/"" for the first page.
	ListPageByConnection(ctx context.Context, tenantID, connectionID string, status *provisioningdomain.ProvisioningTaskStatus, sourceType *provisioningdomain.ProvisioningSourceType, afterCreatedAt time.Time, afterID string, limit int) ([]*provisioningdomain.ProvisioningTask, error)
	ListPageBeforeByConnection(ctx context.Context, tenantID, connectionID string, status *provisioningdomain.ProvisioningTaskStatus, sourceType *provisioningdomain.ProvisioningSourceType, beforeCreatedAt time.Time, beforeID string, limit int) ([]*provisioningdomain.ProvisioningTask, error)
	// ListUnenqueued は pending のタスクを (created_at, id) の昇順で、カーソルより後から返す。
	// 隔離または無効化による保留では前の job_id を持つため、job_id の有無では絞らない。
	ListUnenqueued(ctx context.Context, afterCreatedAt time.Time, afterID string, limit int) ([]*provisioningdomain.ProvisioningTask, error)
	// AttachJob は pending のタスクを新しいジョブへ関連付けて in_flight にする。
	// 前のジョブを持つ保留も対象とし、pending かつ走査時の previousJobID に一致するときだけ更新する。
	AttachJob(ctx context.Context, tenantID, taskID, jobID string, previousJobID *string) (attached bool, err error)
	// Suspend は接続の隔離または無効化により、一致するジョブで実行中のタスクだけを pending に戻す。
	// 再投入の重複排除に使う前の job_id と last_error は保持する。
	Suspend(ctx context.Context, tenantID, taskID, jobID string) (bool, error)
	// UpdateStatus は終端に達していないタスクの状態と直近のエラー（nil なら消す）を保存する。
	// タスクがないか、別のジョブが先に終端へ進めていれば、何も変えず false を返す。
	// 遷移先がライフサイクルの宣言する遷移であることは、呼び出し側が確かめる。
	UpdateStatus(ctx context.Context, tenantID, taskID string, status provisioningdomain.ProvisioningTaskStatus, lastError *string) (bool, error)
	// RetryDeadLetter は dead_letter のタスクを pending に戻し、last_error を消す。dead_letter でなければ false を返す。
	// 前の job_id は保持する。断念したジョブは Jobs でまだ終わっていないことがあり、次の投入の重複排除で
	// そのジョブに戻らないためである。
	RetryDeadLetter(ctx context.Context, tenantID, taskID string) (bool, error)
	// ListUnsettledByConnection は接続の sourceType のタスクのうち succeeded 以外を返す。
	// インクリメンタル同期が、決着を待つべき対象を見分けるために読む。
	ListUnsettledByConnection(ctx context.Context, tenantID, connectionID string, sourceType provisioningdomain.ProvisioningSourceType) ([]*provisioningdomain.ProvisioningTask, error)

	// LatestUserStops は、User の無効化と削除のタスクのうち source_version が sinceVersion 以上のものから、
	// connectionIDs の接続ごとに最新の一件を、接続の ID をキーにして返す。
	LatestUserStops(ctx context.Context, tenantID string, connectionIDs []string, userID string, sinceVersion int64) (map[string]*provisioningdomain.ProvisioningTask, error)

	// 猶予期間つき削除の予約はプロビジョニングタスクの前段であり、実体化で予約の遷移とプロビジョニングタスクの挿入を
	// 同時に行うため、プロビジョニングタスクと同じリポジトリが持つ。

	// ScheduleDeprovision は予約を保存する。同じ (tenant, connection, user) に scheduled の
	// 予約があれば、その期限を保つために作らず created=false を返す。
	ScheduleDeprovision(ctx context.Context, s *provisioningdomain.ScheduledDeprovision) (created bool, err error)
	// CancelScheduledDeprovisions は (tenant, connection, user) の scheduled の予約のうち、
	// SourceVersion が beforeVersion より小さいものを cancelled にし、その件数を返す。
	CancelScheduledDeprovisions(ctx context.Context, tenantID, connectionID, userID string, beforeVersion int64, now time.Time) (int, error)
	// ListDueDeprovisions は全テナントから、now の時点で期限に達した scheduled の予約を期限の古い順に返す。
	ListDueDeprovisions(ctx context.Context, now time.Time, limit int) ([]*provisioningdomain.ScheduledDeprovision, error)
	// MaterializeDeprovision は予約がまだ scheduled のときだけ materialized にし、d を挿入する。
	// 取消と競合して予約が scheduled でなくなっていれば、何も変えず false を返す。
	MaterializeDeprovision(ctx context.Context, s *provisioningdomain.ScheduledDeprovision, d *provisioningdomain.ProvisioningTask) (bool, error)

	// フル同期は対象のプロビジョニングタスクを数えて完了を判定するため、プロビジョニングタスクと同じリポジトリが持つ。

	// StartFullResync は、running のフル同期、その対象のプロビジョニングタスク、接続の最後のフル同期の時刻を一緒に確定し、
	// 作ったタスクの数を返す。どれかを保存できなければ、何も残さない。
	StartFullResync(ctx context.Context, r *provisioningdomain.FullResync, tasks []*provisioningdomain.ProvisioningTask) (created int, err error)
	// SaveFullResync は running のフル同期を保存する。
	SaveFullResync(ctx context.Context, r *provisioningdomain.FullResync) error
	// SaveFullResyncTask は d を挿入し、同じ文でフル同期へ関連付ける。
	// 同じ冪等キーのプロビジョニングタスクがあれば、どちらもせず created=false を返す。
	SaveFullResyncTask(ctx context.Context, fullResyncID string, d *provisioningdomain.ProvisioningTask) (created bool, err error)
	// FindFullResyncByTask はプロビジョニングタスクが属するフル同期を返す。属さなければ nil を返す。
	FindFullResyncByTask(ctx context.Context, tenantID, taskID string) (*provisioningdomain.FullResync, error)
	// TallyFullResync はフル同期へ関連付いたプロビジョニングタスクを状態ごとに数える。
	TallyFullResync(ctx context.Context, tenantID, fullResyncID string) (provisioningdomain.FullResyncTally, error)
	// CompleteFullResync は保存済みのフル同期が running のときだけ r の完了を書き込む。
	// 別の呼び出しがすでに完了させていれば、何も変えず false を返す。
	CompleteFullResync(ctx context.Context, r *provisioningdomain.FullResync) (bool, error)
}
