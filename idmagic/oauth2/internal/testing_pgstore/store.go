// Package testing_pgstore は、OAuth2 のテストに PostgreSQL の保存先を渡す。
package testing_pgstore

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	clientpg "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"
	consentpg "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/db_postgres"
	oauthpg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	logoutpg "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/db_postgres"
	tokenpg "github.com/ambi/idmagic/idmagic/oauth2/internal/token/db_postgres"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

type (
	ConsentRepository              = consentpg.ConsentRepository
	AuthorizationRequestStore      = oauthpg.AuthorizationRequestStore
	AuthorizationCodeStore         = oauthpg.AuthorizationCodeStore
	PARStore                       = oauthpg.PARStore
	DeviceCodeStore                = oauthpg.DeviceCodeStore
	ApprovalRequestStore           = oauthpg.ApprovalRequestStore
	AccessTokenDenylist            = oauthpg.AccessTokenDenylist
	RefreshTokenStore              = tokenpg.RefreshTokenStore
	AgentGuardrailPolicyRepository = oauthpg.AgentGuardrailPolicyRepository
	CrossAppAccessPolicyRepository = oauthpg.CrossAppAccessPolicyRepository
	ClientSessionStore             = logoutpg.ClientSessionStore
	LogoutNotificationStore        = logoutpg.NotificationStore
	ReplayStore                    = oauthpg.ReplayStore
)

// DefaultTenant は、テナントを指定しない文脈が指すデフォルトテナントである。
const DefaultTenant = rows.DefaultTenant

// DB は、テナントだけが入ったデータベースを返す。使い方の制約は testing_rows.DB に従う。
func DB(tb testing.TB) sharedpg.DB {
	tb.Helper()
	return rows.DB(tb)
}

// ID は、テストで使う名前に決まった UUID を割り当てる。
func ID(name string) string { return rows.ID(name) }

func NewClientRepository(tb testing.TB) *OAuth2ClientRepository {
	tb.Helper()
	return &OAuth2ClientRepository{OAuth2ClientRepository: &clientpg.OAuth2ClientRepository{Pool: DB(tb)}, tb: tb}
}

func NewConsentRepository(tb testing.TB) *ConsentRepository {
	tb.Helper()
	return &ConsentRepository{Pool: DB(tb)}
}

func NewAuthorizationRequestStore(tb testing.TB) *AuthorizationRequestStore {
	tb.Helper()
	return &AuthorizationRequestStore{Pool: DB(tb)}
}

func NewAuthorizationCodeStore(tb testing.TB) *AuthorizationCodeStore {
	tb.Helper()
	return &AuthorizationCodeStore{Pool: DB(tb)}
}

func NewPARStore(tb testing.TB) *PARStore {
	tb.Helper()
	return &PARStore{Pool: DB(tb)}
}

func NewDeviceCodeStore(tb testing.TB) *DeviceCodeStore {
	tb.Helper()
	return &DeviceCodeStore{Pool: DB(tb)}
}

func NewApprovalRequestStore(tb testing.TB) *ApprovalRequestStore {
	tb.Helper()
	return &ApprovalRequestStore{Pool: DB(tb)}
}

func NewAccessTokenDenylist(tb testing.TB) *AccessTokenDenylist {
	tb.Helper()
	return &AccessTokenDenylist{Pool: DB(tb)}
}

func NewRefreshTokenStore(tb testing.TB) *RefreshTokenStore {
	tb.Helper()
	return &RefreshTokenStore{Pool: DB(tb)}
}

func NewMcpResourceServerRepository(tb testing.TB) *McpResourceServerRepository {
	tb.Helper()
	return &McpResourceServerRepository{McpResourceServerRepository: &oauthpg.McpResourceServerRepository{Pool: DB(tb)}, tb: tb}
}

func NewAgentGuardrailPolicyRepository(tb testing.TB) *AgentGuardrailPolicyRepository {
	tb.Helper()
	return &AgentGuardrailPolicyRepository{Pool: DB(tb)}
}

func NewCrossAppAccessPolicyRepository(tb testing.TB) *CrossAppAccessPolicyRepository {
	tb.Helper()
	return &CrossAppAccessPolicyRepository{Pool: DB(tb)}
}

func NewClientSessionStore(tb testing.TB) *ClientSessionStore {
	tb.Helper()
	return &ClientSessionStore{Pool: DB(tb)}
}

func NewLogoutNotificationStore(tb testing.TB) *LogoutNotificationStore {
	tb.Helper()
	return &LogoutNotificationStore{Pool: DB(tb)}
}

