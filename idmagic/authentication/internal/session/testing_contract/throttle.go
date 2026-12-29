package testing_contract

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
)

// ThrottleFixture の Context と Other は別のテナントの文脈を作る。New は閾値ごとに新しい制限を返す。
type ThrottleFixture struct {
	New     func(sessionports.LoginThrottleConfigs) sessionports.LoginAttemptThrottle
	Context func(context.Context) context.Context
	Other   func(context.Context) context.Context
	Now     time.Time
}

// RunThrottle は、ログインの失敗の制限の保存先の約束を検査する。
func RunThrottle(t *testing.T, newFixture func(*testing.T) ThrottleFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, ThrottleFixture)
	}{
		{"ロックと解放", throttleLock},
		{"テナントと種類の分離", throttleScope},
		{"成功による解除", throttleSuccess},
		{"同時の失敗", throttleBurst},
		{"窓の中の失敗の回数", throttleRecentFailures},
		{"照合の前の予約", throttleReserve},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

var throttleConfigs = sessionports.LoginThrottleConfigs{
	Account: sessionports.LoginThrottleConfig{MaxFailures: 3, WindowSeconds: 120, LockoutSeconds: 300},
	IP:      sessionports.LoginThrottleConfig{MaxFailures: 5, WindowSeconds: 120, LockoutSeconds: 300},
}

func recordFailure(ctx context.Context, t *testing.T, throttle sessionports.LoginAttemptThrottle, kind sessionports.LoginThrottleKind, key string, now time.Time) sessionports.LoginThrottleResult {
	t.Helper()
	got, err := throttle.RecordFailure(ctx, kind, key, now)
	if err != nil {
		t.Fatalf("RecordFailure: %v", err)
	}
	return got
}

func tryAcquire(ctx context.Context, t *testing.T, throttle sessionports.LoginAttemptThrottle, kind sessionports.LoginThrottleKind, key string, now time.Time) sessionports.LoginThrottleResult {
	t.Helper()
	got, err := throttle.TryAcquire(ctx, kind, key, now)
	if err != nil {
		t.Fatalf("TryAcquire: %v", err)
	}
	return got
}

// throttleLock は、期間内の失敗が閾値に達するとロックし、ロックの間は残りの秒数を返し、期間とロックの時間が過ぎれば
// 数え直すことを確かめる。パスワードの認証は TryAcquire の結果で試行を拒む。
//
//spec:covers REQ-AUTHENTICATION-007: 期間内の失敗が閾値に達するとロックの秒数を返してロックし、ロックの間は残りの秒数で拒み、ロックの時間と期間が過ぎれば数え直すこと。
func throttleLock(t *testing.T, f ThrottleFixture) {
	t.Helper()
	throttle, ctx, account := f.New(throttleConfigs), f.Context(context.Background()), sessionports.LoginThrottleAccount
	if got := tryAcquire(ctx, t, throttle, account, "alice", f.Now); !got.Allowed || got.Locked {
		t.Fatalf("失敗の前の TryAcquire = %+v", got)
	}
	for i := range 2 {
		if got := recordFailure(ctx, t, throttle, account, "alice", f.Now); !got.Allowed || got.Locked {
			t.Fatalf("%d 回目の失敗 = %+v、閾値の前は許すはず", i+1, got)
		}
	}
	if got := recordFailure(ctx, t, throttle, account, "alice", f.Now); got.Allowed || !got.Locked || got.RetryAfterSeconds != 300 {
		t.Fatalf("閾値の失敗 = %+v、300 秒のロックのはず", got)
	}
	if got := tryAcquire(ctx, t, throttle, account, "alice", f.Now.Add(100*time.Second)); got.Allowed || !got.Locked || got.RetryAfterSeconds != 200 {
		t.Fatalf("ロックの間の TryAcquire = %+v、残り 200 秒のはず", got)
	}
	if got := tryAcquire(ctx, t, throttle, account, "alice", f.Now.Add(301*time.Second)); !got.Allowed || got.Locked {
		t.Fatalf("ロックの後の TryAcquire = %+v", got)
	}
	// 期間の外の失敗は数え直す。
	recordFailure(ctx, t, throttle, account, "carol", f.Now)
	recordFailure(ctx, t, throttle, account, "carol", f.Now)
	if got := recordFailure(ctx, t, throttle, account, "carol", f.Now.Add(121*time.Second)); !got.Allowed || got.Locked {
		t.Fatalf("期間の後の失敗 = %+v、数え直すはず", got)
	}
}

// throttleScope は、失敗をテナントと種類ごとに数えることを確かめる。別のテナントの同じ利用者名や、同じ文字列の IP の
// 失敗でロックしない。
//
//spec:covers REQ-AUTHENTICATION-007: 失敗はテナントと種類ごとに数え、別のテナントの同じ識別子と、ほかの種類の同じ識別子をロックしないこと。
func throttleScope(t *testing.T, f ThrottleFixture) {
	t.Helper()
	throttle, ctx, other := f.New(throttleConfigs), f.Context(context.Background()), f.Other(context.Background())
	for range 3 {
		recordFailure(ctx, t, throttle, sessionports.LoginThrottleAccount, "alice", f.Now)
	}
	if got := tryAcquire(other, t, throttle, sessionports.LoginThrottleAccount, "alice", f.Now); !got.Allowed {
		t.Fatalf("別のテナントの TryAcquire = %+v、許すはず", got)
	}
	if got := tryAcquire(ctx, t, throttle, sessionports.LoginThrottleIP, "alice", f.Now); !got.Allowed {
		t.Fatalf("ほかの種類の TryAcquire = %+v、許すはず", got)
	}
	if got := recordFailure(other, t, throttle, sessionports.LoginThrottleAccount, "alice", f.Now); !got.Allowed || got.Locked {
		t.Fatalf("別のテナントの最初の失敗 = %+v、許すはず", got)
	}
}

// throttleSuccess は、成功が同じ種類の失敗とロックだけを消すことを確かめる。利用者のログインの成功は、IP の制限を
// 解かない。
//
//spec:covers REQ-AUTHENTICATION-007: 成功は同じテナントと種類の失敗とロックを消し、ほかの種類のロックを残すこと。
func throttleSuccess(t *testing.T, f ThrottleFixture) {
	t.Helper()
	configs := sessionports.LoginThrottleConfigs{
		Account: sessionports.LoginThrottleConfig{MaxFailures: 1, WindowSeconds: 60, LockoutSeconds: 120},
		IP:      sessionports.LoginThrottleConfig{MaxFailures: 1, WindowSeconds: 60, LockoutSeconds: 120},
	}
	throttle, ctx := f.New(configs), f.Context(context.Background())
	recordFailure(ctx, t, throttle, sessionports.LoginThrottleAccount, "alice", f.Now)
	recordFailure(ctx, t, throttle, sessionports.LoginThrottleIP, "203.0.113.1", f.Now)
	if err := throttle.RecordSuccess(ctx, sessionports.LoginThrottleAccount, "alice"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if got := tryAcquire(ctx, t, throttle, sessionports.LoginThrottleAccount, "alice", f.Now); !got.Allowed {
		t.Fatalf("成功の後の TryAcquire = %+v、許すはず", got)
	}
	if got := tryAcquire(ctx, t, throttle, sessionports.LoginThrottleIP, "203.0.113.1", f.Now); got.Allowed || !got.Locked {
		t.Fatalf("ほかの種類の TryAcquire = %+v、ロックのままのはず", got)
	}
}

// throttleBurst は、記録のない識別子への同時の失敗をすべて数え、閾値と同じ数の同時の失敗でちょうど一つがロックを張る
// ことを確かめる。
//
//spec:covers REQ-AUTHENTICATION-007: 記録のない識別子への同時の失敗をすべて数え、閾値でちょうど一つがロックを張ること。
func throttleBurst(t *testing.T, f ThrottleFixture) {
	t.Helper()
	const concurrency = 16
	throttle := f.New(sessionports.LoginThrottleConfigs{
		Account: sessionports.LoginThrottleConfig{MaxFailures: concurrency, WindowSeconds: 120, LockoutSeconds: 300},
	})
	ctx := f.Context(context.Background())
	for round := range 10 {
		key := "burst-" + string(rune('a'+round))
		start := make(chan struct{})
		var (
			wg     sync.WaitGroup
			locked atomic.Int32
		)
		for range concurrency {
			wg.Go(func() {
				<-start
				got, err := throttle.RecordFailure(ctx, sessionports.LoginThrottleAccount, key, f.Now)
				if err != nil {
					t.Errorf("RecordFailure: %v", err)
					return
				}
				if got.Locked {
					locked.Add(1)
				}
			})
		}
		close(start)
		wg.Wait()
		if got := locked.Load(); got != 1 {
			t.Fatalf("%d 回目: ロックを張った失敗 = %d、1 のはず", round, got)
		}
	}
}

// throttleRecentFailures は、許可した試行に現在の窓の失敗の回数を添え、窓が過ぎたら 0 に戻すことを確かめる。
// サインインのリスクは、成功した試行の直前の失敗の集中をこの値で判定する。
//
//spec:covers REQ-AUTHENTICATION-046: 失敗の集中の信号は、抑制の窓の中の失敗の回数を読む。
func throttleRecentFailures(t *testing.T, f ThrottleFixture) {
	t.Helper()
	ctx := f.Context(context.Background())
	throttle := f.New(throttleConfigs)
	kind, key := sessionports.LoginThrottleIP, "198.51.100.9"
	if got := tryAcquire(ctx, t, throttle, kind, key, f.Now); !got.Allowed || got.RecentFailures != 0 {
		t.Fatalf("失敗の前の TryAcquire = %+v", got)
	}
	recordFailure(ctx, t, throttle, kind, key, f.Now)
	recordFailure(ctx, t, throttle, kind, key, f.Now.Add(time.Second))
	if got := tryAcquire(ctx, t, throttle, kind, key, f.Now.Add(2*time.Second)); !got.Allowed || got.RecentFailures != 2 {
		t.Fatalf("窓の中の TryAcquire = %+v、失敗 2 回のはず", got)
	}
	if got := tryAcquire(ctx, t, throttle, kind, key, f.Now.Add(121*time.Second)); !got.Allowed || got.RecentFailures != 0 {
		t.Fatalf("窓の後の TryAcquire = %+v、失敗 0 回のはず", got)
	}
}

// throttleReserve は、並行な予約のうち閾値の回数だけを許し、ロックの間は拒み、成功で解けることを確かめる。
// 第二要素の照合は、予約が許した試行だけで行う。
//
//spec:covers REQ-AUTHENTICATION-060: 並行な試行のうち閾値の回数だけを許し、残りを残り秒数とともに拒み、成功が回数とロックを消すこと。
func throttleReserve(t *testing.T, f ThrottleFixture) {
	t.Helper()
	const limit, concurrency = 3, 24
	throttle, ctx, kind := f.New(throttleConfigs), f.Context(context.Background()), sessionports.LoginThrottleSecondFactor
	var (
		wg              sync.WaitGroup
		allowed, locked atomic.Int32
	)
	start := make(chan struct{})
	for range concurrency {
		wg.Go(func() {
			<-start
			got, err := throttle.Reserve(ctx, kind, "user", f.Now)
			if err != nil {
				t.Errorf("Reserve: %v", err)
				return
			}
			if got.Allowed {
				allowed.Add(1)
				if got.Locked {
					locked.Add(1)
				}
			} else if got.RetryAfterSeconds != 300 {
				t.Errorf("拒んだ Reserve = %+v、300 秒のはず", got)
			}
		})
	}
	close(start)
	wg.Wait()
	if allowed.Load() != limit || locked.Load() != 1 {
		t.Fatalf("許した試行 = %d、ロックを張った試行 = %d、%d と 1 のはず", allowed.Load(), locked.Load(), limit)
	}
	if err := throttle.RecordSuccess(ctx, kind, "user"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if got, err := throttle.Reserve(ctx, kind, "user", f.Now); err != nil || !got.Allowed || got.Locked {
		t.Fatalf("成功の後の Reserve = (%+v, %v)、許すはず", got, err)
	}
	for range limit {
		recordFailure(ctx, t, throttle, kind, "later", f.Now)
	}
	if got, err := throttle.Reserve(ctx, kind, "later", f.Now.Add(301*time.Second)); err != nil || !got.Allowed {
		t.Fatalf("ロックの後の Reserve = (%+v, %v)、許すはず", got, err)
	}
}
