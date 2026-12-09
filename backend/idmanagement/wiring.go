package idmanagement

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	auditports "github.com/ambi/idmagic/backend/audit/ports"

	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	agentmemory "github.com/ambi/idmagic/backend/idmanagement/internal/agent/db_memory"
	agentpostgres "github.com/ambi/idmagic/backend/idmanagement/internal/agent/db_postgres"
	agentusecases "github.com/ambi/idmagic/backend/idmanagement/internal/agent/usecases"
	idmmemory "github.com/ambi/idmagic/backend/idmanagement/internal/db_memory"
	idmpostgres "github.com/ambi/idmagic/backend/idmanagement/internal/db_postgres"
	idmhttpdeps "github.com/ambi/idmagic/backend/idmanagement/internal/deps_http"
	groupmemory "github.com/ambi/idmagic/backend/idmanagement/internal/group/db_memory"
	grouppostgres "github.com/ambi/idmagic/backend/idmanagement/internal/group/db_postgres"
	groupusecases "github.com/ambi/idmagic/backend/idmanagement/internal/group/usecases"
	idmhttp "github.com/ambi/idmagic/backend/idmanagement/internal/handlers_http"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
	idmusecases "github.com/ambi/idmagic/backend/idmanagement/internal/usecases"
	usermemory "github.com/ambi/idmagic/backend/idmanagement/internal/user/db_memory"
	userpostgres "github.com/ambi/idmagic/backend/idmanagement/internal/user/db_postgres"
	userhttp "github.com/ambi/idmagic/backend/idmanagement/internal/user/handlers_http"
	userusecases "github.com/ambi/idmagic/backend/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/backend/shared/notification/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// NewMemoryModule は IdManagement が所有する保存先をメモリで作る。User と Group の CSV の取り込みの
// 確定はほかのモジュールの保存先も使うので、WithMemoryImports で設定する。ここで設定する Group の
// committer は使用量を扱わない。
func NewMemoryModule() Module {
	users, userSchemas := usermemory.NewUserStore()
	groups := groupmemory.NewGroupRepository()
	agents := agentmemory.NewAgentRepository()
	return Module{
		UserRepo:              users,
		GroupRepo:             groups,
		AgentRepo:             agents,
		AgentObservationRepo:  agentmemory.NewAgentObservationRepository(agents),
		EmailChangeTokenStore: usermemory.NewEmailChangeTokenStore(users),
		CSVArtifacts:          idmmemory.NewCSVArtifactStore(),
		newGroupImportCommitter: func(_ func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer, _ func(spec.DomainEvent)) groupports.GroupImportRowCommitter {
			return groupmemory.NewGroupImportRowCommitter(groups, nil)
		},
		memoryGroups:                   groups,
		GroupMembershipImportCommitter: groupmemory.NewGroupMembershipImportRowCommitter(groups),
		AttrSchemaRepo:                 userSchemas,
		GroupAttrSchemaRepo:            groupmemory.NewTenantGroupAttributeSchemaRepository(),
		RoleDefinitions:                idmmemory.NewRoleDefinitionRepository(),
	}
}

// WithMemoryImports は、User の CSV の取り込みの 1 行を、パスワードの履歴、使用量、監査の記録と
// まとめて確定する committer と、Group の CSV の取り込みの 1 行を使用量とまとめて確定する
// committer を設定した Module を返す。
func (m Module) WithMemoryImports(
	passwordHistory userports.PasswordHistoryWriter, quota tenantports.QuotaRepository, audit auditports.AuditEventRepository,
) Module {
	m.UserImportCommitter = usermemory.UserImportRowCommitter{
		Users: m.UserRepo, PasswordHistory: passwordHistory, Quota: quota, Audit: audit,
	}
	groups := m.memoryGroups
	if groups == nil {
		panic("idmanagement: WithMemoryImports requires a module built by NewMemoryModule")
	}
	m.newGroupImportCommitter = func(_ func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer, _ func(spec.DomainEvent)) groupports.GroupImportRowCommitter {
		return groupmemory.NewGroupImportRowCommitter(groups, quota)
	}
	return m
}

