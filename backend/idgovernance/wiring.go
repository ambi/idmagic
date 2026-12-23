package idgovernance

import (
	"context"
	"time"

	appports "github.com/ambi/idmagic/backend/application/ports"
	"github.com/ambi/idmagic/backend/idgovernance/internal/db_memory"
	"github.com/ambi/idmagic/backend/idgovernance/internal/db_postgres"
	"github.com/ambi/idmagic/backend/idgovernance/internal/handlers_http"
	igports "github.com/ambi/idmagic/backend/idgovernance/internal/ports"
	igusecases "github.com/ambi/idmagic/backend/idgovernance/internal/usecases"
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/backend/shared/notification/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

func NewMemoryModule(users userports.UserRepository) Module {
	reviews := db_memory.NewAccessReviewRepository()
	workflows := db_memory.NewLifecycleWorkflowRepository()
	runs := db_memory.NewLifecycleWorkflowRunRepository()
	capture := &db_memory.UserWorkflowCapture{Users: users, Runs: runs}
	return Module{
		AccessReviewPlans: reviews, AccessReviews: reviews,
		LifecycleWorkflowRepo: workflows, LifecycleWorkflowRunRepo: runs, UserWorkflowCapture: capture,
		UserMutationCommitter: igusecases.UserMutationCommitter{WorkflowRepo: workflows, Capture: capture, UserRepo: users, RunRepo: runs},
		memoryRuns:            runs,
	}
}

// WithMemoryJobs は、メモリの実行の記録の排他の中で newEnqueuer の投入器を使い、Job の投入と関連付けを行う操作を結ぶ。
// newEnqueuer は、発行するイベントを渡された emit に預ける投入器を返す。
func (m Module) WithMemoryJobs(newEnqueuer func(emit func(spec.DomainEvent)) jobsports.Enqueuer) Module {
	if m.memoryRuns == nil || newEnqueuer == nil {
		panic("idgovernance: WithMemoryJobs requires a memory module and an enqueuer")
	}
	runs := m.memoryRuns
	m.runJobQueue = func(emit func(spec.DomainEvent)) igports.LifecycleWorkflowRunJobQueue {
		return db_memory.RunJobQueue{Runs: runs, NewEnqueuer: newEnqueuer, Emit: emit}
	}
	return m
}

// WithPostgresJobs は、実行の行のロック、Job の投入、関連付けを一つの Tx で確定する操作を結ぶ。
// enqueuerInTx は、渡された Tx で投入し、使用量も同じ Tx で加算し、イベントを emit に預ける投入器を返す。
func (m Module) WithPostgresJobs(enqueuerInTx func(tx pgx.Tx, emit func(spec.DomainEvent)) jobsports.Enqueuer) Module {
	if m.pool == nil || enqueuerInTx == nil {
		panic("idgovernance: WithPostgresJobs requires a PostgreSQL module and an in-transaction enqueuer")
	}
	pool := m.pool
	m.runJobQueue = func(emit func(spec.DomainEvent)) igports.LifecycleWorkflowRunJobQueue {
		return db_postgres.RunJobQueue{Pool: pool, EnqueuerInTx: enqueuerInTx, Emit: emit}
	}
	return m
}

// RunJobQueue は、emit を発行先として、WorkflowRun の Job の投入と関連付けを一つに確定する操作を返す。
func (m Module) RunJobQueue(emit func(spec.DomainEvent)) igports.LifecycleWorkflowRunJobQueue {
	if m.runJobQueue == nil {
		panic("idgovernance: bind the job queue with WithMemoryJobs or WithPostgresJobs")
	}
	if emit == nil {
		emit = func(spec.DomainEvent) {}
	}
	return m.runJobQueue(emit)
}

func NewPostgresModule(pool postgres.DB, users userports.UserRepository, usersInTx func(pgx.Tx) userports.UserWriter) Module {
	reviews := &db_postgres.AccessReviewRepository{Pool: pool}
	workflows := &db_postgres.LifecycleWorkflowRepository{Pool: pool}
	runs := &db_postgres.LifecycleWorkflowRunRepository{Pool: pool}
	capture := db_postgres.NewUserWorkflowCapture(pool, usersInTx)
	return Module{
		AccessReviewPlans: reviews, AccessReviews: reviews,
		LifecycleWorkflowRepo: workflows, LifecycleWorkflowRunRepo: runs, UserWorkflowCapture: capture,
		UserMutationCommitter: igusecases.UserMutationCommitter{WorkflowRepo: workflows, Capture: capture, UserRepo: users, RunRepo: runs},
		pool:                  pool,
	}
}

type RouteDeps struct {
	AgentRepo agentports.AgentRepository
	support.Deps
	*support.Authenticator
	UserRepo        userports.UserRepository
	GroupRepo       groupports.GroupRepository
	ApplicationRepo appports.ApplicationRepository
	AssignmentRepo  appports.AssignmentRepository
	Notifier        notificationports.Notifier
	AttrSchemaRepo  userports.TenantUserAttributeSchemaRepository
}

// RegisterRoutes は管理と本人の経路を登録する。Job の投入を結んでいない Module では、再試行の後の投入を
// 定期のディスパッチャーに任せる。
func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	var runJobs igports.LifecycleWorkflowRunJobQueue
	if m.runJobQueue != nil {
		runJobs = m.RunJobQueue(d.Emit)
	}
	handlers_http.RegisterRoutes(g, handlers_http.Deps{
		AccessReviewPlans: m.AccessReviewPlans, AccessReviews: m.AccessReviews, AgentRepo: d.AgentRepo,
		Deps: d.Deps, Authenticator: d.Authenticator,
		LifecycleWorkflowRepo: m.LifecycleWorkflowRepo, LifecycleWorkflowRunRepo: m.LifecycleWorkflowRunRepo,
		RunJobs: runJobs, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo,
		ApplicationRepo: d.ApplicationRepo, AssignmentRepo: d.AssignmentRepo, Notifier: d.Notifier, AttrSchemaRepo: d.AttrSchemaRepo,
	})
}

