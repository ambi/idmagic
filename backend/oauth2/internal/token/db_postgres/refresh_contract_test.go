package db_postgres

import (
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"

	clientpostgres "github.com/ambi/idmagic/backend/oauth2/internal/client/db_postgres"

	"github.com/ambi/idmagic/backend/oauth2/internal/token/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func TestRefreshPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	users := idmanagement.NewPostgresModule(db).UserRepo
	clients := &clientpostgres.OAuth2ClientRepository{Pool: db}
	grantee := func() testing_contract.RefreshGrantee {
		tenant := pgfixtures.SeedTenant(t, db)
		return testing_contract.RefreshGrantee{
			TenantID: tenant.ID,
			ClientID: pgfixtures.SeedClient(t, clients, tenant.ID).ClientID,
			UserID:   pgfixtures.SeedUser(t, users, tenant.ID).ID,
		}
	}
	owner, other := grantee(), grantee()
	testing_contract.RunRefresh(t, func(*testing.T) testing_contract.RefreshFixture {
		return testing_contract.RefreshFixture{Store: &RefreshTokenStore{Pool: db}, Owner: owner, Other: other, Now: pgfixtures.TestClock().Add(1000 * 24 * time.Hour)}
	})
}