// NewPostgresModule は IdManagement が所有する保存先を PostgreSQL で作る。
// CSV の行の確定は、他モジュールの操作とともに WithPostgresImports で組み立てる。
func NewPostgresModule(pool postgres.DB) Module {
	return Module{
		UserRepo:              &userpostgres.UserRepository{Pool: pool},
		GroupRepo:             &grouppostgres.GroupRepository{Pool: pool},
		AgentRepo:             &agentpostgres.AgentRepository{Pool: pool},
		AgentObservationRepo:  &agentpostgres.AgentObservationRepository{Pool: pool},
		EmailChangeTokenStore: &userpostgres.EmailChangeTokenStore{Pool: pool},
		CSVArtifacts:          &idmpostgres.CSVArtifactStore{Pool: pool},
		AttrSchemaRepo:        &userpostgres.TenantUserAttributeSchemaRepository{Pool: pool},
		GroupAttrSchemaRepo:   &grouppostgres.TenantGroupAttributeSchemaRepository{Pool: pool},
		RoleDefinitions:       &idmpostgres.RoleDefinitionRepository{Pool: pool},
	}
}

// PostgresImportDeps は、CSV の行と同じ Tx に参加する所有者の操作である。
type PostgresImportDeps struct {
	QuotasInTx  func(pgx.Tx) tenantports.QuotaRepository
	AuditInTx   func(pgx.Tx) auditports.AuditEventWriter
	HistoryInTx func(pgx.Tx) userports.PasswordHistoryWriter
}

// WithPostgresImports は行、使用量、監査と履歴を同じ Tx で確定する CSV の操作を組み立てる。
func (m Module) WithPostgresImports(pool postgres.DB, d PostgresImportDeps) Module {
	m.UserImportCommitter = userpostgres.NewUserImportCommitter(pool, d.QuotasInTx, d.AuditInTx, d.HistoryInTx)
	m.newGroupImportCommitter = func(enqueuersInTx func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer, emit func(spec.DomainEvent)) groupports.GroupImportRowCommitter {
		return grouppostgres.NewGroupImportCommitter(pool, d.QuotasInTx, enqueuersInTx, emit, d.AuditInTx)
	}
	m.GroupMembershipImportCommitter = grouppostgres.NewGroupMembershipImportRowCommitter(pool, d.AuditInTx)
	return m
}

// UserWriterInTx は、呼び出し側のトランザクションで User を保存する UserWriter を返す。
// ほかのモジュールの書き込みと User の変更を同じトランザクションで確定させるため、組み立て地点が渡す。
func UserWriterInTx(tx pgx.Tx) userports.UserWriter { return userpostgres.UserWriterInTx(tx) }

// JobHandlerDeps は、CSV の取り込みと書き出し、動的 Group の再計算のジョブが、ほかのモジュールと
// 共通基盤から受け取る依存である。
type JobHandlerDeps struct {
	EnqueuerInTx        func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer
	Jobs                jobsports.JobRepository
	AttrSchemaRepo      userports.TenantUserAttributeSchemaRepository
	GroupAttrSchemaRepo groupports.TenantGroupAttributeSchemaRepository
	UserOwnershipGuard  userports.UserSourceOwnershipGuard
	GroupOwnershipGuard groupports.GroupSourceOwnershipGuard
	PasswordHasher      userports.PasswordHasher
	Emit                func(spec.DomainEvent) error
}

