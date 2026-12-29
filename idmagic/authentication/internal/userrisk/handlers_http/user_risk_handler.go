// Package handlers_http は、管理者による利用者のリスクの参照と解除の HTTP アダプターである。
package handlers_http

import (
	"errors"
	"time"

	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	userriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type userRiskResponse struct {
	Level     string                 `json:"level"`
	Reasons   []userriskports.Reason `json:"reasons"`
	UpdatedAt *time.Time             `json:"updated_at,omitempty"`
}

func toUserRiskResponse(risk userriskports.UserRisk) userRiskResponse {
	response := userRiskResponse{Level: string(risk.Level), Reasons: risk.Reasons}
	if response.Reasons == nil {
		response.Reasons = []userriskports.Reason{}
	}
	if !risk.UpdatedAt.IsZero() {
		response.UpdatedAt = &risk.UpdatedAt
	}
	return response
}

// errUserNotFound は、経路の User が要求先のテナントにないことを表す。
var errUserNotFound = errors.New("user not found in the tenant")

// currentUserRisk は、要求先のテナントの User の利用者のリスクを読む。
func currentUserRisk(d httpdeps.Deps, c *echo.Context) (userriskports.UserRisk, error) {
	ctx, tenantID, userID := c.Request().Context(), support.RequestTenantID(c), c.Param("sub")
	user, err := d.UserRepo.FindBySub(ctx, userID)
	if err != nil {
		return userriskports.UserRisk{}, err
	}
	if user == nil || user.TenantID != tenantID {
		return userriskports.UserRisk{}, errUserNotFound
	}
	return d.UserRiskDeps().Current(ctx, tenantID, userID)
}

func problemUserNotFound() contract.Body {
	return contract.Problem("user_not_found", "The user does not exist.")
}

// HandleGetUserRisk は User の利用者のリスクを返す (REQ-AUTHENTICATION-054)。
func HandleGetUserRisk(d httpdeps.Deps, c *echo.Context) error {
	r := contract.GetUserRisk{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	risk, err := currentUserRisk(d, c)
	if errors.Is(err, errUserNotFound) {
		return r.Status404(c, problemUserNotFound())
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toUserRiskResponse(risk)))
}

// HandleClearUserRisk は User の利用者のリスクを解除する (REQ-AUTHENTICATION-054)。
func HandleClearUserRisk(d httpdeps.Deps, c *echo.Context) error {
	r := contract.ClearUserRisk{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	risk, err := currentUserRisk(d, c)
	if errors.Is(err, errUserNotFound) {
		return r.Status404(c, problemUserNotFound())
	}
	if err != nil {
		return err
	}
	if err := d.UserRiskDeps().Clear(
		c.Request().Context(), risk.TenantID, risk.UserID, actor.ID, userriskusecases.RemediatedByAdmin, clock.Now(),
	); err != nil {
		return err
	}
	cleared, err := currentUserRisk(d, c)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toUserRiskResponse(cleared)))
}
