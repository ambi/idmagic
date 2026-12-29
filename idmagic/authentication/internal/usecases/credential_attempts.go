package usecases

import (
	"context"
	"fmt"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// AttemptsThrottledError は、試行の制限により値を照合しなかったことを表す。
type AttemptsThrottledError struct{ RetryAfterSeconds int }

func (e *AttemptsThrottledError) Error() string {
	return fmt.Sprintf("credential attempts are throttled for %d seconds", e.RetryAfterSeconds)
}

// CredentialAttempts は、第二要素のコードと再認証のパスワードの試行を利用者ごとに制限する
// (REQ-AUTHENTICATION-060)。
type CredentialAttempts struct {
	// Throttle が nil なら試行の制限を数えない。
	Throttle        sessionports.LoginAttemptThrottle
	TenantSaltStore auditports.TenantSaltStore
	Metrics         LoginThrottleMetrics
	Emit            func(spec.DomainEvent)
}

// Attempt は、試行を数えてから verify を呼ぶ。verify は値を受け付けたかを返す。制限の間は verify を
// 呼ばずに AttemptsThrottledError を返す。verify のエラーはそのまま返し、受け付けた値だけが回数を消す。
func (a CredentialAttempts) Attempt(
	ctx context.Context, kind sessionports.LoginThrottleKind, userID string, verify func() (accepted bool, err error),
) error {
	if a.Throttle == nil {
		_, err := verify()
		return err
	}
	now := clock.Now()
	reserved, err := a.Throttle.Reserve(ctx, kind, userID, now)
	a.recordMetric(kind, reserved.Allowed, err)
	if err != nil {
		return err
	}
	if !reserved.Allowed {
		return &AttemptsThrottledError{RetryAfterSeconds: reserved.RetryAfterSeconds}
	}
	accepted, verifyErr := verify()
	if accepted {
		if err := a.Throttle.RecordSuccess(ctx, kind, userID); err != nil {
			return err
		}
		return verifyErr
	}
	if reserved.Locked && a.Emit != nil {
		a.Emit(&authdomain.LoginThrottled{
			At: now, TenantID: tenantports.TenantID(ctx), Kind: string(kind),
			KeyHash:           throttleKeyHash(ctx, a.TenantSaltStore, userID),
			RetryAfterSeconds: reserved.RetryAfterSeconds,
		})
	}
	return verifyErr
}

func (a CredentialAttempts) recordMetric(kind sessionports.LoginThrottleKind, allowed bool, err error) {
	if a.Metrics == nil {
		return
	}
	outcome := "allowed"
	switch {
	case err != nil:
		outcome = "store_unavailable"
	case !allowed:
		outcome = "throttled"
	}
	a.Metrics.RecordLoginThrottle(string(kind), outcome)
}