// RegisterJobHandlers は、User、Group、所属の CSV の取り込み、データの書き出し、動的 Group の再計算の
// ジョブのハンドラーを登録する。
func (m Module) RegisterJobHandlers(registry jobsports.HandlerRegistrar, d JobHandlerDeps) {
	if d.Emit == nil {
		panic("idmanagement: job handlers require an event sink")
	}
	groupCommitter := m.newGroupImportCommitter(d.EnqueuerInTx, func(event spec.DomainEvent) { _ = d.Emit(event) })
	policy := idmdomain.DefaultCSVTransferPolicy()
	userSchemaReader := userusecases.TenantUserCSVSchemaReader{Repository: d.AttrSchemaRepo}
	dynamicGroups := groupusecases.DynamicGroupDeps{
		GroupRepo: m.GroupRepo, UserRepo: m.UserRepo, SchemaRepo: d.AttrSchemaRepo,
	}

	userPlan := userusecases.UserImportPlanDeps{
		UserRepo: m.UserRepo, SchemaReader: userSchemaReader, OwnershipGuard: d.UserOwnershipGuard,
		RoleDefinitions: m.RoleDefinitions,
	}
	userImport := userusecases.UserImportJobDeps{
		Artifacts: m.CSVArtifacts, Jobs: d.Jobs, Plan: userPlan,
		Apply: userusecases.UserImportApplyDeps{
			Plan: userPlan, Committer: m.UserImportCommitter, PasswordHasher: d.PasswordHasher, DynamicGroups: dynamicGroups,
			Emit: d.Emit,
		},
		Policy: policy,
	}
	registry.Register(jobsdomain.KindUserImportPreview, userusecases.UserImportJobHandler(userImport, userusecases.UserImportModePreview))
	registry.Register(jobsdomain.KindUserImportApply, userusecases.UserImportJobHandler(userImport, userusecases.UserImportModeApply))

	groupSchemaReader := groupusecases.TenantGroupCSVSchemaReader{Repository: d.GroupAttrSchemaRepo}
	groupPlan := groupusecases.GroupImportPlanDeps{
		GroupRepo: m.GroupRepo, SchemaRepo: d.AttrSchemaRepo, GroupSchemaReader: groupSchemaReader,
		OwnershipGuard: d.GroupOwnershipGuard, RoleDefinitions: m.RoleDefinitions,
	}
	groupImport := groupusecases.GroupImportJobDeps{
		Artifacts: m.CSVArtifacts, Jobs: d.Jobs, Plan: groupPlan,
		Apply:  groupusecases.GroupImportApplyDeps{Plan: groupPlan, Committer: groupCommitter, Emit: d.Emit},
		Policy: policy,
	}
	registry.Register(jobsdomain.KindGroupImportPreview, groupusecases.GroupImportJobHandler(groupImport, groupusecases.GroupImportModePreview))
	registry.Register(jobsdomain.KindGroupImportApply, groupusecases.GroupImportJobHandler(groupImport, groupusecases.GroupImportModeApply))

	membershipPlan := groupusecases.GroupMembershipImportPlanDeps{
		GroupRepo: m.GroupRepo, UserRepo: m.UserRepo,
		GroupOwnershipGuard: d.GroupOwnershipGuard, UserOwnershipGuard: d.UserOwnershipGuard,
	}
	membershipImport := groupusecases.GroupMembershipImportJobDeps{
		Artifacts: m.CSVArtifacts, Jobs: d.Jobs, Plan: membershipPlan,
		Apply: groupusecases.GroupMembershipImportApplyDeps{
			Plan: membershipPlan, Committer: m.GroupMembershipImportCommitter,
		},
		Policy: policy,
	}
	registry.Register(jobsdomain.KindGroupMembershipImportPreview,
		groupusecases.GroupMembershipImportJobHandler(membershipImport, groupusecases.GroupMembershipImportModePreview))
	registry.Register(jobsdomain.KindGroupMembershipImportApply,
		groupusecases.GroupMembershipImportJobHandler(membershipImport, groupusecases.GroupMembershipImportModeApply))

	reconcile := dynamicGroups
	reconcile.Emit = d.Emit
	registry.Register(jobsdomain.KindDynamicGroupReconcile, groupusecases.DynamicGroupReconcileHandler(reconcile))

	exportDeps := idmusecases.DataExportDeps{
		UserRepo: m.UserRepo, GroupRepo: m.GroupRepo, JobRepo: d.Jobs, CSVArtifacts: m.CSVArtifacts,
		UserCSVExporter: userusecases.UserCSVExporter{
			Deps:   userusecases.UserCSVExportDeps{UserRepo: m.UserRepo, SchemaReader: userSchemaReader, Artifacts: m.CSVArtifacts},
			Policy: policy,
		},
		GroupCSVExporter: groupusecases.GroupCSVExporter{
			Deps:   groupusecases.GroupCSVExportDeps{GroupRepo: m.GroupRepo, SchemaReader: groupSchemaReader, Artifacts: m.CSVArtifacts},
			Policy: policy,
		},
		GroupMembershipCSVExporter: groupusecases.GroupMembershipCSVExporter{
			Deps:   groupusecases.GroupMembershipCSVExportDeps{GroupRepo: m.GroupRepo, UserRepo: m.UserRepo, Artifacts: m.CSVArtifacts},
			Policy: policy,
		},
		Emit: d.Emit,
	}
	registry.Register(idmusecases.KindDataExport, idmusecases.DataExportHandler(exportDeps), idmusecases.DataExportSettlementHandler(exportDeps))
}

