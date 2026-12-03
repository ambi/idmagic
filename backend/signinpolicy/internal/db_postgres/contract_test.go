package db_postgres

import (
	"testing"

	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	"github.com/ambi/idmagic/backend/signinpolicy/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenant := pgfixtures.SeedTenant(t, db)
		now := pgfixtures.TestClock()
		seedApplication := func() string {
			id := pgfixtures.NewUUID(t)
			//sql:raw ポリシーの外部キーの親を作る。アプリケーションのモジュールはこのモジュールに依存するので、その保存先を使わない。
			if _, err := db.Exec(t.Context(), `INSERT INTO applications (tenant_id, id, name, kind, status, category_ids, created_at, updated_at)
				VALUES ($1, $2, $3, 'weblink', 'active', '{}', $4, $4)`, tenant.ID, id, "app-"+id, now); err != nil {
				t.Fatalf("seed application: %v", err)
			}
			return id
		}
		return testing_contract.Fixture{
			Applications: &SignInPolicyRepository{Pool: db}, Defaults: &DefaultSignInPolicyRepository{Pool: db},
			TenantA: tenant.ID, TenantB: pgfixtures.SeedTenant(t, db).ID,
			ApplicationID: seedApplication(), OtherApplicationID: seedApplication(), Now: now,
		}
	})
}
