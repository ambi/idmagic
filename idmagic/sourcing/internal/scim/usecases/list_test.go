package usecases_test

import (
	"context"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	scimusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/usecases"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// ListUsers/ListGroups は tenant_id で厳密に境界を切り、他 tenant の resource を
// 一覧にも filter match にも漏らさない (scenario
// "SCIM clientはUsersとGroups collectionを検索できる")。
func TestListUsersTenantIsolation(t *testing.T) {
	ctx := context.Background()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo
	u := scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {}))

	tenantB := rows.ID("tenant-b")
	if _, err := u.CreateUser(ctx, tenancydomain.DefaultTenantID, map[string]any{"userName": "a-user@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.CreateUser(ctx, tenantB, map[string]any{"userName": "b-user@example.com"}); err != nil {
		t.Fatal(err)
	}

	result, err := u.ListUsers(ctx, tenancydomain.DefaultTenantID, scimusecases.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 {
		t.Fatalf("Total = %d, want 1 (tenant-b user must not leak)", result.Total)
	}
	if got := result.Items[0]["userName"].(string); got != "a-user@example.com" {
		t.Errorf("userName = %q, want a-user@example.com", got)
	}

	// tenant-b の token で他 tenant の userName を filter しても一致しない。
	result, err = u.ListUsers(ctx, tenantB, scimusecases.ListQuery{Filter: `userName eq "a-user@example.com"`})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 0 {
		t.Fatalf("Total = %d, want 0 (cross-tenant filter must not match)", result.Total)
	}
}

func TestListGroupsTenantIsolation(t *testing.T) {
	ctx := context.Background()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo
	u := scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {}))

	tenantB := rows.ID("tenant-b")
	if _, err := u.CreateGroup(ctx, tenancydomain.DefaultTenantID, map[string]any{"displayName": "A-Team"}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.CreateGroup(ctx, tenantB, map[string]any{"displayName": "B-Team"}); err != nil {
		t.Fatal(err)
	}

	result, err := u.ListGroups(ctx, tenancydomain.DefaultTenantID, scimusecases.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 {
		t.Fatalf("Total = %d, want 1 (tenant-b group must not leak)", result.Total)
	}
	if got := result.Items[0]["displayName"].(string); got != "A-Team" {
		t.Errorf("displayName = %q, want A-Team", got)
	}
}
