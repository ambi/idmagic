package bootstrap

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-TENANCY-051: 保持期限バッチが、期限切れ、失効、削除で終わったセッションの分を含む使用量を、テナントごとに有効なセッション（確認待ちを含む）の件数へ置き換え、ほかのリソースの使用量を変えない。
func TestRetentionSweepRecountsActiveSessionUsage(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	deps.OAuth2.EventSink = &recordingEventSink{}
	tenants := map[string]*tenancydomain.Tenant{}
	for _, id := range []string{rows.ID("tenant-a"), rows.ID("tenant-b")} {
		tenant := &tenancydomain.Tenant{ID: id, Realm: id, Status: tenancydomain.TenantStatusActive, DisplayName: "T", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
		if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, tenant); err != nil {
			t.Fatal(err)
		}
		tenants[id] = tenant
		if err := testing_put.User(ctx, deps.IdManagement.UserRepo, &userdomain.User{ID: rows.ID("user-" + id), TenantID: id, PreferredUsername: "user", PasswordHash: "hash", Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		if err := deps.Tenancy.QuotaRepo.CheckAndIncrement(ctx, id, tenancydomain.ResourceGroups, 2); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	saveSession := func(tenantID string, expiresAt time.Time, pending bool) string {
		t.Helper()
		n++
		id := rows.ID(tenantID + "-session-" + string(rune('0'+n)))
		sess := &sessiondomain.LoginSession{
			ID: id, TenantID: tenantID, UserID: rows.ID("user-" + tenantID), AuthTime: now.Unix(), AMR: []string{"pwd"},
			ACR: "urn:idmagic:acr:pwd", ExpiresAt: expiresAt, AuthenticationPending: pending,
		}
		if err := deps.Authentication.SessionStore.Create(tenantports.WithTenant(ctx, tenants[tenantID], "", ""), sess); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// tenant-a：有効が一件と確認待ちが一件。期限切れ二件と失効済み一件は使用量を占めない。
	// 加算は五件分あり、期限切れの二件と、減算されずに消えた一件の分だけ多い。
	saveSession(rows.ID("tenant-a"), now.Add(time.Minute), false)
	saveSession(rows.ID("tenant-a"), now.Add(time.Hour), true)
	saveSession(rows.ID("tenant-a"), now.Add(-time.Minute), false)
	saveSession(rows.ID("tenant-a"), now, false)
	revoked := saveSession(rows.ID("tenant-a"), now.Add(time.Hour), false)
	tenantCtx := tenantports.WithTenant(ctx, tenants[rows.ID("tenant-a")], "", "")
	if _, err := deps.Authentication.SessionStore.Revoke(tenantCtx, revoked, spec.SessionEndLogout, now); err != nil {
		t.Fatal(err)
	}
	if err := deps.Tenancy.QuotaRepo.CheckAndIncrement(ctx, rows.ID("tenant-a"), tenancydomain.ResourceActiveSessions, 5); err != nil {
		t.Fatal(err)
	}
	// tenant-b：有効が一件あるのに、使用量は 0 まで減りすぎている。
	saveSession(rows.ID("tenant-b"), now.Add(time.Hour), false)

	if err := RunRetentionSweepOnce(ctx, deps, now); err != nil {
		t.Fatal(err)
	}

	for tenantID, want := range map[string]int{rows.ID("tenant-a"): 2, rows.ID("tenant-b"): 1} {
		usage, err := deps.Tenancy.QuotaRepo.GetUsage(ctx, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		if usage.ActiveSessions != want || usage.Groups != 2 {
			t.Fatalf("%s: usage active_sessions=%d groups=%d, want active_sessions=%d groups=2", tenantID, usage.ActiveSessions, usage.Groups, want)
		}
	}
}
