package db_postgres

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRepositoryRoundTripScopesAndTenantRevoke(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	now := time.Date(2026, 7, 23, 10, 0, 0, 0, time.UTC)
	tenant := &tenancydomain.Tenant{
		ID: newUUID(t), Realm: "api-token-" + newUUID(t)[:8], DisplayName: "API Token Test",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_tenant.Put(ctx, tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	expiresAt := now.Add(time.Hour)
	userID := newUUID(t)
	if err := testing_put.User(ctx, idmanagement.NewPostgresModule(db).UserRepo, &userdomain.User{
		ID: userID, TenantID: tenant.ID,
		PreferredUsername: "api-token-owner", PasswordHash: "test-hash", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	token := &apitokendomain.ApiToken{
		ID: newUUID(t), TenantID: tenant.ID, UserID: userID, JTI: "jti-" + newUUID(t),
		ClientID: "idmagic-api-token", Audience: "https://idp.test/realms/" + tenant.Realm,
		Scopes: apitokendomain.Scopes{
			apitokendomain.ScopeScimUsersRead, apitokendomain.ScopeScimUsersWrite, apitokendomain.ScopeAgentObservationsImport,
		},
		Description: "SCIM", CreatedAt: now, ExpiresAt: &expiresAt,
	}
	repository := &Repository{Pool: db}
	if err := repository.Create(ctx, token); err != nil {
		t.Fatal(err)
	}
	found, err := repository.FindByJTI(ctx, tenant.ID, token.JTI)
	if err != nil || found == nil || found.ID != token.ID || !slices.Equal(found.Scopes, token.Scopes) {
		t.Fatalf("found = %+v, err = %v", found, err)
	}
	listed, err := repository.List(ctx, tenant.ID)
	if err != nil || len(listed) != 1 || listed[0].Description != "SCIM" {
		t.Fatalf("listed = %+v, err = %v", listed, err)
	}
	if err := repository.Revoke(ctx, newUUID(t), token.ID, now); err != nil {
		t.Fatal(err)
	}
	if stillThere, _ := repository.FindByJTI(ctx, tenant.ID, token.JTI); stillThere == nil || stillThere.RevokedAt != nil {
		t.Fatal("cross-tenant delete removed token")
	}
	if err := repository.Revoke(ctx, tenant.ID, token.ID, now); err != nil {
		t.Fatal(err)
	}
	if revoked, _ := repository.FindByJTI(ctx, tenant.ID, token.JTI); revoked == nil || revoked.RevokedAt == nil {
		t.Fatalf("revocation tombstone missing: %+v", revoked)
	}
}
