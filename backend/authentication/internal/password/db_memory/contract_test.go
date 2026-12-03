package db_memory

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication/internal/password/testing_contract"
	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		users := idmanagement.NewMemoryModule().UserRepo
		user := &userdomain.User{ID: "password-user", PreferredUsername: "password-user", PasswordHash: "hash-before", CreatedAt: now, UpdatedAt: now}
		if err := users.Save(context.Background(), user); err != nil {
			t.Fatal(err)
		}
		history := NewPasswordHistoryRepository()
		return testing_contract.Fixture{
			History: history, Reset: NewPasswordResetTokenStore(users, history), Users: users, User: user, Now: now,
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
