package db_postgres_test

import (
	"testing"
	"time"
	"uuid"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	authzcontract "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/testing_contract"
	oauth2postgres "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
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

//spec:covers REQ-OAUTH2-005: 認証、同意、応答の保存が重なっても、先に読んだ値で認可の要求を書き戻さないこと。
func TestAuthorizationRequestChangesLockTheRow(t *testing.T) {
	db := pgtest.Require(t)
	tenants := authorizationTenants(t)
	ctx, now := tenants.In(tenants.Owner), pgtest.Now()
	store := &oauth2postgres.AuthorizationRequestStore{Pool: db}
	req := &oauthdomain.AuthorizationRequest{
		ID: uuid.NewV4().String(), TenantID: tenants.Owner.ID, State: spec.AuthFlowReceived, ClientID: uuid.NewV4().String(),
		RedirectURI: "https://client.example.test/cb", ResponseType: spec.ResponseTypeCode, Scope: "openid",
		CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute),
	}
	if err := store.Create(ctx, req); err != nil {
		t.Fatal(err)
	}
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		return store.Mutate(ctx, req.ID, func(*oauthdomain.AuthorizationRequest) error { during(); return nil })
	})
}
