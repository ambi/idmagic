package db_postgres

import (
	"testing"

	"github.com/ambi/idmagic/backend/authentication/internal/signinrisk/testing_contract"
	"github.com/ambi/idmagic/backend/idmanagement"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		users := idmanagement.NewPostgresModule(db).UserRepo
		tenant := pgfixtures.SeedTenant(t, db)
		other := pgfixtures.SeedTenant(t, db)
		return testing_contract.Fixture{
			Repository: &FamiliarPropertyRepository{Pool: db},
			TenantID:   tenant.ID, OtherTenantID: other.ID,
			UserID:      pgfixtures.SeedUser(t, users, tenant.ID).ID,
			OtherUserID: pgfixtures.SeedUser(t, users, tenant.ID).ID,
			Now:         pgtest.Now(),
		}
	})
}
