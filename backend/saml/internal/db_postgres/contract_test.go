package db_postgres

import (
	"testing"

	"github.com/ambi/idmagic/backend/saml/internal/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		return testing_contract.Fixture{
			Replay: &AuthnRequestReplayStore{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			Now: pgfixtures.TestClock(),
		}
	})
}

func TestServiceProviderContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunServiceProviders(t, func(t *testing.T) testing_contract.ServiceProviderFixture {
		t.Helper()
		return testing_contract.ServiceProviderFixture{
			Providers: &SamlServiceProviderRepository{Pool: db}, TenantA: pgfixtures.SeedTenant(t, db).ID,
			TenantB: pgfixtures.SeedTenant(t, db).ID, Now: pgfixtures.TestClock(),
		}
	})
}