type ExecutorDeps struct {
	UserRepo               userports.UserRepository
	GroupRepo              groupports.GroupRepository
	ApplicationRepo        appports.ApplicationRepository
	AssignmentRepo         appports.AssignmentRepository
	ApplicationAssignments igports.ApplicationAssignments
	UserLifecycle          igports.UserLifecycle
	GroupMembership        igports.GroupMembership
	UserRequiredActions    igports.UserRequiredActions
	Notifier               notificationports.Notifier
	Emit                   func(spec.DomainEvent) error
}

const LifecycleWorkflowRunJobKind = igusecases.LifecycleWorkflowRunJobKind

func (m Module) Executor(d ExecutorDeps) jobsports.Handler {
	return igusecases.LifecycleWorkflowRunHandler(igusecases.LifecycleWorkflowExecutorDeps{
		RunRepo: m.LifecycleWorkflowRunRepo, WorkflowRepo: m.LifecycleWorkflowRepo,
		UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, ApplicationRepo: d.ApplicationRepo, AssignmentRepo: d.AssignmentRepo,
		ApplicationAssignments: d.ApplicationAssignments, UserLifecycle: d.UserLifecycle,
		GroupMembership: d.GroupMembership, UserRequiredActions: d.UserRequiredActions, Notifier: d.Notifier, Emit: d.Emit,
	})
}

// DispatchQueuedRuns は、Job を持たない queued の WorkflowRun に Job を投入して関連付ける。emit は確定した投入のイベントを受ける。
func (m Module) DispatchQueuedRuns(ctx context.Context, emit func(spec.DomainEvent), limit int, now time.Time) error {
	return igusecases.DispatchQueuedLifecycleWorkflowRuns(ctx, igusecases.LifecycleWorkflowDispatcherDeps{RunRepo: m.LifecycleWorkflowRunRepo, Jobs: m.RunJobQueue(emit)}, limit, now)
}
