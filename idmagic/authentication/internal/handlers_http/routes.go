// Package http: authentication コンテキストの HTTP アダプタ。
//
// Deps 型定義・route 登録・feature 横断ハンドラ (account context, consents, signin
// activity, auth event buckets, security 集計) を所有する。feature 固有のハンドラは
// password/totp/webauthn/mfa/session/recovery の handlers_http パッケージへ分割されている。
// 共有基盤 support.Deps を受け取り router から登録される。
package handlers_http

import (
	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	ipintelligencehttp "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/handlers_http"
	mfahttp "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/handlers_http"
	passwordhttp "github.com/ambi/idmagic/idmagic/authentication/internal/password/handlers_http"
	recoveryhttp "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/handlers_http"
	securitynotificationhttp "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/handlers_http"
	sessionhttp "github.com/ambi/idmagic/idmagic/authentication/internal/session/handlers_http"
	signinhttp "github.com/ambi/idmagic/idmagic/authentication/internal/signin/handlers_http"
	trusteddevicehttp "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/handlers_http"
	userriskhttp "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/handlers_http"
	webauthnhttp "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/handlers_http"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"

	"github.com/labstack/echo/v5"
)

// Deps は authentication HTTP ハンドラが必要とする依存。型定義自体は leaf package
// httpdeps にあり、この alias で従来通り http.Deps として参照できる。
type Deps = httpdeps.Deps

