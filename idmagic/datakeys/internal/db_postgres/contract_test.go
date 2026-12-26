package db_postgres

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/datakeys/internal/testing_contract"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	repo, err := NewDataKeyRepository(context.Background(), db)
	if err != nil {
		t.Fatalf("NewDataKeyRepository: %v", err)
	}
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		return testing_contract.Fixture{
			Repository: repo, TenantID: seedTenant(t, repo).ID, OtherTenantID: seedTenant(t, repo).ID, Now: pgtest.Now(),
		}
	})
}
