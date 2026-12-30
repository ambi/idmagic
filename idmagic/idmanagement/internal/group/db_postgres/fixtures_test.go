package db_postgres

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	agentpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/agent/db_postgres"
	userpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/db_postgres"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// 本パッケージは pgfixtures が依存する Group repository 自身を所有するため、
// pgfixtures を import すると postgres -> pgfixtures -> postgres の import cycle に
// なる。shared/db_postgres 自身の内部テストと同じ理由で、
// 引き続き自前の unexported フィクスチャヘルパーを持つ。

// testClock は決定的なタイムスタンプ生成に用いる基準時刻。
func testClock() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

var idSeq atomic.Uint64

// uniqueID はテスト間の行衝突を避けるための一意な識別子を生成する。
func uniqueID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, idSeq.Add(1))
}

// newUUID は UUID 列向けの一意な UUID を生成する。
func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("new uuid: %v", err)
	}
	return id
}

// seedTenant はテナントを作成して返す。FK 親が必要なテストの前提として使う。
func seedTenant(t *testing.T, db sharedpg.DB) *tenancydomain.Tenant {
	t.Helper()
	now := testClock()
	tenant := &tenancydomain.Tenant{
		ID:          newUUID(t),
		Realm:       uniqueID("tenant"),
		DisplayName: "Test Tenant",
		Status:      tenancydomain.TenantStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return tenant
}

// seedUser は指定テナントにユーザを作成して返す。user/db_postgres は
// 本パッケージへ依存しないため、そのまま import して再利用できる。
func seedUser(t *testing.T, db sharedpg.DB, tenantID string) *userdomain.User {
	t.Helper()
	now := testClock()
	user := &userdomain.User{
		ID:                newUUID(t),
		TenantID:          tenantID,
		PreferredUsername: uniqueID("username"),
		PasswordHash:      "hash",
		Roles:             []string{},
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := (&userpg.UserRepository{Pool: db}).Create(context.Background(), user); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return user
}

// seedAgent は指定テナントに owner の Agent を作成して返す。
func seedAgent(t *testing.T, db sharedpg.DB, tenantID, ownerUserID string) *agentdomain.Agent {
	t.Helper()
	now := testClock()
	agent := &agentdomain.Agent{
		ID: newUUID(t), TenantID: tenantID, Name: uniqueID("agent"), Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: ownerUserID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := (&agentpg.AgentRepository{Pool: db}).Create(context.Background(), agent); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	return agent
}

// seedGroup は指定テナントにグループを作成して返す。
func seedGroup(t *testing.T, db sharedpg.DB, tenantID string) *groupdomain.Group {
	t.Helper()
	now := testClock()
	group := &groupdomain.Group{
		ID:        newUUID(t),
		TenantID:  tenantID,
		Name:      uniqueID("group-name"),
		Roles:     []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := (&GroupRepository{Pool: db}).Create(context.Background(), group); err != nil {
		t.Fatalf("seed group: %v", err)
	}
	return group
}