// RegisterRoutes はテナント解決済みグループに authentication コンテキストの
// エンドポイントを登録する。セッションの失効は OAuth のトークンの失効を伴い、対話のログインは
// 認証を終えたら認可要求を続けるので、sessionTokens と authorizations を必須とし、nil なら
// 起動時に拒否する。
func RegisterRoutes(
	g *echo.Group, d Deps, sessionTokens httpdeps.SessionTokenRevoker, authorizations signinports.PendingAuthorizations,
) {
	if sessionTokens == nil {
		panic("authentication: RegisterRoutes requires a SessionTokenRevoker")
	}
	if authorizations == nil {
		panic("authentication: RegisterRoutes requires PendingAuthorizations")
	}
	d.SessionTokens = sessionTokens
	d.Authorizations = authorizations
	signinhttp.RegisterRoutes(g, signinhttp.Deps{Deps: d})
	g.GET("/api/auth/account", func(c *echo.Context) error { return handleAccountContext(d, c) })
	g.POST("/api/account/v1/step-up/start", func(c *echo.Context) error { return mfahttp.HandleStartStepUp(d, c) })
	g.POST("/api/account/v1/step-up/complete", func(c *echo.Context) error { return mfahttp.HandleCompleteStepUp(d, c) })
	g.POST("/api/account/v1/step-up/webauthn/challenge", func(c *echo.Context) error { return mfahttp.HandleStepUpWebAuthnChallenge(d, c) })
	g.GET("/api/account/v1/security", func(c *echo.Context) error { return handleGetAccountSecurity(d, c) })
	g.GET("/api/account/v1/notification-preferences", func(c *echo.Context) error {
		return securitynotificationhttp.HandleGetNotificationPreferences(d, c)
	})
	g.PUT("/api/account/v1/notification-preferences", func(c *echo.Context) error {
		return securitynotificationhttp.HandleUpdateNotificationPreferences(d, c)
	})
	g.POST("/api/account/v1/mfa/totp/enroll/start", func(c *echo.Context) error { return mfahttp.HandleStartTotpEnrollment(d, c) })
	g.POST("/api/account/v1/mfa/totp/enroll/confirm", func(c *echo.Context) error { return mfahttp.HandleConfirmTotpEnrollment(d, c) })
	g.POST("/api/account/v1/mfa/totp/remove", func(c *echo.Context) error { return mfahttp.HandleRemoveTotpFactor(d, c) })
	g.POST("/api/account/v1/mfa/webauthn/register/start", func(c *echo.Context) error { return webauthnhttp.HandleStartWebAuthnRegistration(d, c) })
	g.POST("/api/account/v1/mfa/webauthn/register/finish", func(c *echo.Context) error { return webauthnhttp.HandleFinishWebAuthnRegistration(d, c) })
	g.POST("/api/account/v1/mfa/webauthn/remove", func(c *echo.Context) error { return webauthnhttp.HandleRemoveWebAuthnCredential(d, c) })
	g.POST("/api/account/v1/mfa/recovery-codes/generate", func(c *echo.Context) error { return recoveryhttp.HandleGenerateRecoveryCodes(d, c) })
	g.POST("/api/account/v1/mfa/recovery-codes/revoke", func(c *echo.Context) error { return recoveryhttp.HandleRevokeRecoveryCodes(d, c) })
	g.GET("/api/account/v1/signin-activity", func(c *echo.Context) error { return handleListSignInActivity(d, c) })
	g.GET("/api/account/v1/sessions", func(c *echo.Context) error { return sessionhttp.HandleListAccountSessions(d, c) })
	g.POST("/api/account/v1/sessions/:id/revoke", func(c *echo.Context) error { return sessionhttp.HandleRevokeAccountSession(d, c) })
	g.POST("/api/account/v1/sessions/revoke-others", func(c *echo.Context) error { return sessionhttp.HandleRevokeOtherAccountSessions(d, c) })
	g.GET("/api/account/v1/trusted-devices", func(c *echo.Context) error { return trusteddevicehttp.HandleListTrustedDevices(d, c) })
	g.POST("/api/account/v1/trusted-devices/:id/revoke", func(c *echo.Context) error { return trusteddevicehttp.HandleRevokeTrustedDevice(d, c) })
	g.POST("/api/account/v1/trusted-devices/revoke-all", func(c *echo.Context) error { return trusteddevicehttp.HandleRevokeAllTrustedDevices(d, c) })
	g.POST("/api/auth/change-password", func(c *echo.Context) error { return passwordhttp.HandleChangePasswordAPI(d, c) })
	g.GET("/api/auth/password-reset-context", func(c *echo.Context) error { return passwordhttp.HandlePasswordResetContext(d, c) })
	g.POST("/api/auth/forgot-password", func(c *echo.Context) error { return passwordhttp.HandleForgotPasswordAPI(d, c) })
	g.POST("/api/auth/reset-password", func(c *echo.Context) error { return passwordhttp.HandleResetPasswordAPI(d, c) })
	g.GET("/api/admin/v1/users/:sub/signin-activity", func(c *echo.Context) error { return handleGetUserSignInActivity(d, c) })
	g.GET("/api/admin/v1/users/:sub/sessions", func(c *echo.Context) error { return sessionhttp.HandleAdminListSessions(d, c) })
	g.POST("/api/admin/v1/users/:sub/sessions/:id/revoke", func(c *echo.Context) error { return sessionhttp.HandleAdminRevokeSession(d, c) })
	g.POST("/api/admin/v1/users/:sub/sessions/revoke-all", func(c *echo.Context) error { return sessionhttp.HandleAdminRevokeAllSessions(d, c) })
	g.GET("/api/admin/v1/users/:sub/risk", func(c *echo.Context) error { return userriskhttp.HandleGetUserRisk(d, c) })
	g.POST("/api/admin/v1/users/:sub/risk/clear", func(c *echo.Context) error { return userriskhttp.HandleClearUserRisk(d, c) })
	g.GET("/api/admin/v1/risky-sign-ins", func(c *echo.Context) error { return sessionhttp.HandleListRiskySignIns(d, c) })
	g.POST("/api/admin/v1/risky-sign-ins/:id/confirm-safe", func(c *echo.Context) error { return sessionhttp.HandleConfirmRiskySignInSafe(d, c) })
	g.POST("/api/admin/v1/risky-sign-ins/:id/confirm-compromised", func(c *echo.Context) error { return sessionhttp.HandleConfirmRiskySignInCompromised(d, c) })
	g.GET("/api/admin/v1/ip-data-sources", func(c *echo.Context) error { return ipintelligencehttp.HandleListIPDataSources(d, c) })
	g.GET("/api/admin/v1/authentication-event-buckets", func(c *echo.Context) error { return handleListAuthEventBuckets(d, c) })
	g.POST("/api/admin/v1/users/:sub/mfa-enrollment-bypass", func(c *echo.Context) error { return mfahttp.HandleIssueMfaEnrollmentBypass(d, c) })
	g.DELETE("/api/admin/v1/users/:sub/mfa-enrollment-bypass", func(c *echo.Context) error { return mfahttp.HandleRevokeMfaEnrollmentBypass(d, c) })
	g.POST("/api/admin/v1/users/:sub/authenticator-reset", func(c *echo.Context) error { return mfahttp.HandleResetUserAuthenticators(d, c) })
}
