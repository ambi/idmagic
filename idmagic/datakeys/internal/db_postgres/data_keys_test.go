package db_postgres

import (
	"context"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	datakeysports "github.com/ambi/idmagic/idmagic/datakeys/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancypostgres "github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func TestImplementsDataKeyRepositoryPort(t *testing.T) {
	var _ datakeysports.DataKeyRepository = (*DataKeyRepository)(nil)
}

func seedTenant(t *testing.T, db *DataKeyRepository) *tenancydomain.Tenant {
	t.Helper()
	now := pgtest.Now()
	tenant := &tenancydomain.Tenant{
		ID: mustUUID(t), Realm: "datakeys-" + mustUUID(t)[:8], DisplayName: "DataKeys Test",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_tenant.Put(context.Background(), tenancypostgres.NewPostgresModule(db.Pool).TenantRepo, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return tenant
}

func mustUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("generate uuid: %v", err)
	}
	return id
}

//spec:covers REQ-DATAKEYS-009: 存在しないバージョンは別のバージョンへ折り返さず、無効化も行わないこと
//spec:covers REQ-DATAKEYS-005: 指定していないバージョンの鍵素材を破棄しないこと
func TestOutOfRangeVersionsDoNotAliasExistingKeys(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("int32 を超える入力は 64 ビット環境で検査する")
	}
	pool := pgtest.Require(t)
	ctx := context.Background()
	repo, err := NewDataKeyRepository(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	tenant := seedTenant(t, repo)
	now := pgtest.Now()
	if _, err := repo.Bootstrap(ctx, tenant.ID, []byte("wrapped-1"), "master-1", now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Rotate(ctx, tenant.ID, []byte("wrapped-2"), "master-1", now); err != nil {
		t.Fatal(err)
	}
	for _, version64 := range []int64{0, -1, math.MaxInt32, math.MaxInt32 + 1, 1<<32 + 1, -(1 << 32) + 1} {
		t.Run(strconv.FormatInt(version64, 10), func(t *testing.T) {
			version := int(version64)
			if key, err := repo.FindByVersion(ctx, tenant.ID, version); key != nil || !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
				t.Errorf("FindByVersion(%d) = (%v, %v), want nil, ErrDataKeyNotFound", version, key, err)
			}
			if key, err := repo.Disable(ctx, tenant.ID, version, now); key != nil || !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
				t.Errorf("Disable(%d) = (%v, %v), want nil, ErrDataKeyNotFound", version, key, err)
			}
			if key, err := repo.Destroy(ctx, tenant.ID, version, now); key != nil || !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
				t.Errorf("Destroy(%d) = (%v, %v), want nil, ErrDataKeyNotFound", version, key, err)
			}
			key, err := repo.FindByVersion(ctx, tenant.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if key.Status != datakeysdomain.DataKeyStatusRetiring || string(key.WrappedDEK) != "wrapped-1" {
				t.Fatalf("v1 status=%s wrapped_dek=%q, want retiring and original material", key.Status, key.WrappedDEK)
			}
		})
	}
	limitTenant := seedTenant(t, repo)
	if err := New(pool).InsertDataKey(ctx, InsertDataKeyParams{
		ID: mustUUID(t), TenantID: limitTenant.ID, Version: math.MaxInt32,
		WrappedDek: []byte("wrapped-limit"), MasterKeyID: "master-1", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	key, err := repo.FindByVersion(ctx, limitTenant.ID, math.MaxInt32)
	if err != nil || key == nil || key.Version != math.MaxInt32 {
		t.Fatalf("FindByVersion(MaxInt32) = (%v, %v), want the existing key", key, err)
	}
}
