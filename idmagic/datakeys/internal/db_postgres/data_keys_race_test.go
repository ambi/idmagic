package db_postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	sharedpostgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

// beforeWrite は、操作が鍵の状態を読んだ後、書く直前に、別の操作を一度だけ確定させる。
type beforeWrite struct {
	sharedpostgres.DB
	commit func()
}

func (db *beforeWrite) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if commit := db.commit; commit != nil {
		db.commit = nil
		commit()
	}
	return db.DB.Exec(ctx, sql, args...)
}

// 破棄した鍵は暗号文を復号できないので、無効な鍵として扱い直すと、残りの手順の判断を誤らせる。
//
//spec:covers REQ-DATAKEYS-002: 鍵の無効化と破棄が、同時に確定した破棄を取り消さず、破棄の時刻も変えないこと。
func TestDataKeyChangesKeepAConcurrentDestruction(t *testing.T) {
	type change = func(*DataKeyRepository, context.Context, string, int, time.Time) (*datakeysdomain.TenantDataEncryptionKey, error)
	for name, tc := range map[string]struct {
		operation change
		want      error
	}{
		"無効化": {(*DataKeyRepository).Disable, datakeysdomain.ErrDataKeyNotDisableable},
		"破棄":  {(*DataKeyRepository).Destroy, datakeysdomain.ErrDataKeyNotDestroyable},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			db := pgtest.Require(t)
			repo, err := NewDataKeyRepository(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			tenantID, now := seedTenant(t, repo).ID, pgtest.Now()
			if _, err := repo.Bootstrap(ctx, tenantID, []byte("first"), "master", now); err != nil {
				t.Fatal(err)
			}
			if _, _, err := repo.Rotate(ctx, tenantID, []byte("second"), "master", now); err != nil {
				t.Fatal(err)
			}
			destroyedAt := now.Add(time.Hour)
			raced := &DataKeyRepository{Pool: &beforeWrite{DB: db, commit: func() {
				if _, err := repo.Destroy(ctx, tenantID, 1, destroyedAt); err != nil {
					t.Error(err)
				}
			}}}
			if _, err := tc.operation(raced, ctx, tenantID, 1, now.Add(2*time.Hour)); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			key, err := repo.FindByVersion(ctx, tenantID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if key.Status != datakeysdomain.DataKeyStatusDestroyed || key.DisabledAt != nil || key.DestroyedAt == nil || !key.DestroyedAt.Equal(destroyedAt) {
				t.Fatalf("key = %+v, want the first destruction", key)
			}
		})
	}
}
