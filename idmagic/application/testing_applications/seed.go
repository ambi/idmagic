// Package testing_applications は、アプリケーションを親にもつ行を使うテストのために、親の行を用意する。
package testing_applications

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/jackc/pgx/v5"
)

// Module は、weblink アプリケーションと割り当てを扱う Application の PostgreSQL の組み立てを返す。
// 連携方式の結び付けは何もしないので、連携方式を持つアプリケーションの保存には使えない。
// 本物の結び付けを渡すと、Application と各連携方式のモジュールが循環して依存する。
func Module(db sharedpg.DB) application.Module {
	unused := func(context.Context, pgx.Tx, string, string, string) error { return nil }
	return application.NewPostgresModule(db, application.ProtocolLinkers{
		OIDC: unused, SAML: unused, WsFed: unused,
		PrepareWsFedDeletion: func(context.Context, pgx.Tx, string, string) error { return nil },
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
