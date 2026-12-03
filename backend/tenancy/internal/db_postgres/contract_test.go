package db_postgres

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/backend/shared/spec"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/tenancy/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		now := pgtest.Now()
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		return testing_contract.Fixture{Repository: &TenantRepository{Pool: db}, Tenant: &tenancydomain.Tenant{
			ID: id, Realm: "contract-" + id[:8], DisplayName: "Contract Tenant",
			Status: tenancydomain.TenantStatusActive, EndpointStyle: tenancydomain.TenantEndpointStylePath, CreatedAt: now, UpdatedAt: now,
		}}
	})
}

//spec:covers REQ-TENANCY-049, REQ-TENANCY-051, EX-TENANCY-036-01, EX-TENANCY-036-02, EX-TENANCY-036-03, EX-TENANCY-036-04, EX-TENANCY-037-01, EX-TENANCY-037-02: PostgreSQL の実装が、上書きとデフォルトの実効値、拒否した加算の使用量、未知のリソース、0 で止まる減算、全置換の更新、使用量を下回る上限、User とセッションの使用量の再集計と数えている間の加算を共通の契約どおりに扱う。
func TestQuotaContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunQuota(t, func(t *testing.T) testing_contract.QuotaFixture {
		t.Helper()
		tenant := seedQuotaTenant(context.Background(), t, db)
		return testing_contract.QuotaFixture{Repository: NewQuotaRepository(db), TenantID: tenant.ID}
	})
}

//spec:covers REQ-TENANCY-047: Soft の上限を超える加算、0 の上書き、2 GiB 超、負の量の拒否、並行の計数を PostgreSQL で確かめる。
func TestSoftQuotaContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunSoftQuota(t, func(t *testing.T) testing_contract.QuotaFixture {
		t.Helper()
		tenant := seedQuotaTenant(context.Background(), t, db)
		return testing_contract.QuotaFixture{Repository: NewQuotaRepository(db), TenantID: tenant.ID}
	})
}

func TestSettingsContract(t *testing.T) {
	db := pgtest.Require(t)
	newTenant := func(t *testing.T) string {
		t.Helper()
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		return seedTestTenant(t, db, id).ID
	}
	testing_contract.RunSettings(t, func(t *testing.T) testing_contract.SettingsFixture {
		t.Helper()
		return testing_contract.SettingsFixture{
			Templates: &NotificationTemplateRepository{Pool: db}, Branding: &TenantBrandingRepository{Pool: db}, Assets: &TenantBrandingAssetStore{Pool: db},
			TenantA: newTenant(t), TenantB: newTenant(t), Now: pgtest.Now(),
			NewID: func() string {
				id, err := spec.NewUUIDv4()
				if err != nil {
					t.Fatal(err)
				}
				return id
			},
		}
	})
}
