// /device_authorization + browser device approval API
package handlers_http

import (
	"net/http"
	"net/url"
	"strings"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	deviceusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/device/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type deviceAPIRequest struct {
	UserCode string `json:"user_code"`
	Action   string `json:"action"`
}

func (d Deps) handleDeviceAuthorization(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return c.JSON(http.StatusBadRequest, support.OAuthErrorBody("invalid_request", "form parse"))
	}
	client, err := d.authenticateTokenClient(c)
	if err != nil {
		return writeOAuthError(c, err)
	}
	clientIP := c.RealIP()
	if blocked, err := support.CheckRateLimit(c, d.RateLimiter, d.Metrics, "device_authorization", client.ID+"|"+clientIP); err != nil {
		return err
	} else if blocked {
		return nil
	}
	in := deviceusecases.DeviceAuthorizationInput{
		ClientID: client.ID,
		Scope:    c.Request().PostFormValue("scope"),
	}
	res, err := deviceusecases.RequestDeviceAuthorization(c.Request().Context(), deviceusecases.DeviceAuthorizationDeps{
		ClientRepo: d.ClientRepo, DeviceCodeStore: d.DeviceCodeStore,
		BaseVerification: support.RequestIssuer(c, d.Issuer) + "/device", Emit: d.Emit,
		McpResourceServerRepo: d.McpResourceServerRepo,
	}, in, clock.Now())
	if err != nil {
		return writeOAuthError(c, err)
	}
	return c.JSON(http.StatusOK, res)
}

func (d Deps) handleDeviceContext(c *echo.Context) error {
	csrf, err := d.EnsureCSRFCookie(c)
	if err != nil {
		return err
	}
	userCode := strings.ToUpper(strings.TrimSpace(c.QueryParam("user_code")))
	return support.NoStoreJSON(c, http.StatusOK, map[string]string{
		"kind": "device", "user_code": userCode, "csrf_token": csrf,
	})
}

func (d Deps) handleDeviceAPI(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	var input deviceAPIRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if strings.TrimSpace(input.UserCode) == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "A device code is required.")
	}
	authn, _ := d.AuthnResolver.Resolve(
		c.Request().Context(),
		authdomain.HTTPHeadersAdapter{H: c.Request().Header},
	)
	if authn == nil {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
	}
	if input.Action == "deny" {
		if err := deviceusecases.DenyUserCode(
			c.Request().Context(),
			deviceusecases.VerifyUserCodeDeps{DeviceCodeStore: d.DeviceCodeStore, Emit: d.Emit, Delegation: d.Delegation},
			input.UserCode,
			authn.UserID,
			clock.Now(),
		); err != nil {
			return writeOAuthError(c, err)
		}
		return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: "/status?state=denied"})
	}
	decision, err := deviceusecases.ApproveUserCode(
		c.Request().Context(),
		deviceusecases.VerifyUserCodeDeps{DeviceCodeStore: d.DeviceCodeStore, Emit: d.Emit, Delegation: d.Delegation},
		d.ApplicationGate,
		deviceusecases.ApproveUserCodeInput{UserCode: input.UserCode, Authn: authn, ClientIP: c.RealIP()},
		clock.Now(),
	)
	if err != nil {
		return writeOAuthError(c, err)
	}
	if decision.StepUpRequired {
		if len(d.SignIn.SecondFactorMethods(c, authn.UserID)) > 0 {
			pending, err := d.SignIn.RequireSecondFactor(c.Request().Context(), c, authn.SessionID)
			if err != nil {
				return err
			}
			if pending == nil {
				return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "The session has expired.")
			}
			return d.resumeDeviceAfter(c, pending, input.UserCode)
		}
		return support.WriteProblem(c, http.StatusForbidden, "access_denied", "The application's sign-in policy requirements were not met.")
	}
	if decision.PasswordChangeRequired {
		held, err := d.SignIn.RequirePasswordChange(c.Request().Context(), authn)
		if err != nil {
			return err
		}
		if held {
			return d.resumeDeviceAfter(c, authn, input.UserCode)
		}
	}
	if !decision.Allowed {
		return support.WriteProblem(c, http.StatusForbidden, "access_denied", "The user is not allowed to access this application.")
	}
	return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{Next: "/status?state=approved"})
}

// resumeDeviceAfter は、保留中のセッションが進む画面へ送り、済んだら同じユーザーコードの承認へ戻す。
func (d Deps) resumeDeviceAfter(c *echo.Context, pending *authdomain.AuthenticationContext, userCode string) error {
	returnTo := support.TenantRoute(c, "/device") + "?user_code=" + url.QueryEscape(userCode)
	return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{
		Next: d.SignIn.PendingPath(c, pending) + "?return_to=" + url.QueryEscape(returnTo),
	})
}
