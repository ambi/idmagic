// authorization_details type 定義 (RFC 9396) の管理 API。
// AdminAuthorizationDetailTypesManage で保護され、テナント境界に閉じる。
package handlers_http

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type authorizationDetailTypeRequest struct {
	Impact          *oauthdomain.PermissionImpact            `json:"impact"`
	Type            string                                   `json:"type"`
	Description     string                                   `json:"description"`
	Schema          oauthdomain.AuthorizationDetailsSchema   `json:"schema"`
	DisplayTemplate string                                   `json:"display_template"`
	State           oauthdomain.AuthorizationDetailTypeState `json:"state"`
}

// updateAuthorizationDetailTypeRequest omits `type`: the path already names the
// type being updated, and the update handler reads it from there. Sharing the
// create struct declared the same name twice for one request and left a field
// the handler never reads.
type updateAuthorizationDetailTypeRequest struct {
	Impact          json.RawMessage                          `json:"impact"`
	Description     string                                   `json:"description"`
	Schema          oauthdomain.AuthorizationDetailsSchema   `json:"schema"`
	DisplayTemplate string                                   `json:"display_template"`
	State           oauthdomain.AuthorizationDetailTypeState `json:"state"`
}

func toAuthorizationDetailTypeResponse(t *oauthdomain.AuthorizationDetailType) map[string]any {
	response := map[string]any{
		"tenant_id":        t.TenantID,
		"type":             t.Type,
		"description":      t.Description,
		"schema":           toAuthorizationDetailsSchemaResponse(t.Schema),
		"display_template": t.DisplayTemplate,
		"state":            t.State,
		"created_at":       t.CreatedAt,
		"updated_at":       t.UpdatedAt,
	}
	if t.Impact != nil {
		response["impact"] = toPermissionImpactResponse(t.Impact)
	}
	return response
}

func (d Deps) handleListAuthorizationDetailTypes(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	types, err := d.AuthzDetailTypeRepo.ListAll(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	slices.SortFunc(types, func(a, b *oauthdomain.AuthorizationDetailType) int { return strings.Compare(a.Type, b.Type) })
	out := make([]map[string]any, len(types))
	for i, t := range types {
		out[i] = toAuthorizationDetailTypeResponse(t)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"types": out})
}

func (d Deps) handleGetAuthorizationDetailType(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	t, err := d.AuthzDetailTypeRepo.FindByType(c.Request().Context(), support.RequestTenantID(c), c.Param("type"))
	if err != nil {
		return err
	}
	if t == nil {
		return support.WriteProblem(c, http.StatusNotFound, "type_not_found", "The authorization_details type does not exist.")
	}
	return support.NoStoreJSON(c, http.StatusOK, toAuthorizationDetailTypeResponse(t))
}

func (d Deps) handleCreateAuthorizationDetailType(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	var req authorizationDetailTypeRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if strings.TrimSpace(req.Type) == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "type is required.")
	}
	tenantID := support.RequestTenantID(c)
	existing, err := d.AuthzDetailTypeRepo.FindByType(c.Request().Context(), tenantID, req.Type)
	if err != nil {
		return err
	}
	if existing != nil {
		return support.WriteProblem(c, http.StatusConflict, "type_exists", "A type with the same name already exists.")
	}
	now := time.Now().UTC()
	state := req.State
	if state == "" {
		state = oauthdomain.DetailTypeEnabled
	}
	t := &oauthdomain.AuthorizationDetailType{
		Impact:   req.Impact,
		TenantID: tenantID, Type: req.Type, Description: req.Description,
		Schema: req.Schema, DisplayTemplate: req.DisplayTemplate, State: state,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := d.saveValidatedType(c, t); err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "authorization_detail_type", t.Type, nil, detailImpact(t))
	return support.NoStoreJSON(c, http.StatusCreated, toAuthorizationDetailTypeResponse(t))
}

func (d Deps) handleUpdateAuthorizationDetailType(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	tenantID := support.RequestTenantID(c)
	existing, err := d.AuthzDetailTypeRepo.FindByType(c.Request().Context(), tenantID, c.Param("type"))
	if err != nil {
		return err
	}
	if existing == nil {
		return support.WriteProblem(c, http.StatusNotFound, "type_not_found", "The authorization_details type does not exist.")
	}
	var req updateAuthorizationDetailTypeRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	before := detailImpact(existing)
	if req.Impact != nil {
		existing.Impact = nil
		if err := json.Unmarshal(req.Impact, &existing.Impact); err != nil {
			return support.WriteProblem(c, http.StatusUnprocessableEntity, "invalid_type", "The permission impact is invalid.")
		}
	}
	existing.Description = req.Description
	existing.Schema = req.Schema
	existing.DisplayTemplate = req.DisplayTemplate
	if req.State != "" {
		existing.State = req.State
	}
	existing.UpdatedAt = time.Now().UTC()
	if err := d.saveValidatedType(c, existing); err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "authorization_detail_type", existing.Type, before, detailImpact(existing))
	return support.NoStoreJSON(c, http.StatusOK, toAuthorizationDetailTypeResponse(existing))
}

func (d Deps) handleDeleteAuthorizationDetailType(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	existing, err := d.AuthzDetailTypeRepo.FindByType(c.Request().Context(), support.RequestTenantID(c), c.Param("type"))
	if err != nil {
		return err
	}
	if err := d.AuthzDetailTypeRepo.Delete(c.Request().Context(), support.RequestTenantID(c), c.Param("type")); err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "authorization_detail_type", c.Param("type"), detailImpact(existing), nil)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// saveValidatedType は登録 type を schema 検証してから保存する。display_template が
// 参照するフィールドが schema 規則に存在するかも軽く確認する (fail-closed 寄り)。
func (d Deps) saveValidatedType(c *echo.Context, t *oauthdomain.AuthorizationDetailType) error {
	if err := t.Validate(); err != nil {
		_ = support.WriteProblem(c, http.StatusUnprocessableEntity, "invalid_type", err.Error())
		return support.ErrResponseWritten
	}
	for _, rule := range t.Schema.Rules {
		if !rule.Semantics.Valid() {
			_ = support.WriteProblem(c, http.StatusUnprocessableEntity, "invalid_type", "Unknown field semantics: "+string(rule.Semantics))
			return support.ErrResponseWritten
		}
	}
	if err := d.AuthzDetailTypeRepo.Save(c.Request().Context(), t); err != nil {
		return err
	}
	return nil
}
