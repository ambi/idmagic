package db_postgres

import (
	"testing"
	"uuid"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"

	clientpostgres "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"

	"github.com/ambi/idmagic/idmagic/oauth2/internal/consent/testing_contract"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	module := idmanagement.NewPostgresModule(db)
	clients := &clientpostgres.OAuth2ClientRepository{Pool: db}
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		tenant := pgfixtures.SeedTenant(t, db)
		user := pgfixtures.SeedUser(t, module.UserRepo, tenant.ID)
		now := pgfixtures.TestClock()
		agentID := uuid.NewV4().String()
		if err := testing_put.Agent(t.Context(), module.AgentRepo, &agentdomain.Agent{
			ID: agentID, TenantID: tenant.ID, Name: "bot", Kind: idmdomain.AgentKindAutonomous,
			OwnerUserID: user.ID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed agent: %v", err)
		}
		return testing_contract.Fixture{
			Repository: &ConsentRepository{Pool: db}, TenantID: tenant.ID, OtherTenantID: pgfixtures.SeedTenant(t, db).ID,
			UserID: user.ID, OtherUserID: pgfixtures.SeedUser(t, module.UserRepo, tenant.ID).ID,
			ClientID: pgfixtures.SeedClient(t, clients, tenant.ID).ClientID, OtherClientID: pgfixtures.SeedClient(t, clients, tenant.ID).ClientID,
			AgentID: agentID, Now: now,
		}
	})
}
