package handlers_http

import (
	"errors"
	"net/http"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type GroupAttributeSchemaResponse struct {
	TenantID   string                      `json:"tenant_id"`
	Attributes []groupAttributeDefResponse `json:"attributes"`
	CreatedAt  time.Time                   `json:"created_at"`
	UpdatedAt  time.Time                   `json:"updated_at"`
}

type groupAttributeDefResponse struct {
	Key         string                  `json:"key"`
	Label       string                  `json:"label,omitempty"`
	Type        idmdomain.AttributeType `json:"type"`
	MultiValued bool                    `json:"multi_valued"`
	Required    bool                    `json:"required"`
}

type groupAttributeSchemaUpdateRequest struct {
	Attributes []groupdomain.GroupAttributeDef `json:"attributes"`
}

func toGroupAttributeSchemaResponse(schema *groupdomain.TenantGroupAttributeSchema) GroupAttributeSchemaResponse {
	attributes := schema.Attributes
	if attributes == nil {
		attributes = []groupdomain.GroupAttributeDef{}
	}
	response := make([]groupAttributeDefResponse, len(attributes))
	for i, def := range attributes {
		response[i] = groupAttributeDefResponse{
			Key: def.Key, Label: def.Label, Type: def.Type, MultiValued: def.MultiValued, Required: def.Required,
		}
	}
	return GroupAttributeSchemaResponse{
		TenantID:   schema.TenantID,
		Attributes: response,
		CreatedAt:  schema.CreatedAt,
		UpdatedAt:  schema.UpdatedAt,
	}
}

func handleGetGroupAttributeSchema(d Deps, c *echo.Context) error {
	actor, err := requireAttributeSchemaAdmin(d, c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	schema, err := groupusecases.GetGroupAttributeSchema(c.Request().Context(), d.GroupAttrSchemaRepo, actor.TenantID)
	if err != nil {
		return err
	}
	return support.ETagJSON(c, http.StatusOK, toGroupAttributeSchemaResponse(schema))
}

func handleUpdateGroupAttributeSchema(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := requireAttributeSchemaAdmin(d, c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input groupAttributeSchemaUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	schema, err := groupusecases.UpdateGroupAttributeSchema(
		c.Request().Context(), d.GroupAttrSchemaRepo, actor.TenantID, input.Attributes, clock.Now(),
		func(current *groupdomain.TenantGroupAttributeSchema) error {
			return condition.Check(toGroupAttributeSchemaResponse(current))
		},
	)
	if err != nil {
		if errors.Is(err, groupusecases.ErrInvalidGroupAttributeSchema) {
			return support.WriteProblem(c, http.StatusUnprocessableEntity, "invalid_attribute_schema", "The attribute definition is invalid.")
		}
		return err
	}
	if d.Emit != nil {
		keys := make([]string, len(schema.Attributes))
		for i, def := range schema.Attributes {
			keys[i] = def.Key
		}
		d.Emit(&tenancydomain.TenantGroupAttributeSchemaUpdated{
			At: clock.Now(), ActorUserID: actor.ID, TenantID: actor.TenantID, AttributeKeys: keys,
		})
	}
	return support.ETagJSON(c, http.StatusOK, toGroupAttributeSchemaResponse(schema))
}
