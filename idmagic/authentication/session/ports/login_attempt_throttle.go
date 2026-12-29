package ports

import (
	"context"
	"time"
)

type LoginThrottleKind string

const (
	LoginThrottleAccount LoginThrottleKind = "account"
	LoginThrottleIP      LoginThrottleKind = "ip"
	// 次の二つは User の ID を鍵とし、照合の前に Reserve で数える (REQ-AUTHENTICATION-060)。
	LoginThrottleSecondFactor     LoginThrottleKind = "second_factor"
	LoginThrottleReauthentication LoginThrottleKind = "reauthentication"
)

type LoginThrottleResult struct {
	Allowed           bool
	Locked            bool
	RetryAfterSeconds int
	// RecentFailures は TryAcquire が許可したとき、現在の窓の中の失敗の回数を返す。
	// サインインのリスクが失敗の集中の判定に読む。
	RecentFailures int
}

// LoginThrottleConfig は 1 軸 (per-account または per-IP) の fixed-window しきい値。
type LoginThrottleConfig struct {
	MaxFailures    int
	WindowSeconds  int
	LockoutSeconds int
}

// LoginThrottleConfigs は per-account / per-IP の両軸のしきい値を束ねる。Account は、第二要素と再認証の
// 利用者ごとの制限にも使う。
// memory / postgres いずれの adapter も同一の port 型を消費する。
type LoginThrottleConfigs struct {
	Account LoginThrottleConfig
	IP      LoginThrottleConfig
}

type LoginAttemptThrottle interface {
	TryAcquire(ctx context.Context, kind LoginThrottleKind, key string, now time.Time) (LoginThrottleResult, error)
	RecordFailure(ctx context.Context, kind LoginThrottleKind, key string, now time.Time) (LoginThrottleResult, error)
	RecordSuccess(ctx context.Context, kind LoginThrottleKind, key string) error
	// Reserve は、照合の前に一回の試行を失敗として数える。ロックの間は数えずに Allowed=false を返す。
	// 閾値に達した試行は、ロックを張ったうえで Allowed=true と Locked=true を返す。並行な試行のうち
	// 照合へ進むのは、ロックを張るまでの閾値の回数だけである。
	Reserve(ctx context.Context, kind LoginThrottleKind, key string, now time.Time) (LoginThrottleResult, error)
}
