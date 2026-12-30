package db_postgres

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/accesscontrol/internal/testing_contract"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

var realmSeq atomic.Uint64

func seedTenant(t *testing.T, db sharedpg.DB) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("new uuid: %v", err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tenant := &tenancydomain.Tenant{
		ID: id, Realm: fmt.Sprintf("authz-tenant-%d", realmSeq.Add(1)), DisplayName: "Authorization Test Tenant",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return id
}

// newFixture は契約が使う記号名ごとに実在するテナントを 1 つ用意する。
// PostgreSQL 側は外部キーを持つので、記号名をそのままテナント id には使えない。
func newFixture(t *testing.T, tenantNames ...string) testing_contract.Fixture {
	t.Helper()
	pool := pgtest.Require(t)
	tenants := make(map[string]string, len(tenantNames))
	for _, name := range tenantNames {
		tenants[name] = seedTenant(t, pool)
	}
	return testing_contract.Fixture{
		Tuples:  &RelationTupleRepository{Pool: pool},
		Tenants: tenants,
	}
}

func TestRelationTupleRepositoryContract(t *testing.T) {
	testing_contract.RunRelationTupleRepositoryContract(t, newFixture)
}
