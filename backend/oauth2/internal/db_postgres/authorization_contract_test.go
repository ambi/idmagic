package db_postgres_test

import (
	"testing"

	authzcontract "github.com/ambi/idmagic/backend/oauth2/internal/authorization/testing_contract"
	oauth2postgres "github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
)

func authorizationTenants(t *testing.T) authzcontract.Tenants {
	t.Helper()
	db := pgtest.Require(t)
	return authzcontract.Tenants{Owner: seedTenant(t, db), Other: seedTenant(t, db)}
}

func TestAuthorizationCodeContract(t *testing.T) {
	db := pgtest.Require(t)
	tenants := authorizationTenants(t)
	authzcontract.RunAuthorizationCodes(t, func(*testing.T) authzcontract.CodeFixture {
		return authzcontract.CodeFixture{Store: &oauth2postgres.AuthorizationCodeStore{Pool: db}, Tenants: tenants, Now: pgtest.Now()}
	})
}

func TestPARContract(t *testing.T) {
	db := pgtest.Require(t)
	tenants := authorizationTenants(t)
	authzcontract.RunPAR(t, func(*testing.T) authzcontract.PARFixture {
		return authzcontract.PARFixture{Store: &oauth2postgres.PARStore{Pool: db}, Tenants: tenants, Now: pgtest.Now()}
	})
}

func TestAuthorizationRequestContract(t *testing.T) {
	db := pgtest.Require(t)
	tenants := authorizationTenants(t)
	authzcontract.RunAuthorizationRequests(t, func(*testing.T) authzcontract.RequestFixture {
		return authzcontract.RequestFixture{Store: &oauth2postgres.AuthorizationRequestStore{Pool: db}, Tenants: tenants, Now: pgtest.Now()}
	})
}
