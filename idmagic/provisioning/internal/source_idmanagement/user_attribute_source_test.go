package source_idmanagement_test

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	identitysource "github.com/ambi/idmagic/idmagic/provisioning/internal/source_idmanagement"
)

func TestUserAttributeSource_ResolveAttributes_MapsCoreFields(t *testing.T) {
	userRepo := idmanagement.NewPostgresModule(rows.DB(t)).UserRepo
	ctx := context.Background()
	name := "Alice Example"
	given := "Alice"
	family := "Example"
	email := "alice@example.com"
	user := &userdomain.User{
		ID: rows.ID("user-1"), TenantID: rows.ID("tenant-a"), PreferredUsername: "alice", PasswordHash: "hash",
		Name: &name, GivenName: &given, FamilyName: &family, Email: &email,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now(),
	}
	if err := testing_put.User(ctx, userRepo, user); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	source := &identitysource.UserAttributeSource{UserRepo: userRepo}
	attrs, exists, err := source.ResolveAttributes(ctx, rows.ID("tenant-a"), provisioningdomain.SourceTypeUser, rows.ID("user-1"))
	if err != nil {
		t.Fatalf("ResolveAttributes() error = %v", err)
	}
	if !exists {
		t.Fatal("ResolveAttributes() exists = false, want true")
	}
	want := map[string]any{
		"id": rows.ID("user-1"), "preferred_username": "alice", "display_name": "Alice Example",
		"given_name": "Alice", "family_name": "Example", "email": "alice@example.com", "active": true,
	}
	for k, v := range want {
		if attrs[k] != v {
			t.Errorf("attrs[%q] = %v, want %v", k, attrs[k], v)
		}
	}
}

func TestUserAttributeSource_ResolveAttributes_NotFoundOrOtherTenant(t *testing.T) {
	userRepo := idmanagement.NewPostgresModule(rows.DB(t)).UserRepo
	ctx := context.Background()
	user := &userdomain.User{ID: rows.ID("user-1"), TenantID: rows.ID("tenant-a"), PreferredUsername: "alice", PasswordHash: "hash", Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now()}
	_ = testing_put.User(ctx, userRepo, user)

	source := &identitysource.UserAttributeSource{UserRepo: userRepo}
	_, exists, err := source.ResolveAttributes(ctx, rows.ID("tenant-a"), provisioningdomain.SourceTypeUser, rows.ID("missing"))
	if err != nil || exists {
		t.Errorf("ResolveAttributes() for missing user = (exists=%v, err=%v), want (false, nil)", exists, err)
	}
	_, exists, err = source.ResolveAttributes(ctx, rows.ID("tenant-b"), provisioningdomain.SourceTypeUser, rows.ID("user-1"))
	if err != nil || exists {
		t.Errorf("ResolveAttributes() across tenants = (exists=%v, err=%v), want (false, nil)", exists, err)
	}
}

func TestUserAttributeSource_ResolveAttributes_DisabledUserIsInactive(t *testing.T) {
	userRepo := idmanagement.NewPostgresModule(rows.DB(t)).UserRepo
	ctx := context.Background()
	user := &userdomain.User{ID: rows.ID("user-1"), TenantID: rows.ID("tenant-a"), PreferredUsername: "alice", PasswordHash: "hash", Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusDisabled}, CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now()}
	_ = testing_put.User(ctx, userRepo, user)

	source := &identitysource.UserAttributeSource{UserRepo: userRepo}
	attrs, exists, err := source.ResolveAttributes(ctx, rows.ID("tenant-a"), provisioningdomain.SourceTypeUser, rows.ID("user-1"))
	if err != nil || !exists {
		t.Fatalf("ResolveAttributes() = (exists=%v, err=%v)", exists, err)
	}
	if attrs["active"] != false {
		t.Errorf("attrs[active] = %v, want false for a disabled user", attrs["active"])
	}
}

// TestUserAttributeSource_ResolveAttributes_DeletedUserStillResolvesAsInactive
// pins an E2E finding: a deactivate/delete task created for
// TriggerUserDeleted must still resolve attributes for the now-tombstoned
// user, or DeprovisionPolicy.OnDelete=deactivate (the default) would silently
// never reach the downstream (FindBySub excludes deleted users; the fix uses
// FindBySubIncludingDeleted).
func TestUserAttributeSource_ResolveAttributes_DeletedUserStillResolvesAsInactive(t *testing.T) {
	userRepo := idmanagement.NewPostgresModule(rows.DB(t)).UserRepo
	ctx := context.Background()
	user := &userdomain.User{
		ID: rows.ID("user-1"), TenantID: rows.ID("tenant-a"), PreferredUsername: "deleted:user-1", PasswordHash: "hash",
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusDeleted}, CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now(),
	}
	if err := testing_put.User(ctx, userRepo, user); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	source := &identitysource.UserAttributeSource{UserRepo: userRepo}
	attrs, exists, err := source.ResolveAttributes(ctx, rows.ID("tenant-a"), provisioningdomain.SourceTypeUser, rows.ID("user-1"))
	if err != nil {
		t.Fatalf("ResolveAttributes() error = %v", err)
	}
	if !exists {
		t.Fatal("ResolveAttributes() exists = false for a tombstoned user, want true (needed to execute deactivate)")
	}
	if attrs["active"] != false {
		t.Errorf("attrs[active] = %v, want false for a deleted user", attrs["active"])
	}
}
