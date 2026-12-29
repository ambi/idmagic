package handlers_http

import (
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func (d Deps) emitAuthenticationFailure(c *echo.Context, username, reason string) {
	if d.Emit != nil {
		d.Emit(&authdomain.AuthenticationFailed{
			At: clock.Now(), TenantID: support.RequestTenantID(c), Username: username, Reason: reason,
			IP: c.RealIP(), CountryCode: d.ClientIPIntelligence(c).CountryCode, UserAgent: c.Request().UserAgent(),
		})
	}
}

// writeLoginThrottled renders the login throttle's 429 through the same SCL RateLimitedError
// shape the endpoint rate limiter uses, reconciling what was previously an
// undeclared ad hoc "too_many_requests" body.
func writeLoginThrottled(c *echo.Context, retryAfterSeconds int) error {
	return support.WriteRateLimited(c, retryAfterSeconds)
}
