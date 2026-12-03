package db_postgres

import (
	"testing"
	"uuid"

	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/backend/sharedsignals/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := seedTenant(t, db)
		tenantB := seedTenant(t, db)
		agent := seedAgent(t, db, tenantA.ID)
		return testing_contract.Fixture{
			Epochs: &AgentRevocationEpochRepository{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			AgentID: agent.ID, DeletedAgentID: uuid.NewV4().String(), Now: testClock(),
		}
	})
}

func TestStreamContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunStreams(t, func(t *testing.T) testing_contract.StreamFixture {
		t.Helper()
		tenantA := seedTenant(t, db)
		agent := seedAgent(t, db, tenantA.ID)
		return testing_contract.StreamFixture{
			Streams: &SsfStreamRepository{Pool: db}, Transmitters: &SsfTransmitterConfigRepository{Pool: db},
			Receivers: &SsfReceiverConfigRepository{Pool: db}, Deliveries: &SecurityEventDeliveryRepository{Pool: db},
			Received: &ReceivedSecurityEventRepository{Pool: db}, UserEpochs: &UserRevocationEpochRepository{Pool: db},
			TenantA: tenantA.ID, TenantB: seedTenant(t, db).ID, UserID: agent.OwnerUserID, Now: testClock(),
			NewID: func() string { return newUUID(t) },
		}
	})
}
