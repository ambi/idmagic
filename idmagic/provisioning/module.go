// Package provisioning is the Provisioning module's top-level wiring
// point (Module pattern): Module aggregates the persistence
// dependencies bootstrap injects, and JobEnqueuer/Notifiers build the
// cross-module adapters (Jobs enqueue, IdManagement/Application capture
// notification) other composition-root code wires in.
package provisioning

import (
	"context"
	"encoding/json"

	appports "github.com/ambi/idmagic/idmagic/application/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	provisioningscim "github.com/ambi/idmagic/idmagic/provisioning/internal/client_scim"
	"github.com/ambi/idmagic/idmagic/provisioning/internal/db_postgres"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioninghttp "github.com/ambi/idmagic/idmagic/provisioning/internal/handlers_http"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

// NewTargetClient builds the outbound SCIM wire client for conn (decision 2).
// The connection's auth method selects how the outbound Authorization value is
// obtained: bearer_token presents the stored secret, oauth2_client_credentials
// exchanges it for an access token (RFC 6749 §4.4) and refreshes it. secret is
// the decrypted credential — a bearer token, or the OAuth2 client secret.
func NewTargetClient(conn *provisioningdomain.ProvisioningConnection, secret string) (provisioningports.ProvisioningTargetClient, error) {
	return provisioningscim.NewClient(conn.BaseURL, conn.Credential, secret)
}

// TargetClientFactory は、worker の通信先をテストで差し替えるために使う。
type TargetClientFactory = func(*provisioningdomain.ProvisioningConnection, string) (provisioningports.ProvisioningTargetClient, error)

// Module holds the Provisioning module's persistence dependencies.
type Module struct {
	ConnectionRepo provisioningports.ProvisioningConnectionRepository
	RemoteLinkRepo provisioningports.RemoteResourceLinkRepository
	TaskRepo       provisioningports.ProvisioningTaskRepository
	pool           postgres.DB
}

func (m Module) captureDeps(assignmentRepo appports.AssignmentRepository) provisioningusecases.CaptureDeps {
	return provisioningusecases.CaptureDeps{ConnectionRepo: m.ConnectionRepo, TaskRepo: m.TaskRepo, AssignmentRepo: assignmentRepo}
}

// UserNotifier builds the userports.ProvisioningNotifier IdManagement calls
// after committing a User mutation (decision 4).
func (m Module) UserNotifier(assignmentRepo appports.AssignmentRepository) userports.ProvisioningNotifier {
	return provisioningusecases.UserMutationNotifier{CaptureDeps: m.captureDeps(assignmentRepo)}
}

// GroupNotifier builds the groupports.ProvisioningNotifier IdManagement calls
// after committing a Group mutation. Group tasks are gated by the
// connection's push_groups flag inside capture, so wiring this unconditionally
// does not start writing downstream for connections that have it off.
func (m Module) GroupNotifier(assignmentRepo appports.AssignmentRepository) groupports.ProvisioningNotifier {
	return provisioningusecases.GroupMutationNotifier{CaptureDeps: m.captureDeps(assignmentRepo)}
}

// AssignmentNotifier builds the appports.ProvisioningNotifier Application calls
// after committing an assignment change.
func (m Module) AssignmentNotifier(assignmentRepo appports.AssignmentRepository) appports.ProvisioningNotifier {
	return provisioningusecases.AssignmentMutationNotifier{CaptureDeps: m.captureDeps(assignmentRepo)}
}

// jobEnqueuer implements usecases.Enqueuer against the Jobs module.
type jobEnqueuer struct {
	Jobs jobsports.Enqueuer
}

func (e jobEnqueuer) EnqueueProvisioningTask(ctx context.Context, tenantID, dedupKey, taskID string) (string, error) {
	params, err := json.Marshal(map[string]string{"task_id": taskID})
	if err != nil {
		return "", err
	}
	now := clock.Now()
	job, err := e.Jobs.Enqueue(ctx, jobsports.EnqueueInput{
		TenantID: tenantID, Kind: provisioningusecases.KindProvisioningTask, Params: params, DedupKey: &dedupKey, Now: now,
	}, now)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// DispatchJobs は、ディスパッチャーがタスクの関連付けと同じトランザクションでジョブを投入するために、
// Jobs と Tenancy から受け取る依存である。
type DispatchJobs struct {
	EnqueuerInTx func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer
	QuotasInTx   func(pgx.Tx) tenantports.QuotaRepository
}

// DispatcherDeps は DispatchPendingTasks の依存を組み立てる。emit は投入のイベントと ProvisioningTaskStarted を受け取る。
// worker が発行先を決めずに組み立てられないよう引数にする。
func (m Module) DispatcherDeps(jobs DispatchJobs, emit func(spec.DomainEvent)) provisioningusecases.DispatcherDeps {
	if m.pool == nil || jobs.EnqueuerInTx == nil || jobs.QuotasInTx == nil || emit == nil {
		panic("provisioning: the dispatcher requires a database, transactional job and quota factories, and an event sink")
	}
	return provisioningusecases.DispatcherDeps{TaskRepo: m.TaskRepo, ConnectionRepo: m.ConnectionRepo, InTransaction: m.dispatchTransaction(jobs, emit), Emit: emit}
}

func (m Module) dispatchTransaction(jobs DispatchJobs, emit func(spec.DomainEvent)) provisioningusecases.DispatchTransaction {
	return func(ctx context.Context, run func(provisioningusecases.Enqueuer, provisioningusecases.JobAttacher) error) error {
		var events []spec.DomainEvent
		_, err := postgres.InTransaction(ctx, m.pool, func(tx pgx.Tx) (struct{}, error) {
			enqueuer := jobs.EnqueuerInTx(tx, jobs.QuotasInTx(tx), func(event spec.DomainEvent) { events = append(events, event) })
			return struct{}{}, run(jobEnqueuer{Jobs: enqueuer}, &db_postgres.ProvisioningTaskRepository{Pool: postgres.BindTransaction(tx)})
		})
		for _, event := range events {
			// 巻き戻した投入のイベントは捨てる。クォータの拒否は、巻き戻しても起きた事実なので知らせる。
			if _, refused := event.(*tenancydomain.QuotaExceeded); err == nil || refused {
				emit(event)
			}
		}
		return err
	}
}

// ReconcileDeps はインクリメンタル同期の依存を組み立てる。User と割り当ては、インクリメンタル同期があるべき状態として読む記録の正である。
// emit は誤削除ガードによる ConnectionQuarantined を、notifier はその隔離を notification_email へ知らせるメールを受け取る。
// worker が発行先と送信手段を決めずに組み立てられないよう引数にする。
func (m Module) ReconcileDeps(userRepo userports.UserRepository, assignmentRepo appports.AssignmentRepository, emit func(spec.DomainEvent), notifier notificationports.Notifier) provisioningusecases.ReconcileDeps {
	return provisioningusecases.ReconcileDeps{
		ConnectionRepo: m.ConnectionRepo, TaskRepo: m.TaskRepo, LinkRepo: m.RemoteLinkRepo,
		AssignmentRepo: assignmentRepo, UserRepo: userRepo, Emit: emit, Notifier: notifier,
	}
}

// JobHandlerDeps builds ProvisioningTaskHandler's dependencies.
// memberSource is what makes push_groups reach a downstream: without it the
// Group's own attributes still go out, but its membership does not. emit receives
// the task's terminal transition and the connection's quarantine, and notifier
// receives the mail that tells notification_email about the quarantine.
func (m Module) JobHandlerDeps(
	attrSource provisioningports.AttributeSource,
	memberSource provisioningports.GroupMemberSource,
	newTargetClient func(*provisioningdomain.ProvisioningConnection, string) (provisioningports.ProvisioningTargetClient, error),
	emit func(spec.DomainEvent),
	notifier notificationports.Notifier,
) provisioningusecases.JobHandlerDeps {
	return provisioningusecases.JobHandlerDeps{
		ExecuteTaskDeps: provisioningusecases.ExecuteTaskDeps{
			ConnectionRepo: m.ConnectionRepo, TaskRepo: m.TaskRepo, LinkRepo: m.RemoteLinkRepo,
			AttributeSource: attrSource, GroupMemberSource: memberSource, NewTargetClient: newTargetClient,
		},
		ConnectionRepo: m.ConnectionRepo, TaskRepo: m.TaskRepo, Emit: emit, Notifier: notifier,
	}
}

// Register registers the Application-detail "provisioning" subroute and the
// tenant-wide aggregate view (docs/modules/provisioning/ §設定の置き場所).
func (m Module) Register(g *echo.Group, deps support.Deps, authenticator *support.Authenticator, applicationRepo appports.ApplicationRepository, assignmentRepo appports.AssignmentRepository, userRepo userports.UserRepository, groupRepo groupports.GroupRepository, newClient TargetClientFactory) {
	provisioninghttp.RegisterRoutes(g, provisioninghttp.Deps{
		Deps: deps, Authenticator: authenticator,
		ConnectionRepo: m.ConnectionRepo, TaskRepo: m.TaskRepo, LinkRepo: m.RemoteLinkRepo,
		ApplicationRepo: applicationRepo, AssignmentRepo: assignmentRepo, UserRepo: userRepo, GroupRepo: groupRepo,
		NewTargetClient: newClient,
	})
}

// KindProvisioningTask re-exports usecases.KindProvisioningTask so
// bootstrap/worker code doesn't need to import idmagic/provisioning/usecases
// directly just for the Jobs handler registry key.
const KindProvisioningTask = provisioningusecases.KindProvisioningTask

// Handler re-exports usecases.ProvisioningTaskHandler for worker wiring.
func Handler(deps provisioningusecases.JobHandlerDeps) jobsports.Handler {
	return provisioningusecases.ProvisioningTaskHandler(deps)
}
