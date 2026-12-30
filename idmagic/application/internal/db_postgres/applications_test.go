package db_postgres

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/oauth2"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

// seedApplication は指定テナントに Application を作成して返す。application_id は UUID 列の
// ため UUID を生成する。icon / assignment / sign-in policy は本 Application を FK 親に持つ。
func seedApplication(t *testing.T, db sharedpg.DB, tenantID string) *appdomain.Application {
	t.Helper()
	now := pgfixtures.TestClock()
	app := &appdomain.Application{
		TenantID:    tenantID,
		ID:          pgfixtures.NewUUID(t),
		Name:        pgfixtures.UniqueID("app-name"),
		Kind:        appdomain.ApplicationWeblink,
		Status:      appdomain.ApplicationActive,
		LaunchURL:   "https://example.com",
		CategoryIDs: []string{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := NewApplicationRepository(db, testProtocolLinkers()).Create(context.Background(), app); err != nil {
		t.Fatalf("seed application: %v", err)
	}
	return app
}

func TestApplicationProtocolRelationConstraintsAndCascade(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	first := pgfixtures.SeedClient(t, oauth2.NewPostgresModule(db).ClientRepo, tenant.ID)
	second := pgfixtures.SeedClient(t, oauth2.NewPostgresModule(db).ClientRepo, tenant.ID)
	ctx := context.Background()
	repo := NewApplicationRepository(db, testProtocolLinkers())
	now := pgfixtures.TestClock()
	app := &appdomain.Application{
		TenantID: tenant.ID, ID: pgfixtures.NewUUID(t), Name: "OIDC App",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:    &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: first.ClientID},
		CategoryIDs: []string{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Create(ctx, app); err != nil {
		t.Fatalf("create application with protocol: %v", err)
	}

	if _, err := db.Exec(ctx, `UPDATE oauth2_clients SET application_id = $1 WHERE client_id = $2`, app.ID, second.ClientID); err == nil {
		t.Fatal("expected unique application_id constraint to reject a second OAuth2 client")
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO saml_service_providers
			(tenant_id, entity_id, application_id, display_name, acs_urls, claim_policy)
		VALUES ($1, 'urn:test:sp', $2, 'SP', '[]'::jsonb, '{}'::jsonb)
	`, tenant.ID, app.ID); err == nil {
		t.Fatal("expected protocol discriminator foreign key to reject SAML row for OIDC application")
	}

	if err := repo.Delete(ctx, tenant.ID, app.ID); err != nil {
		t.Fatalf("delete application: %v", err)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM oauth2_clients WHERE client_id = $1`, first.ClientID).Scan(&count); err != nil {
		t.Fatalf("count cascaded client: %v", err)
	}
	if count != 0 {
		t.Fatalf("Application delete did not cascade OAuth2 client: count=%d", count)
	}
}
