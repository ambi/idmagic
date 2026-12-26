package db_memory_test

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/accesscontrol/internal/db_memory"
	"github.com/ambi/idmagic/idmagic/accesscontrol/internal/testing_contract"
)

func newFixture(_ *testing.T, _ ...string) testing_contract.Fixture {
	store := db_memory.NewStore()
	return testing_contract.Fixture{
		Tuples: db_memory.NewRelationTupleRepository(store),
	}
}

func TestRelationTupleRepositoryContract(t *testing.T) {
	testing_contract.RunRelationTupleRepositoryContract(t, newFixture)
}
