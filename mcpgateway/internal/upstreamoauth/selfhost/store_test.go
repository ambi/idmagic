package selfhost

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ambi/idmagic/backend/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/backend/shared/security/envelope_crypto"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/db_postgres"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/testing_contract"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// requireStore は、配布するスキーマの SQL だけを適用した専用の名前空間への接続を返す。
func requireStore(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := pgtest.Require(t)
	schema := "upstream_oauth_" + strings.ReplaceAll(newID(), "-", "")
	config := base.Config()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	statements := "CREATE SCHEMA " + schema + ";\n"
	for _, path := range []string{"schema.sql", "connectors.sql"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		statements += string(raw)
	}
	if _, err := pool.Exec(t.Context(), statements); err != nil {
		t.Fatal(err)
	}
	return pool
}

func newID() string { return uuid.NewV4().String() }

func newCipher(t *testing.T) fieldCipher {
	t.Helper()
	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	return fieldCipher{crypto: envelope_crypto.NewTinkEnvelopeCrypto(master)}
}

//spec:covers REQ-UPSTREAMOAUTH-012: バージョンとリースの条件付き更新、REQ-UPSTREAMOAUTH-004: 連携の束縛と一回性、REQ-UPSTREAMOAUTH-002: 削除が接続を消すこと
func TestPersistenceContract(t *testing.T) {
	pool := requireStore(t)
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		cipher := newCipher(t)
		return testing_contract.Fixture{
			Connectors:  &db_postgres.ConnectorRepository{Pool: pool, Cipher: cipher},
			Connections: &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher},
			Attempts:    &db_postgres.AttemptStore{Pool: pool, Cipher: cipher},
			TenantA:     newID(), TenantB: newID(), UserA: newID(), NewID: newID, Now: pgtest.Now(),
		}
	})
}

type connectionFixture struct {
	pool        sharedpg.DB
	connections *db_postgres.ConnectionRepository
	tenantID    string
	connectorID string
	now         time.Time
}

