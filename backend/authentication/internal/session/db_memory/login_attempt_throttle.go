package db_memory

import (
	"context"
	"math"
	"sync"
	"time"

	sessionports "github.com/ambi/idmagic/backend/authentication/session/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

type loginCounter struct {
	failures  int
	expiresAt time.Time
}

type LoginAttemptThrottle struct {
	mu       sync.Mutex
	configs  sessionports.LoginThrottleConfigs
	counters map[string]loginCounter
	locks    map[string]time.Time
}

func NewLoginAttemptThrottle(configs sessionports.LoginThrottleConfigs) *LoginAttemptThrottle {
	return &LoginAttemptThrottle{
		configs: configs, counters: map[string]loginCounter{}, locks: map[string]time.Time{},
	}
}

func (t *LoginAttemptThrottle) TryAcquire(
	ctx context.Context,
	kind sessionports.LoginThrottleKind,
	key string,
	now time.Time,
) (sessionports.LoginThrottleResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	lockKey := throttleKey(ctx, kind, key)
	allowed := sessionports.LoginThrottleResult{Allowed: true}
	if counter, ok := t.counters[lockKey]; ok && now.Before(counter.expiresAt) {
		allowed.RecentFailures = counter.failures
	}
	expiresAt, ok := t.locks[lockKey]
	if !ok {
		return allowed, nil
	}
	remaining := expiresAt.Sub(now)
	if remaining <= 0 {
		delete(t.locks, lockKey)
		return allowed, nil
	}
	return sessionports.LoginThrottleResult{
		Allowed: false, Locked: true,
		RetryAfterSeconds: int(math.Ceil(remaining.Seconds())),
	}, nil
}

func (t *LoginAttemptThrottle) RecordFailure(
	ctx context.Context,
	kind sessionports.LoginThrottleKind,
	key string,
	now time.Time,
) (sessionports.LoginThrottleResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	config := t.config(kind)
	counterKey := throttleKey(ctx, kind, key)
	counter, ok := t.counters[counterKey]
	if !ok || !now.Before(counter.expiresAt) {
		counter = loginCounter{failures: 1, expiresAt: now.Add(time.Duration(config.WindowSeconds) * time.Second)}
	} else {
		counter.failures++
	}
	t.counters[counterKey] = counter
	if counter.failures < config.MaxFailures {
		return sessionports.LoginThrottleResult{Allowed: true}, nil
	}
	delete(t.counters, counterKey)
	t.locks[counterKey] = now.Add(time.Duration(config.LockoutSeconds) * time.Second)
	return sessionports.LoginThrottleResult{
		Allowed: false, Locked: true, RetryAfterSeconds: config.LockoutSeconds,
	}, nil
}

func (t *LoginAttemptThrottle) RecordSuccess(
	ctx context.Context,
	kind sessionports.LoginThrottleKind,
	key string,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	key = throttleKey(ctx, kind, key)
	delete(t.counters, key)
	delete(t.locks, key)
	return nil
}

func (t *LoginAttemptThrottle) config(kind sessionports.LoginThrottleKind) sessionports.LoginThrottleConfig {
	if kind == sessionports.LoginThrottleIP {
		return t.configs.IP
	}
	return t.configs.Account
}

// throttleKey はテナントごとに数える。別のテナントの同じ識別子の失敗でロックしない。
func throttleKey(ctx context.Context, kind sessionports.LoginThrottleKind, key string) string {
	return tenantports.TenantID(ctx) + ":" + string(kind) + ":" + key
}
