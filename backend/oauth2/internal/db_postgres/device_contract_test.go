package db_postgres_test

import (
	"testing"

	oauth2postgres "github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	devicecontract "github.com/ambi/idmagic/backend/oauth2/internal/device/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
)

//spec:covers REQ-OAUTH2-027: PostgreSQL の保存先が、行の固定で並行した更新を失わず、最新の記録に変更を当て、単回の交換とテナントの束縛を守る。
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
