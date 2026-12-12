package db_postgres

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/backend/idmanagement"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
	"github.com/ambi/idmagic/backend/sourcing/internal/directory/testing_contract"
)

//spec:covers REQ-SOURCING-008 REQ-SOURCING-013
func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	other := pgfixtures.SeedTenant(t, db)
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{Repository: &ConnectorRepository{Pool: db}, TenantID: tenant.ID, OtherTenantID: other.ID}
	})
}

//spec:covers REQ-SOURCING-015, REQ-SOURCING-017, REQ-SOURCING-018, REQ-SOURCING-030, REQ-SOURCING-031: PostgreSQL の保存先が、対応の範囲、実行の打ち切り、バッチの一度だけの記録と件数、完了の条件を守る。
func TestIngestionPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	other := pgfixtures.SeedTenant(t, db)
	connectors := &ConnectorRepository{Pool: db}
	identity := idmanagement.NewPostgresModule(db)
	users := identity.UserRepo
	testing_contract.RunIngestion(t, testing_contract.IngestionFixture{
		Correlations: &CorrelationRepository{Pool: db}, Runs: &IngestionRunRepository{Pool: db},
		GroupCorrelations: &GroupCorrelationRepository{Pool: db},
		TenantID:          tenant.ID, OtherTenantID: other.ID,
		NewConnector: func(t *testing.T, tenantID string) string {
			t.Helper()
			id := uuid.NewV4().String()
			digest := sha256.Sum256([]byte(id))
			connector, err := directorydomain.NewConnector(tenantID, id, "AD", hex.EncodeToString(digest[:]), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if err := connectors.Create(t.Context(), connector); err != nil {
				t.Fatal(err)
			}
			return connector.ID
		},
		NewUser: func(t *testing.T, tenantID string) string {
			t.Helper()
			return pgfixtures.SeedUser(t, users, tenantID).ID
		},
		NewGroup: func(t *testing.T, tenantID string) string {
			t.Helper()
			return pgfixtures.SeedGroup(t, identity.GroupRepo, tenantID).ID
		},
	})
}
