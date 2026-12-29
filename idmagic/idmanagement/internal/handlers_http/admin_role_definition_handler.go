package handlers_http

import (
	"context"
	"errors"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

type roleDefinitionResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	BuiltIn     bool      `json:"built_in"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type roleDefinitionListResponse struct {
	Roles []roleDefinitionResponse `json:"roles"`
}

type roleDefinitionCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type roleDefinitionUpdateRequest struct {
	Description *string `json:"description"`
}

func toRoleDefinitionResponse(def idmdomain.RoleDefinition) roleDefinitionResponse {
	return roleDefinitionResponse{
		ID: def.ID, Name: def.Name, Description: def.Description, BuiltIn: def.BuiltIn,
		CreatedAt: def.CreatedAt, UpdatedAt: def.UpdatedAt,
	}
}

func roleDefinitionDeps(d Deps) idmusecases.RoleDefinitionDeps {
	groups := groupusecases.AdminGroupDeps{GroupRepo: d.GroupRepo, UserRepo: d.UserRepo}
	return idmusecases.RoleDefinitionDeps{
		Repo: d.RoleDefinitions,
		AssignedRoleNames: func(ctx context.Context, tenantID string) ([]string, error) {
			return groupusecases.TenantRoleNames(tenantports.WithTenantID(ctx, tenantID), groups)
		},
		NewID: spec.NewUUIDv4,
		Emit:  d.LegacyEmit(),
	}
}

var (
	problemRoleDefinitionNotFound = contract.Problem("role_definition_not_found", "The role definition does not exist.")
	problemRoleDefinitionBuiltIn  = contract.Problem("role_definition_built_in", "Built-in role definitions cannot be changed or deleted.")
)

func invalidRoleDefinition(err error) contract.Body {
	return contract.Problem("invalid_role_definition", err.Error())
}

func handleListRoleDefinitions(d Deps, c *echo.Context) error {
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	defs, err := idmusecases.ListRoleDefinitions(c.Request().Context(), roleDefinitionDeps(d), actor.TenantID)
	if err != nil {
		return err
	}
	out := make([]roleDefinitionResponse, len(defs))
	for i, def := range defs {
		out[i] = toRoleDefinitionResponse(def)
	}
	return contract.ListRoleDefinitions{}.Status200(c, contract.JSON(roleDefinitionListResponse{Roles: out}))
}

func handleCreateRoleDefinition(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.CreateRoleDefinition{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input roleDefinitionCreateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	def, err := idmusecases.CreateRoleDefinition(c.Request().Context(), roleDefinitionDeps(d), idmusecases.CreateRoleDefinitionInput{
		TenantID: actor.TenantID, ActorUserID: actor.ID, Name: input.Name, Description: input.Description, Now: clock.Now(),
	})
	switch {
	case errors.Is(err, idmdomain.ErrInvalidRoleDefinition):
		return r.Status422(c, invalidRoleDefinition(err))
	case errors.Is(err, idmusecases.ErrRoleDefinitionLimitExceeded):
		return r.Status422(c, contract.Problem("role_definition_limit_exceeded", "The tenant already has the maximum number of role definitions."))
	case errors.Is(err, idmusecases.ErrRoleDefinitionConflict):
		return r.Status409(c, contract.Problem("role_definition_conflict", "A role definition with the same name already exists."))
	case err != nil:
		return err
	}
	return r.Status201(c, contract.JSON(toRoleDefinitionResponse(*def)))
}

func handleUpdateRoleDefinition(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateRoleDefinition{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input roleDefinitionUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil || input.Description == nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	def, err := idmusecases.UpdateRoleDefinition(c.Request().Context(), roleDefinitionDeps(d), idmusecases.UpdateRoleDefinitionInput{
		TenantID: actor.TenantID, ActorUserID: actor.ID, ID: c.Param("role_id"), Description: *input.Description, Now: clock.Now(),
	})
	switch {
	case errors.Is(err, idmusecases.ErrRoleDefinitionBuiltIn):
		return r.Status409(c, problemRoleDefinitionBuiltIn)
	case errors.Is(err, idmports.ErrRoleDefinitionNotFound):
		return r.Status404(c, problemRoleDefinitionNotFound)
	case errors.Is(err, idmdomain.ErrInvalidRoleDefinition):
		return r.Status422(c, invalidRoleDefinition(err))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toRoleDefinitionResponse(*def)))
}

func handleDeleteRoleDefinition(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.DeleteRoleDefinition{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = idmusecases.DeleteRoleDefinition(c.Request().Context(), roleDefinitionDeps(d), idmusecases.DeleteRoleDefinitionInput{
		TenantID: actor.TenantID, ActorUserID: actor.ID, ID: c.Param("role_id"), Now: clock.Now(),
	})
	switch {
	case errors.Is(err, idmusecases.ErrRoleDefinitionBuiltIn):
		return r.Status409(c, problemRoleDefinitionBuiltIn)
	case errors.Is(err, idmusecases.ErrRoleDefinitionInUse):
		return r.Status409(c, contract.Problem("role_definition_in_use", "Users or groups still have this role. Remove the assignments first."))
	case errors.Is(err, idmports.ErrRoleDefinitionNotFound):
		return r.Status404(c, problemRoleDefinitionNotFound)
	case err != nil:
		return err
	}
	return r.Status204(c, contract.NoContent())
}
