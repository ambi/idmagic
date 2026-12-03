package db_memory_test

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
	dbmemory "github.com/ambi/idmagic/backend/sharedsignals/internal/db_memory"
	"github.com/ambi/idmagic/backend/sharedsignals/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Epochs: dbmemory.NewAgentRevocationEpochRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			AgentID: "agent-1", DeletedAgentID: "agent-deleted", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

func TestStreamContract(t *testing.T) {
	testing_contract.RunStreams(t, func(t *testing.T) testing_contract.StreamFixture {
		t.Helper()
		return testing_contract.StreamFixture{
			Streams: dbmemory.NewSsfStreamRepository(), Transmitters: dbmemory.NewSsfTransmitterConfigRepository(),
			Receivers: dbmemory.NewSsfReceiverConfigRepository(), Deliveries: dbmemory.NewSecurityEventDeliveryRepository(),
			Received: dbmemory.NewReceivedSecurityEventRepository(), UserEpochs: dbmemory.NewUserRevocationEpochRepository(),
			TenantA: "tenant-a", TenantB: "tenant-b", UserID: "user-1", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			NewID: func() string {
				id, err := spec.NewUUIDv4()
				if err != nil {
					t.Fatal(err)
				}
				return id
			},
		}
	})
}
