package db_memory

import (
	"testing"
	"time"

	federationdomain "github.com/ambi/idmagic/backend/authentication/internal/federation/domain"
	"github.com/ambi/idmagic/backend/authentication/internal/federation/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		repositories := NewRepositories()
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		connection := &federationdomain.IdentityProviderConnection{
			ID: "provider-1", TenantID: "tenant-a", DisplayName: "OIDC",
			Protocol: federationdomain.ProtocolOIDC, Status: federationdomain.ConnectionActive,
			Issuer: "https://idp.example", ClientID: "client", AuthorizationEndpoint: "https://idp.example/auth",
			TokenEndpoint: "https://idp.example/token", JWKSURI: "https://idp.example/jwks",
			ClaimMapping: federationdomain.ClaimMapping{Subject: "sub", Username: "email"}, LinkingPolicy: federationdomain.LinkingNone,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := repositories.Connections.Save(t.Context(), connection); err != nil {
			t.Fatal(err)
		}
		return testing_contract.Fixture{
			Connections: repositories.Connections,
			Attempts:    repositories.Attempts, Replay: repositories.Replay, TenantA: "tenant-a", TenantB: "tenant-b",
			ProviderID: connection.ID, State: "state-1", Now: now,
		}
	})
}

func TestIdentityContract(t *testing.T) {
	testing_contract.RunIdentities(t, func(*testing.T) testing_contract.IdentityFixture {
		return testing_contract.IdentityFixture{
			Identities: NewRepositories().Identities, TenantA: "tenant-a", TenantB: "tenant-b", ProviderID: "provider-1",
			UserID: "user-1", OtherUserID: "user-2", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}