func NewDpopReplayStore(tb testing.TB) *ReplayStore {
	tb.Helper()
	return &ReplayStore{Pool: DB(tb), Kind: "dpop"}
}

func NewClientAssertionReplayStore(tb testing.TB) *ReplayStore {
	tb.Helper()
	return &ReplayStore{Pool: DB(tb), Kind: "client_assertion"}
}

const seedClients = `INSERT INTO oauth2_clients (tenant_id, client_id, client_type, redirect_uris, grant_types, token_endpoint_auth_method, scope)
SELECT $1::uuid, id, 'public', '["https://client.example/cb"]', '["authorization_code"]', 'none', 'openid' FROM unnest($2::text[]) AS t(id)
ON CONFLICT DO NOTHING`

// SeedClients は、外部キーの親になるクライアントの行だけを、まだなければ作る。クライアントの内容を読むテストでは使わない。
func SeedClients(tb testing.TB, tenantID string, clientIDs ...string) {
	tb.Helper()
	//sql:raw 外部キーの親の行だけを、必須の値で作る。
	if _, err := DB(tb).Exec(tb.Context(), seedClients, tenantID, clientIDs); err != nil {
		tb.Fatalf("seed clients: %v", err)
	}
}

const seedUsers = `INSERT INTO users (id, tenant_id, preferred_username, preferred_username_key, password_hash, roles, created_at, updated_at)
SELECT id::uuid, $1::uuid, id, id, 'unused', '[]', now(), now() FROM unnest($2::text[]) AS t(id)
ON CONFLICT DO NOTHING`

// SeedUsers は、外部キーの親になる User の行だけを、まだなければ作る。ID は UUID で渡す。
func SeedUsers(tb testing.TB, tenantID string, userIDs ...string) {
	tb.Helper()
	//sql:raw IdentityManagement のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := DB(tb).Exec(tb.Context(), seedUsers, tenantID, userIDs); err != nil {
		tb.Fatalf("seed users: %v", err)
	}
}

const seedAgents = `INSERT INTO agents (id, tenant_id, name, kind, owner_user_id, name_key)
SELECT id::uuid, $1::uuid, id, 'autonomous', $2::uuid, id FROM unnest($3::text[]) AS t(id)
ON CONFLICT DO NOTHING`

// SeedAgents は、外部キーの親になる Agent の行だけを、まだなければ作る。ID は UUID で渡し、所有者は保存済みの User にする。
func SeedAgents(tb testing.TB, tenantID, ownerUserID string, agentIDs ...string) {
	tb.Helper()
	//sql:raw IdentityManagement のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := DB(tb).Exec(tb.Context(), seedAgents, tenantID, ownerUserID, agentIDs); err != nil {
		tb.Fatalf("seed agents: %v", err)
	}
}

// StoreAgentKind は、保存済みの Agent の区分を kind に書き換える。保存先は未知の区分を拒否するので、
// 区分を減らす前の行が残っている状態はこの書き換えで作る。
func StoreAgentKind(tb testing.TB, agentID, kind string) {
	tb.Helper()
	//sql:raw 保存先が拒否する行を作る。
	if _, err := DB(tb).Exec(tb.Context(), "UPDATE agents SET kind = $2 WHERE id = $1", agentID, kind); err != nil {
		tb.Fatalf("store agent kind: %v", err)
	}
}

const seedSessions = `INSERT INTO authentication_sessions (id, tenant_id, user_id, auth_time, amr, acr, expires_at)
SELECT id::uuid, $1::uuid, $2::uuid, 0, '{pwd}', 'urn:pwd', now() + interval '1 hour' FROM unnest($3::text[]) AS t(id)
ON CONFLICT DO NOTHING`

// SeedSessions は、外部キーの親になる認証セッションの行だけを、まだなければ作る。User は保存済みにする。
func SeedSessions(tb testing.TB, tenantID, userID string, sessionIDs ...string) {
	tb.Helper()
	//sql:raw Authentication のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := DB(tb).Exec(tb.Context(), seedSessions, tenantID, userID, sessionIDs); err != nil {
		tb.Fatalf("seed sessions: %v", err)
	}
}

// LinkApplicationInTx は、カタログの作成と同じように、クライアントを Application へ結ぶ。
// application.ProtocolLinkers の OIDC に渡す。
func LinkApplicationInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID, clientID string) error {
	//sql:raw OAuth2 のルートパッケージを import できない内側のテストのために、同じ更新を行う。
	_, err := tx.Exec(ctx, linkOwningApplication, tenantID, applicationID, clientID)
	return err
}
