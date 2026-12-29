// Package testing_applications は、アプリケーションを親にもつ行を使うテストのために、親の行を用意する。
package testing_applications

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/saml"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/wsfederation"
)

// Module は、本番と同じ連携方式の結び付けを持つ Application の PostgreSQL の組み立てを返す。
func Module(db sharedpg.DB) application.Module {
	return application.NewPostgresModule(db, application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
	})
}

// Seed は、tenantID に指定した ID の weblink アプリケーションを作る。tenantID の行は先に要る。
func Seed(tb testing.TB, db sharedpg.DB, tenantID string, ids ...string) {
	tb.Helper()
	apps := Module(db).Repo
	now := pgtest.Now()
	for _, id := range ids {
		if err := apps.Save(tb.Context(), &appdomain.Application{
			TenantID: tenantID, ID: id, Name: "app " + id,
			Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
			LaunchURL: "https://" + id + ".example.com", CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
		}); err != nil {
			tb.Fatalf("seed application %s: %v", id, err)
		}
	}
}
