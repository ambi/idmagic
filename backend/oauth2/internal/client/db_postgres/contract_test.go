package db_postgres_test

import (
	"testing"

	"github.com/ambi/idmagic/backend/oauth2/internal/client/db_postgres"
	"github.com/ambi/idmagic/backend/oauth2/internal/client/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		return testing_contract.Fixture{
			Repository: &db_postgres.OAuth2ClientRepository{Pool: db},
			TenantID:   pgfixtures.SeedTenant(t, db).ID, OtherTenantID: pgfixtures.SeedTenant(t, db).ID,
			Now: pgtest.Now(), NewID: func() string { return pgfixtures.NewUUID(t) },
		}
	})
}