func newConnectionFixture(t *testing.T) connectionFixture {
	t.Helper()
	pool, cipher, tenantID := requireStore(t), newCipher(t), newID()
	now := pgtest.Now()
	connector := &upstreamoauthdomain.Connector{
		ID: newID(), TenantID: tenantID, Name: "c", Status: upstreamoauthdomain.ConnectorActive,
		AuthorizationEndpoint: "https://idp.example.com/a", TokenEndpoint: "https://idp.example.com/t",
		ClientID: "c", ClientSecret: "client-secret", TokenEndpointAuthMethod: upstreamoauthdomain.AuthMethodClientSecretBasic,
		RegistrationMethod: upstreamoauthdomain.RegistrationManual, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := (&db_postgres.ConnectorRepository{Pool: pool, Cipher: cipher}).Create(context.Background(), connector); err != nil {
		t.Fatal(err)
	}
	return connectionFixture{pool, &db_postgres.ConnectionRepository{Pool: pool, Cipher: cipher}, tenantID, connector.ID, now}
}

func (f connectionFixture) link(t *testing.T, access, refresh string) *upstreamoauthdomain.Connection {
	t.Helper()
	ctx := context.Background()
	userID := newID()
	if err := f.connections.SaveLinked(ctx, &upstreamoauthdomain.Connection{
		ID: newID(), TenantID: f.tenantID, ConnectorID: f.connectorID, UserID: userID,
		Status: upstreamoauthdomain.ConnectionActive, GrantedScopes: []string{}, AccessToken: access, RefreshToken: refresh, UpdatedAt: f.now,
	}); err != nil {
		t.Fatal(err)
	}
	found, err := f.connections.Find(ctx, f.tenantID, f.connectorID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

//spec:covers REQ-UPSTREAMOAUTH-003: 平文を保存しないこと、別の行へ複製した暗号文を読めないこと
func TestConnectionCiphertextIsBoundToItsRecord(t *testing.T) {
	f := newConnectionFixture(t)
	ctx := context.Background()
	victim := f.link(t, "victim-access-token", "victim-refresh-token")
	attacker := f.link(t, "attacker-access-token", "")

	var access, refresh []byte
	if err := f.pool.QueryRow(ctx, `SELECT access_token_ciphertext, refresh_token_ciphertext FROM upstream_oauth_connections WHERE id=$1`, victim.ID).Scan(&access, &refresh); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(access), "victim-access-token") || strings.Contains(string(refresh), "victim-refresh-token") {
		t.Fatal("tokens are stored in plaintext")
	}
	if _, err := f.pool.Exec(ctx, `UPDATE upstream_oauth_connections SET access_token_ciphertext=$1 WHERE id=$2`, access, attacker.ID); err != nil {
		t.Fatal(err)
	}
	if found, err := f.connections.Find(ctx, f.tenantID, f.connectorID, attacker.UserID); err == nil {
		t.Fatalf("a ciphertext copied to another row decrypted: %+v", found)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-003, REQ-UPSTREAMOAUTH-021: 動的な登録で得たシークレットを平文で保存せず、別の行へ複製した暗号文を読めない。
func TestDynamicClientSecretIsEncryptedAndBoundToItsConnector(t *testing.T) {
	ctx := context.Background()
	pool, tenantID := requireStore(t), newID()
	repo := &db_postgres.ConnectorRepository{Pool: pool, Cipher: newCipher(t)}
	create := func(name, secret string) string {
		now := pgtest.Now()
		connector := &upstreamoauthdomain.Connector{
			ID: newID(), TenantID: tenantID, Name: name, Status: upstreamoauthdomain.ConnectorActive,
			AuthorizationEndpoint: "https://idp.example.com/a", TokenEndpoint: "https://idp.example.com/t",
			Issuer: "https://idp.example.com", Resource: "https://mcp.example.com/mcp",
			ClientID: name, ClientSecret: secret, TokenEndpointAuthMethod: upstreamoauthdomain.AuthMethodClientSecretBasic,
			RegistrationMethod: upstreamoauthdomain.RegistrationDynamic, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := repo.Create(ctx, connector); err != nil {
			t.Fatal(err)
		}
		return connector.ID
	}
	victim, attacker := create("victim", "victim-registered-secret"), create("attacker", "attacker-registered-secret")

	found, err := repo.Find(ctx, tenantID, victim)
	if err != nil || found == nil || found.ClientSecret != "victim-registered-secret" {
		t.Fatalf("connector = %+v, err = %v", found, err)
	}
	var row string
	var ciphertext []byte
	if err := pool.QueryRow(ctx, `SELECT c::text, secret_ciphertext FROM upstream_oauth_connectors c WHERE id=$1`, victim).Scan(&row, &ciphertext); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, "victim-registered-secret") || bytes.Contains(ciphertext, []byte("victim-registered-secret")) {
		t.Fatal("the registered client secret is stored in plaintext")
	}
	if _, err := pool.Exec(ctx, `UPDATE upstream_oauth_connectors SET secret_ciphertext=$1 WHERE id=$2`, ciphertext, attacker); err != nil {
		t.Fatal(err)
	}
	if found, err := repo.Find(ctx, tenantID, attacker); err == nil {
		t.Fatalf("a ciphertext copied to another connector decrypted: %+v", found)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-007: 復号できない行でも解除が成功すること
func TestDeleteSucceedsWhenTokensCannotBeDecrypted(t *testing.T) {
	f := newConnectionFixture(t)
	ctx := context.Background()
	row := f.link(t, "access", "refresh")
	if _, err := f.pool.Exec(ctx, `UPDATE upstream_oauth_connections SET access_token_ciphertext='\x00'::bytea WHERE id=$1`, row.ID); err != nil {
		t.Fatal(err)
	}
	deleted, err := f.connections.Delete(ctx, f.tenantID, f.connectorID, row.UserID)
	if err != nil || deleted == nil || deleted.AccessToken != "" {
		t.Fatalf("delete: %+v, %v", deleted, err)
	}
}
