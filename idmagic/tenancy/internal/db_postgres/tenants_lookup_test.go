package db_postgres

import (
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestFindByIDTreatsANonUUIDAsMissing(t *testing.T) {
	repo := &TenantRepository{Pool: pgtest.Require(t)}
	got, err := repo.FindByID(t.Context(), "acme")
	if got != nil || err != nil {
		t.Fatalf("FindByID(acme) = %+v, %v, want nil, nil", got, err)
	}
}
