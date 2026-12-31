package db_postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// TenantKeyPreparer は、テナントが使う署名鍵を用意し、その記録を呼び出し側のトランザクションで
// 書く操作を返す。鍵の記録は tenants を参照するので、テナントの行の後に書く。
type TenantKeyPreparer interface {
	PrepareTenantKeys(ctx context.Context, tenantID string, now time.Time) (record func(context.Context, pgx.Tx) error, err error)
}

// TenantCreator は、テナントの行と署名鍵の記録を一つのトランザクションで確定する。
type TenantCreator struct {
	Pool sharedpg.DB
	Keys TenantKeyPreparer
}

func (c *TenantCreator) CreateTenant(ctx context.Context, tenant *tenancydomain.Tenant) error {
	if err := tenant.Validate(); err != nil {
		return err
	}
	// 鍵の生成と Vault への要求は時間がかかるので、トランザクションを開く前に済ませる。
	record, err := c.Keys.PrepareTenantKeys(ctx, tenant.ID, tenant.CreatedAt)
	if err != nil {
		return errors.Join(tenantports.ErrTenantKeysUnavailable, err)
	}
	_, err = sharedpg.InTransaction(ctx, c.Pool, func(tx pgx.Tx) (struct{}, error) {
		bound := &TenantRepository{Pool: sharedpg.BindTransaction(tx)}
		if err := bound.Create(ctx, tenant); err != nil {
			return struct{}{}, err
		}
		if err := record(ctx, tx); err != nil {
			return struct{}{}, errors.Join(tenantports.ErrTenantKeysUnavailable, err)
		}
		return struct{}{}, nil
	})
	return err
}
