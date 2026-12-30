package db_postgres_test

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/authentication/internal/federation/db_postgres"
	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	"github.com/ambi/idmagic/idmagic/authentication/internal/federation/testing_contract"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		now := pgfixtures.TestClock()
		connection := &federationdomain.IdentityProviderConnection{
			ID: pgfixtures.NewUUID(t), TenantID: tenantA.ID, DisplayName: "OIDC",
			Protocol: federationdomain.ProtocolOIDC, Status: federationdomain.ConnectionActive,
			Issuer: "https://idp.example", ClientID: "client", AuthorizationEndpoint: "https://idp.example/auth",
			TokenEndpoint: "https://idp.example/token", JWKSURI: "https://idp.example/jwks",
			ClaimMapping: federationdomain.ClaimMapping{Subject: "sub", Username: "email"}, LinkingPolicy: federationdomain.LinkingNone,
			CreatedAt: now, UpdatedAt: now,
		}
		connections := &db_postgres.ConnectionRepository{Pool: db}
		if err := connections.Create(context.Background(), connection); err != nil {
			t.Fatalf("seed connection: %v", err)
		}
		return testing_contract.Fixture{
			Connections: connections,
			Attempts:    &db_postgres.AttemptStore{Pool: db}, Replay: &db_postgres.ReplayStore{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			ProviderID: connection.ID, State: pgfixtures.UniqueID("state"), Now: now,
		}
	})
}

func TestIdentityContract(t *testing.T) {
	db := pgtest.Require(t)
	users := idmanagement.NewPostgresModule(db).UserRepo
	testing_contract.RunIdentities(t, func(t *testing.T) testing_contract.IdentityFixture {
		t.Helper()
		tenant := pgfixtures.SeedTenant(t, db)
		now := pgfixtures.TestClock()
		connection := testConnection(t, tenant.ID, now)
		if err := (&db_postgres.ConnectionRepository{Pool: db}).Create(context.Background(), connection); err != nil {
			t.Fatalf("seed connection: %v", err)
		}
		return testing_contract.IdentityFixture{
			Identities: &db_postgres.IdentityRepository{Pool: db}, TenantA: tenant.ID, TenantB: pgfixtures.SeedTenant(t, db).ID,
			ProviderID: connection.ID, UserID: pgfixtures.SeedUser(t, users, tenant.ID).ID,
			OtherUserID: pgfixtures.SeedUser(t, users, tenant.ID).ID, Now: now,
		}
	})
}
