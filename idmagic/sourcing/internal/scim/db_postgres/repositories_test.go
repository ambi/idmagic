package db_postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// testClock は決定的なタイムスタンプ生成に用いる基準時刻。
func testClock() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

// newUUID は UUID 列向けの一意な UUID を生成する。
func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("new uuid: %v", err)
	}
	return id
}

// seedTenant / seedUser / seedGroup は pgfixtures を使わず自前で用意する。pgfixtures は
// 本パッケージ (scim/postgres) を import しており、本パッケージの内部テストから pgfixtures を
// 使うと postgres -> pgfixtures -> postgres の import cycle になるため。

func seedTenant(t *testing.T, db sharedpg.DB) *tenancydomain.Tenant {
	t.Helper()
	now := testClock()
	tenant := &tenancydomain.Tenant{
		ID:          newUUID(t),
		Realm:       "tenant-" + newUUID(t)[:8],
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

func seedUser(t *testing.T, db sharedpg.DB, tenantID string) *userdomain.User {
	t.Helper()
	now := testClock()
	user := &userdomain.User{
		ID:                newUUID(t),
		TenantID:          tenantID,
		PreferredUsername: "user-" + newUUID(t)[:8],
		PasswordHash:      "hash",
		Roles:             []string{},
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := testing_put.User(context.Background(), idmanagement.NewPostgresModule(db).UserRepo, user); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return user
}

func seedGroup(t *testing.T, db sharedpg.DB, tenantID string) *groupdomain.Group {
	t.Helper()
	now := testClock()
	group := &groupdomain.Group{
		ID:        newUUID(t),
		TenantID:  tenantID,
		Name:      "group-" + newUUID(t)[:8],
		Roles:     []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := testing_put.Group(context.Background(), idmanagement.NewPostgresModule(db).GroupRepo, group); err != nil {
		t.Fatalf("seed group: %v", err)
	}
	return group
}

func TestScimRepositoryRefs(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	user := seedUser(t, db, tenant.ID)
	group := seedGroup(t, db, tenant.ID)
	repo := &ScimRepository{Pool: db}
	ctx := context.Background()

	userRef := &scimports.ScimUserRef{TenantID: tenant.ID, ScimID: "scim-user-" + newUUID(t)[:8], UserID: user.ID}
	if err := repo.CreateUserRef(ctx, userRef); err != nil {
		t.Fatalf("save user ref: %v", err)
	}
	byScim, err := repo.FindUserRefByScimID(ctx, tenant.ID, userRef.ScimID)
	if err != nil || byScim == nil || byScim.UserID != user.ID {
		t.Fatalf("find user ref by scim id: %v %+v", err, byScim)
	}
	byUser, err := repo.FindUserRefByUserID(ctx, tenant.ID, user.ID)
	if err != nil || byUser == nil || byUser.ScimID != userRef.ScimID {
		t.Fatalf("find user ref by user id: %v %+v", err, byUser)
	}

	groupRef := &scimports.ScimGroupRef{TenantID: tenant.ID, ScimID: "scim-group-" + newUUID(t)[:8], GroupID: group.ID}
	if err := repo.CreateGroupRef(ctx, groupRef); err != nil {
		t.Fatalf("save group ref: %v", err)
	}
	gByScim, err := repo.FindGroupRefByScimID(ctx, tenant.ID, groupRef.ScimID)
	if err != nil || gByScim == nil || gByScim.GroupID != group.ID {
		t.Fatalf("find group ref by scim id: %v %+v", err, gByScim)
	}
	gByGroup, err := repo.FindGroupRefByGroupID(ctx, tenant.ID, group.ID)
	if err != nil || gByGroup == nil || gByGroup.ScimID != groupRef.ScimID {
		t.Fatalf("find group ref by group id: %v %+v", err, gByGroup)
	}

	if err := repo.DeleteUserRef(ctx, tenant.ID, userRef.ScimID); err != nil {
		t.Fatalf("delete user ref: %v", err)
	}
	if err := repo.DeleteGroupRef(ctx, tenant.ID, groupRef.ScimID); err != nil {
		t.Fatalf("delete group ref: %v", err)
	}
}

func TestScimRepositoryResolvesRefsInBulkWithinTheTenant(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	tenant := seedTenant(t, db)
	other := seedTenant(t, db)
	repo := &ScimRepository{Pool: db}
	owned, unowned, foreign := seedUser(t, db, tenant.ID), seedUser(t, db, tenant.ID), seedUser(t, db, other.ID)
	ownedGroup, foreignGroup := seedGroup(t, db, tenant.ID), seedGroup(t, db, other.ID)
	for _, ref := range []*scimports.ScimUserRef{
		{TenantID: tenant.ID, ScimID: "scim-" + newUUID(t), UserID: owned.ID},
		{TenantID: other.ID, ScimID: "scim-" + newUUID(t), UserID: foreign.ID},
	} {
		if err := repo.CreateUserRef(ctx, ref); err != nil {
			t.Fatalf("save user ref: %v", err)
		}
	}
	for _, ref := range []*scimports.ScimGroupRef{
		{TenantID: tenant.ID, ScimID: "scim-" + newUUID(t), GroupID: ownedGroup.ID},
		{TenantID: other.ID, ScimID: "scim-" + newUUID(t), GroupID: foreignGroup.ID},
	} {
		if err := repo.CreateGroupRef(ctx, ref); err != nil {
			t.Fatalf("save group ref: %v", err)
		}
	}

	userRefs, err := repo.FindUserRefsByUserIDs(ctx, tenant.ID, []string{owned.ID, unowned.ID, foreign.ID})
	if err != nil {
		t.Fatalf("FindUserRefsByUserIDs: %v", err)
	}
	if len(userRefs) != 1 || userRefs[0].UserID != owned.ID || userRefs[0].TenantID != tenant.ID {
		t.Fatalf("user refs = %+v, want only the ref of %s", userRefs, owned.ID)
	}
	groupRefs, err := repo.FindGroupRefsByGroupIDs(ctx, tenant.ID, []string{ownedGroup.ID, foreignGroup.ID})
	if err != nil {
		t.Fatalf("FindGroupRefsByGroupIDs: %v", err)
	}
	if len(groupRefs) != 1 || groupRefs[0].GroupID != ownedGroup.ID || groupRefs[0].TenantID != tenant.ID {
		t.Fatalf("group refs = %+v, want only the ref of %s", groupRefs, ownedGroup.ID)
	}
}
