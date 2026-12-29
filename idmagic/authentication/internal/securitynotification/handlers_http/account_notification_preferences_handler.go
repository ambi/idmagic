// /api/account/v1/notification-preferences — 本人によるセキュリティ通知の受信設定。
// 取得は認証済みセッションで読めるが、更新は通知を止める操作であり、乗っ取りの
// 直後に最初に行われる操作でもあるため、直近のステップアップ再認証を要求する。
package handlers_http

import (
	"errors"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	securitynotificationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/domain"
	securitynotificationusecases "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type categoryPreferenceResponse struct {
	Category  string `json:"category"`
	Mandatory bool   `json:"mandatory"`
	Enabled   bool   `json:"enabled"`
}

type notificationPreferencesResponse struct {
	Categories []categoryPreferenceResponse `json:"categories"`
}

type updateNotificationPreferencesRequest struct {
	DisabledCategories []string `json:"disabled_categories"`
}

func HandleGetNotificationPreferences(d httpdeps.Deps, c *echo.Context) error {
	r := contract.GetMyNotificationPreferences{}
	sub, err := httpdeps.RequireAuthenticatedSub(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	preferences, err := securitynotificationusecases.GetPreferences(
		c.Request().Context(), d.NotificationPreferenceDeps(), sub,
	)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toResponse(preferences)))
}

func HandleUpdateNotificationPreferences(d httpdeps.Deps, c *echo.Context) error {
	r := contract.UpdateMyNotificationPreferences{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// 通知を止めることは、乗っ取りに気づく手立てを外すことでもある。
	sub, err := httpdeps.RequireStepUpSub(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	var input updateNotificationPreferencesRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	disabled := make([]securitynotificationdomain.Category, 0, len(input.DisabledCategories))
	for _, value := range input.DisabledCategories {
		disabled = append(disabled, securitynotificationdomain.Category(value))
	}
	preferences, err := securitynotificationusecases.UpdatePreferences(
		c.Request().Context(), d.NotificationPreferenceDeps(), sub, disabled, clock.Now(),
	)
	switch {
	case errors.Is(err, securitynotificationdomain.ErrMandatoryCategory):
		return r.Status400(c, contract.Problem("mandatory_notification_category",
			"This security notification cannot be turned off."))
	case errors.Is(err, securitynotificationdomain.ErrUnknownCategory):
		return r.Status400(c, contract.Problem("invalid_request",
			"The request names a notification category that does not exist."))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toResponse(preferences)))
}

func toResponse(preferences []securitynotificationusecases.CategoryPreference) notificationPreferencesResponse {
	categories := make([]categoryPreferenceResponse, 0, len(preferences))
	for _, preference := range preferences {
		categories = append(categories, categoryPreferenceResponse{
			Category:  string(preference.Category),
			Mandatory: preference.Mandatory,
			Enabled:   preference.Enabled,
		})
	}
	return notificationPreferencesResponse{Categories: categories}
}
