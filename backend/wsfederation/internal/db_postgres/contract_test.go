package db_postgres

import (
	"context"
	"os"
	"testing"
	"uuid"

	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"

	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	"github.com/ambi/idmagic/backend/wsfederation/internal/testing_contract"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		return testing_contract.Fixture{
			Repository: &WsFedRelyingPartyRepository{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			Now: pgtest.Now(),
		}
	})
}

//spec:covers REQ-WSFEDERATION-001: 観測記録がテナントとドメインごとに一件で、条件付きの更新が古い取得時刻で上書きせず、別テナントから読めないこと。
func TestEntraObservationPersistenceContract(t *testing.T) {
	testing_contract.RunEntraObservations(t, func(t *testing.T) testing_contract.ObservationFixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		return testing_contract.ObservationFixture{
			Repository: &EntraFederationObservationRepository{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			Now: pgtest.Now(),
		}
	})
}

//spec:covers REQ-WSFEDERATION-001: Entra の連携が Microsoft 365 のアプリごとに保存され、Entra のテナントごとに一つに限られ、構成がほかのアプリの連携を変えず、ドメインが残る連携を消さないこと。
func TestEntraPersistenceContract(t *testing.T) {
	testing_contract.RunEntra(t, func(t *testing.T) testing_contract.EntraFixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		return testing_contract.EntraFixture{
			Repository: &WsFedRelyingPartyRepository{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID, Now: pgtest.Now(),
			NewApplication: func(t *testing.T, tenantID string) string {
				t.Helper()
				id := uuid.NewV4().String()
				if _, err := db.Exec(t.Context(), `INSERT INTO applications (id, tenant_id, name, kind, status, protocol_type)
					VALUES ($1, $2, 'Microsoft 365', 'federated', 'active', 'wsfed')`, id, tenantID); err != nil {
					t.Fatal(err)
				}
				return id
			},
			Insert: func(t *testing.T, rp *wsfeddomain.WsFedRelyingParty) error {
				t.Helper()
				tx, err := db.Begin(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = tx.Rollback(context.Background()) }()
				if err := InsertEntraRelyingParty(t.Context(), tx, rp); err != nil {
					return err
				}
				return tx.Commit(t.Context())
			},
		}
	})
}
