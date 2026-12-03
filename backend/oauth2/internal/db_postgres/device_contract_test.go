package db_postgres_test

import (
	"testing"

	oauth2postgres "github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	devicecontract "github.com/ambi/idmagic/backend/oauth2/internal/device/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
)

func TestDeviceCodeContract(t *testing.T) {
	db := pgtest.Require(t)
	owner, other := seedTenant(t, db), seedTenant(t, db)
	user, otherUser := seedUser(t, db, owner.ID), seedUser(t, db, owner.ID)
	devicecontract.Run(t, func(*testing.T) devicecontract.Fixture {
		return devicecontract.Fixture{
			Store: &oauth2postgres.DeviceCodeStore{Pool: db}, Owner: owner, Other: other,
			UserID: user.ID, OtherUserID: otherUser.ID, Now: pgtest.Now(),
		}
	})
}