// LifecycleDeps は、User を止める、削除する操作が、ほかのモジュールから受け取る依存である。
// 管理 API と、管理 API の外（LifecycleWorkflow、SCIM の取り込み、保持期間の掃除）の経路が同じ集合を使う。
type LifecycleDeps struct {
	AttrSchemaRepo          userports.TenantUserAttributeSchemaRepository
	QuotaRepo               tenantports.QuotaRepository
	ConsentRepo             userports.ConsentPurger
	RefreshStore            userports.UserRecordsPurger
	DeviceCodeStore         userports.UserRecordsPurger
	ApprovalRequestStore    userports.UserRecordsPurger
	SessionStore            userports.SessionPurger
	UserCredentials         userports.UserCredentialPurger
	TrustedDevices          userports.UserDeviceRevoker
	ValidateInitialPassword func(context.Context, string) error
	PasswordHasher          userports.PasswordHasher
	PasswordHistoryRepo     userports.PasswordHistoryWriter
}

// UserLifecycleCommands は、管理 API の外から User を止める操作である。組み立ての地点が名前で受け取れるよう公開する。
type UserLifecycleCommands = userusecases.UserLifecycleCommands

// UserLifecycleCommands は、管理 API の外から User を止める、必須操作を設定する、削除を予約する操作を返す。
// emit は監査のイベントを記録し、revocation は User と所有する Agent を止めたイベントでアクセスを失効させる。
// actor は監査イベントに残る名前である。revocation が nil なら組み立ての誤りとして panic する。
func (m Module) UserLifecycleCommands(
	d LifecycleDeps, emit func(spec.DomainEvent) error, revocation userports.AccessRevocationReactor, actor string,
) UserLifecycleCommands {
	deps := m.adminUserDeps(d, emit)
	deps.Revocation = requireRevocation(revocation)
	return userusecases.UserLifecycleCommands{Deps: deps, Actor: actor}
}

// requireRevocation は、止める操作の組み立てが失効の反応器を渡したことを確かめる。
// 監査の発行だけで止めると失効エポックが進まないので、構築の時点で拒否する。
func requireRevocation(revocation userports.AccessRevocationReactor) userports.AccessRevocationReactor {
	if revocation == nil {
		panic("idmanagement: stopping users and agents requires an access revocation reactor")
	}
	return revocation
}

func (m Module) adminUserDeps(d LifecycleDeps, emit func(spec.DomainEvent) error) userusecases.AdminUserDeps {
	return userusecases.AdminUserDeps{
		UserRepo: m.UserRepo, GroupRepo: m.GroupRepo, AgentRepo: m.AgentRepo,
		AttrSchemaRepo:       d.AttrSchemaRepo,
		RoleDefinitions:      m.RoleDefinitions,
		ProvisioningNotifier: m.ProvisioningNotifier,
		ConsentRepo:          d.ConsentRepo, RefreshStore: d.RefreshStore,
		DeviceCodeStore: d.DeviceCodeStore, ApprovalRequestStore: d.ApprovalRequestStore,
		SessionStore: d.SessionStore, UserCredentials: d.UserCredentials,
		TrustedDevices:          d.TrustedDevices,
		ValidateInitialPassword: d.ValidateInitialPassword,
		PasswordHasher:          d.PasswordHasher, PasswordHistoryRepo: d.PasswordHistoryRepo,
		QuotaRepo: d.QuotaRepo,
		Emit:      emit,
	}
}

