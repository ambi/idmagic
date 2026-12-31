package usecases

import (
	"errors"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func TestRotateClientSecretReplacesCurrentCredentialWithOverlap(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	oldHash := oauthdomain.HashClientSecret("old")
	client := &oauthdomain.OAuth2Client{TenantID: pgstore.DefaultTenant, ClientID: "client", ClientSecretHash: &oldHash, ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, IDTokenSignedResponseAlg: "PS256", FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, client); err != nil {
		t.Fatal(err)
	}
	if err := repo.IssueClientSecretCredential(ctx, nil, oauthdomain.ClientSecretCredential{ID: pgstore.ID("old"), ClientID: client.ClientID, SecretHash: oldHash, CreatedAt: now}, 100, time.Time{}); err != nil {
		t.Fatal(err)
	}

	result, err := RotateClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, RotateClientSecretInput{ActorUserID: "admin", ClientID: client.ClientID, GraceDays: 7, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if result.ClientSecret == "" || result.GraceUntil == nil || !result.GraceUntil.Equal(now.AddDate(0, 0, 7)) {
		t.Fatalf("unexpected rotation result: %#v", result)
	}
	credentials, err := repo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	if len(credentials) != 2 || credentials[0].ExpiresAt == nil || !credentials[0].ExpiresAt.Equal(*result.GraceUntil) {
		t.Fatalf("unexpected credentials: %#v", credentials)
	}
	if !oauthdomain.VerifyClientSecret(result.ClientSecret, credentials[1].SecretHash) {
		t.Fatal("new secret was not stored as a hash")
	}
}

func TestRotateClientSecretRejectsWhenTwoCredentialsAreActive(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	oldHash := oauthdomain.HashClientSecret("old")
	client := &oauthdomain.OAuth2Client{TenantID: pgstore.DefaultTenant, ClientID: "client", ClientSecretHash: &oldHash, ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, IDTokenSignedResponseAlg: "PS256", FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, client); err != nil {
		t.Fatal(err)
	}
	for _, credentialID := range []string{"first", "second"} {
		if err := repo.IssueClientSecretCredential(ctx, nil, oauthdomain.ClientSecretCredential{ID: pgstore.ID(credentialID), ClientID: client.ClientID, SecretHash: oldHash, CreatedAt: now}, 100, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}

	_, err := RotateClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, RotateClientSecretInput{ActorUserID: "admin", ClientID: client.ClientID, GraceDays: 7, Now: now})
	if !errors.Is(err, ErrClientSecretLimitExceeded) {
		t.Fatalf("expected active credential limit error, got %v", err)
	}
	credentials, listErr := repo.ListClientSecretCredentials(ctx, client.ClientID)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(credentials) != 2 || credentials[0].ExpiresAt != nil || credentials[1].ExpiresAt != nil {
		t.Fatalf("limit rejection must not mutate credentials: %#v", credentials)
	}
}
