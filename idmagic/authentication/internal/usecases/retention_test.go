package usecases_test

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	authnpg "github.com/ambi/idmagic/idmagic/authentication/internal/db_postgres"
	securitynotificationports "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/ports"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
)

func daysAgo(now time.Time, d int) time.Time {
	return now.Add(-time.Duration(d) * 24 * time.Hour)
}

func TestRetentionSweepDeletesOldBuckets(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	store := &authnpg.AuthEventBucketStore{Pool: pgstore.DB(t)}
	// 91 日前の窓と直近の窓を作る。
	if _, err := store.Record(ctx, "failed_login", tenancydomain.DefaultTenantID, "old-key", daysAgo(now, 91)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record(ctx, "failed_login", tenancydomain.DefaultTenantID, "fresh-key", now); err != nil {
		t.Fatal(err)
	}
	res, err := authusecases.RunRetentionSweep(ctx, authusecases.RetentionStores{Buckets: store}, authusecases.DefaultRetentionPolicy(), now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Buckets != 1 {
		t.Fatalf("deleted buckets=%d, want 1", res.Buckets)
	}
	buckets, err := store.List(ctx, tenancydomain.DefaultTenantID, time.Time{}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) != 1 || buckets[0].KeyHash != "fresh-key" {
		t.Fatalf("remaining buckets=%#v, want only fresh-key", buckets)
	}
}

// TestRetentionSweepDeletesExpiredSessions: housekeeping cleanup を
// retention sweep に統合する。SessionDays (既定 90 日) を LoginSession の
// tombstone/期限切れ行の物理削除 cutoff に転用する。
func TestRetentionSweepDeletesExpiredSessions(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	store := pgstore.NewSessionRepository(t)
	userID := pgstore.ID("user-1")
	pgstore.SeedUsers(t, pgstore.DefaultTenant, userID)

	mustSave := func(id string, expiresAt time.Time) {
		t.Helper()
		if err := store.Create(ctx, &sessiondomain.LoginSession{
			ID: pgstore.ID(id), TenantID: pgstore.DefaultTenant, UserID: userID,
			AMR: []string{"pwd"}, ACR: "urn:idmagic:acr:pwd",
			ExpiresAt: expiresAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// 90 日 cutoff: 89 日前に失効した行は残り、91 日前に失効した行は消える。
	mustSave("expired-89", daysAgo(now, 89))
	mustSave("expired-91", daysAgo(now, 91))
	mustSave("active", now.Add(time.Hour))

	res, err := authusecases.RunRetentionSweep(ctx, authusecases.RetentionStores{Sessions: store}, authusecases.DefaultRetentionPolicy(), now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Sessions != 1 {
		t.Fatalf("deleted sessions=%d, want 1", res.Sessions)
	}
	if owned, err := store.FindOwned(ctx, pgstore.ID("expired-91"), userID); err != nil || owned != nil {
		t.Error("expired-91 should be purged past the 90-day cutoff")
	}
	if owned, err := store.FindOwned(ctx, pgstore.ID("expired-89"), userID); err != nil || owned == nil {
		t.Error("expired-89 should survive within the 90-day cutoff")
	}
	if owned, err := store.FindOwned(ctx, pgstore.ID("active"), userID); err != nil || owned == nil {
		t.Error("active session should survive")
	}
}

// TestRetentionSweepDeletesIdleKnownSignInDevices: 既知のサインイン端末はサインイン履歴と
// 同じ 365 日で掃除する。履歴から消えた端末を「既知」と呼び続けないためである。
func TestRetentionSweepDeletesIdleKnownSignInDevices(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	store := pgstore.NewKnownDeviceRepository(t)
	userID := pgstore.ID("user-1")
	pgstore.SeedUsers(t, pgstore.DefaultTenant, userID)

	observe := func(hash string, seenAt time.Time) {
		t.Helper()
		if _, err := store.Observe(ctx, securitynotificationports.KnownDevice{
			UserID: userID, DeviceHash: hash, SeenAt: seenAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	observe("recent", daysAgo(now, 364))
	observe("idle", daysAgo(now, 366))

	res, err := authusecases.RunRetentionSweep(ctx, authusecases.RetentionStores{KnownDevices: store}, authusecases.DefaultRetentionPolicy(), now)
	if err != nil {
		t.Fatal(err)
	}
	if res.KnownDevices != 1 {
		t.Fatalf("deleted known devices=%d, want 1", res.KnownDevices)
	}
	// 掃除された端末は次のサインインで再び「新しい端末」になり、残った端末はならない。
	swept, err := store.Observe(ctx, securitynotificationports.KnownDevice{UserID: userID, DeviceHash: "idle", SeenAt: now})
	if err != nil || !swept {
		t.Errorf("the swept device = %v, err %v; want it to count as new again", swept, err)
	}
	kept, err := store.Observe(ctx, securitynotificationports.KnownDevice{UserID: userID, DeviceHash: "recent", SeenAt: now})
	if err != nil || kept {
		t.Errorf("the device within the window = %v, err %v; want it to stay known", kept, err)
	}
}

//spec:covers REQ-AUTHENTICATION-046: 見慣れた性質は最後に見た時刻から 90 日で消える。
func TestRetentionSweepDeletesIdleFamiliarSignInProperties(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	store := pgstore.NewSignInRiskRepository(t)
	userID := pgstore.ID("user-1")
	pgstore.SeedUsers(t, pgstore.DefaultTenant, userID)
	remember := func(hash string, seenAt time.Time) {
		t.Helper()
		if err := store.Remember(ctx, pgstore.DefaultTenant, userID, []signinriskports.FamiliarProperty{
			{Kind: signinriskports.PropertyDevice, ValueHash: hash},
		}, seenAt, 50); err != nil {
			t.Fatal(err)
		}
	}
	remember("recent", daysAgo(now, 89))
	remember("idle", daysAgo(now, 91))

	res, err := authusecases.RunRetentionSweep(ctx, authusecases.RetentionStores{FamiliarProperties: store}, authusecases.DefaultRetentionPolicy(), now)
	if err != nil {
		t.Fatal(err)
	}
	if res.FamiliarProperties != 1 {
		t.Fatalf("deleted familiar properties=%d, want 1", res.FamiliarProperties)
	}
	kept, err := store.Familiarity(ctx, pgstore.DefaultTenant, userID, signinriskports.PropertyHashes{Device: "recent"}, time.Time{})
	if err != nil || !kept.DeviceFamiliar {
		t.Errorf("the property within the window = %+v, err %v; want it to stay", kept, err)
	}
	swept, err := store.Familiarity(ctx, pgstore.DefaultTenant, userID, signinriskports.PropertyHashes{Device: "idle"}, time.Time{})
	if err != nil || swept.DeviceFamiliar {
		t.Errorf("the idle property = %+v, err %v; want it swept", swept, err)
	}
}

//spec:covers REQ-AUTHENTICATION-047: リスクのあるサインインは、確認の状態によらずサインインから 90 日で消える。
func TestRetentionSweepDeletesOldRiskySignIns(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	store := pgstore.NewSignInRiskRepository(t)
	userID := pgstore.ID("user-1")
	pgstore.SeedUsers(t, pgstore.DefaultTenant, userID)
	for id, detectedAt := range map[string]time.Time{
		"kept": daysAgo(now, 90), "old": daysAgo(now, 90).Add(-time.Second), "old-reviewed": daysAgo(now, 91),
	} {
		if err := store.Record(ctx, signinriskports.RiskySignIn{
			ID: pgstore.ID(id), TenantID: tenancydomain.DefaultTenantID, UserID: userID, DetectedAt: detectedAt,
			SessionID: pgstore.ID("session-1"), RiskLevel: "high", RiskSignals: []string{}, State: signinriskports.Unreviewed,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// 確認した時刻は保持期間を延ばさない。
	if _, changed, err := store.Review(ctx, signinriskports.Review{
		TenantID: tenancydomain.DefaultTenantID, ID: pgstore.ID("old-reviewed"), State: signinriskports.ConfirmedCompromised,
		ReviewerID: pgstore.ID("admin"), At: now,
	}); err != nil || !changed {
		t.Fatalf("Review = %v, %v", changed, err)
	}

	res, err := authusecases.RunRetentionSweep(ctx, authusecases.RetentionStores{RiskySignIns: store}, authusecases.DefaultRetentionPolicy(), now)
	if err != nil {
		t.Fatal(err)
	}
	if res.RiskySignIns != 2 {
		t.Errorf("deleted risky sign-ins=%d, want 2", res.RiskySignIns)
	}
	remaining, err := store.ListPage(ctx, signinriskports.RiskySignInFilter{TenantID: tenancydomain.DefaultTenantID}, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].ID != pgstore.ID("kept") {
		t.Errorf("remaining = %#v, want only kept", remaining)
	}
}