// GroupMembershipCommands は、管理 API と同じ所属のイベントとプロビジョニングの通知を伴って、Group の所属を
// 変える操作を返す。actor は監査イベントに残る名前である。
func (m Module) GroupMembershipCommands(emit func(spec.DomainEvent) error, actor string) groupusecases.GroupMembershipCommands {
	return groupusecases.GroupMembershipCommands{Actor: actor, Deps: groupusecases.AdminGroupDeps{
		GroupRepo: m.GroupRepo, UserRepo: m.UserRepo,
		ProvisioningNotifier: m.GroupProvisioningNotifier,
		Emit:                 emit,
	}}
}

// PurgeExpiredCSVArtifacts は保持期間を過ぎた CSV の成果物を削除し、削除した件数を返す。
// 保存先が期限切れの削除を持たなければ purged を false にする。
func (m Module) PurgeExpiredCSVArtifacts(ctx context.Context, jobs jobsports.JobRepository, canceler jobsports.Canceler, now time.Time) (deleted int64, purged bool, err error) {
	artifacts, ok := m.CSVArtifacts.(idmports.CSVArtifactPurger)
	if !ok {
		return 0, false, nil
	}
	if err := idmusecases.CancelExpiredCSVImports(ctx, m.CSVArtifacts, jobs, canceler, now); err != nil {
		return 0, false, err
	}
	deleted, err = idmusecases.PurgeExpiredCSVArtifacts(ctx, artifacts, now)
	return deleted, true, err
}

// PurgeExpiredAgentObservations は保持期限を過ぎた、確認していない観測を消し、件数を返す。
func (m Module) PurgeExpiredAgentObservations(ctx context.Context, now time.Time) (int64, error) {
	if m.AgentObservationRepo == nil {
		return 0, nil
	}
	return agentusecases.PurgeExpiredObservations(ctx, m.AgentObservationRepo, now)
}

// Principals は、管理 API と account API の認証が主体の User と所属 Group を引く先を返す。
func (m Module) Principals() support.PrincipalDirectory {
	return idmhttpdeps.Principals{Users: m.UserRepo, Groups: m.GroupRepo}
}

// RouteDeps は IdManagement の経路が共通基盤とほかのモジュールから受け取る依存である。
type RouteDeps struct {
	TenantRepo      tenantports.TenantRepository
	AccountIdentity idmhttpdeps.AccountIdentity
	LifecycleDeps
	support.Deps
	*support.Authenticator
	// Reactor は管理 API が User と Agent を止めたイベントでアクセスを失効させる。必須である。
	Reactor    userports.AccessRevocationReactor
	ClientRepo agentports.ClientLookup
	// AgentActivity は Agent の棚卸しが最終のトークン発行を読む先である。
	AgentActivity agentports.AgentActivityReader
	// WorkloadSubjects は観測の候補が有効な関連付けを読む先である。
	WorkloadSubjects    agentports.WorkloadSubjectMatcher
	SCIMUsers           userports.SCIMUserLookup
	SCIMGroups          groupports.SCIMGroupLookup
	GroupAttrSchemaRepo groupports.TenantGroupAttributeSchemaRepository
	Consents            func(context.Context, string) ([]userports.AccountConsent, error)
	EmailSender         notificationports.EmailSender
	Notifier            notificationports.Notifier
	JobRepo             jobsports.JobRepository
	JobEnqueuer         jobsports.Enqueuer
	// JobCanceler はデータエクスポートの取り消しで、遷移、active_jobs の減算、JobCanceled の発行を Jobs に任せる。
	JobCanceler jobsports.Canceler
}

