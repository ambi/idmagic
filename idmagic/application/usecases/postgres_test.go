package usecases_test

import (
	"context"
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	"github.com/ambi/idmagic/idmagic/tenancy"
	"github.com/jackc/pgx/v5"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// 以下は、そのテストのデータベースを使う保存先を返す。
func appRepo(t *testing.T) appports.ApplicationRepository {
	t.Helper()
	db := rows.Isolated(t)
	return &clientSeedingApps{
		ApplicationRepository: application.NewPostgresModule(db, application.ProtocolLinkers{
			OIDC:       oauth2.LinkApplicationInTx,
			DeleteOIDC: oauth2.PrepareApplicationDeletionInTx,
			SAML:       unlinked, WsFed: unlinked,
			PrepareWsFedDeletion: func(context.Context, pgx.Tx, string, string) error { return nil },
			QuotaInTx:            tenancy.QuotaRepositoryInTx,
		}).Repo,
		clients: oauth2.NewPostgresModule(db).ClientRepo,
	}
}

// unlinked は、このパッケージのテストが使わない連携方式の結び付けである。
func unlinked(context.Context, pgx.Tx, string, string, string) error { return nil }

// clientSeedingApps は、OIDC のアプリケーションを保存する前に、結び付ける相手のクライアントを置く。
// PostgreSQL の保存先は、連携方式の相手の行がないアプリケーションを保存しない。
type clientSeedingApps struct {
	appports.ApplicationRepository
	clients oauthports.OAuth2ClientRepository
}

// Save は、まだない行を Create で置く。Save だけでは連携方式が結び付かない。
func (r *clientSeedingApps) Save(ctx context.Context, app *appdomain.Application) error {
	existing, err := r.FindByID(ctx, app.TenantID, app.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return r.Create(ctx, app)
	}
	return r.ApplicationRepository.Save(ctx, app)
}

func (r *clientSeedingApps) Create(ctx context.Context, app *appdomain.Application) error {
	if app.Protocol != nil && app.Protocol.Type == appdomain.ApplicationProtocolOIDC {
		client, err := r.clients.FindByID(ctx, app.TenantID, app.Protocol.ClientID)
		if err != nil {
			return err
		}
		if client == nil {
			now := pgtest.Now()
			if err := r.clients.Save(ctx, &oauthdomain.OAuth2Client{
				TenantID: app.TenantID, ClientID: app.Protocol.ClientID, ClientType: spec.ClientConfidential,
				GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
				IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				return err
			}
		}
	}
	return r.ApplicationRepository.Create(ctx, app)
}

func assignmentRepo(t *testing.T) appports.AssignmentRepository {
	t.Helper()
	return testapps.Module(rows.Isolated(t)).AssignmentRepo
}

func signInPolicies(t *testing.T) signinpolicy.Module {
	t.Helper()
	return signinpolicy.NewPostgresModule(rows.Isolated(t))
}
