package handlers_http_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/saml"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/wsfederation"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// 以下は、そのテストのデータベースを使う各モジュールの組み立てを返す。
func applications(t *testing.T) application.Module {
	t.Helper()
	return application.NewPostgresModule(rows.Isolated(t), application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		CreateEntra:          wsfederation.CreateEntraInTx,
		PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
		DeleteOIDC: func(ctx context.Context, tx pgx.Tx, tenantID, clientID string) (int, error) {
			count, err := oauth2.PrepareApplicationDeletionInTx(ctx, tx, tenantID, clientID)
			if err != nil {
				return 0, err
			}
			return count, idmanagement.DeleteClientBindingsInTx(ctx, tx, tenantID, clientID)
		},
		QuotaInTx: tenancy.QuotaRepositoryInTx,
	})
}

func idmModule(t *testing.T) idmanagement.Module {
	t.Helper()
	return idmanagement.NewPostgresModule(rows.Isolated(t))
}

func oauth2Module(t *testing.T) oauth2.Module {
	t.Helper()
	return oauth2.NewPostgresModule(rows.Isolated(t))
}

func samlModule(t *testing.T) saml.Module {
	t.Helper()
	return saml.NewPostgresModule(rows.Isolated(t))
}

func wsfedModule(t *testing.T) wsfederation.Module {
	t.Helper()
	return wsfederation.NewPostgresModule(rows.Isolated(t))
}

func signInPolicies(t *testing.T) signinpolicy.Module {
	t.Helper()
	return signinpolicy.NewPostgresModule(rows.Isolated(t))
}

func tenants(t *testing.T) tenantports.TenantRepository {
	t.Helper()
	return tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
}

func quotaRepository(t *testing.T) tenantports.QuotaRepository {
	t.Helper()
	return tenancy.NewQuotaRepository(rows.Isolated(t))
}