// RegisterRoutes は User、Group、Agent の管理 API と、本人のプロフィールとデータの経路を登録する。
func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	idmhttp.RegisterRoutes(g, m.httpDeps(d))
}

// FederatedUserInput は、外部の IdP で認証した利用者から作る User の属性である。
type FederatedUserInput = userusecases.ProvisionFederatedUserInput

// FederatedUserProvisioner は、外部の IdP で認証した利用者を、管理 API と同じ規則で User として作る操作を返す。
func (m Module) FederatedUserProvisioner(d RouteDeps) func(context.Context, FederatedUserInput) (*userdomain.User, error) {
	return userhttp.FederatedUserProvisioner(m.httpDeps(d))
}

func (m Module) httpDeps(d RouteDeps) idmhttp.Deps {
	if d.UserCredentials == nil || d.ValidateInitialPassword == nil || d.AccountIdentity == nil {
		panic("identity routes require credential deletion, password validation, and account identity")
	}
	return idmhttp.Deps{
		TenantRepo:                d.TenantRepo,
		Deps:                      d.Deps,
		Authenticator:             d.Authenticator,
		UserRepo:                  m.UserRepo,
		GroupRepo:                 m.GroupRepo,
		AgentRepo:                 m.AgentRepo,
		UserMutationCommitter:     m.UserMutationCommitter,
		ProvisioningNotifier:      m.ProvisioningNotifier,
		GroupProvisioningNotifier: m.GroupProvisioningNotifier,
		Reactor:                   requireRevocation(d.Reactor),
		ClientRepo:                d.ClientRepo,
		AgentActivity:             d.AgentActivity,
		AgentObservationRepo:      m.AgentObservationRepo,
		WorkloadSubjects:          d.WorkloadSubjects,
		SCIMUsers:                 d.SCIMUsers,
		SCIMGroups:                d.SCIMGroups,
		AttrSchemaRepo:            d.AttrSchemaRepo,
		GroupAttrSchemaRepo:       d.GroupAttrSchemaRepo,
		RoleDefinitions:           m.RoleDefinitions,
		ConsentRepo:               d.ConsentRepo,
		Consents:                  d.Consents,
		RefreshStore:              d.RefreshStore,
		DeviceCodeStore:           d.DeviceCodeStore,
		ApprovalRequestStore:      d.ApprovalRequestStore,
		UserCredentials:           d.UserCredentials,
		TrustedDevices:            d.TrustedDevices,
		ValidateInitialPassword:   d.ValidateInitialPassword,
		AccountIdentity:           d.AccountIdentity,
		PasswordHasher:            d.PasswordHasher,
		PasswordHistoryRepo:       d.PasswordHistoryRepo,
		SessionStore:              d.SessionStore,
		EmailChangeTokenStore:     m.EmailChangeTokenStore,
		CSVArtifacts:              m.CSVArtifacts,
		EmailSender:               d.EmailSender,
		Notifier:                  d.Notifier,
		JobRepo:                   d.JobRepo,
		JobEnqueuer:               d.JobEnqueuer,
		JobCanceler:               d.JobCanceler,
		QuotaRepo:                 d.QuotaRepo,
	}
}

// roleDefinitionDeps は定義の操作の依存を組み立てる。使用中の判定は Group と User の保存先から読む。
func (m Module) roleDefinitionDeps(groups groupusecases.AdminGroupDeps, emit func(spec.DomainEvent) error) idmusecases.RoleDefinitionDeps {
	return idmusecases.RoleDefinitionDeps{
		Repo: m.RoleDefinitions,
		AssignedRoleNames: func(ctx context.Context, tenantID string) ([]string, error) {
			return groupusecases.TenantRoleNames(tenantports.WithTenantID(ctx, tenantID), groups)
		},
		NewID: spec.NewUUIDv4,
		Emit:  emit,
	}
}
