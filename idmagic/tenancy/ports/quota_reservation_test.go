package ports_test

import (
	"context"
	"errors"
	"os"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func groupsUsage(t *testing.T, repo tenantports.QuotaRepository, tenantID string) int {
	t.Helper()
	usage, err := repo.GetUsage(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return usage.Groups
}

//spec:covers REQ-TENANCY-050: 確定しなかった予約は加算を戻し、Keep した予約は加算を残す。上限の超過では予約を返さない。
func TestQuotaReservationReleasesUnlessKept(t *testing.T) {
	ctx := context.Background()
	tenantID := rows.ID("acme")
	repo := tenancy.NewQuotaRepository(rows.DB(t))
	limit := 1
	if err := repo.SetQuota(ctx, tenantID, &tenancydomain.TenantQuota{Groups: &limit}); err != nil {
		t.Fatal(err)
	}

	failed, err := tenantports.ReserveQuota(ctx, repo, tenantID, tenancydomain.ResourceGroups, 1)
	if err != nil {
		t.Fatalf("ReserveQuota: %v", err)
	}
	failed.Release(ctx)
	failed.Release(ctx) // 二度目は何も戻さない。
	if got := groupsUsage(t, repo, tenantID); got != 0 {
		t.Fatalf("usage after releasing an unkept reservation = %d, want 0", got)
	}

	created, err := tenantports.ReserveQuota(ctx, repo, tenantID, tenancydomain.ResourceGroups, 1)
	if err != nil {
		t.Fatalf("ReserveQuota after the release: %v", err)
	}
	created.Keep()
	created.Release(ctx)
	if got := groupsUsage(t, repo, tenantID); got != 1 {
		t.Fatalf("usage after a kept reservation = %d, want 1", got)
	}

	over, err := tenantports.ReserveQuota(ctx, repo, tenantID, tenancydomain.ResourceGroups, 1)
	if qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); !ok || over != nil {
		t.Fatalf("ReserveQuota over the limit = (%v, %v), want (nil, QuotaExceededError)", over, qErr)
	}
	over.Release(ctx) // 予約のない Release は何もしない。
	if got := groupsUsage(t, repo, tenantID); got != 1 {
		t.Fatalf("usage after a rejected reservation = %d, want 1", got)
	}
}

// 上限を強制しない構成では、予約は何も加算せず、戻す操作も何もしない。
func TestQuotaReservationWithoutRepositoryDoesNothing(t *testing.T) {
	ctx := context.Background()
	reservation, err := tenantports.ReserveQuota(ctx, nil, "acme", tenancydomain.ResourceGroups, 1)
	if err != nil || reservation == nil {
		t.Fatalf("ReserveQuota without a repository = (%v, %v), want a no-op reservation", reservation, err)
	}
	reservation.Release(ctx)
	reservation.Keep()
}
