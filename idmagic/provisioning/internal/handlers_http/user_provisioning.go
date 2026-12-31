package handlers_http

import (
	"errors"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type userProvisioningResponse struct {
	Connections []userProvisioningConnectionResponse `json:"connections"`
}

type userProvisioningConnectionResponse struct {
	ApplicationID   string                                     `json:"application_id"`
	ApplicationName string                                     `json:"application_name"`
	DisableEffect   provisioningdomain.UserDisableEffect       `json:"disable_effect"`
	Downstream      provisioningdomain.UserDownstreamState     `json:"downstream"`
	Deprovisioning  provisioningdomain.UserDeprovisioningState `json:"deprovisioning"`
	Task            *taskResponse                              `json:"task,omitempty"`
}

// handleGetUserProvisioning は User の停止が接続ごとにどこまで反映されたかを返す (REQ-PROVISIONING-023)。
func (d Deps) handleGetUserProvisioning(c *echo.Context) error {
	r := contract.GetUserProvisioning{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	connections, err := provisioningusecases.GetUserProvisioning(c.Request().Context(), d.userProvisioningDeps(), support.RequestTenantID(c), c.Param("sub"))
	if errors.Is(err, provisioningusecases.ErrUserNotFound) {
		return r.Status404(c, contract.Problem("user_not_found", "The user does not exist."))
	}
	if err != nil {
		return err
	}
	out := userProvisioningResponse{Connections: make([]userProvisioningConnectionResponse, len(connections))}
	for i, conn := range connections {
		out.Connections[i] = userProvisioningConnectionResponse{
			ApplicationID: conn.ApplicationID, ApplicationName: conn.ApplicationName, DisableEffect: conn.DisableEffect,
			Downstream: conn.Downstream, Deprovisioning: conn.Deprovisioning, Task: toTaskResponse(conn.Task),
		}
	}
	return r.Status200(c, contract.JSON(out))
}
