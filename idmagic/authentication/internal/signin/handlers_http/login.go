package handlers_http

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	passwordusecases "github.com/ambi/idmagic/idmagic/authentication/internal/password/usecases"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"

	"github.com/labstack/echo/v5"
)

// ErrSignInPolicyRefused は enforceDefaultSignInPolicy が拒否の応答を書き終えたことを表す。
// support.ErrResponseWritten を包むので、応答済みかどうかだけを見たい呼び出し元は
// errors.Is(err, support.ErrResponseWritten) で足りる。
//
// 番人が応答を書いた結果 (成功時は nil) をそのまま返すと、呼び出し元の
// `if err != nil { return err }` は素通りし、拒否したはずの要求がそのまま先へ進む。
// サインインポリシーの拒否では、それが認可コードの発行まで届いていた。
var ErrSignInPolicyRefused = fmt.Errorf("%w: sign-in policy refused", support.ErrResponseWritten)

// refusedBySignInPolicy は応答の書き込み結果を、呼び出し元が止まれる形へ変える。
// 書き込み自体が失敗していればその失敗を優先する。
func refusedBySignInPolicy(writeErr error) error {
	if writeErr != nil {
		return writeErr
	}
	return ErrSignInPolicyRefused
}

type loginAPIRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	ReturnTo string `json:"return_to,omitempty"`
}

func (d Deps) handleLoginAPI(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	var input loginAPIRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if strings.TrimSpace(input.Username) == "" || input.Password == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "A username and password are required.")
	}
	authorization, directAdminLogin, err := d.authorizationOrDirectLogin(c, input.ReturnTo)
	if err != nil {
		return err
	}
	clientIP := c.RealIP()
	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "login", clientIP); err != nil {
		return err
	} else if blocked {
		return nil
	}

	outcome, err := d.PasswordAuthentication().AuthenticatePassword(c.Request().Context(), signinports.PasswordAttempt{
		Username: input.Username, Password: input.Password, ClientIP: clientIP, UserAgent: c.Request().UserAgent(),
	})
	// 監査イベントは集約時に抑制されるが、golden signal のカウンタは集約の有無と失敗の記録の
	// 成否に関わらず、確定した失敗ごとに記録する (攻撃バーストで無音化しない)。
	switch outcome.Refusal {
	case signinports.PasswordRefusalThrottled:
		d.recordLoginOutcome("throttled", "", "password")
	case signinports.PasswordRefusalInvalidCredentials, signinports.PasswordRefusalAccountDisabled:
		d.recordLoginOutcome("failure", string(outcome.Refusal), "password")
	}
	if err != nil {
		return err
	}
	switch outcome.Refusal {
	case signinports.PasswordRefusalThrottled:
		return writeLoginThrottled(c, outcome.RetryAfterSeconds)
	case signinports.PasswordRefusalInvalidCredentials, signinports.PasswordRefusalAccountDisabled:
		return support.WriteProblem(c, http.StatusUnauthorized, "invalid_credentials", "Check the username or password.")
	case signinports.PasswordRefusalPasswordPolicy:
		return support.WriteProblem(c, http.StatusUnauthorized, "password_policy", "The password does not meet the security requirements.")
	}
	user := outcome.User

	authTime := clock.Now()
	authn, err := d.CreatePrimarySession(
		c, user.ID, []string{"pwd"}, authTime, outcome.AccountRecentFailures, outcome.IPRecentFailures,
	)
	if err != nil {
		return err
	}
	d.setSessionCookie(c, authn.SessionID)
	if directAdminLogin {
		if handled, err := d.satisfyDirectLogin(c, authn, input.ReturnTo); err != nil || handled {
			return err
		}
		d.emitAuthenticationSuccess(c, authTime, user, authn, "")
		gateNext, err := d.recordLoginAndRequiredAction(c, user, authn, authTime)
		if err != nil {
			return err
		}
		if gateNext != "" {
			return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: withReturnTo(gateNext, input.ReturnTo)})
		}
		return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{RedirectTo: input.ReturnTo})
	}
	if handled, err := d.satisfySignInRequirement(c, authorization, authn); err != nil || handled {
		return err
	}
	d.emitAuthenticationSuccess(c, authTime, user, authn, authorization.ClientID())
	// full authentication 完了。last_login_at 記録 + required action gate。
	gateNext, err := d.recordLoginAndRequiredAction(c, user, authn, authTime)
	if err != nil {
		return err
	}
	if gateNext != "" {
		return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: gateNext})
	}
	return authorization.ContinueAfterPassword(c, authn)
}

