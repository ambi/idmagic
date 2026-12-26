// MCP resource server 登録 (RFC 9728 / RFC 8707) の管理 API。
// AdminMcpResourcesManage で保護され、テナント境界に閉じる。
package handlers_http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type mcpResourceServerRequest struct {
	ScopeHints            map[string]*oauthdomain.PermissionImpact `json:"scope_hints"`
	Resource              string                                   `json:"resource"`
	Name                  string                                   `json:"name"`
	Scopes                []string                                 `json:"scopes"`
	State                 oauthdomain.McpResourceServerState       `json:"state"`
	AccessTokenTTLSeconds *int32                                   `json:"access_token_ttl_seconds"`
	DPoPRequired          *bool                                    `json:"dpop_bound_access_tokens_required"`
	// ClientID と Downstream は承認とトークン交換の設定である (REQ-OAUTH2-143)。更新では、省略した項目を保ち、
	// client_id の空文字列と downstream の null で外す。
	ClientID   *string         `json:"client_id"`
	Downstream json.RawMessage `json:"downstream"`
}

func toMcpResourceServerResponse(m *oauthdomain.McpResourceServer) map[string]any {
	response := map[string]any{
		"tenant_id":                         m.TenantID,
		"id":                                m.ID,
		"resource":                          m.Resource,
		"name":                              m.Name,
		"scopes":                            m.Scopes,
		"access_token_ttl_seconds":          m.TokenLifetimeSeconds(),
		"dpop_bound_access_tokens_required": m.RequiresDPoP(),
		"state":                             m.State,
		"created_at":                        m.CreatedAt,
		"updated_at":                        m.UpdatedAt,
	}
	if m.ClientID != "" {
		response["client_id"] = m.ClientID
	}
	if m.Downstream != nil {
		response["downstream"] = m.Downstream
	}
	if len(m.ScopeHints) > 0 {
		response["scope_hints"] = toPermissionImpactResponses(m.ScopeHints)
	}
	return response
}

func (d Deps) handleListAdminMcpResourceServers(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	servers, err := d.McpResourceServerRepo.ListAll(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	slices.SortFunc(servers, func(a, b *oauthdomain.McpResourceServer) int { return strings.Compare(a.Resource, b.Resource) })
	out := make([]map[string]any, len(servers))
	for i, s := range servers {
		out[i] = toMcpResourceServerResponse(s)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"resource_servers": out})
}

func (d Deps) handleGetAdminMcpResourceServer(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	m, err := d.McpResourceServerRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), c.Param("id"))
	if err != nil {
		return err
	}
	if m == nil {
		return support.WriteProblem(c, http.StatusNotFound, "resource_server_not_found", "The MCP resource server does not exist.")
	}
	return support.NoStoreJSON(c, http.StatusOK, toMcpResourceServerResponse(m))
}

func (d Deps) handleCreateAdminMcpResourceServer(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	var req mcpResourceServerRequest
	if err := support.DecodeStrictJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if strings.TrimSpace(req.Resource) == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "resource is required.")
	}
	tenantID := support.RequestTenantID(c)
	existing, err := d.McpResourceServerRepo.FindByResource(c.Request().Context(), tenantID, req.Resource)
	if err != nil {
		return err
	}
	if existing != nil {
		return support.WriteProblem(c, http.StatusConflict, "resource_exists", "The same resource is already registered.")
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	state := req.State
	if state == "" {
		state = oauthdomain.McpResourceServerActive
	}
	// スコープを省いた登録は空のスコープを持ち、割当の「すべて」だけで使える (REQ-OAUTH2-064)。
	scopes := req.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	m := &oauthdomain.McpResourceServer{
		ScopeHints: req.ScopeHints,
		TenantID:   tenantID, ID: id, Resource: req.Resource,
		Name: req.Name, Scopes: scopes, State: state,
		CreatedAt: now, UpdatedAt: now,
		AccessTokenTTLSeconds: oauthdomain.DefaultMcpAccessTokenTTLSeconds,
		DPoPRequired:          req.DPoPRequired,
	}
	if req.AccessTokenTTLSeconds != nil {
		if !oauthdomain.ValidMcpAccessTokenTTLSeconds(*req.AccessTokenTTLSeconds) {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", "access_token_ttl_seconds must be between 60 and 600")
		}
		m.AccessTokenTTLSeconds = *req.AccessTokenTTLSeconds
	}
	if err := d.applyMcpExchangeSettings(c, m, req); err != nil {
		return err
	}
	if err := d.validateMcpResourceServer(c, m); err != nil {
		return err
	}
	if m.DPoPRequired == nil {
		required := tokenusecases.McpServerRequiresDPoP(c.Request().Context(), d.McpMetadataFetcher, m.Resource)
		m.DPoPRequired = &required
	}
	if err := d.McpResourceServerRepo.Save(c.Request().Context(), m); err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "mcp_resource_server", m.ID, nil, resourceImpact(m))
	return support.NoStoreJSON(c, http.StatusCreated, toMcpResourceServerResponse(m))
}

type mcpServerMetadataRequest struct {
	Resource string `json:"resource"`
}

type mcpServerMetadataResponse struct {
	Scopes []string `json:"scopes"`
}

