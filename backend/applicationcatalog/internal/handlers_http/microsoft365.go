package handlers_http

import (
	"errors"
	"net/http"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appusecases "github.com/ambi/idmagic/backend/application/usecases"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	"github.com/labstack/echo/v5"
)

// handleRegisterMicrosoft365 は、Entra のテナント ID と最初の割り当てで Microsoft 365 のアプリと、ドメインの
// ない Entra ID の連携を作る（REQ-APPLICATION-019）。
func (d Deps) handleRegisterMicrosoft365(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req struct {
		EntraTenantID string              `json:"entra_tenant_id"`
		Assignments   []assignmentRequest `json:"assignments"`
	}
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Enter the Entra tenant ID.")
	}
	entraTenantID, err := wsfeddomain.NormalizeEntraTenantID(req.EntraTenantID)
	if err != nil || entraTenantID == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The Entra tenant ID must be a GUID.")
	}
	input := appusecases.Microsoft365Registration{
		ActorID: actor.ID, EntraTenantID: entraTenantID,
		Protocol: appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: wsfeddomain.EntraRealm},
	}
	for _, subject := range req.Assignments {
		input.Assignments = append(input.Assignments, appusecases.AssignApplicationInput{
			SubjectID: subject.SubjectID, SubjectType: subject.SubjectType, Visibility: subject.Visibility,
		})
	}
	id, err := appusecases.RegisterMicrosoft365(c.Request().Context(), d.RegisterMicrosoft365, appusecases.AssignmentDeps{
		SubjectDirectory: d.AssignmentSubjectDirectory, Emit: d.Emit, ProvisioningNotifier: d.ProvisioningNotifier,
	}, input)
	if errors.Is(err, wsfeddomain.ErrEntraTenantInUse) {
		return support.WriteProblem(c, http.StatusConflict, "entra_tenant_in_use", "A Microsoft Entra ID application already uses this Entra tenant.")
	}
	if invalid, ok := invalidApplicationRequest(err); ok {
		return contract.RegisterMicrosoft365Application{}.Status400(c, invalid)
	}
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusCreated, map[string]string{"application_id": id})
}
