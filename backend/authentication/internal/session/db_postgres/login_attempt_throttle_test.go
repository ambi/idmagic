package db_postgres

import (
	"context"
	"testing"
	"time"

	sessionports "github.com/ambi/idmagic/backend/authentication/session/ports"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

// TestLoginAttemptThrottleDeletesExpiredRows は、期間とロックの過ぎた行を掃除が消すことを確かめる。共通の約束は
// testing_contract.RunThrottle が検査する。
func TestLoginAttemptThrottleDeletesExpiredRows(t *testing.T) {
	db := pgtest.Require(t)
	throttle := &LoginAttemptThrottle{Pool: db, Configs: sessionports.LoginThrottleConfigs{
		Account: sessionports.LoginThrottleConfig{WindowSeconds: 120, MaxFailures: 3, LockoutSeconds: 300},
	}}
	ctx := withTenant(context.Background(), pgfixtures.SeedTenant(t, db))
	now := pgtest.Now()
	if _, err := throttle.RecordFailure(ctx, sessionports.LoginThrottleAccount, "alice", now); err != nil {
		t.Fatalf("RecordFailure: %v", err)
	}
	if n, err := throttle.DeleteExpiredBatch(ctx, now.Add(time.Hour), 100); err != nil || n < 1 {
		t.Fatalf("DeleteExpiredBatch = (%d, %v)、1 件以上のはず", n, err)
	}
}
