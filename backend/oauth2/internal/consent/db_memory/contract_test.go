package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/oauth2/internal/consent/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Repository: NewConsentRepository(), TenantID: "tenant-contract", OtherTenantID: "tenant-other",
			UserID: "user-a", OtherUserID: "user-b", ClientID: "client-a", OtherClientID: "client-b", AgentID: "agent-contract",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}
