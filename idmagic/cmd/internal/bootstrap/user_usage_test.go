package bootstrap

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-TENANCY-049: 保持期限バッチが、保存に失敗した作成で増えたままの使用量と減りすぎた使用量を、テナントごとに使用量を占める User の件数へ戻し、ほかのリソースの使用量を変えない。
func TestRetentionSweepRecountsUserUsage(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	deps.OAuth2.EventSink = &recordingEventSink{}
	saveUser := func(tenantID, id string, lifecycle userdomain.UserLifecycle) {
		t.Helper()
		if err := testing_put.User(ctx, deps.IdManagement.UserRepo, &userdomain.User{
			ID: rows.ID(id), TenantID: tenantID, PreferredUsername: id, PasswordHash: "hash", Lifecycle: lifecycle, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{rows.ID("tenant-a"), rows.ID("tenant-b")} {
		if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, &tenancydomain.Tenant{ID: id, Realm: id, Status: tenancydomain.TenantStatusActive, DisplayName: "T", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
		if err := deps.Tenancy.QuotaRepo.CheckAndIncrement(ctx, id, tenancydomain.ResourceGroups, 2); err != nil {
			t.Fatal(err)
		}
	}
	// tenant-a: 二人が使用量を占め、完全削除を終えた Tombstone は占めない。User の保存に失敗した作成の分だけ使用量が多い。
	withinGrace := now.Add(-time.Hour)
	saveUser(rows.ID("tenant-a"), "alice", userdomain.UserLifecycle{Status: idmdomain.UserStatusActive})
	saveUser(rows.ID("tenant-a"), "bob", userdomain.UserLifecycle{Status: idmdomain.UserStatusPendingDeletion, StatusChangedAt: &withinGrace})
	saveUser(rows.ID("tenant-a"), "carol", userdomain.UserLifecycle{Status: idmdomain.UserStatusDeleted})
	if err := deps.Tenancy.QuotaRepo.CheckAndIncrement(ctx, rows.ID("tenant-a"), tenancydomain.ResourceUsers, 3); err != nil {
		t.Fatal(err)
	}
	// tenant-b: 完全削除の再実行が減算を繰り返し、使用量が一人分少ない。
	saveUser(rows.ID("tenant-b"), "dave", userdomain.UserLifecycle{Status: idmdomain.UserStatusActive})

	if err := RunRetentionSweepOnce(ctx, deps, now); err != nil {
		t.Fatal(err)
	}
	for tenantID, wantUsers := range map[string]int{rows.ID("tenant-a"): 2, rows.ID("tenant-b"): 1} {
		usage, err := deps.Tenancy.QuotaRepo.GetUsage(ctx, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		if usage.Users != wantUsers || usage.Groups != 2 {
			t.Fatalf("%s: usage users=%d groups=%d, want users=%d groups=2", tenantID, usage.Users, usage.Groups, wantUsers)
		}
	}
}

type holdingCountFailure struct {
	userports.UserRepository
}

func (r holdingCountFailure) CountHoldingQuota(ctx context.Context, tenantID string) (int64, error) {
	if tenantID == rows.ID("tenant-a") {
		return 0, errors.New("users unavailable")
	}
	return r.UserRepository.CountHoldingQuota(ctx, tenantID)
}

//spec:covers REQ-TENANCY-049: 件数の測定に失敗したテナントの使用量を保ち、残りのテナントを再集計してからバッチの失敗を返す。
func TestRetentionSweepKeepsUserUsageWhenTheCountFails(t *testing.T) {
	ctx := context.Background()
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	deps.OAuth2.EventSink = &recordingEventSink{}
	for _, id := range []string{rows.ID("tenant-a"), rows.ID("tenant-b")} {
		if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, &tenancydomain.Tenant{ID: id, Realm: id, Status: tenancydomain.TenantStatusActive, DisplayName: "T", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
		if err := deps.Tenancy.QuotaRepo.CheckAndIncrement(ctx, id, tenancydomain.ResourceUsers, 4); err != nil {
			t.Fatal(err)
		}
	}
	deps.IdManagement.UserRepo = holdingCountFailure{deps.IdManagement.UserRepo}

	if err := RunRetentionSweepOnce(ctx, deps, time.Now()); err == nil {
		t.Fatal("count failure was ignored")
	}
	for tenantID, wantUsers := range map[string]int{rows.ID("tenant-a"): 4, rows.ID("tenant-b"): 0} {
		usage, err := deps.Tenancy.QuotaRepo.GetUsage(ctx, tenantID)
		if err != nil || usage.Users != wantUsers {
			t.Fatalf("%s: usage=%+v err=%v, want users=%d", tenantID, usage, err, wantUsers)
		}
	}
}
