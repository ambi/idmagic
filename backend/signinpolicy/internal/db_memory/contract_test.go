package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/signinpolicy/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Applications: NewSignInPolicyRepository(), Defaults: NewDefaultSignInPolicyRepository(), Agents: NewAgentSignInPolicyRepository(),
			AgentID: "agent-a", OtherAgentID: "agent-b",
			TenantA: "tenant-a", TenantB: "tenant-b", ApplicationID: "app-a", OtherApplicationID: "app-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}