// satisfyDirectLogin は、直接のログインにテナントのデフォルトのポリシーを満たさせる。追加の手順への遷移の
// 応答を書いたときは handled=true を返す。
func (d Deps) satisfyDirectLogin(
	c *echo.Context, authn *authdomain.AuthenticationContext, returnTo string,
) (handled bool, err error) {
	redirected, err := d.enforceDefaultSignInPolicy(c, authn, true)
	if err != nil || !redirected {
		return false, err
	}
	return true, support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{
		Next: withReturnTo(d.pendingAuthPath(c, authn), returnTo),
	})
}

// satisfySignInRequirement は、認可要求の続きが求めるサインインポリシーと認証の水準を、authn に
// 満たさせる。拒否か追加の認証への遷移の応答を書いたときは handled=true を返す。
func (d Deps) satisfySignInRequirement(
	c *echo.Context, authorization signinports.Authorization, authn *authdomain.AuthenticationContext,
) (handled bool, err error) {
	decision, err := authorization.Requirement(c, authn)
	if err != nil {
		return true, err
	}
	if !decision.TenantDefault {
		if decision.StepUpRequired {
			// 記憶済みの信頼済みデバイスは第二要素の提示を省略できる。成立すると
			// authn は tdev 込みへ昇格するので、そのまま通常の完了経路へ落ちる。
			// 再認証を伴う MFA の要求では記憶済みの端末を照合しない (REQ-AUTHENTICATION-027)。
			// 照合すると Cookie を回転させるだけで、充足には数えない。
			trustedAllowed := decision.TrustedDeviceAllowed && !decision.Requested.ExcludesTrustedDevice()
			trusted, err := d.trustedDeviceSatisfiesSecondFactor(c, trustedAllowed, authn)
			if err != nil {
				return true, err
			}
			if trusted {
				// 第二要素の不足がこの decision の唯一の拒否理由だったので、昇格した
				// 時点で下の !decision.Allowed による拒否も当たらない。
				decision.Allowed = true
			} else {
				if len(d.secondFactorMethods(c, authn.UserID)) == 0 {
					// リスクの規則の追加認証では、パスワードを持つ攻撃者に第二要素を登録させない (REQ-APPLICATION-016)。
					if !decision.EnrollmentAllowed {
						return true, writeDeniedAuthorization(c, authorization, "access_denied", "The application's sign-in policy requirements were not met.")
					}
					enrollment, policyErr := authorization.EnrollmentPolicy(c, decision.ApplicationID)
					if policyErr != nil {
						return true, policyErr
					}
					if begun, err := d.beginMfaEnrollment(c, authn, enrollment); err != nil {
						return true, err
					} else if begun {
						return true, support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: support.TenantRoute(c, "/mfa-enrollment")})
					}
					return true, writeDeniedAuthorization(c, authorization, "access_denied", "The application's sign-in policy requirements were not met.")
				}
				pending, err := d.requireSecondFactor(c.Request().Context(), c, authn.SessionID)
				if err != nil {
					return true, err
				}
				if pending == nil {
					return true, support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "The session has expired.")
				}
				d.setSessionCookie(c, pending.SessionID)
				return true, support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: d.pendingAuthPath(c, authn)})
			}
		}
		if decision.PasswordChangeRequired {
			held, err := d.holdForPasswordChange(c.Request().Context(), authn)
			if err != nil {
				return true, err
			}
			if held {
				return true, support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: d.pendingAuthPath(c, authn)})
			}
		}
		if !decision.Allowed {
			return true, writeDeniedAuthorization(c, authorization, "access_denied", "The user is not allowed to access this application.")
		}
	}
	if decision.TenantDefault {
		if redirected, err := d.enforceDefaultSignInPolicy(c, authn, true); err != nil {
			return true, err
		} else if redirected {
			return true, support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: d.pendingAuthPath(c, authn)})
		}
	}
	return d.enforceRequestedAssurance(c, authorization, decision.Requested, authn)
}

