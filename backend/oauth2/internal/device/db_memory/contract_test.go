package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/oauth2/internal/device/testing_contract"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

func TestDeviceCodeContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Store: NewDeviceCodeStore(), Owner: &tenancydomain.Tenant{ID: "tenant-contract"}, Other: &tenancydomain.Tenant{ID: "tenant-other"},
			UserID: "user-contract", OtherUserID: "user-other", Now: time.Now().UTC().Truncate(time.Microsecond),
		}
	})
}
