package usecases

import (
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	seededTenantID = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a21"
	seededUserID   = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a22"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// seedUser は、トークンが参照するテナントと利用者を置く。
func seedUser(t *testing.T, db sharedpg.DB) {
	t.Helper()
	now := time.Now().UTC()
	if err := tenancy.NewPostgresModule(db).TenantRepo.Save(t.Context(), &tenancydomain.Tenant{
		ID: seededTenantID, Realm: "tenant", DisplayName: "tenant", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := idmanagement.NewPostgresModule(db).UserRepo.Save(t.Context(), &userdomain.User{
		ID: seededUserID, TenantID: seededTenantID, PreferredUsername: "user", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}
