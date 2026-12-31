package usecases

import (
	"context"
	"errors"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
)

// ErrUserNotFound は、User がテナントに存在しないことを表す。
var ErrUserNotFound = errors.New("provisioning: user not found")

// UserProvisioningDeps are GetUserProvisioning's dependencies.
type UserProvisioningDeps struct {
	ConnectionRepo  provisioningports.ProvisioningConnectionRepository
	TaskRepo        provisioningports.ProvisioningTaskRepository
	LinkRepo        provisioningports.RemoteResourceLinkRepository
	ApplicationRepo appports.ApplicationRepository
	AssignmentRepo  appports.AssignmentRepository
	UserRepo        userports.UserRepository
}

// UserProvisioningConnection は、一つの接続から見た User のプロビジョニングの状況である。
type UserProvisioningConnection struct {
	ApplicationID   string
	ApplicationName string
	DisableEffect   provisioningdomain.UserDisableEffect
	Downstream      provisioningdomain.UserDownstreamState
	Deprovisioning  provisioningdomain.UserDeprovisioningState
	// Task は Deprovisioning の根拠にしたタスクである。
	Task *provisioningdomain.ProvisioningTask
}

// GetUserProvisioning は、User に関わる接続ごとに、無効化したときに行うことと、いまの停止の反映の状況を返す
// (REQ-PROVISIONING-023)。
func GetUserProvisioning(ctx context.Context, deps UserProvisioningDeps, tenantID, userID string) ([]UserProvisioningConnection, error) {
	user, err := deps.UserRepo.FindBySub(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantID {
		return nil, ErrUserNotFound
	}
	connections, err := deps.ConnectionRepo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(connections))
	for i, conn := range connections {
		ids[i] = conn.ApplicationID
	}
	links, err := deps.LinkRepo.ListByUser(ctx, tenantID, ids, userID)
	if err != nil {
		return nil, err
	}
	stopped := !user.IsActive()
	// 停止した時刻が分からない User では、どのタスクがいまの停止のものか決められないので、記録なしとして扱う。
	stops := map[string]*provisioningdomain.ProvisioningTask{}
	if at := user.Lifecycle.StatusChangedAt; stopped && at != nil {
		if stops, err = deps.TaskRepo.LatestUserStops(ctx, tenantID, ids, userID, at.UnixNano()); err != nil {
			return nil, err
		}
	}
	assigned, err := assignedApplications(ctx, deps.AssignmentRepo, tenantID, userID)
	if err != nil {
		return nil, err
	}
	out := make([]UserProvisioningConnection, 0, len(connections))
	for _, conn := range connections {
		id := conn.ApplicationID
		inScope := conn.Scope == provisioningdomain.ScopeAllUsers || assigned[id]
		if !inScope && links[id] == nil && stops[id] == nil {
			continue
		}
		app, err := deps.ApplicationRepo.FindByID(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if app == nil {
			// 接続を読んだ後にアプリケーションごと削除された。
			continue
		}
		out = append(out, UserProvisioningConnection{
			ApplicationID: id, ApplicationName: app.Name,
			DisableEffect:  conn.DisableEffectOn(inScope),
			Downstream:     provisioningdomain.DownstreamStateOf(links[id]),
			Deprovisioning: provisioningdomain.DeprovisioningStateOf(stopped, stops[id]),
			Task:           stops[id],
		})
	}
	return out, nil
}

// assignedApplications は、User に直接割り当てたアプリケーションの集合を返す。
func assignedApplications(ctx context.Context, repo appports.AssignmentRepository, tenantID, userID string) (map[string]bool, error) {
	assignments, err := repo.ListBySubjects(ctx, tenantID, []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: userID}})
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(assignments))
	for _, a := range assignments {
		out[a.ApplicationID] = true
	}
	return out, nil
}
