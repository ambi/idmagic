package deps_http

import (
	"crypto/rand"
	"net/http"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	signinriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/usecases"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// deviceIDCookie は端末の識別子の cookie 名。realm ごとの接頭辞は TenantCookieName が付ける。
// 信頼済みデバイスと違い、第二要素を肩代わりしない。サインインのリスクの照合だけに使う。
const deviceIDCookie = "idmagic_device"

// deviceIDCookieMaxAge は端末の識別子の cookie の有効期間 (REQ-AUTHENTICATION-046)。
const deviceIDCookieMaxAge = 400 * 24 * time.Hour

// issuedDeviceIDKey は、同じ要求の中で発行した識別子を後の処理 (完了の記録) へ渡す echo の文脈の鍵。
// 発行した cookie は応答にしか載らず、要求からは読めないためである。
const issuedDeviceIDKey = "authentication.signin.issued_device_id"

// deviceID は要求の端末の識別子を返す。同じ要求の中で発行していればそれを返す。
func deviceID(c *echo.Context) string {
	if issued, ok := c.Get(issuedDeviceIDKey).(string); ok && issued != "" {
		return issued
	}
	if cookie, err := c.Request().Cookie(support.TenantCookieName(c, deviceIDCookie)); err == nil {
		return cookie.Value
	}
	return ""
}

// ensureDeviceID は端末の識別子を返し、要求が持たなければ新しく発行して cookie に入れる。
// 新しく発行した識別子はまだ見慣れたものではないので、照合では見慣れない端末になる。
func (d Deps) ensureDeviceID(c *echo.Context) string {
	if id := deviceID(c); id != "" {
		return id
	}
	id := rand.Text()
	c.Set(issuedDeviceIDKey, id)
	c.SetCookie(&http.Cookie{ //nolint:gosec // Secure is selected from the configured issuer scheme.
		Name:     support.TenantCookieName(c, deviceIDCookie),
		Value:    id,
		Path:     support.TenantCookiePath(c),
		Secure:   d.SecureCookies() || support.TenantCookieSecure(c),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(deviceIDCookieMaxAge.Seconds()),
	})
	return id
}

// ClientIPIntelligence は、要求元の IP の国、ASN、位置、匿名性を返す。得られない値はゼロ値にする。
func (d Deps) ClientIPIntelligence(c *echo.Context) authdomain.IPIntelligence {
	return ipintelligenceports.Lookup(c.Request().Context(), d.IPIntelligence, c.RealIP())
}

// riskAttempt は一次認証に成功した要求の事実を集める。
func (d Deps) riskAttempt(c *echo.Context, userID string, accountFailures, ipFailures int) signinriskusecases.Attempt {
	return signinriskusecases.Attempt{
		TenantID: support.RequestTenantID(c), UserID: userID,
		DeviceID: deviceID(c), ClientIP: c.RealIP(), UserAgent: c.Request().UserAgent(),
		IP:                    d.ClientIPIntelligence(c),
		AccountRecentFailures: accountFailures, IPRecentFailures: ipFailures,
	}
}

// CreatePrimarySession は一次認証の成功でセッションを作る。リスクを算出する構成では、端末の
// 識別子を確かめてリスクを算出し、セッションに記録して SignInRiskDetected を発行する
// (REQ-AUTHENTICATION-046)。照合に失敗したらセッションを作らずにエラーを返す。
// 失敗の回数はパスワードの一次認証だけが渡し、ほかの経路は 0 にする。
func (d Deps) CreatePrimarySession(
	c *echo.Context, userID string, amr []string, authTime time.Time, accountFailures, ipFailures int,
) (*authdomain.AuthenticationContext, error) {
	risk := d.SignInRiskDeps()
	if !risk.Enabled() {
		return d.SessionManager.Create(c.Request().Context(), userID, amr, authTime)
	}
	d.ensureDeviceID(c)
	attempt := d.riskAttempt(c, userID, accountFailures, ipFailures)
	assessed, err := risk.Assess(c.Request().Context(), attempt, authTime)
	if err != nil {
		return nil, err
	}
	authn, err := d.SessionManager.CreateAssessed(c.Request().Context(), userID, amr, authTime, assessed)
	if err != nil {
		return nil, err
	}
	risk.Detected(c.Request().Context(), attempt, authn.SessionID, assessed, authTime)
	return authn, nil
}

// RememberCompletedSignIn はサインインの完了の時点で、端末、ネットワーク、国、ASN を見慣れた性質にし、
// 直前の位置を更新する。
func (d Deps) RememberCompletedSignIn(c *echo.Context, userID string, at time.Time) {
	d.SignInRiskDeps().RememberCompletion(c.Request().Context(), d.riskAttempt(c, userID, 0, 0), at)
}
