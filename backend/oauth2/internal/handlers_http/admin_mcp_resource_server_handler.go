// MCP resource server 登録 (RFC 9728 / RFC 8707) の管理 API。
// AdminMcpResourcesManage で保護され、テナント境界に閉じる。
package handlers_http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type mcpResourceServerRequest struct {
	ScopeHints map[string]*oauthdomain.PermissionImpact `json:"scope_hints"`
	Resource   string                                   `json:"resource"`
	Name       string                                   `json:"name"`
	Scopes     []string                                 `json:"scopes"`
	State      oauthdomain.McpResourceServerState       `json:"state"`
	// AIApplicationIDs は省くと変えず、指定すると置き換える (REQ-OAUTH2-121)。
	AIApplicationIDs      *[]string `json:"ai_application_ids"`
	AccessTokenTTLSeconds *int32    `json:"access_token_ttl_seconds"`
	DPoPRequired          *bool     `json:"dpop_bound_access_tokens_required"`
	// Relay は IdMagic 経由で中継する上流で、作成でだけ受け付ける (REQ-OAUTH2-140)。
	Relay *mcpRelayRequest `json:"relay"`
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
		// 許可した AI アプリがない登録も null でなく空の配列で返す。
		"ai_application_ids": nonNilStrings(m.AIApplicationIDs),
		"state":              m.State,
		"created_at":         m.CreatedAt,
		"updated_at":         m.UpdatedAt,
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
		view, err := d.withoutDeletedAIApplications(c.Request().Context(), s)
		if err != nil {
			return err
		}
		out[i] = toMcpResourceServerResponse(view)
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
	response, err := d.mcpResourceServerResponse(c.Request().Context(), m)
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, response)
}

func (d Deps) handleCreateAdminMcpResourceServer(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, requireScope, err := d.RequireAdminWithScopeCheck(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	var req mcpResourceServerRequest
	if err := support.DecodeStrictJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if req.Relay != nil {
		if err := requireConnectorScope(requireScope, req.Relay.Authentication); err != nil {
			return d.WriteAdminAccessError(c, err)
		}
		if problem := req.Relay.connectorProblem(); problem != "" {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", problem)
		}
		if req.Resource != "" {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "resource cannot be combined with relay. The public URL is derived from relay.path.")
		}
		// 公開パスの誤りを、公開パスから作った resource の誤りとして示さない。
		if !oauthdomain.ValidMcpGatewayPath(req.Relay.Path) {
			return writeInvalidMcpGateway(c, "relay.path must be 1 to 63 lowercase letters, digits, or inner hyphens.")
		}
		req.Resource = oauthdomain.McpGatewayPublicURL(support.RequestIssuer(c, d.Issuer), req.Relay.Path)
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
	// スコープを省いた登録は空のスコープを持つ。Gateway が執行する構成でトークンが持つべきスコープは段階の
	// スコープだけである (REQ-OAUTH2-064)。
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
	if req.AIApplicationIDs != nil {
		m.AIApplicationIDs = *req.AIApplicationIDs
	}
	if req.AccessTokenTTLSeconds != nil {
		if !oauthdomain.ValidMcpAccessTokenTTLSeconds(*req.AccessTokenTTLSeconds) {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", "access_token_ttl_seconds must be between 60 and 600")
		}
		m.AccessTokenTTLSeconds = *req.AccessTokenTTLSeconds
	}
	if err := d.validateMcpResourceServer(c, m); err != nil {
		return err
	}
	if m.DPoPRequired == nil {
		// 中継の公開 URL は IdMagic 自身なので、宣言を読みに行かない (REQ-OAUTH2-137)。
		required := req.Relay == nil && tokenusecases.McpServerRequiresDPoP(c.Request().Context(), d.McpToolDiscovery, m.Resource)
		m.DPoPRequired = &required
	}
	if req.Relay != nil {
		err = d.saveMcpRelay(c, actor.ID, m, *req.Relay)
	} else {
		err = d.McpResourceServerRepo.Save(c.Request().Context(), m)
	}
	if err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "mcp_resource_server", m.ID, nil, resourceImpact(m))
	return d.writeMcpResourceServer(c, http.StatusCreated, m)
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
	if req.Relay != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "relay can only be set when the resource server is created. Edit the gateway instead.")
	}
	existing, err = d.withoutDeletedAIApplications(c.Request().Context(), existing)
	if err != nil {
		return err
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
	if req.AIApplicationIDs != nil {
		existing.AIApplicationIDs = *req.AIApplicationIDs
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
	return d.writeMcpResourceServer(c, http.StatusOK, existing)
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
	// Gateway の上流か集約が参照する接続先は消さない。PostgreSQL では参照の制約が同時の変更も拒む (REQ-OAUTH2-128)。
	inUse, err := d.McpGatewayRepo.FindByResourceServer(ctx, tenantID, c.Param("id"))
	if err != nil {
		return err
	}
	err = nil
	if inUse == nil {
		err = d.McpResourceServerRepo.Delete(ctx, tenantID, c.Param("id"))
	}
	if inUse != nil || errors.Is(err, oauthports.ErrMcpResourceServerInUse) {
		return support.WriteProblem(c, http.StatusConflict, "resource_server_in_use", "A gateway upstream or aggregation uses the resource server. Remove it from the gateway first.")
	}
	if err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "mcp_resource_server", c.Param("id"), resourceImpact(existing), nil)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// validateMcpResourceServer は保存の前に登録を検証する。応答を書いたときは support.ErrResponseWritten を返す。
//
//status:follow
func (d Deps) validateMcpResourceServer(c *echo.Context, m *oauthdomain.McpResourceServer) error {
	if err := m.Validate(); err != nil {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", err.Error())
		return support.ErrResponseWritten
	}
	if ok, err := d.knownAIApplications(c.Request().Context(), m); err != nil {
		return err
	} else if !ok {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", "ai_application_ids must name OIDC applications of the tenant.")
		return support.ErrResponseWritten
	}
	return nil
}

func (d Deps) writeMcpResourceServer(c *echo.Context, status int, m *oauthdomain.McpResourceServer) error {
	response, err := d.mcpResourceServerResponse(c.Request().Context(), m)
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, status, response)
}

