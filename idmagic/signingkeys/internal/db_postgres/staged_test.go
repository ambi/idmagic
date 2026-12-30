package db_postgres

import (
	"context"
	"testing"
	"uuid"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	contract "github.com/ambi/idmagic/idmagic/signingkeys/internal/testing_contract"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-SIGNINGKEYS-006: PostgreSQL の提供元の準備、切り替えと並行要求は共有契約を満たすこと。
func TestPreparedKeyContract(t *testing.T) {
	contract.Run(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		db := testing_rows.DB(t)
		now := pgtest.Now()
		tenant := &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
		if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
			t.Fatal(err)
		}
		ctx := tenantports.WithTenant(context.Background(), tenant, "", "")
		store, err := newTestKeyStore(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return contract.Fixture{Store: store, Context: ctx}
	})
}

//spec:covers REQ-SIGNINGKEYS-003: PostgreSQL の提供元のスコープの列挙は共有契約を満たすこと。
func TestKeyScopesContract(t *testing.T) {
	contract.RunKeyScopes(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		db := testing_rows.DB(t)
		ctx := newContractTenant(t, db)
		store, err := newTestKeyStore(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return contract.Fixture{Store: store, Context: ctx}
	})
}

// newContractTenant は、新しいテナントを保存し、その文脈を返す。
func newContractTenant(t *testing.T, db postgres.DB) context.Context {
	t.Helper()
	now := pgtest.Now()
	id := uuid.NewV4().String()
	tenant := &tenancydomain.Tenant{ID: id, Realm: "contract-" + id, DisplayName: "Contract", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	return tenantports.WithTenant(context.Background(), tenant, "", "")
}

//spec:covers REQ-SIGNINGKEYS-010: PostgreSQL の無効化は鍵素材とアーカイブ時刻を保持し、公開から外す。
func TestDisableKeyContract(t *testing.T) {
	contract.RunDisable(t, func(t *testing.T) contract.Fixture {
		t.Helper()
		db := testing_rows.DB(t)
		ctx := newContractTenant(t, db)
		store, err := newTestKeyStore(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return contract.Fixture{Store: store, Context: ctx, OtherTenantID: tenantports.TenantID(newContractTenant(t, db))}
	})
}
