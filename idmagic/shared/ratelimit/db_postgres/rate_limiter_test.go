package db_postgres

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func withTenant(ctx context.Context, tenant *tenancydomain.Tenant) context.Context {
	return tenantports.WithTenant(ctx, tenant, "", "")
}

// TestRateLimiter verifies the shared endpoint rate limiter: fixed-window Allow
// blocks at threshold, resets after window expiry, isolates by tenant/policy/key, and GC
// reclaims expired rows.
func TestRateLimiter(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	other := pgfixtures.SeedTenant(t, db)
	limiter := &RateLimiter{Pool: db, Configs: rlports.RateLimitConfigs{
		"token": {MaxRequests: 3, WindowSeconds: 120},
	}}
	ctx := withTenant(context.Background(), tenant)
	otherCtx := withTenant(context.Background(), other)
	now := pgtest.Now()

	for i := range 3 {
		if r, err := limiter.Allow(ctx, "token", "client-1|203.0.113.1", now); err != nil || !r.Allowed {
			t.Fatalf("request %d=%+v err=%v (want allowed)", i+1, r, err)
		}
	}
	r, err := limiter.Allow(ctx, "token", "client-1|203.0.113.1", now)
	if err != nil || r.Allowed || r.RetryAfterSeconds <= 0 {
		t.Fatalf("4th request=%+v err=%v (want blocked with positive retry)", r, err)
	}
	// 設定にないポリシー名は、上限がないものとして通さず、エラーにする。
	if r, err := limiter.Allow(ctx, "unknown", "client-1|203.0.113.1", now); err == nil || r.Allowed {
		t.Fatalf("unknown policy=%+v err=%v (want an error)", r, err)
	}
	// other tenant is independent (isolation).
	if r, err := limiter.Allow(otherCtx, "token", "client-1|203.0.113.1", now); err != nil || !r.Allowed {
		t.Fatalf("cross-tenant request=%+v err=%v (want allowed)", r, err)
	}
	// after window expiry, allowed again (counter reset).
	if r, err := limiter.Allow(ctx, "token", "client-1|203.0.113.1", now.Add(121*time.Second)); err != nil || !r.Allowed {
		t.Fatalf("post-window request=%+v err=%v (want allowed)", r, err)
	}
	// GC removes fully-expired rows.
	if n, err := limiter.DeleteExpiredBatch(ctx, now.Add(3600*time.Second), 100); err != nil || n < 1 {
		t.Fatalf("gc n=%d err=%v (want >=1)", n, err)
	}
}

// A long window keeps counting after the limit, so a full counter must stay over the limit
// rather than wrap to a negative count.
func TestRateLimiterSaturatesInsteadOfWrapping(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	limiter := &RateLimiter{Pool: db}
	ctx := withTenant(context.Background(), tenant)
	now := pgtest.Now()
	config := rlports.RateLimitPolicyConfig{MaxRequests: 1, WindowSeconds: 60}
	if err := New(db).UpsertRateLimitCounter(ctx, UpsertRateLimitCounterParams{
		TenantID: tenant.ID, PolicyID: "saturation", KeyHash: hashRateLimitKey("key"), Count: math.MaxInt32, WindowExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if r, err := limiter.AllowWithin(ctx, "saturation", "key", config, now); err != nil || r.Allowed {
			t.Fatalf("attempt %d=%+v err=%v (want blocked)", i+1, r, err)
		}
	}
}

// TestRateLimiterConcurrentAllow proves the tx + SELECT FOR UPDATE read-modify-write is
// atomic under real concurrency: with MaxRequests=8 and 16 concurrent callers on the same
// key, exactly 8 must be allowed, matching the 16-way concurrency proof for the same
// CAS pattern (login_throttle_counters).
func TestRateLimiterConcurrentAllow(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	limiter := &RateLimiter{Pool: db, Configs: rlports.RateLimitConfigs{
		"token": {MaxRequests: 8, WindowSeconds: 120},
	}}
	ctx := withTenant(context.Background(), tenant)
	now := pgtest.Now()

	const concurrency = 16
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		allowed int
	)
	wg.Add(concurrency)
	for range concurrency {
		go func() {
			defer wg.Done()
			r, err := limiter.Allow(ctx, "token", "shared-key", now)
			if err != nil {
				t.Errorf("Allow: %v", err)
				return
			}
			if r.Allowed {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 8 {
		t.Fatalf("allowed=%d, want exactly 8 (MaxRequests) out of %d concurrent callers", allowed, concurrency)
	}
}

// TestRateLimiterFirstBurstOnNewKeysStaysWithinLimit は、行のないキーへの同時の最初の要求でも
// 上限を超えないことを確かめる。行がなければ FOR UPDATE はロックを取らないので、
// 同時に始まる要求を新しいキーごとに繰り返して競合を起こす。
//
//spec:covers REQ-OAUTH2-040: 行のないキーへの同時の最初の要求でも、許可は上限の数に収まる。
func TestRateLimiterFirstBurstOnNewKeysStaysWithinLimit(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	limiter := &RateLimiter{Pool: db, Configs: rlports.RateLimitConfigs{
		"token": {MaxRequests: 8, WindowSeconds: 120},
	}}
	ctx := withTenant(context.Background(), tenant)
	now := pgtest.Now()

	const concurrency = 16
	for round := range 30 {
		key := fmt.Sprintf("burst-%d", round)
		start := make(chan struct{})
		var (
			wg      sync.WaitGroup
			allowed atomic.Int32
		)
		wg.Add(concurrency)
		for range concurrency {
			go func() {
				defer wg.Done()
				<-start
				r, err := limiter.Allow(ctx, "token", key, now)
				if err != nil {
					t.Errorf("Allow: %v", err)
					return
				}
				if r.Allowed {
					allowed.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		if got := allowed.Load(); got != 8 {
			t.Fatalf("round %d: allowed=%d, want exactly 8", round, got)
		}
	}
}

// TestRateLimiterSurvivesCrashRecovery は、上限に達したカウンタが PostgreSQL のクラッシュ復旧を
// 越えて残り、同じ時間枠の次の要求を拒否し続けることを確かめる。
//
//spec:covers REQ-AUTHENTICATION-008: 上限に達した識別子と IP の組は、クラッシュ復旧の後も同じ時間枠の中で拒否される。
func TestRateLimiterSurvivesCrashRecovery(t *testing.T) {
	db := pgtest.StartCrashable(t)
	tenant := pgfixtures.SeedTenant(t, db.Pool())
	configs := rlports.RateLimitConfigs{"password_reset": {MaxRequests: 2, WindowSeconds: 600}}
	ctx := withTenant(context.Background(), tenant)
	now := pgtest.Now()
	const key = "alice@example.com|203.0.113.1"

	limiter := &RateLimiter{Pool: db.Pool(), Configs: configs}
	for i := range 2 {
		if r, err := limiter.Allow(ctx, "password_reset", key, now); err != nil || !r.Allowed {
			t.Fatalf("request %d=%+v err=%v (want allowed)", i+1, r, err)
		}
	}

	db.CrashAndRecover(t)

	limiter = &RateLimiter{Pool: db.Pool(), Configs: configs}
	r, err := limiter.Allow(ctx, "password_reset", key, now.Add(time.Second))
	if err != nil || r.Allowed {
		t.Fatalf("request after recovery=%+v err=%v (want blocked within the window)", r, err)
	}
}
