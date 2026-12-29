package handlers_http

import (
	"errors"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

type mfaEnrollmentConfirmRequest struct {
	Secret   string `json:"secret"`
	Code     string `json:"code"`
	ReturnTo string `json:"return_to,omitempty"`
}

// enrollmentNow は MFA の登録期限を決め、確定の時点で期限と TOTP のコードを照らす時刻を返す。
func (d Deps) enrollmentNow() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return clock.Now()
}

func (d Deps) pendingAuthPath(c *echo.Context, authn *authdomain.AuthenticationContext) string {
	if authn != nil && authn.PendingPurpose == authdomain.LoginPendingEnrollment {
		return support.TenantRoute(c, "/mfa-enrollment")
	}
	if authn != nil && authn.PendingPurpose == authdomain.LoginPendingPasswordChange {
		return support.TenantRoute(c, changePasswordPath)
	}
	return support.TenantRoute(c, "/totp")
}

func (d Deps) beginMfaEnrollment(c *echo.Context, authn *authdomain.AuthenticationContext, policy *policydomain.MfaEnrollmentPolicy) (bool, error) {
	if policy == nil || policy.EnforcementStartAt == nil || policy.GracePeriodSeconds == nil || d.MfaEnrollmentBypassRepo == nil {
		return false, nil
	}
	now := d.enrollmentNow()
	bypass, err := d.MfaEnrollmentBypassRepo.FindActive(c.Request().Context(), support.RequestTenantID(c), authn.UserID, now)
	if err != nil {
		return false, err
	}
	if bypass == nil {
		expired, expireErr := d.MfaEnrollmentBypassRepo.ExpireOpen(c.Request().Context(), support.RequestTenantID(c), authn.UserID, now)
		if expireErr != nil {
			return false, expireErr
		}
		if expired != nil && d.Emit != nil {
			d.Emit(&authdomain.MfaEnrollmentBypassExpired{At: now, TenantID: tenantports.TenantID(c.Request().Context()), UserID: authn.UserID, BypassID: expired.ID})
		}
	}
	decision, deadline := mfadomain.EvaluateMfaEnrollment(now, policy.EnforcementStartAt, time.Duration(*policy.GracePeriodSeconds)*time.Second, policy.AllowAdminBypass, bypass)
	if decision != mfadomain.MfaEnrollmentRequired || deadline == nil {
		return false, nil
	}
	consumed, err := d.MfaEnrollmentBypassRepo.ConsumeActive(c.Request().Context(), support.RequestTenantID(c), authn.UserID, now)
	if err != nil {
		return false, err
	}
	if consumed == nil {
		return false, nil
	}
	pending, err := d.SessionManager.RequireEnrollment(c.Request().Context(), authn.SessionID, *deadline, consumed.ID)
	if err != nil {
		return false, err
	}
	if pending == nil {
		return false, nil
	}
	*authn = *pending
	d.setSessionCookie(c, pending.SessionID)
	if d.Emit != nil {
		d.Emit(&authdomain.MfaEnrollmentBypassConsumed{At: now, TenantID: tenantports.TenantID(c.Request().Context()), UserID: authn.UserID, BypassID: consumed.ID, SessionID: pending.SessionID})
		d.Emit(&authdomain.MfaEnrollmentRequiredEvent{At: now, TenantID: tenantports.TenantID(c.Request().Context()), UserID: authn.UserID, BypassID: consumed.ID, SessionID: pending.SessionID, Deadline: *deadline})
	}
	return true, nil
}

func (d Deps) requireEnrollmentSession(c *echo.Context) (*authdomain.AuthenticationContext, error) {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return nil, err
	}
	if authn == nil || !authn.AuthenticationPending || authn.PendingPurpose != authdomain.LoginPendingEnrollment || authn.EnrollmentDeadline == nil {
		return nil, mfausecases.ErrMfaEnrollmentNotAllowed
	}
	if d.enrollmentNow().After(*authn.EnrollmentDeadline) {
		return nil, mfausecases.ErrMfaEnrollmentExpired
	}
	return authn, nil
}

