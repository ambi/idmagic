package db_postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func seedTestTenant(t *testing.T, db sharedpg.DB, id string) *tenancydomain.Tenant {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	tenant := &tenancydomain.Tenant{
		ID: id, Realm: "branding-" + id[len(id)-8:], DisplayName: "Branding Test Tenant",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_tenant.Put(context.Background(), (&TenantRepository{Pool: db}), tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return tenant
}
