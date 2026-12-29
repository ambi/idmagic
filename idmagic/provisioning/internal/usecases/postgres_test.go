package usecases_test

import (
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/saml"
	"github.com/ambi/idmagic/idmagic/wsfederation"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	"github.com/ambi/idmagic/idmagic/provisioning"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var linkers = application.ProtocolLinkers{
	OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
	PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
}

// stores は、接続の親になるアプリケーションを用意して、Provisioning の保存先を返す。
func stores(t *testing.T) provisioning.Module {
	t.Helper()
	db := rows.Isolated(t)
	apps := application.NewPostgresModule(db, linkers).Repo
	now := pgtest.Now()
	for _, name := range []string{"app-1", "app-2", "app-d", "app-q"} {
		if err := apps.Save(t.Context(), &appdomain.Application{
			TenantID: testTenantID, ID: rows.ID(name), Name: name,
			Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
			LaunchURL: "https://" + name + ".example.com", CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed application %s: %v", name, err)
		}
	}
	return provisioning.NewPostgresModule(db)
}
