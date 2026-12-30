package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
)

type reconcileFixture struct {
	t              *testing.T
	deps           provisioningusecases.ReconcileDeps
	connRepo       provisioningports.ProvisioningConnectionRepository
	taskRepo       provisioningports.ProvisioningTaskRepository
	linkRepo       provisioningports.RemoteResourceLinkRepository
	userRepo       userports.UserRepository
	assignmentRepo appports.AssignmentRepository
}

func newReconcileFixture(t *testing.T, conn *provisioningdomain.ProvisioningConnection) *reconcileFixture {
	t.Helper()
	f := &reconcileFixture{
		t: t, taskRepo: stores(t).TaskRepo,
		linkRepo: stores(t).RemoteLinkRepo, userRepo: idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo,
		assignmentRepo: apps.Module(rows.Isolated(t)).AssignmentRepo,
	}
	f.connRepo = stores(t).ConnectionRepo
	f.deps = provisioningusecases.ReconcileDeps{
		ConnectionRepo: f.connRepo, TaskRepo: f.taskRepo, LinkRepo: f.linkRepo, UserRepo: f.userRepo, AssignmentRepo: f.assignmentRepo,
	}
	if err := f.connRepo.Register(context.Background(), conn, "secret"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return f
}

func (f *reconcileFixture) saveUser(tenantID, id string, status idmdomain.UserStatus) {
	f.t.Helper()
	user := &userdomain.User{
		ID: id, TenantID: tenantID, PreferredUsername: id, Lifecycle: userdomain.UserLifecycle{Status: status},
		CreatedAt: clock.Now().Add(-time.Hour), UpdatedAt: clock.Now().Add(-time.Hour),
	}
	if err := testing_put.User(context.Background(), f.userRepo, user); err != nil {
		f.t.Fatalf("Save(user) error = %v", err)
	}
}

func (f *reconcileFixture) linkActiveUser(connectionID, userID string) {
	f.t.Helper()
	link := provisioningdomain.NewRemoteResourceLink(connectionID, testTenantID, provisioningdomain.SourceTypeUser, userID)
	_ = link.ApplySync(clock.Now().UnixNano(), "remote-"+userID, userID, nil, clock.Now())
	link.Active = true
	if err := f.linkRepo.Upsert(context.Background(), link); err != nil {
		f.t.Fatalf("Upsert(link) error = %v", err)
	}
}

func (f *reconcileFixture) reconcile(now time.Time) int {
	f.t.Helper()
	created, err := provisioningusecases.ReconcileConnections(context.Background(), f.deps, 100, now)
	if err != nil {
		f.t.Fatalf("ReconcileConnections() error = %v", err)
	}
	return created
}

func (f *reconcileFixture) tasks(connectionID string) []*provisioningdomain.ProvisioningTask {
	f.t.Helper()
	tasks, err := f.taskRepo.ListByConnection(context.Background(), testTenantID, connectionID, nil, 100)
	if err != nil {
		f.t.Fatalf("ListByConnection() error = %v", err)
	}
	return tasks
}

// 猶予期間つきの削除は、削除のプロビジョニングタスクではなく予約として保存し、期限の到来後に実体化する。
func TestReconcileConnections_SchedulesTheDeletionOfADeletedUserWithAGracePeriod(t *testing.T) {
	conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
	conn.DeprovisionPolicy.OnDelete = provisioningdomain.DeprovisionDelete
	conn.DeprovisionPolicy.GracePeriodDays = 7
	f := newReconcileFixture(t, conn)
	f.saveUser(testTenantID, rows.ID("u-deleted"), idmdomain.UserStatusDeleted)
	f.linkActiveUser(rows.ID("app-1"), rows.ID("u-deleted"))
	now := clock.Now()

	if created := f.reconcile(now); created != 1 {
		t.Fatalf("created = %d, want 1 reservation", created)
	}
	if tasks := f.tasks(rows.ID("app-1")); len(tasks) != 0 {
		t.Fatalf("tasks = %+v, want none before the grace period elapses", tasks)
	}
	due, err := f.taskRepo.ListDueDeprovisions(context.Background(), now.Add(8*24*time.Hour), 10)
	if err != nil || len(due) != 1 || due[0].UserID != rows.ID("u-deleted") {
		t.Fatalf("due reservations = %+v, err=%v, want one for u-deleted", due, err)
	}
	if created := f.reconcile(now.Add(time.Minute)); created != 0 {
		t.Fatalf("second reconcile created = %d, want 0 (the reservation already exists)", created)
	}
}

// 削除済みの User の読み取りはテナントを取らないので、リンクが別テナントの User を指していれば手を出さない。
func TestReconcileConnections_LeavesALinkToAnotherTenantsUserAlone(t *testing.T) {
	f := newReconcileFixture(t, activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers))
	f.saveUser(rows.ID("tenant-b"), rows.ID("u-foreign"), idmdomain.UserStatusDeleted)
	f.linkActiveUser(rows.ID("app-1"), rows.ID("u-foreign"))

	if created := f.reconcile(clock.Now()); created != 0 {
		t.Fatalf("created = %d, want 0 for another tenant's user: %+v", created, f.tasks(rows.ID("app-1")))
	}
}

// assigned_only の接続では、割り当てのある User だけがスコープに入る。
func TestReconcileConnections_ScopesAnAssignedOnlyConnectionByAssignments(t *testing.T) {
	f := newReconcileFixture(t, activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAssignedOnly))
	f.saveUser(testTenantID, rows.ID("u-assigned"), idmdomain.UserStatusActive)
	f.saveUser(testTenantID, rows.ID("u-unassigned"), idmdomain.UserStatusActive)
	if err := f.assignmentRepo.Replace(context.Background(), &appdomain.ApplicationAssignment{
		TenantID: testTenantID, ApplicationID: rows.ID("app-1"), SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("u-assigned"),
		CreatedAt: clock.Now(), UpdatedAt: clock.Now(), Visibility: appdomain.AssignmentVisible,
	}); err != nil {
		t.Fatalf("Save(assignment) error = %v", err)
	}

	if created := f.reconcile(clock.Now()); created != 1 {
		t.Fatalf("created = %d, want 1", created)
	}
	tasks := f.tasks(rows.ID("app-1"))
	if len(tasks) != 1 || tasks[0].SourceID != rows.ID("u-assigned") || tasks[0].Operation != provisioningdomain.OperationCreate {
		t.Fatalf("tasks = %+v, want one create for u-assigned", tasks)
	}
}

// 隔離中と無効の接続にはインクリメンタル同期を実行しない。インクリメンタル同期が隔離を迂回して下流へ書き込むと、隔離の意味がなくなる。
func TestReconcileConnections_SkipsQuarantinedAndDisabledConnections(t *testing.T) {
	quarantined := activeConnection(rows.ID("app-q"), provisioningdomain.ScopeAllUsers)
	quarantined.Health = provisioningdomain.HealthQuarantined
	now := clock.Now()
	quarantined.QuarantinedAt = &now
	f := newReconcileFixture(t, quarantined)
	disabled := activeConnection(rows.ID("app-d"), provisioningdomain.ScopeAllUsers)
	disabled.Status = provisioningdomain.ConnectionDisabled
	if err := f.connRepo.Register(context.Background(), disabled, "secret"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	f.saveUser(testTenantID, rows.ID("u1"), idmdomain.UserStatusActive)

	if created := f.reconcile(now); created != 0 {
		t.Fatalf("created = %d, want 0 for quarantined and disabled connections", created)
	}
}