// knownAIApplications は、許可する AI アプリがすべて同じテナントの OIDC のアプリケーションかを返す (REQ-OAUTH2-121)。
// Application の口がない配線では、AI アプリを使えないので、許可の指定を受け付けない。
func (d Deps) knownAIApplications(ctx context.Context, m *oauthdomain.McpResourceServer) (bool, error) {
	if len(m.AIApplicationIDs) == 0 {
		return true, nil
	}
	if d.AIApplications.Gate == nil {
		return false, nil
	}
	found, err := d.AIApplications.Gate.OIDCApplicationIDs(ctx, m.TenantID, m.AIApplicationIDs)
	if err != nil {
		return false, err
	}
	return len(found) == len(m.AIApplicationIDs), nil
}

// withoutDeletedAIApplications は、削除したアプリケーションを許可の一覧から除いた登録を返す (REQ-OAUTH2-121)。
// 更新は、この結果を元に保存するので、削除したアプリケーションの ID が更新を拒ませることはない。
func (d Deps) withoutDeletedAIApplications(ctx context.Context, m *oauthdomain.McpResourceServer) (*oauthdomain.McpResourceServer, error) {
	if len(m.AIApplicationIDs) == 0 || d.AIApplications.Gate == nil {
		return m, nil
	}
	found, err := d.AIApplications.Gate.OIDCApplicationIDs(ctx, m.TenantID, m.AIApplicationIDs)
	if err != nil {
		return nil, err
	}
	view := *m
	view.AIApplicationIDs = nil
	for _, id := range m.AIApplicationIDs {
		if found[id] {
			view.AIApplicationIDs = append(view.AIApplicationIDs, id)
		}
	}
	return &view, nil
}

func (d Deps) mcpResourceServerResponse(ctx context.Context, m *oauthdomain.McpResourceServer) (map[string]any, error) {
	m, err := d.withoutDeletedAIApplications(ctx, m)
	if err != nil {
		return nil, err
	}
	return toMcpResourceServerResponse(m), nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
