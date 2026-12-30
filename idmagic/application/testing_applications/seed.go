// Package testing_applications は、アプリケーションを親にもつ行を使うテストのために、親の行を用意する。
package testing_applications

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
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

// Seed は、tenantID に指定した ID の weblink アプリケーションを、まだなければ作る。tenantID の行は先に要る。
func Seed(tb testing.TB, db sharedpg.DB, tenantID string, ids ...string) {
	tb.Helper()
	apps := Module(db).Repo
	now := pgtest.Now()
	for _, id := range ids {
		stored, err := apps.FindByID(tb.Context(), tenantID, id)
		if err != nil {
			tb.Fatalf("find application %s: %v", id, err)
		}
		if stored != nil {
			continue
		}
		if err := apps.Create(tb.Context(), &appdomain.Application{
			TenantID: tenantID, ID: id, Name: "app " + id,
			Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
			LaunchURL: "https://" + id + ".example.com", CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
		}); err != nil {
			tb.Fatalf("seed application %s: %v", id, err)
		}
	}
}

// SetStatus は、保存済みのアプリケーションの状態を変える。
func SetStatus(tb testing.TB, repo appports.ApplicationRepository, tenantID, id string, status appdomain.ApplicationStatus) {
	tb.Helper()
	if _, err := repo.Update(tb.Context(), tenantID, id, func(app *appdomain.Application) (*appdomain.Application, error) {
		app.Status = status
		return app, nil
	}); err != nil {
		tb.Fatalf("set status of application %s: %v", id, err)
	}
}

// SeedUnlinked は、連携方式の相手と結び付いていないアプリケーションの行だけを置く。
// 製品の Create は結び付けまで確定するので、結び付けを別に行うテストだけがこれを使う。
func SeedUnlinked(tb testing.TB, db sharedpg.DB, app *appdomain.Application) {
	tb.Helper()
	if _, err := db.Exec(tb.Context(), `INSERT INTO applications (tenant_id, id, name, kind, status, protocol_type, launch_url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		app.TenantID, app.ID, app.Name, string(app.Kind), string(app.Status), string(app.Protocol.Type), app.LaunchURL, app.CreatedAt, app.UpdatedAt,
	); err != nil {
		tb.Fatalf("seed application %s: %v", app.ID, err)
	}
}
