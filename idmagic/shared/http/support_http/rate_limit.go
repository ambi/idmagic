package support_http

import (
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/labstack/echo/v5"
)

// storeUnavailableRetryAfterSeconds is the Retry-After a fail-closed refusal offers when the
// counter cannot be read. No window state is known in that case, so the value is a fixed short
// backoff rather than a remainder computed from a window nobody could read.
const storeUnavailableRetryAfterSeconds = 30

// CheckRateLimit applies the shared endpoint rate limiter for policyID/key, distinct
// from the per-account/per-IP login throttle. When the limiter is nil (not wired — e.g. some
// tests) it allows the request through, matching LoginAttemptThrottle's optional-by-construction
// convention.
//
// Deliberately returns (blocked bool, err error) rather than a single error: WriteRateLimited
// returns nil on a successful write, so a caller written as `if err := CheckRateLimit(...); err
// != nil { return err }` would silently fall through on a blocked-but-successfully-written
// request instead of stopping — the response would already be committed while the handler kept
// running. Callers must check both, mirroring the existing acquireLoginThrottle callers
// (`if err != nil { return err } else if !result.Allowed { return writeLoginThrottled(...) }`):
//
//	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "token", key); err != nil {
//		return err
//	} else if blocked {
//		return nil
//	}
//
// metrics may be nil (some tests don't wire it); RecordEndpointRateLimit is skipped in that case.
// 担保するルールは docs/design/application/api-guidelines.md の「レートリミットの適用範囲」。
func CheckRateLimit(c *echo.Context, limiter rlports.RateLimiter, metrics Metrics, policyID, key string) (blocked bool, err error) {
	if limiter == nil {
		return false, nil
	}
	result, err := limiter.Allow(c.Request().Context(), policyID, key, clock.Now())
	if err != nil {
		if metrics != nil {
			metrics.RecordEndpointRateLimit(policyID, "store_unavailable")
		}
		// 到達できないカウンターは 429 として閉じる。エラーをそのまま返すと 500 になるが、
		// 保護対象の操作はどれも 500 を宣言していないうえ、正しい答えが「間隔を空けて
		// やり直せ」であるときに「サーバーが壊れている」と伝えてしまう。
		return true, WriteRateLimited(c, storeUnavailableRetryAfterSeconds)
	}
	if !result.Allowed {
		if metrics != nil {
			metrics.RecordEndpointRateLimit(policyID, "rate_limited")
		}
		return true, WriteRateLimited(c, result.RetryAfterSeconds)
	}
	if metrics != nil {
		metrics.RecordEndpointRateLimit(policyID, "allowed")
	}
	return false, nil
}
