package application_test

import (
	"context"
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/jackc/pgx/v5"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// linkedModule は、OIDC のアプリケーションを保存できる、そのテストのデータベースの組み立てを返す。
// clientIDs のクライアントは default テナントに先に置く。
func linkedModule(t *testing.T, clientIDs ...string) application.Module {
	t.Helper()
	db := rows.Isolated(t)
	clients := oauth2.NewPostgresModule(db).ClientRepo
	now := pgtest.Now()
	for _, id := range clientIDs {
		if err := testing_oauth2.PutClient(t.Context(), clients, &oauthdomain.OAuth2Client{
			TenantID: tenancydomain.DefaultTenantID, ClientID: id, ClientType: spec.ClientConfidential,
			GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
			IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	unlinked := func(context.Context, pgx.Tx, string, string, string) error { return nil }
	return application.NewPostgresModule(db, application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: unlinked, WsFed: unlinked,
		PrepareWsFedDeletion: func(context.Context, pgx.Tx, string, string) error { return nil },
	})
}
