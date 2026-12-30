package db_postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSamlIdentityProviderProfileRepository(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	ctx := context.Background()
	profiles := &SamlIdentityProviderProfileRepository{Pool: db}
	serviceProviders := &SamlServiceProviderRepository{Pool: db}

	defaultProfile, err := profiles.EnsureDefaultIDPProfile(ctx, tenant.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if !defaultProfile.IsDefault || defaultProfile.ProfileID != samldomain.DefaultIDPProfileID {
		t.Fatalf("default profile = %+v", defaultProfile)
	}

	dedicated := &samldomain.SamlIdentityProviderProfile{
		TenantID: tenant.ID, ProfileID: "dedicated-a", Name: "Dedicated A", Mode: samldomain.IDPProfileModeDedicated, UpdatedAt: time.Now().UTC(),
	}
	if err := profiles.CreateIDPProfile(ctx, dedicated); err != nil {
		t.Fatal(err)
	}
	createProfile := func(p *samldomain.SamlIdentityProviderProfile) error { return profiles.CreateIDPProfile(ctx, p) }
	loadProfile := func() (*samldomain.SamlIdentityProviderProfile, error) {
		return profiles.FindIDPProfileByID(ctx, tenant.ID, dedicated.ProfileID)
	}
	testing_invariants.RequireRejected(t, *dedicated, createProfile, loadProfile)
	testing_invariants.RequireRejected(t, *dedicated, func(p *samldomain.SamlIdentityProviderProfile) error {
		_, err := profiles.UpdateIDPProfile(ctx, tenant.ID, dedicated.ProfileID, func(current *samldomain.SamlIdentityProviderProfile) { *current = *p })
		return err
	}, loadProfile)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := profiles.UpdateIDPProfile(ctx, tenant.ID, dedicated.ProfileID, func(*samldomain.SamlIdentityProviderProfile) { during() })
		return err
	})
	recreated := *dedicated
	recreated.Name, recreated.Mode = "Recreated", samldomain.IDPProfileModeShared
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, createProfile, loadProfile)
	if err := serviceProviders.Create(ctx, &samldomain.SamlServiceProvider{
		TenantID: tenant.ID, EntityID: "urn:sp:a", IDPProfileID: dedicated.ProfileID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := serviceProviders.Create(ctx, &samldomain.SamlServiceProvider{
		TenantID: tenant.ID, EntityID: "urn:sp:b", IDPProfileID: dedicated.ProfileID,
	}); !errors.Is(err, samldomain.ErrDedicatedIDPProfileCardinality) {
		t.Fatalf("second dedicated binding error = %v", err)
	}
	if err := profiles.DeleteIDPProfile(ctx, tenant.ID, dedicated.ProfileID); !errors.Is(err, samldomain.ErrIDPProfileInUse) {
		t.Fatalf("delete in-use profile error = %v", err)
	}
	if err := profiles.DeleteIDPProfile(ctx, tenant.ID, samldomain.DefaultIDPProfileID); !errors.Is(err, samldomain.ErrDefaultIDPProfile) {
		t.Fatalf("delete default profile error = %v", err)
	}

	list, err := profiles.ListIDPProfilesByTenant(ctx, tenant.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].IsDefault {
		t.Fatalf("profiles = %+v", list)
	}
}

// 別のトランザクションが SP を関連付ける途中で更新を重ねる。ロック待ちを観測してから確定するので、
// タイミングに依らず同じ順序になる。
//
//spec:covers REQ-SAML-004: 同時に shared のプロファイルへ SP が二つ関連付けば、dedicated への更新は確定後の件数で拒否され、プロファイルは shared のまま残る。
func TestUpdateIDPProfileSeesConcurrentBindingsBeforeValidating(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	ctx := context.Background()
	profiles := &SamlIdentityProviderProfileRepository{Pool: db}
	now := pgtest.Now()

	if err := profiles.CreateIDPProfile(ctx, &samldomain.SamlIdentityProviderProfile{
		TenantID: tenant.ID, ProfileID: "concurrent", Name: "Concurrent", Mode: samldomain.IDPProfileModeShared, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	if _, err := q.GetSamlIDPProfileForUpdate(ctx, GetSamlIDPProfileForUpdateParams{TenantID: tenant.ID, ProfileID: "concurrent"}); err != nil {
		t.Fatal(err)
	}
	for _, entityID := range []string{"urn:sp:a", "urn:sp:b"} {
		if err := q.CreateSamlServiceProvider(ctx, CreateSamlServiceProviderParams{
			TenantID: tenant.ID, EntityID: entityID, IdpProfileID: "concurrent", AcsUrls: []byte("[]"), ClaimPolicy: []byte("{}"), CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	saved := make(chan error, 1)
	go func() {
		_, err := profiles.UpdateIDPProfile(ctx, tenant.ID, "concurrent", func(p *samldomain.SamlIdentityProviderProfile) {
			p.Name, p.Mode, p.UpdatedAt = "Dedicated", samldomain.IDPProfileModeDedicated, time.Now().UTC()
		})
		saved <- err
	}()
	waitForBlockedUpdate(t, db)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if err := <-saved; !errors.Is(err, samldomain.ErrDedicatedIDPProfileCardinality) {
		t.Fatalf("update error = %v, want ErrDedicatedIDPProfileCardinality", err)
	}
	stored, err := profiles.FindIDPProfileByID(ctx, tenant.ID, "concurrent")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Mode != samldomain.IDPProfileModeShared {
		t.Fatalf("mode = %q, want shared", stored.Mode)
	}
}

func waitForBlockedUpdate(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var blocked int
		if err := db.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND datname = current_database() AND query LIKE '%saml_identity_provider_profiles%'`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the update never blocked on the uncommitted bindings")
}
