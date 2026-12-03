package db_memory

import (
	"testing"

	"github.com/ambi/idmagic/backend/oauth2/internal/authorization/testing_contract"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

func contractTenants() testing_contract.Tenants {
	return testing_contract.Tenants{Owner: &tenancydomain.Tenant{ID: "tenant-contract"}, Other: &tenancydomain.Tenant{ID: "tenant-other"}}
}

func TestAuthorizationCodeContract(t *testing.T) {
	testing_contract.RunAuthorizationCodes(t, func(*testing.T) testing_contract.CodeFixture {
		return testing_contract.CodeFixture{Store: NewAuthorizationCodeStore(), Tenants: contractTenants(), Now: testing_contract.Now()}
	})
}

func TestPARContract(t *testing.T) {
	testing_contract.RunPAR(t, func(*testing.T) testing_contract.PARFixture {
		return testing_contract.PARFixture{Store: NewPARStore(), Tenants: contractTenants(), Now: testing_contract.Now()}
	})
}

func TestAuthorizationRequestContract(t *testing.T) {
	testing_contract.RunAuthorizationRequests(t, func(*testing.T) testing_contract.RequestFixture {
		return testing_contract.RequestFixture{Store: NewAuthorizationRequestStore(), Tenants: contractTenants(), Now: testing_contract.Now()}
	})
}
