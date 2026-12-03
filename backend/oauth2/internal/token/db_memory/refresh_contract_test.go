package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/oauth2/internal/token/testing_contract"
)

func TestRefreshPersistenceContract(t *testing.T) {
	testing_contract.RunRefresh(t, func(*testing.T) testing_contract.RefreshFixture {
		return testing_contract.RefreshFixture{
			Store: NewRefreshTokenStore(),
			Owner: testing_contract.RefreshGrantee{TenantID: "tenant-contract", ClientID: "client-contract", UserID: "user-contract"},
			Other: testing_contract.RefreshGrantee{TenantID: "tenant-other", ClientID: "client-other", UserID: "user-other"},
			Now:   time.Now().UTC().Truncate(time.Microsecond),
		}
	})
}
