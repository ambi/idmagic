package db_memory

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/internal/testing_contract"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
)

//spec:covers REQ-OAUTH2-072: メモリの保存先が許可の共有契約を満たすこと
func TestCrossAppAccessPolicyRepositoryContract(t *testing.T) {
	testing_contract.RunCrossAppAccess(t, testing_contract.CrossAppAccessFixture{
		Policies: NewCrossAppAccessPolicyRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
		Now: time.Now().UTC().Truncate(time.Microsecond),
	})
}

//spec:covers REQ-OAUTH2-077: メモリの保存先がガードレールの共有契約を満たすこと
func TestAgentGuardrailPolicyRepositoryContract(t *testing.T) {
	testing_contract.RunAgentGuardrail(t, testing_contract.AgentGuardrailFixture{
		Repo: NewAgentGuardrailPolicyRepository(), Context: context.Background(),
		TenantID: "tenant-a", Other: "tenant-b", AgentID: "agent-a",
		Now: time.Now().UTC().Truncate(time.Microsecond),
	})
}

func TestReplayContract(t *testing.T) {
	for name, store := range map[string]func() oauthports.DpopReplayStore{
		"dpop":             func() oauthports.DpopReplayStore { return NewDpopReplayStore() },
		"client_assertion": func() oauthports.DpopReplayStore { return NewClientAssertionReplayStore() },
	} {
		t.Run(name, func(t *testing.T) {
			testing_contract.RunReplay(t, func(*testing.T) testing_contract.ReplayFixture {
				return testing_contract.ReplayFixture{Store: store(), Context: context.Background(), Now: time.Now().UTC().Truncate(time.Microsecond)}
			})
		})
	}
}
