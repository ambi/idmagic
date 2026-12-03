package db_memory

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/oauth2/internal/testing_contract"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			DetailTypes: NewAuthorizationDetailTypeRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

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

//spec:covers REQ-OAUTH2-086: メモリの保存先がカタログの置き換え、テナントの分離、削除の共有契約を満たすこと
func TestMcpToolCatalogRepositoryContract(t *testing.T) {
	testing_contract.RunMcpToolCatalogs(t, NewMcpToolCatalogRepository(), "tenant-a", "tenant-b", "server-a", time.Now().UTC().Truncate(time.Microsecond))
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

func TestTokenExchangeGrantContract(t *testing.T) {
	testing_contract.RunTokenExchangeGrants(t, func(*testing.T) testing_contract.TokenExchangeGrantFixture {
		return testing_contract.TokenExchangeGrantFixture{
			Store:   NewTokenExchangeGrantStore(),
			Context: tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: "tenant-a"}, "", ""),
			Other:   tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: "tenant-b"}, "", ""),
			Now:     time.Now().UTC().Truncate(time.Microsecond),
		}
	})
}
