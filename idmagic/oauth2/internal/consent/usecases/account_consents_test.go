package usecases_test

import (
	"context"
	"testing"
	"time"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	consentusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func accountConsentCtx() context.Context {
	return tenantports.WithTenant(
		context.Background(),
		&tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Status: tenancydomain.TenantStatusActive},
		"http://idp.test", "",
	)
}

func saveConsent(t *testing.T, repo *pgstore.ConsentRepository, sub, client string, state oauthdomain.ConsentState) {
	t.Helper()
	now := time.Now().UTC()
	consent := &oauthdomain.Consent{
		UserID: sub, ClientID: client, Scopes: []string{"openid"},
		State: state, GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	if state == oauthdomain.ConsentRevoked {
		consent.RevokedAt = &now
	}
	if err := repo.Grant(accountConsentCtx(), tenancydomain.DefaultTenantID, consent); err != nil {
		t.Fatal(err)
	}
}

func TestListConsentsForSubReturnsOnlyOwnGrantedConsents(t *testing.T) {
	ctx := accountConsentCtx()
	repo := pgstore.NewConsentRepository(t)
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("user-alice"), pgstore.ID("user-bob"))
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "app-1", "app-2", "app-3")
	saveConsent(t, repo, pgstore.ID("user-alice"), "app-1", oauthdomain.ConsentGranted)
	saveConsent(t, repo, pgstore.ID("user-alice"), "app-2", oauthdomain.ConsentRevoked)
	saveConsent(t, repo, pgstore.ID("user-bob"), "app-3", oauthdomain.ConsentGranted)

	got, err := consentusecases.ListConsentsForSub(ctx, consentusecases.ConsentDeps{ConsentRepo: repo}, pgstore.ID("user-alice"), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ClientID != "app-1" {
		t.Fatalf("expected only alice's granted app-1, got %#v", got)
	}
}

func TestRevokeConsentSelfMarksRevokedAndEmits(t *testing.T) {
	ctx := accountConsentCtx()
	repo := pgstore.NewConsentRepository(t)
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("user-alice"), pgstore.ID("user-bob"))
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "app-1", "app-2", "app-3")
	saveConsent(t, repo, pgstore.ID("user-alice"), "app-1", oauthdomain.ConsentGranted)

	var events []spec.DomainEvent
	deps := consentusecases.ConsentDeps{ConsentRepo: repo, Emit: func(e spec.DomainEvent) { events = append(events, e) }}
	if err := consentusecases.RevokeConsent(ctx, deps, pgstore.ID("user-alice"), pgstore.ID("user-alice"), "app-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	got, _ := consentusecases.ListConsentsForSub(ctx, deps, pgstore.ID("user-alice"), time.Now().UTC())
	if len(got) != 0 {
		t.Fatalf("revoked consent must not appear in active list: %#v", got)
	}
	if len(events) != 1 || events[0].EventType() != "ConsentRevoked" {
		t.Fatalf("unexpected events: %#v", events)
	}
}
