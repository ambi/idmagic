package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func secretClient(ctx context.Context, t *testing.T, repo *pgstore.OAuth2ClientRepository, now time.Time) *oauthdomain.OAuth2Client {
	t.Helper()
	hash := oauthdomain.HashClientSecret("legacy-secret")
	client := &oauthdomain.OAuth2Client{
		TenantID: pgstore.DefaultTenant, ClientID: "client", ClientSecretHash: &hash,
		ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		IDTokenSignedResponseAlg: "PS256", FapiProfile: oauthdomain.FapiNone,
		CreatedAt: now.AddDate(0, -1, 0), UpdatedAt: now,
	}
	if err := repo.Create(ctx, client); err != nil {
		t.Fatal(err)
	}
	return client
}

func TestIssueClientSecretAddsExpiringCredentialWithoutChangingExisting(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	client := secretClient(ctx, t, repo, now)
	legacy := oauthdomain.ClientSecretCredential{
		ID: pgstore.ID("legacy"), ClientID: client.ClientID,
		SecretHash: *client.ClientSecretHash, CreatedAt: client.CreatedAt,
	}
	if err := repo.IssueClientSecretCredential(ctx, nil, legacy, 100, time.Time{}); err != nil {
		t.Fatal(err)
	}
	var events []spec.DomainEvent

	result, err := IssueClientSecret(ctx, AdminOAuth2ClientDeps{
		ClientRepo: repo,
		Emit:       func(event spec.DomainEvent) { events = append(events, event) },
	}, IssueClientSecretInput{ActorUserID: "admin", ClientID: client.ClientID, ExpiresInDays: 90, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if result.ClientSecret == "" || result.Credential.ExpiresAt == nil ||
		!result.Credential.ExpiresAt.Equal(now.AddDate(0, 0, 90)) {
		t.Fatalf("unexpected issue result: %#v", result)
	}
	if len(result.Credentials) != 2 || result.Credentials[0].ExpiresAt != nil || result.Credentials[0].RevokedAt != nil {
		t.Fatalf("existing credential changed: %#v", result.Credentials)
	}
	if !oauthdomain.VerifyClientSecret(result.ClientSecret, result.Credential.SecretHash) {
		t.Fatal("issued secret was not stored as a hash")
	}
	if len(events) != 1 {
		t.Fatalf("events=%d, want 1", len(events))
	}
	event, ok := events[0].(*oauthdomain.ClientSecretIssued)
	if !ok || event.ClientID != client.ClientID || event.CredentialID != result.Credential.ID ||
		!event.ExpiresAt.Equal(*result.Credential.ExpiresAt) {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestIssueClientSecretValidatesExpiryAndActiveLimit(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

	for _, days := range []int{0, 731} {
		t.Run("invalid expiry", func(t *testing.T) {
			repo := pgstore.NewClientRepository(t) //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
			client := secretClient(ctx, t, repo, now)
			_, err := IssueClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, IssueClientSecretInput{
				ClientID: client.ClientID, ExpiresInDays: days, Now: now,
			})
			if err == nil {
				t.Fatalf("expires_in_days=%d succeeded", days)
			}
		})
	}

	repo := pgstore.NewClientRepository(t)
	client := secretClient(ctx, t, repo, now)
	future := now.Add(time.Hour)
	for _, id := range []string{"one", "two"} {
		if err := repo.IssueClientSecretCredential(ctx, nil, oauthdomain.ClientSecretCredential{
			ID: pgstore.ID(id), ClientID: client.ClientID, SecretHash: oauthdomain.HashClientSecret(id),
			CreatedAt: now.Add(-time.Hour), ExpiresAt: &future,
		}, 100, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := IssueClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, IssueClientSecretInput{
		ClientID: client.ClientID, ExpiresInDays: 90, Now: now,
	})
	if !errors.Is(err, ErrClientSecretLimitExceeded) {
		t.Fatalf("error=%v, want ErrClientSecretLimitExceeded", err)
	}
}

func TestIssueClientSecretBackfillsLegacyCredential(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	client := secretClient(ctx, t, repo, now)

	result, err := IssueClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, IssueClientSecretInput{
		ClientID: client.ClientID, ExpiresInDays: 30, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Credentials) != 2 || result.Credentials[0].ExpiresAt != nil ||
		result.Credentials[0].SecretHash != *client.ClientSecretHash {
		t.Fatalf("legacy credential was not backfilled: %#v", result.Credentials)
	}
}

func TestIssueClientSecretRejectsNonSecretClient(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	client := secretClient(ctx, t, repo, now)
	client.TokenEndpointAuthMethod = oauthdomain.AuthMethodPrivateKeyJwt
	repo.Seed(client)

	_, err := IssueClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, IssueClientSecretInput{
		ClientID: client.ClientID, ExpiresInDays: 90, Now: now,
	})
	if !errors.Is(err, ErrClientSecretNotManageable) {
		t.Fatalf("error=%v, want ErrClientSecretNotManageable", err)
	}
}

func TestRevokeClientSecretIsScopedAndIdempotent(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	client := secretClient(ctx, t, repo, now)
	if err := repo.IssueClientSecretCredential(ctx, nil, oauthdomain.ClientSecretCredential{
		ID: pgstore.ID("old"), ClientID: client.ClientID, SecretHash: oauthdomain.HashClientSecret("old"), CreatedAt: now.Add(-time.Hour),
	}, 100, time.Time{}); err != nil {
		t.Fatal(err)
	}
	var events []spec.DomainEvent
	deps := AdminOAuth2ClientDeps{ClientRepo: repo, Emit: func(event spec.DomainEvent) { events = append(events, event) }}

	result, err := RevokeClientSecret(ctx, deps, RevokeClientSecretInput{
		ActorUserID: "admin", ClientID: client.ClientID, CredentialID: pgstore.ID("old"), Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Credentials) != 1 || result.Credentials[0].RevokedAt == nil || !result.Credentials[0].RevokedAt.Equal(now) {
		t.Fatalf("unexpected credentials: %#v", result.Credentials)
	}
	if len(events) != 1 {
		t.Fatalf("events=%d, want 1", len(events))
	}
	event, ok := events[0].(*oauthdomain.ClientSecretRevoked)
	if !ok || event.CredentialID != pgstore.ID("old") || event.ClientID != client.ClientID {
		t.Fatalf("unexpected event: %#v", events[0])
	}

	if _, err := RevokeClientSecret(ctx, deps, RevokeClientSecretInput{
		ActorUserID: "admin", ClientID: client.ClientID, CredentialID: pgstore.ID("old"), Now: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("idempotent revoke failed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("idempotent revoke emitted duplicate event: %d", len(events))
	}

	_, err = RevokeClientSecret(ctx, deps, RevokeClientSecretInput{
		ActorUserID: "admin", ClientID: client.ClientID, CredentialID: "other", Now: now,
	})
	if !errors.Is(err, ErrClientSecretCredentialNotFound) {
		t.Fatalf("error=%v, want ErrClientSecretCredentialNotFound", err)
	}
	credentials, err := repo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	if len(credentials) != 1 || credentials[0].RevokedAt == nil || !credentials[0].RevokedAt.Equal(now) {
		t.Fatalf("missing-credential refusal changed credentials: %#v", credentials)
	}
	if len(events) != 1 {
		t.Fatalf("missing-credential refusal emitted events: %#v", events)
	}
}

//spec:covers REQ-OAUTH2-036: 期限の切れた資格情報の失効を入力の誤りとして拒否し、資格情報を変えない。
func TestRevokeClientSecretRefusesAnExpiredCredential(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	repo := pgstore.NewClientRepository(t)
	client := secretClient(ctx, t, repo, now)
	expired := now.Add(-time.Minute)
	if err := repo.IssueClientSecretCredential(ctx, nil, oauthdomain.ClientSecretCredential{
		ID: pgstore.ID("old"), ClientID: client.ClientID, SecretHash: oauthdomain.HashClientSecret("old"),
		CreatedAt: now.Add(-time.Hour), ExpiresAt: &expired,
	}, 100, time.Time{}); err != nil {
		t.Fatal(err)
	}
	_, err := RevokeClientSecret(ctx, AdminOAuth2ClientDeps{ClientRepo: repo}, RevokeClientSecretInput{
		ActorUserID: "admin", ClientID: client.ClientID, CredentialID: pgstore.ID("old"), Now: now,
	})
	if _, ok := errors.AsType[*clientports.ClientSecretRefusal](err); !ok {
		t.Fatalf("error=%v, want a client secret refusal", err)
	}
	credentials, err := repo.ListClientSecretCredentials(ctx, client.ClientID)
	if err != nil || len(credentials) != 1 || credentials[0].RevokedAt != nil {
		t.Fatalf("credentials=%#v err=%v, want unchanged", credentials, err)
	}
}
