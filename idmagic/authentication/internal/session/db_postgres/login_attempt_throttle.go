package db_postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"time"

	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// LoginAttemptThrottle は login throttle の counter / lock を PostgreSQL の共有行で数える。
// 共有ストア化・fail-closed・SHA-256 識別子・tenant scoping を維持しつつ、機構を
// PostgreSQL に置く (Postgres は既に hard dependency で依存を増やさない)。
// fixed-window の counter と lockout を 1 行 (failures / window_expires_at / locked_until) に統合し、
// RecordFailure は tx + SELECT FOR UPDATE の read-modify-write で 1 往復に原子化する。
// 到達不能時はエラーを返し、呼び出し側で fail-closed に倒れる。
type LoginAttemptThrottle struct {
	Pool    sharedpg.DB
	Configs sessionports.LoginThrottleConfigs
}

func (t *LoginAttemptThrottle) config(kind sessionports.LoginThrottleKind) sessionports.LoginThrottleConfig {
	if kind == sessionports.LoginThrottleIP {
		return t.Configs.IP
	}
	return t.Configs.Account
}

func hashThrottleIdentifier(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (t *LoginAttemptThrottle) TryAcquire(ctx context.Context, kind sessionports.LoginThrottleKind, key string, now time.Time) (sessionports.LoginThrottleResult, error) {
	row, err := New(t.Pool).GetThrottleLock(ctx, GetThrottleLockParams{
		TenantID:       tenantports.TenantID(ctx),
		Kind:           string(kind),
		IdentifierHash: hashThrottleIdentifier(key),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sessionports.LoginThrottleResult{Allowed: true}, nil
	}
	if err != nil {
		return sessionports.LoginThrottleResult{}, err
	}
	allowed := sessionports.LoginThrottleResult{Allowed: true}
	if now.Before(row.WindowExpiresAt) {
		allowed.RecentFailures = int(row.Failures)
	}
	if !row.LockedUntil.Valid {
		return allowed, nil
	}
	remaining := row.LockedUntil.Time.Sub(now)
	if remaining <= 0 {
		return allowed, nil
	}
	return sessionports.LoginThrottleResult{
		Allowed: false, Locked: true,
		RetryAfterSeconds: int(math.Ceil(remaining.Seconds())),
	}, nil
}

func (t *LoginAttemptThrottle) RecordFailure(ctx context.Context, kind sessionports.LoginThrottleKind, key string, now time.Time) (sessionports.LoginThrottleResult, error) {
	return t.count(ctx, kind, key, now, false)
}

func (t *LoginAttemptThrottle) Reserve(ctx context.Context, kind sessionports.LoginThrottleKind, key string, now time.Time) (sessionports.LoginThrottleResult, error) {
	return t.count(ctx, kind, key, now, true)
}

// count は一回の失敗を数える。reserve なら、行を固定したまま既存のロックを確かめ、ロックの間は数えずに拒む。
func (t *LoginAttemptThrottle) count(ctx context.Context, kind sessionports.LoginThrottleKind, key string, now time.Time, reserve bool) (sessionports.LoginThrottleResult, error) {
	config := t.config(kind)
	tenantID := tenantports.TenantID(ctx)
	hash := hashThrottleIdentifier(key)

	tx, err := t.Pool.Begin(ctx)
	if err != nil {
		return sessionports.LoginThrottleResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)

	if err := q.EnsureThrottleCounter(ctx, EnsureThrottleCounterParams{
		TenantID: tenantID, Kind: string(kind), IdentifierHash: hash,
		WindowExpiresAt: now.Add(time.Duration(config.WindowSeconds) * time.Second),
	}); err != nil {
		return sessionports.LoginThrottleResult{}, err
	}
	row, err := q.LockThrottleCounter(ctx, LockThrottleCounterParams{TenantID: tenantID, Kind: string(kind), IdentifierHash: hash})
	if reserve && err == nil && row.LockedUntil.Valid && now.Before(row.LockedUntil.Time) {
		return sessionports.LoginThrottleResult{
			Locked: true, RetryAfterSeconds: int(math.Ceil(row.LockedUntil.Time.Sub(now).Seconds())),
		}, nil
	}
	var (
		failures    int
		windowExp   time.Time
		lockedUntil pgtype.Timestamptz
	)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		failures = 1
		windowExp = now.Add(time.Duration(config.WindowSeconds) * time.Second)
	case err != nil:
		return sessionports.LoginThrottleResult{}, err
	case !now.Before(row.WindowExpiresAt):
		// window 経過: counter をリセットする。既存の lock は保持する。
		failures = 1
		windowExp = now.Add(time.Duration(config.WindowSeconds) * time.Second)
		lockedUntil = row.LockedUntil
	default:
		failures = int(row.Failures) + 1
		windowExp = row.WindowExpiresAt
		lockedUntil = row.LockedUntil
	}

	result := sessionports.LoginThrottleResult{Allowed: true}
	if failures >= config.MaxFailures {
		// しきい値到達: lockout を張り counter をリセットする。
		lockedUntil = pgtype.Timestamptz{Time: now.Add(time.Duration(config.LockoutSeconds) * time.Second), Valid: true}
		failures = 0
		windowExp = now.Add(time.Duration(config.WindowSeconds) * time.Second)
		result = sessionports.LoginThrottleResult{Allowed: reserve, Locked: true, RetryAfterSeconds: config.LockoutSeconds}
	}

	if err := q.UpsertThrottleCounter(ctx, UpsertThrottleCounterParams{
		TenantID:        tenantID,
		Kind:            string(kind),
		IdentifierHash:  hash,
		Failures:        int32(failures),
		WindowExpiresAt: windowExp,
		LockedUntil:     lockedUntil,
	}); err != nil {
		return sessionports.LoginThrottleResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return sessionports.LoginThrottleResult{}, err
	}
	return result, nil
}

func (t *LoginAttemptThrottle) RecordSuccess(ctx context.Context, kind sessionports.LoginThrottleKind, key string) error {
	return New(t.Pool).DeleteThrottleCounter(ctx, DeleteThrottleCounterParams{
		TenantID:       tenantports.TenantID(ctx),
		Kind:           string(kind),
		IdentifierHash: hashThrottleIdentifier(key),
	})
}

func (t *LoginAttemptThrottle) DeleteExpiredBatch(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	deleted, err := New(t.Pool).DeleteExpiredThrottleCountersBatch(ctx, DeleteExpiredThrottleCountersBatchParams{
		Cutoff:     cutoff,
		BatchLimit: int32(limit), //nolint:gosec // G115: small housekeeping batch size
	})
	return int(deleted), err
}
