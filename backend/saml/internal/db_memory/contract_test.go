package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/saml/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Replay: NewAuthnRequestReplayStore(), TenantA: "tenant-a", TenantB: "tenant-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

func TestServiceProviderContract(t *testing.T) {
	testing_contract.RunServiceProviders(t, func(*testing.T) testing_contract.ServiceProviderFixture {
		return testing_contract.ServiceProviderFixture{
			Providers: NewSamlServiceProviderRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}