func (d Deps) enforceDefaultSignInPolicy(
	c *echo.Context,
	authn *authdomain.AuthenticationContext,
	allowChallenge bool,
) (bool, error) {
	if d.DefaultSignInPolicyRepo == nil {
		return false, nil
	}
	policy, err := d.DefaultSignInPolicyRepo.Get(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return false, err
	}
	if policy == nil || len(policy.Rules) == 0 {
		return false, nil
	}
	userRisk, err := policyports.UserRiskForRules(
		c.Request().Context(), d.UserRiskReader(), policy.Rules, support.RequestTenantID(c), authn.UserID,
	)
	if err != nil {
		return false, err
	}
	evaluation := policydomain.EvaluateSignInRules(policy.Rules, authn, userRisk, c.RealIP(), clock.Now())
	switch evaluation.Decision {
	case policydomain.PolicyAllow:
		return false, nil
	case policydomain.PolicyStepUpRequired:
		if !allowChallenge {
			return true, nil
		}
		// 記憶済みの信頼済みデバイスは第二要素の提示を省略できる。成立すると
		// authn は tdev 込みへ昇格し、遷移は起きない。
		trusted, err := d.trustedDeviceSatisfiesSecondFactor(c, evaluation.TrustedDeviceAllowed, authn)
		if err != nil {
			return false, err
		}
		if trusted {
			return false, nil
		}
		if len(d.secondFactorMethods(c, authn.UserID)) == 0 {
			// リスクの規則の追加認証では、パスワードを持つ攻撃者に第二要素を登録させない (REQ-APPLICATION-016)。
			if !evaluation.EnrollmentAllowed {
				return false, refusedBySignInPolicy(support.WriteProblem(
					c, http.StatusForbidden, "access_denied", "MFA is required, but no second factor is available."))
			}
			enrollment := policydomain.MfaEnrollmentPolicyFromRules(policy.Rules)
			if begun, err := d.beginMfaEnrollment(c, authn, enrollment); err != nil {
				return false, err
			} else if begun {
				return true, nil
			}
			return false, refusedBySignInPolicy(support.WriteProblem(
				c, http.StatusForbidden, "access_denied", "MFA is required, but no second factor is available."))
		}
		pending, err := d.requireSecondFactor(c.Request().Context(), c, authn.SessionID)
		if err != nil {
			return false, err
		}
		if pending == nil {
			return false, refusedBySignInPolicy(support.WriteProblem(
				c, http.StatusUnauthorized, "authentication_required", "The session has expired."))
		}
		d.setSessionCookie(c, pending.SessionID)
		return true, nil
	case policydomain.PolicyPasswordChangeRequired:
		if !allowChallenge {
			return true, nil
		}
		held, err := d.holdForPasswordChange(c.Request().Context(), authn)
		if err != nil || held {
			return held, err
		}
		return false, refusedBySignInPolicy(support.WriteProblem(
			c, http.StatusForbidden, "access_denied", "A password change is required, but the user has no password to change."))
	default:
		return false, refusedBySignInPolicy(support.WriteProblem(
			c, http.StatusForbidden, "access_denied", "The sign-in policy cannot be satisfied."))
	}
}

