package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ReconcileDeps は ReconcileConnections の依存である。
type ReconcileDeps struct {
	ConnectionRepo provisioningports.ProvisioningConnectionRepository
	TaskRepo       provisioningports.ProvisioningTaskRepository
	LinkRepo       provisioningports.RemoteResourceLinkRepository
	// AssignmentRepo は assigned_only の接続のスコープを決める。nil なら、どの User も割り当てられていないとみなす。
	AssignmentRepo appports.AssignmentRepository
	UserRepo       userports.UserRepository
	// Emit は誤削除ガードで接続を隔離したときの ConnectionQuarantined を、保存の後に発行する。nil なら発行しない。
	Emit func(spec.DomainEvent)
	// Notifier は誤削除ガードで接続を隔離したときに notification_email へメールを送る。nil なら送らない。
	Notifier notificationports.Notifier
}

// ReconcileConnections は全テナントの有効な接続をインクリメンタル同期で処理し、作ったプロビジョニングタスクと予約の数を返す。
// 1 接続の失敗はほかの接続のインクリメンタル同期を止めず、まとめて返す。limit は 1 接続につき 1 回で作る数の上限である。
func ReconcileConnections(ctx context.Context, deps ReconcileDeps, limit int, now time.Time) (int, error) {
	tenants, err := deps.ConnectionRepo.ListTenantsWithActiveConnections(ctx)
	if err != nil {
		return 0, err
	}
	created := 0
	var errs []error
	for _, tenantID := range tenants {
		connections, err := deps.ConnectionRepo.ListAll(ctx, tenantID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, conn := range connections {
			if !conn.CanProvision() {
				continue
			}
			n, err := reconcileConnection(ctx, deps, *conn, limit, now)
			created += n
			if err != nil {
				errs = append(errs, fmt.Errorf("provisioning: reconcile connection %s: %w", conn.ApplicationID, err))
			}
		}
	}
	return created, errors.Join(errs...)
}

func reconcileConnection(ctx context.Context, deps ReconcileDeps, conn provisioningdomain.ProvisioningConnection, limit int, now time.Time) (int, error) {
	in, err := readReconcileInput(ctx, deps, conn)
	if err != nil {
		return 0, err
	}
	in.Limit = limit
	plan := provisioningdomain.PlanReconciliation(in)
	if plan.QuarantineReason != "" {
		// インクリメンタル同期の開始時に読んだ接続ではなく最新の接続を隔離し、その間の管理操作を上書きしない。
		current, err := deps.ConnectionRepo.Update(ctx, conn.TenantID, conn.ApplicationID, func(current *provisioningdomain.ProvisioningConnection) (*string, error) {
			return nil, current.Quarantine(plan.QuarantineReason, now)
		})
		if errors.Is(err, provisioningdomain.ErrConnectionAlreadyQuarantined) {
			return 0, nil
		}
		if err != nil || current == nil {
			return 0, err
		}
		announceQuarantine(ctx, deps.Emit, deps.Notifier, current, plan.QuarantineReason, now)
		return 0, nil
	}
	created := 0
	for _, action := range plan.Actions {
		ok, err := saveReconcileAction(ctx, deps, conn, action, now)
		if err != nil {
			return created, err
		}
		if ok {
			created++
		}
	}
	return created, nil
}

// readReconcileInput は、接続のスコープ内の User と、リンクだけが残る User を読む。
//
// 読み取りは一つのトランザクションではないので、タスク、リンク、割り当てと User の順を入れ替えてはならない。
// ExecuteTask はリンクを保存してからタスクを succeeded にする。リンクを先に読むと、その後に完了したタスクは
// リンクにも未確定のタスクにも現れず、反映済みの User にタスクを作り直してしまう。
// 割り当てをリンクより先に読むと、その間に解除を反映した User を、古い割り当てを根拠に再有効化してしまう。
func readReconcileInput(ctx context.Context, deps ReconcileDeps, conn provisioningdomain.ProvisioningConnection) (provisioningdomain.ReconcileInput, error) {
	tenantID := conn.TenantID
	tasks, err := deps.TaskRepo.ListUnsettledByConnection(ctx, tenantID, conn.ApplicationID, provisioningdomain.SourceTypeUser)
	if err != nil {
		return provisioningdomain.ReconcileInput{}, err
	}
	links, err := deps.LinkRepo.ListByConnection(ctx, tenantID, conn.ApplicationID, provisioningdomain.SourceTypeUser)
	if err != nil {
		return provisioningdomain.ReconcileInput{}, err
	}
	assigned, err := assignedUserIDs(ctx, deps, conn)
	if err != nil {
		return provisioningdomain.ReconcileInput{}, err
	}
	users, err := deps.UserRepo.FindAll(ctx, tenantID)
	if err != nil {
		return provisioningdomain.ReconcileInput{}, err
	}

	in := provisioningdomain.ReconcileInput{
		Connection: conn,
		Links:      make(map[string]provisioningdomain.RemoteResourceLink, len(links)),
		Tasks:      map[string][]provisioningdomain.ReconcileTask{},
	}
	seen := make(map[string]bool, len(users))
	for _, user := range users {
		seen[user.ID] = true
		in.Users = append(in.Users, provisioningdomain.ReconcileUser{
			ID: user.ID, Active: user.IsActive(), Version: user.UpdatedAt.UnixNano(),
			InScope: conn.Scope == provisioningdomain.ScopeAllUsers || assigned[user.ID],
		})
	}
	for _, link := range links {
		in.Links[link.SourceID] = *link
		if seen[link.SourceID] {
			continue
		}
		user, err := deps.UserRepo.FindBySubIncludingDeleted(ctx, link.SourceID)
		if err != nil {
			return provisioningdomain.ReconcileInput{}, err
		}
		if user != nil && user.TenantID != tenantID {
			// FindBySubIncludingDeleted はテナントを取らない。別テナントの User を消す判断はしない。
			continue
		}
		in.Users = append(in.Users, provisioningdomain.ReconcileUser{ID: link.SourceID, Deleted: true, Version: deletedVersion(user)})
	}
	for _, task := range tasks {
		in.Tasks[task.SourceID] = append(in.Tasks[task.SourceID], provisioningdomain.ReconcileTask{Status: task.Status, SourceVersion: task.SourceVersion})
	}
	return in, nil
}

func assignedUserIDs(ctx context.Context, deps ReconcileDeps, conn provisioningdomain.ProvisioningConnection) (map[string]bool, error) {
	assigned := map[string]bool{}
	if conn.Scope == provisioningdomain.ScopeAllUsers || deps.AssignmentRepo == nil {
		return assigned, nil
	}
	assignments, err := deps.AssignmentRepo.ListByApplication(ctx, conn.TenantID, conn.ApplicationID)
	if err != nil {
		return nil, err
	}
	for _, a := range assignments {
		if a.SubjectType == appdomain.AssignmentSubjectUser {
			assigned[a.SubjectID] = true
		}
	}
	return assigned, nil
}

// deletedVersion は削除済みの User のバージョンを返す。行ごと消えた User は、どの dead_letter よりも古いとみなす。
func deletedVersion(user *userdomain.User) int64 {
	if user == nil {
		return 0
	}
	return user.UpdatedAt.UnixNano()
}

// saveReconcileAction はインクリメンタル同期の結果 1 件を保存し、新しく作ったかを返す。
func saveReconcileAction(ctx context.Context, deps ReconcileDeps, conn provisioningdomain.ProvisioningConnection, action provisioningdomain.ReconcileAction, now time.Time) (bool, error) {
	id, err := spec.NewUUIDv4()
	if err != nil {
		return false, err
	}
	version := now.UnixNano()
	if action.Schedule {
		reservation := provisioningdomain.NewScheduledDeprovision(id, conn.TenantID, conn.ApplicationID, action.UserID, version, now, conn.DeprovisionPolicy.GracePeriodDays)
		return deps.TaskRepo.ScheduleDeprovision(ctx, reservation)
	}
	return deps.TaskRepo.Save(ctx, &provisioningdomain.ProvisioningTask{
		ID: id, TenantID: conn.TenantID, ConnectionID: conn.ApplicationID, SourceType: provisioningdomain.SourceTypeUser, SourceID: action.UserID,
		SourceVersion: version, Operation: action.Operation, Status: provisioningdomain.TaskPending, CreatedAt: now, UpdatedAt: now,
	})
}
