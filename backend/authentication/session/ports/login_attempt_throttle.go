package ports

import (
	"context"
	"time"
)

type LoginThrottleKind string

const (
	LoginThrottleAccount LoginThrottleKind = "account"
	LoginThrottleIP      LoginThrottleKind = "ip"
)

type LoginThrottleResult struct {
	Allowed           bool
	Locked            bool
	RetryAfterSeconds int
	// RecentFailures は TryAcquire が許可したとき、現在の窓の中の失敗の回数を返す。
	// サインインのリスクが失敗の集中の判定に読む (wi-150)。
	RecentFailures int
}

// LoginThrottleConfig は 1 軸 (per-account または per-IP) の fixed-window しきい値。
type LoginThrottleConfig struct {
	MaxFailures    int
	WindowSeconds  int
	LockoutSeconds int
}

// LoginThrottleConfigs は per-account / per-IP の両軸のしきい値を束ねる。
// memory / postgres いずれの adapter も同一の port 型を消費する。
type LoginThrottleConfigs struct {
	Account LoginThrottleConfig
	IP      LoginThrottleConfig
}

type LoginAttemptThrottle interface {
	TryAcquire(ctx context.Context, kind LoginThrottleKind, key string, now time.Time) (LoginThrottleResult, error)
	RecordFailure(ctx context.Context, kind LoginThrottleKind, key string, now time.Time) (LoginThrottleResult, error)
	RecordSuccess(ctx context.Context, kind LoginThrottleKind, key string) error
}