func (d Deps) emitAuthenticationSuccess(
	c *echo.Context,
	at time.Time,
	user *userdomain.User,
	authn *authdomain.AuthenticationContext,
	clientID string,
) {
	if user == nil {
		return
	}
	d.recordLoginOutcome("success", "", loginMethod(authn))
	// 完了したサインインの性質だけを見慣れたものにする (REQ-AUTHENTICATION-046)。
	d.RememberCompletedSignIn(c, user.ID, at)
	if d.Emit == nil {
		return
	}
	event := &authdomain.UserAuthenticated{
		At: at, TenantID: user.TenantID, UserID: user.ID,
		AMR: authn.AMR, SessionID: authn.SessionID, ClientID: clientID, ACR: authn.ACR,
		IP: c.RealIP(), CountryCode: d.ClientIPIntelligence(c).CountryCode, UserAgent: c.Request().UserAgent(),
	}
	if level, evaluated := authn.SignInRisk(); evaluated {
		event.RiskLevel, event.RiskSignals = string(level), authn.SignInRiskSignals
	}
	d.Emit(event)
}

// loginMethod returns the just-completed authentication factor (the last AMR
// entry) as the bounded "method" label for the login golden signal, or
// "unknown" when AMR is empty.
func loginMethod(authn *authdomain.AuthenticationContext) string {
	if authn == nil || len(authn.AMR) == 0 {
		return "unknown"
	}
	return authn.AMR[len(authn.AMR)-1]
}

// recordLoginOutcome records one confirmed login decision point (independent
// of whether the corresponding audit event was aggregated/suppressed, so the
// golden signal stays accurate under a credential-stuffing burst).
func (d Deps) recordLoginOutcome(outcome, reasonClass, method string) {
	if d.Metrics != nil {
		d.Metrics.RecordLoginOutcome(outcome, reasonClass, method)
	}
}

// recordLoginAndRequiredAction records last_login_at once full authentication
// completes and returns where an unmet required action forces the user next. A
// non-empty gateNext means the sign-in does not complete: the session is held
// pending and the user is sent to that screen instead (REQ-AUTHENTICATION-051).
// Only update_password gates today, because it is the action with a screen of its
// own. A user without a password credential cannot satisfy it and is let through.
//
// An expired password is evaluated here too (REQ-AUTHENTICATION-024): the login
// itself already succeeded, and the expiry only adds the required action, which
// the same gate below then routes to change-password.
func (d Deps) recordLoginAndRequiredAction(c *echo.Context, user *userdomain.User, authn *authdomain.AuthenticationContext, now time.Time) (string, error) {
	ctx := c.Request().Context()
	// 先に読んだ User を保存すると、照合の後に行われた無効化や編集を書き戻すので、
	// 行を固定して読み直した最新の User に当てる。
	expired := false
	updated, err := d.UserRepo.Update(ctx, user.ID, func(latest *userdomain.User) (bool, error) {
		latest.Lifecycle.LastLoginAt = &now
		expired = passwordusecases.EnforcePasswordExpiry(latest, passwordusecases.ResolveTenantPolicy(ctx), now)
		return true, nil
	})
	if err != nil {
		return "", err
	}
	if updated == nil {
		return "", fmt.Errorf("record login: user %s no longer exists", user.ID)
	}
	*user = *updated
	if expired && d.Emit != nil {
		// The actor is the system, not the user: the action was imposed by the
		// tenant's policy rather than by anyone's request.
		d.Emit(&idmdomain.UserRequiredActionSet{
			At: now, TenantID: updated.TenantID, ActorUserID: "", TargetUserID: updated.ID,
			Action: string(idmdomain.RequiredActionUpdatePassword),
		})
	}
	if !passwordChangeRequired(updated) {
		return "", nil
	}
	pending, err := d.SessionManager.RequirePasswordChange(ctx, authn.SessionID)
	if err != nil {
		return "", err
	}
	// セッションが失効していても認可は続けない。進んだ先の画面がログインからやり直させる。
	if pending != nil {
		*authn = *pending
	}
	return support.TenantRoute(c, changePasswordPath), nil
}
