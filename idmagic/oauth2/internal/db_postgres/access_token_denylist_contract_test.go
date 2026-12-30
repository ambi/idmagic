package db_postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/oauth2/internal/token/testing_contract"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func TestDenylistPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	now := pgtest.Now()
	tenant := &tenancydomain.Tenant{ID: "55555555-5555-5555-5555-555555555551", Realm: "denylist-contract", DisplayName: "Denylist Contract", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	testing_contract.RunDenylist(t, func(*testing.T) testing_contract.DenylistFixture {
		return testing_contract.DenylistFixture{Denylist: &AccessTokenDenylist{Pool: db}, Context: tenantports.WithTenant(context.Background(), tenant, "", ""), Now: now.Add(1000 * 24 * time.Hour)}
	})
}
