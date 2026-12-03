package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/oauth2/internal/client/testing_contract"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		return testing_contract.Fixture{
			Repository: NewClientRepository(), TenantID: "tenant-contract", OtherTenantID: "tenant-other",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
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
