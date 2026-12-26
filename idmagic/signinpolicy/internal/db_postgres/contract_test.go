package db_postgres

import (
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	"github.com/ambi/idmagic/idmagic/signinpolicy/internal/testing_contract"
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
		ownerID := pgfixtures.NewUUID(t)
		//sql:raw Agent の外部キーの親を作る。IdManagement の保存先は、このモジュールのテストの対象ではない。
		if _, err := db.Exec(t.Context(), `INSERT INTO users (id, tenant_id, preferred_username, preferred_username_key, password_hash, roles)
			VALUES ($1, $2, 'owner', 'owner', 'hash', '{}')`, ownerID, tenant.ID); err != nil {
			t.Fatalf("seed owner: %v", err)
		}
		seedAgent := func() string {
			id := pgfixtures.NewUUID(t)
			//sql:raw ポリシーの外部キーの親を作る。
			if _, err := db.Exec(t.Context(), `INSERT INTO agents (id, tenant_id, name, name_key, kind, owner_user_id)
				VALUES ($1, $2, $3, $3, 'autonomous', $4)`, id, tenant.ID, "agent-"+id, ownerID); err != nil {
				t.Fatalf("seed agent: %v", err)
			}
			return id
		}
		return testing_contract.Fixture{
			Agents: &AgentSignInPolicyRepository{Pool: db}, AgentID: seedAgent(), OtherAgentID: seedAgent(),
			Applications: &SignInPolicyRepository{Pool: db}, Defaults: &DefaultSignInPolicyRepository{Pool: db},
			TenantA: tenant.ID, TenantB: pgfixtures.SeedTenant(t, db).ID,
			ApplicationID: seedApplication(), OtherApplicationID: seedApplication(), Now: now,
		}
	})
}
