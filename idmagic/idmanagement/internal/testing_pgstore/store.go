// Package testing_pgstore は、IdentityManagement のテストに PostgreSQL の保存先を渡す。
// 一つのデータベースをパッケージのテストが順に使い、テストが終わるたびに全テーブルの行を消す。
// 並行して動くテストでは使えない。
package testing_pgstore

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	agentpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/agent/db_postgres"
	idmpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/db_postgres"
	grouppg "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/db_postgres"
	userpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/db_postgres"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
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
	if err := r.Save(context.Background(), user); err != nil {
		r.tb.Fatalf("seed user: %v", err)
	}
}

// DefaultTenant は、テナントを指定しない利用者が属するデフォルトテナントである。
const DefaultTenant = "00000000-0000-4000-8000-000000000000"

// tenants は、グループなどの外部キーの親として、どのテストにも用意するテナントである。
var tenants = []string{
	DefaultTenant, ID("acme"), ID("another-tenant"), ID("foreign-tenant"), ID("other-tenant"), ID("tenant-a"), ID("tenant-b"),
}

const seedTenants = `INSERT INTO tenants (id, realm, display_name, status, created_at, updated_at)
SELECT id::uuid, 'realm-' || n, 'Test', 'active', now(), now()
FROM unnest($1::text[]) WITH ORDINALITY AS t(id, n)`

// deleteRowsStatement は、全テーブルの行を消す文を作る。
// 空のテーブルにも時間がかかる TRUNCATE は使わない。外部キーの検査を止めるので、消す順序は問わない。
const deleteRowsStatement = `SELECT 'BEGIN; SET LOCAL session_replication_role = replica; ' ||
	string_agg('DELETE FROM ' || quote_ident(tablename), ';') || '; COMMIT'
FROM pg_tables WHERE schemaname = 'public'`

var (
	mu    sync.Mutex
	owner testing.TB
)

// DB は、テナントだけが入ったデータベースを返す。同じテストの中では、何度呼んでも同じ内容を指す。
func DB(tb testing.TB) sharedpg.DB {
	tb.Helper()
	pool := pgtest.Require(tb)
	mu.Lock()
	defer mu.Unlock()
	if owner == tb {
		return pool
	}
	if owner != nil {
		tb.Fatalf("%s がデータベースを使っている間は、%s で使えない", owner.Name(), tb.Name())
	}
	owner = tb
	// 後始末は、テストの文脈が取り消された後に動く。
	ctx := context.WithoutCancel(tb.Context())
	tb.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		owner = nil
		if err := deleteRows(ctx, pool); err != nil {
			tb.Errorf("delete rows: %v", err)
		}
	})
	//sql:raw テナントのモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := pool.Exec(ctx, seedTenants, tenants); err != nil {
		tb.Fatalf("seed tenants: %v", err)
	}
	return pool
}

func deleteRows(ctx context.Context, db sharedpg.DB) error {
	var statement string
	//sql:raw テーブルの一覧をカタログから読む。
	if err := db.QueryRow(ctx, deleteRowsStatement).Scan(&statement); err != nil {
		return err
	}
	//sql:raw カタログから組み立てた DELETE をまとめて送る。
	_, err := db.Exec(ctx, statement)
	return err
}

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
	return &UserRepository{UserRepository: &userpg.UserRepository{Pool: DB(tb)}, tb: tb}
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
// quotas には tenancy.NewQuotaRepository を渡す。
func NewUserImportRowCommitter(tb testing.TB, quotas func(sharedpg.DB) tenantports.QuotaRepository) userports.UserImportRowCommitter {
	tb.Helper()
	return userpg.NewUserImportCommitter(DB(tb),
		func(tx pgx.Tx) tenantports.QuotaRepository { return quotas(txDB{tx}) },
		DiscardAuditInTx, func(pgx.Tx) userports.PasswordHistoryWriter { return discardPasswordHistory{} })
}

type discardPasswordHistory struct{}

func (discardPasswordHistory) Add(context.Context, string, string, time.Time) error { return nil }

// txDB は、トランザクションを DB として渡す。
type txDB struct{ pgx.Tx }

func (txDB) Ping(context.Context) error { return nil }

type discardAudit struct{}

func (discardAudit) Append(context.Context, auditports.AuditEventRecord, string) error { return nil }

// DiscardAuditInTx は、書き込みを捨てる監査の書き込み先を返す。
func DiscardAuditInTx(pgx.Tx) auditports.AuditEventWriter { return discardAudit{} }

const seedClients = `INSERT INTO oauth2_clients (tenant_id, client_id, client_type, redirect_uris, grant_types, token_endpoint_auth_method, scope)
SELECT $1::uuid, id, 'public', '[]', '["authorization_code"]', 'none', 'openid' FROM unnest($2::text[]) AS t(id)`

// SeedClients は、同意、トークン、Agent の束縛の外部キーの親になるクライアントの行だけを作る。
func SeedClients(tb testing.TB, tenantID string, clientIDs ...string) {
	tb.Helper()
	//sql:raw OAuth2 のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := DB(tb).Exec(tb.Context(), seedClients, tenantID, clientIDs); err != nil {
		tb.Fatalf("seed clients: %v", err)
	}
}
