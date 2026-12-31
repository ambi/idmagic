// Package testing_pgstore は、IdentityManagement のテストに PostgreSQL の保存先を渡す。
package testing_pgstore

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/jackc/pgx/v5"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	agentpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/agent/db_postgres"
	idmpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/db_postgres"
	grouppg "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/db_postgres"
	userpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/db_postgres"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type (
	GroupRepository                      = grouppg.GroupRepository
	TenantGroupAttributeSchemaRepository = grouppg.TenantGroupAttributeSchemaRepository
	AgentRepository                      = agentpg.AgentRepository
	AgentObservationRepository           = agentpg.AgentObservationRepository
	TenantUserAttributeSchemaRepository  = userpg.TenantUserAttributeSchemaRepository
	EmailChangeTokenStore                = userpg.EmailChangeTokenStore
	RoleDefinitionRepository             = idmpg.RoleDefinitionRepository
	CSVArtifactStore                     = idmpg.CSVArtifactStore
)

// UserRepository は、保存に失敗したらテストを止める Seed を、本番の実装に足す。
type UserRepository struct {
	*userpg.UserRepository
	tb testing.TB
}

func (r *UserRepository) Seed(user *userdomain.User) {
	r.tb.Helper()
	if user.TenantID == "" {
		user.TenantID = DefaultTenant
	}
	if err := testing_put.User(context.Background(), r.UserRepository, user); err != nil {
		r.tb.Fatalf("seed user: %v", err)
	}
}

// DefaultTenant は、テナントを指定しない利用者が属するデフォルトテナントである。
const DefaultTenant = rows.DefaultTenant

// DB は、テナントだけが入ったデータベースを返す。使い方の制約は testing_rows.DB に従う。
func DB(tb testing.TB) sharedpg.DB {
	tb.Helper()
	return rows.DB(tb)
}

// ID は、テストで使う名前に決まった UUID を割り当てる。
func ID(name string) string { return rows.ID(name) }

func NewGroupRepository(tb testing.TB) *GroupRepository {
	tb.Helper()
	return &GroupRepository{Pool: DB(tb)}
}

func NewTenantGroupAttributeSchemaRepository(tb testing.TB) *TenantGroupAttributeSchemaRepository {
	tb.Helper()
	return &TenantGroupAttributeSchemaRepository{Pool: DB(tb)}
}

func NewUserRepository(tb testing.TB) *UserRepository {
	tb.Helper()
	return &UserRepository{UserRepository: &userpg.UserRepository{Pool: DB(tb), HistoryInTx: passwordHistoryInTx}, tb: tb}
}

func NewAgentRepository(tb testing.TB) *AgentRepository {
	tb.Helper()
	return &AgentRepository{Pool: DB(tb)}
}

func NewAgentObservationRepository(tb testing.TB) *AgentObservationRepository {
	tb.Helper()
	return &AgentObservationRepository{Pool: DB(tb)}
}

func NewTenantUserAttributeSchemaRepository(tb testing.TB) *TenantUserAttributeSchemaRepository {
	tb.Helper()
	return &TenantUserAttributeSchemaRepository{Pool: DB(tb)}
}

func NewEmailChangeTokenStore(tb testing.TB) *EmailChangeTokenStore {
	tb.Helper()
	return &EmailChangeTokenStore{Pool: DB(tb)}
}

func NewRoleDefinitionRepository(tb testing.TB) *RoleDefinitionRepository {
	tb.Helper()
	return &RoleDefinitionRepository{Pool: DB(tb)}
}

func NewCSVArtifactStore(tb testing.TB) *CSVArtifactStore {
	tb.Helper()
	return &CSVArtifactStore{Pool: DB(tb)}
}

// NewGroupMembershipImportRowCommitter は、所属の行を本番と同じトランザクションで確定し、監査を捨てる。
func NewGroupMembershipImportRowCommitter(tb testing.TB) groupports.GroupMembershipImportRowCommitter {
	tb.Helper()
	return grouppg.NewGroupMembershipImportRowCommitter(DB(tb), DiscardAuditInTx)
}

// NewUserImportRowCommitter は、CSV の User の行を本番と同じトランザクションで確定し、監査とパスワードの履歴を捨てる。
// quotasInTx には tenancy.QuotaRepositoryInTx を渡す。
func NewUserImportRowCommitter(tb testing.TB, quotasInTx func(pgx.Tx) tenantports.QuotaRepository) userports.UserImportRowCommitter {
	tb.Helper()
	return userpg.NewUserImportCommitter(DB(tb), quotasInTx, DiscardAuditInTx,
		func(pgx.Tx) userports.PasswordHistoryWriter { return discardPasswordHistory{} })
}

// NewDynamicRuleCommitter は、規則の変更と再評価のジョブを本番と同じトランザクションで確定し、イベントを捨てる。
// quotasInTx には tenancy.QuotaRepositoryInTx、enqueuersInTx には jobs.NewEnqueuerInTx を渡す。
func NewDynamicRuleCommitter(
	tb testing.TB, quotasInTx func(pgx.Tx) tenantports.QuotaRepository,
	enqueuersInTx func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer,
) groupports.DynamicRuleCommitter {
	tb.Helper()
	return grouppg.NewDynamicRuleCommitter(DB(tb), quotasInTx, enqueuersInTx, func(spec.DomainEvent) {})
}

func passwordHistoryInTx(tx pgx.Tx) userports.PasswordHistoryWriter { return passwordHistory{tx: tx} }

// passwordHistory は、Authentication に依存せず、本番と同じ表へ履歴を書く。
type passwordHistory struct{ tx pgx.Tx }

func (h passwordHistory) Add(ctx context.Context, sub, encoded string, now time.Time) error {
	//sql:raw Authentication のモジュールに依存すると、このパッケージを使うテストが循環する。
	_, err := h.tx.Exec(ctx, "INSERT INTO password_history (id, user_id, encoded, created_at) VALUES (gen_random_uuid(), $1, $2, $3)", sub, encoded, now)
	return err
}

type discardPasswordHistory struct{}

func (discardPasswordHistory) Add(context.Context, string, string, time.Time) error { return nil }

type discardAudit struct{}

func (discardAudit) Append(context.Context, auditports.AuditEventRecord, string) error { return nil }

// DiscardAuditInTx は、書き込みを捨てる監査の書き込み先を返す。
func DiscardAuditInTx(pgx.Tx) auditports.AuditEventWriter { return discardAudit{} }

const seedClients = `INSERT INTO oauth2_clients (tenant_id, client_id, client_type, redirect_uris, grant_types, token_endpoint_auth_method, scope)
SELECT $1::uuid, id, 'public', '["https://client.example/cb"]', '["authorization_code"]', 'none', 'openid' FROM unnest($2::text[]) AS t(id)`

// SeedClients は、同意、トークン、Agent の束縛の外部キーの親になるクライアントの行だけを作る。
func SeedClients(tb testing.TB, tenantID string, clientIDs ...string) {
	tb.Helper()
	//sql:raw OAuth2 のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := DB(tb).Exec(tb.Context(), seedClients, tenantID, clientIDs); err != nil {
		tb.Fatalf("seed clients: %v", err)
	}
}
