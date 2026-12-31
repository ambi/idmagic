package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	dbpg "github.com/ambi/idmagic/idmagic/tenancy/internal/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// noKeys は、署名鍵を作らずに成功する提供元である。鍵の記録は SigningKeys と結ぶテストが確かめる。
type noKeys struct{}

func (noKeys) ProvisionTenantKeys(context.Context, string, time.Time) error { return nil }

func (noKeys) PrepareTenantKeys(context.Context, string, time.Time) (func(context.Context, pgx.Tx) error, error) {
	return func(context.Context, pgx.Tx) error { return nil }, nil
}

func creatorFor(repo *dbpg.TenantRepository) tenantports.TenantCreator {
	return &dbpg.TenantCreator{Pool: repo.Pool, Keys: noKeys{}}
}

// overtakenCreator は、別のプロセスが同じテナントを先に確定した後の作成を表す。
type overtakenCreator struct{ first tenantports.TenantCreator }

func (c overtakenCreator) CreateTenant(ctx context.Context, tenant *tenancydomain.Tenant) error {
	return errors.Join(c.first.CreateTenant(ctx, tenant), c.first.CreateTenant(ctx, tenant))
}

//spec:covers REQ-TENANCY-003: 同時に起動した別のプロセスが先に default テナントを作っても、起動は失敗せず、そのテナントを使うこと。
func TestEnsureDefaultUsesTheTenantCreatedByAnotherProcess(t *testing.T) {
	repo := &dbpg.TenantRepository{Pool: rows.DB(t)}
	//sql:raw 試験用のデータベースに最初からある default テナントを除く。製品にテナントを消す操作はない。
	if _, err := repo.Pool.Exec(t.Context(), "DELETE FROM tenants WHERE id = $1", tenancydomain.DefaultTenantID); err != nil {
		t.Fatal(err)
	}
	creator := overtakenCreator{first: creatorFor(repo)}
	if err := EnsureDefault(t.Context(), repo, noKeys{}, creator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if tenant, err := repo.FindByID(t.Context(), tenancydomain.DefaultTenantID); err != nil || tenant == nil {
		t.Fatalf("default テナント = %+v err=%v", tenant, err)
	}
}
