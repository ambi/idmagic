package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/application/internal/testing_contract"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		return testing_contract.Fixture{
			Applications: NewApplicationRepository(), Icons: NewApplicationIconStore(),
			Assignments: NewApplicationAssignmentRepository(), Orderings: NewApplicationOrderingRepository(),
			Categories: NewApplicationCategoryRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			CategoryA: "category-a", CategoryB: "category-b", ClientID: "client-a", UserID: "user-a", GroupID: "group-a",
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