func (d Deps) handleStartMfaEnrollmentAPI(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.StartBrowserMfaEnrollment{}
	authn, err := d.requireEnrollmentSession(c)
	if body, ok := enrollmentRefused(err); ok {
		return r.Status403(c, body)
	}
	if err != nil {
		return err
	}
	start, err := mfausecases.StartTOTPEnrollment(c.Request().Context(), mfausecases.AccountMfaDeps{
		UserRepo: d.UserRepo, MfaFactorRepo: d.MfaFactorRepo, Emit: d.Emit, Issuer: d.Issuer,
	}, authn.UserID)
	if body, ok := enrollmentRefused(err); ok {
		return r.Status403(c, body)
	}
	if body, ok := alreadyEnrolled(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"secret": start.Secret, "otpauth_uri": start.OTPAuthURI, "account_name": start.AccountName, "issuer": start.Issuer}))
}

func (d Deps) handleConfirmMfaEnrollmentAPI(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.ConfirmBrowserMfaEnrollment{}
	authn, err := d.requireEnrollmentSession(c)
	if body, ok := enrollmentRefused(err); ok {
		return r.Status403(c, body)
	}
	if err != nil {
		return err
	}
	var input mfaEnrollmentConfirmRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	authorization, directAdminLogin, err := d.authorizationOrDirectLogin(c, input.ReturnTo)
	if err != nil {
		return err
	}
	now := d.enrollmentNow()
	// 登録の迂回で到達する経路でも、アカウントの登録と同じく記憶済みの端末を失効させる。
	if err := mfausecases.ConfirmTOTPEnrollment(c.Request().Context(), mfausecases.AccountMfaDeps{
		UserRepo: d.UserRepo, MfaFactorRepo: d.MfaFactorRepo, TrustedDevices: d.TrustedDeviceRevoker(),
		Emit: d.Emit, Issuer: d.Issuer,
	}, mfausecases.ConfirmTOTPEnrollmentInput{Sub: authn.UserID, Secret: input.Secret, Code: input.Code, Now: now}); err != nil {
		if body, ok := enrollmentRefused(err); ok {
			return r.Status403(c, body)
		}
		if body, ok := alreadyEnrolled(err); ok {
			return r.Status409(c, body)
		}
		if body, ok := invalidTOTP(err); ok {
			return r.Status400(c, body)
		}
		return err
	}
	if d.Emit != nil {
		d.Emit(&authdomain.MfaEnrollmentCompleted{At: now, TenantID: tenantports.TenantID(c.Request().Context()), UserID: authn.UserID, SessionID: authn.SessionID, FactorType: "Totp"})
	}
	// 登録専用フローからはデバイスを記憶しない。ここは管理者が発行した bypass で
	// 到達する経路であり、記憶の同意を出す画面でもない。
	return d.finishSecondFactor(c, authn.SessionID, authorization, "otp", directAdminLogin, input.ReturnTo, false)
}

// enrollmentRefused は、登録の期限が過ぎたか、登録を許されていなければ、その本文を返す。
func enrollmentRefused(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, mfausecases.ErrMfaEnrollmentExpired):
		return contract.Problem("mfa_enrollment_expired", "The MFA enrollment period has expired. Contact an administrator."), true
	case errors.Is(err, mfausecases.ErrMfaEnrollmentNotAllowed):
		return contract.Problem("mfa_enrollment_not_allowed", "MFA enrollment cannot be started."), true
	}
	return contract.Body{}, false
}

// alreadyEnrolled は、認証アプリがすでに登録済みであれば、その本文を返す。
// 「既に登録済み」は要求元セッションへの認可判断ではなく現在の状態との衝突なので、
// 「登録が許可されていない」とは別の code で返す。管理 API と account API が
// 同じ条件に使っている 409 mfa_already_enrolled に揃える。利用者から見て前者は
// 何もしなくてよい状況、後者は管理者に問い合わせる状況で、案内が違う。
func alreadyEnrolled(err error) (contract.Body, bool) {
	if errors.Is(err, mfausecases.ErrMfaAlreadyEnrolled) {
		return contract.Problem("mfa_already_enrolled", "An authenticator app is already enrolled."), true
	}
	return contract.Body{}, false
}

// invalidTOTP は、認証コードか秘密鍵が正しくなければ、その本文を返す。
func invalidTOTP(err error) (contract.Body, bool) {
	if errors.Is(err, mfausecases.ErrInvalidTOTPCode) || errors.Is(err, mfausecases.ErrInvalidTOTPSecret) {
		return contract.Problem("invalid_totp", "Check the authentication code."), true
	}
	return contract.Body{}, false
}
