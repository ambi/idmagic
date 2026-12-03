package db_postgres

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"

	"github.com/ambi/idmagic/backend/idmanagement"

	clientpostgres "github.com/ambi/idmagic/backend/oauth2/internal/client/db_postgres"

	sessiondomain "github.com/ambi/idmagic/backend/authentication/session/domain"
	"github.com/ambi/idmagic/backend/oauth2/internal/logout/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	users := idmanagement.NewPostgresModule(db).UserRepo
	sessions := authentication.NewPostgresModule(db, nil, nil).SessionStore
	clients := &clientpostgres.OAuth2ClientRepository{Pool: db}
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		tenant := pgfixtures.SeedTenant(t, db)
		user := pgfixtures.SeedUser(t, users, tenant.ID)
		now := pgtest.Now()
		seedSession := func() string {
			id := pgfixtures.NewUUID(t)
			if err := sessions.Save(t.Context(), &sessiondomain.LoginSession{ID: id, TenantID: tenant.ID, UserID: user.ID, AuthTime: now.Unix(), AMR: []string{}, ExpiresAt: now.Add(time.Hour), LastSeenAt: now}); err != nil {
				t.Fatalf("seed authentication session: %v", err)
			}
			return id
		}
		return testing_contract.Fixture{
			Sessions: &ClientSessionStore{Pool: db}, Notifications: &NotificationStore{Pool: db},
			TenantID: tenant.ID, OtherTenantID: pgfixtures.SeedTenant(t, db).ID, Sid: seedSession(), OtherSid: seedSession(),
			ClientID: pgfixtures.SeedClient(t, clients, tenant.ID).ClientID, OtherClientID: pgfixtures.SeedClient(t, clients, tenant.ID).ClientID,
			Now: now, NewID: func() string { return pgfixtures.NewUUID(t) },
		}
	})
}
