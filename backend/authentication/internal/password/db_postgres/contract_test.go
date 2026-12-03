package db_postgres

import (
	"testing"

	"github.com/ambi/idmagic/backend/authentication/internal/password/testing_contract"
	"github.com/ambi/idmagic/backend/idmanagement"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	users := idmanagement.NewPostgresModule(db).UserRepo
	history := &PasswordHistoryRepository{Pool: db}
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		return testing_contract.Fixture{
			History: history, Reset: NewPasswordResetTokenStore(db, idmanagement.UserWriterInTx), Users: users,
			User: pgfixtures.SeedUser(t, users, tenant.ID), Now: pgfixtures.TestClock(),
			NewID: func() string { return pgfixtures.NewUUID(t) },
		}
	})
}
