package handlers_http

import (
	"errors"
	"net/http"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
	appusecases "github.com/ambi/idmagic/backend/application/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	"github.com/labstack/echo/v5"
)

func (d Deps) handleRegisterMicrosoft365(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req struct {
		Domains     []string            `json:"domains"`
		Assignments []assignmentRequest `json:"assignments"`
	}
	if err := support.DecodeJSON(c.Request(), &req); err != nil || len(req.Domains) == 0 || len(req.Assignments) == 0 {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Confirm the domains and assign at least one user or group.")
	}
	input := appusecases.Microsoft365Registration{
		ActorID: actor.ID, Domains: req.Domains,
		Protocol: appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: wsfeddomain.EntraRealm},
	}
	for _, subject := range req.Assignments {
		input.Assignments = append(input.Assignments, appusecases.AssignApplicationInput{
			SubjectID: subject.SubjectID, SubjectType: subject.SubjectType, Visibility: subject.Visibility,
		})
	}
	id, created, err := appusecases.RegisterMicrosoft365(c.Request().Context(), d.RegisterMicrosoft365, appusecases.AssignmentDeps{
		SubjectDirectory: d.AssignmentSubjectDirectory, Emit: d.Emit, ProvisioningNotifier: d.ProvisioningNotifier,
	}, input)
	if errors.Is(err, appports.ErrMicrosoft365DomainsChanged) {
		return support.WriteProblem(c, http.StatusConflict, "entra_relying_party", "The Entra ID domains changed. Reload and confirm the current domains.")
	}
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return support.NoStoreJSON(c, status, map[string]string{"application_id": id})
}
