package db_postgres

import (
	"testing"

	"github.com/ambi/idmagic/backend/application/internal/testing_contract"
	"github.com/ambi/idmagic/backend/idmanagement"
	"github.com/ambi/idmagic/backend/oauth2"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		identities := idmanagement.NewPostgresModule(db)
		return testing_contract.Fixture{
			Applications: NewApplicationRepository(db, testProtocolLinkers()), Icons: &ApplicationIconStore{Pool: db},
			Assignments: &ApplicationAssignmentRepository{Pool: db}, Orderings: &ApplicationOrderingRepository{Pool: db},
			Categories: &ApplicationCategoryRepository{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			CategoryA: pgfixtures.NewUUID(t), CategoryB: pgfixtures.NewUUID(t),
			ClientID: pgfixtures.SeedClient(t, oauth2.NewPostgresModule(db).ClientRepo, tenantA.ID).ClientID,
			UserID:   pgfixtures.SeedUser(t, identities.UserRepo, tenantA.ID).ID,
			GroupID:  pgfixtures.SeedGroup(t, identities.GroupRepo, tenantA.ID).ID,
			Now:      pgfixtures.TestClock(), NewID: func() string { return pgfixtures.NewUUID(t) },
		}
	})
}
