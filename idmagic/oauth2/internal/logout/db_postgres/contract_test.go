package db_postgres

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	clientpostgres "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/logout/testing_contract"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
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
			if err := sessions.Create(t.Context(), &sessiondomain.LoginSession{ID: id, TenantID: tenant.ID, UserID: user.ID, AuthTime: now.Unix(), AMR: []string{"pwd"}, ACR: "urn:idmagic:acr:pwd", ExpiresAt: now.Add(time.Hour), LastSeenAt: now}); err != nil {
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