// handleDiscoverAdminMcpServerMetadata は、MCP サーバーが公開するスコープを入力の候補として返す (REQ-OAUTH2-144)。
func (d Deps) handleDiscoverAdminMcpServerMetadata(c *echo.Context) error {
	r := contract.DiscoverAdminMcpServerMetadata{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req mcpServerMetadataRequest
	if err := support.DecodeStrictJSON(c.Request(), &req); err != nil || strings.TrimSpace(req.Resource) == "" {
		return r.Status400(c, contract.Problem("invalid_request", "resource is required."))
	}
	scopes, err := tokenusecases.DiscoverMcpServerScopes(c.Request().Context(), d.McpMetadataFetcher, strings.TrimSpace(req.Resource))
	if err != nil {
		return r.Status400(c, contract.Problem("mcp_server_metadata_invalid", "Could not read valid metadata from the MCP server."))
	}
	return r.Status200(c, contract.JSON(mcpServerMetadataResponse{Scopes: scopes}))
}

func (d Deps) handleUpdateAdminMcpResourceServer(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	tenantID := support.RequestTenantID(c)
	existing, err := d.McpResourceServerRepo.FindByID(c.Request().Context(), tenantID, c.Param("id"))
	if err != nil {
		return err
	}
	if existing == nil {
		return support.WriteProblem(c, http.StatusNotFound, "resource_server_not_found", "The MCP resource server does not exist.")
	}
	var req mcpResourceServerRequest
	if err := support.DecodeStrictJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	before := resourceImpact(existing)
	if req.ScopeHints != nil {
		existing.ScopeHints = req.ScopeHints
	}
	// resource (canonical URI) は不変 — 発行済みトークンの aud 意味が変わるため更新不可。
	expectedUpdatedAt := existing.UpdatedAt
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Scopes != nil {
		existing.Scopes = req.Scopes
	}
	if req.State != "" {
		existing.State = req.State
	}
	if req.AccessTokenTTLSeconds != nil {
		if !oauthdomain.ValidMcpAccessTokenTTLSeconds(*req.AccessTokenTTLSeconds) {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", "access_token_ttl_seconds must be between 60 and 600")
		}
		existing.AccessTokenTTLSeconds = *req.AccessTokenTTLSeconds
	}
	if req.DPoPRequired != nil {
		existing.DPoPRequired = req.DPoPRequired
	}
	if err := d.applyMcpExchangeSettings(c, existing, req); err != nil {
		return err
	}
	existing.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if !existing.UpdatedAt.After(expectedUpdatedAt) {
		existing.UpdatedAt = expectedUpdatedAt.Add(time.Microsecond)
	}
	if err := d.validateMcpResourceServer(c, existing); err != nil {
		return err
	}
	saved, err := d.McpResourceServerRepo.SaveIfUnchanged(c.Request().Context(), existing, expectedUpdatedAt)
	if err != nil {
		return err
	}
	if !saved {
		return support.WriteProblem(c, http.StatusConflict, "resource_server_conflict", "The resource server changed. Reload and retry.")
	}
	d.emitPermissionImpact(c, actor.ID, "mcp_resource_server", existing.ID, before, resourceImpact(existing))
	return support.NoStoreJSON(c, http.StatusOK, toMcpResourceServerResponse(existing))
}

func (d Deps) handleDeleteAdminMcpResourceServer(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	ctx, tenantID := c.Request().Context(), support.RequestTenantID(c)
	existing, err := d.McpResourceServerRepo.FindByID(ctx, tenantID, c.Param("id"))
	if err != nil {
		return err
	}
	if err := d.McpResourceServerRepo.Delete(ctx, tenantID, c.Param("id")); err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "mcp_resource_server", c.Param("id"), resourceImpact(existing), nil)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// applyMcpExchangeSettings は、承認とトークン交換の設定を登録へ写す (REQ-OAUTH2-143)。クライアントは変えたときだけ、
// 同じテナントの機密クライアントであることを確かめる。応答を書いたときは support.ErrResponseWritten を返す。
//
//status:follow
func (d Deps) applyMcpExchangeSettings(c *echo.Context, m *oauthdomain.McpResourceServer, req mcpResourceServerRequest) error {
	invalid := func(detail string) error {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", detail)
		return support.ErrResponseWritten
	}
	if len(req.Downstream) > 0 {
		var downstream *oauthdomain.McpDownstream
		decoder := json.NewDecoder(bytes.NewReader(req.Downstream))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&downstream); err != nil {
			return invalid("downstream must be an object with resource and scopes")
		}
		m.Downstream = downstream
	}
	if req.ClientID == nil || *req.ClientID == m.ClientID {
		return nil
	}
	m.ClientID = *req.ClientID
	if m.ClientID == "" {
		return nil
	}
	client, err := d.AdminClientRepo.FindByID(c.Request().Context(), m.TenantID, m.ClientID)
	if err != nil {
		return err
	}
	if client == nil || client.ClientType != spec.ClientConfidential {
		return invalid("client_id must name a confidential client of the tenant")
	}
	return nil
}

// validateMcpResourceServer は保存の前に登録を検証する。応答を書いたときは support.ErrResponseWritten を返す。
//
//status:follow
func (d Deps) validateMcpResourceServer(c *echo.Context, m *oauthdomain.McpResourceServer) error {
	if err := m.Validate(); err != nil {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", err.Error())
		return support.ErrResponseWritten
	}
	return nil
}
