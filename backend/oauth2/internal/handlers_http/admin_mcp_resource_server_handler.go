// MCP resource server 登録 (RFC 9728 / RFC 8707) の管理 API。
// AdminMcpResourcesManage で保護され、テナント境界に閉じる。
package handlers_http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	mcprules "github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type mcpResourceServerRequest struct {
	ScopeHints map[string]*oauthdomain.PermissionImpact `json:"scope_hints"`
	Resource   string                                   `json:"resource"`
	Name       string                                   `json:"name"`
	Scopes     []string                                 `json:"scopes"`
	// ClientID と AccessRules は、更新で省くと変えない (REQ-OAUTH2-064)。
	ClientID    *string                            `json:"client_id"`
	AccessRules []oauthdomain.ResourceAccessRule   `json:"access_rules"`
	State       oauthdomain.McpResourceServerState `json:"state"`
	Hosting     *hostedMcpConfigurationRequest     `json:"hosting"`
	// Downstream は省くと変えず、null なら除く (REQ-OAUTH2-117)。
	Downstream json.RawMessage `json:"downstream"`
	// AIApplicationIDs は省くと変えず、指定すると置き換える (REQ-OAUTH2-121)。
	AIApplicationIDs *[]string `json:"ai_application_ids"`
}

// hostedMcpConfigurationRequest は hosting の本文である。gateway_rules は API では tools と読み取り専用の version を持ち、
// 保存はツール名から規則への対応だけを持つ (REQ-OAUTH2-123)。
type hostedMcpConfigurationRequest struct {
	oauthdomain.HostedMcpConfiguration
	GatewayRules json.RawMessage `json:"gateway_rules"`
}

type gatewayRulesRequest struct {
	Tools map[string]json.RawMessage `json:"tools"`
	// Version は応答の値を送り返す画面のために受け、読まない。
	Version string `json:"version"`
}

func (r *hostedMcpConfigurationRequest) domain() (*oauthdomain.HostedMcpConfiguration, error) {
	if r == nil {
		return nil, nil //nolint:nilnil // hosting を省いた本文はマネージド型の設定を持たない。
	}
	hosting := r.HostedMcpConfiguration
	hosting.GatewayRules = nil
	if len(r.GatewayRules) > 0 {
		var input gatewayRulesRequest
		decoder := json.NewDecoder(bytes.NewReader(r.GatewayRules))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			return nil, fmt.Errorf("hosting.gateway_rules: %w", err)
		}
		hosting.GatewayRules = make(map[string]mcprules.ToolRule, len(input.Tools))
		for _, name := range slices.Sorted(maps.Keys(input.Tools)) {
			var rule mcprules.ToolRule
			decoder := json.NewDecoder(bytes.NewReader(input.Tools[name]))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&rule); err != nil {
				return nil, fmt.Errorf("hosting.gateway_rules.tools[%q]: %w", name, err)
			}
			hosting.GatewayRules[name] = rule
		}
	}
	return &hosting, nil
}

// applyDownstream は本文の downstream を登録へ写す。読めない値は不正な本文として扱う。
func (r mcpResourceServerRequest) applyDownstream(m *oauthdomain.McpResourceServer) bool {
	if r.Downstream == nil {
		return true
	}
	var downstream *oauthdomain.McpDownstream
	if err := json.Unmarshal(r.Downstream, &downstream); err != nil {
		return false
	}
	m.Downstream = downstream
	return true
}

func toMcpResourceServerResponse(m *oauthdomain.McpResourceServer) map[string]any {
	// 規則を持たない登録も null でなく空の配列で返す。
	accessRules := make([]resourceAccessRuleResponse, len(m.AccessRules))
	for i, rule := range m.AccessRules {
		accessRules[i] = toResourceAccessRuleResponse(rule)
	}
	response := map[string]any{
		"tenant_id":    m.TenantID,
		"id":           m.ID,
		"resource":     m.Resource,
		"name":         m.Name,
		"scopes":       m.Scopes,
		"access_rules": accessRules,
		// 許可した AI アプリがない登録も null でなく空の配列で返す。
		"ai_application_ids": nonNilStrings(m.AIApplicationIDs),
		"state":              m.State,
		"created_at":         m.CreatedAt,
		"updated_at":         m.UpdatedAt,
	}
	if len(m.ScopeHints) > 0 {
		response["scope_hints"] = toPermissionImpactResponses(m.ScopeHints)
	}
	if m.ClientID != "" {
		response["client_id"] = m.ClientID
	}
	if m.Hosting != nil {
		response["hosting"] = toHostedMcpConfigurationResponse(m.Hosting)
	}
	if m.Downstream != nil {
		response["downstream"] = m.Downstream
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
		return support.WriteProblem(c, http.StatusServiceUnavailable, "temporarily_unavailable", "The gateway signing key is unavailable.")
	}
	return support.NoStoreJSON(c, http.StatusOK, response)
}

// handleGetAdminMcpToolCatalog は最新のカタログを公開中のツールと別に返す (REQ-OAUTH2-087)。
func (d Deps) handleGetAdminMcpToolCatalog(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx, tenantID := c.Request().Context(), support.RequestTenantID(c)
	m, err := d.McpResourceServerRepo.FindByID(ctx, tenantID, c.Param("id"))
	if err != nil {
		return err
	}
	if m == nil {
		return support.WriteProblem(c, http.StatusNotFound, "resource_server_not_found", "The MCP resource server does not exist.")
	}
	response := map[string]any{"tools": []catalogToolResponse{}, "complete": false}
	catalog, err := d.McpToolCatalogRepo.Find(ctx, tenantID, m.ID)
	if err != nil {
		return err
	}
	if catalog != nil {
		response["tools"], response["complete"], response["received_at"] = toCatalogToolResponses(catalog.Tools), catalog.Complete, catalog.ReceivedAt
		if changes := catalog.Changes(); changes != nil {
			response["changes"] = toToolCatalogChangesResponse(changes)
		}
		if catalog.DownstreamResource != "" {
			response["downstream_resource"] = catalog.DownstreamResource
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, response)
}

// toolCatalogChangesResponse は TypeSpec の ToolCatalogChanges の形である。
type toolCatalogChangesResponse struct {
	ChangedAt time.Time                         `json:"changed_at"`
	Added     []string                          `json:"added"`
	Removed   []string                          `json:"removed"`
	Modified  []catalogToolModificationResponse `json:"modified"`
}

type catalogToolModificationResponse struct {
	Name     string              `json:"name"`
	Fields   []string            `json:"fields"`
	Previous catalogToolResponse `json:"previous"`
}

func toToolCatalogChangesResponse(changes *oauthdomain.ToolCatalogChanges) toolCatalogChangesResponse {
	modified := make([]catalogToolModificationResponse, len(changes.Modified))
	for index, tool := range changes.Modified {
		modified[index] = catalogToolModificationResponse{Name: tool.Name, Fields: tool.Fields, Previous: toCatalogToolResponse(tool.Previous)}
	}
	return toolCatalogChangesResponse{ChangedAt: changes.ChangedAt, Added: changes.Added, Removed: changes.Removed, Modified: modified}
}

// defaultMcpScope は、スコープを省いた登録に補う唯一のスコープである。Gateway が執行する構成では
// スコープは IdMagic の中だけの認証上限なので、管理者に名前を考えさせない (REQ-OAUTH2-064)。
const defaultMcpScope = "mcp"

func (d Deps) handleCreateAdminMcpResourceServer(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	var req mcpResourceServerRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	hosting, err := req.Hosting.domain()
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", err.Error())
	}
	if req.Hosting == nil && strings.TrimSpace(req.Resource) == "" {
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
	if req.Hosting != nil {
		req.Resource = support.TenantURL(c, "/mcp/"+id, d.Issuer)
	}
	now := time.Now().UTC()
	state := req.State
	if state == "" {
		state = oauthdomain.McpResourceServerActive
	}
	scopes := req.Scopes
	if len(scopes) == 0 {
		scopes = []string{defaultMcpScope}
	}
	m := &oauthdomain.McpResourceServer{
		ScopeHints: req.ScopeHints,
		TenantID:   tenantID, ID: id, Resource: req.Resource,
		Name: req.Name, Scopes: scopes, AccessRules: req.AccessRules, State: state, Hosting: hosting,
		CreatedAt: now, UpdatedAt: now,
	}
	if req.ClientID != nil {
		m.ClientID = *req.ClientID
	}
	if req.AIApplicationIDs != nil {
		m.AIApplicationIDs = *req.AIApplicationIDs
	}
	if !req.applyDownstream(m) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if err := prepareMcpToolIDs(m.AccessRules, nil); err != nil {
		return err
	}
	if err := d.saveValidatedMcpResourceServer(c, m, nil); err != nil {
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
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	existing, err = d.withoutDeletedAIApplications(c.Request().Context(), existing)
	if err != nil {
		return err
	}
	before := resourceImpact(existing)
	if req.ScopeHints != nil {
		existing.ScopeHints = req.ScopeHints
	}
	if req.Hosting != nil && existing.Hosting == nil || (existing.Hosting != nil && req.Resource != "" && req.Resource != existing.Resource) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", "The hosting mode and public URL are immutable.")
	}
	if req.Hosting != nil {
		hosting, err := req.Hosting.domain()
		if err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", err.Error())
		}
		existing.Hosting = hosting
	}
	// resource (canonical URI) は不変 — 発行済みトークンの aud 意味が変わるため更新不可。
	expectedUpdatedAt := existing.UpdatedAt
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Scopes != nil {
		existing.Scopes = req.Scopes
	}
	if req.ClientID != nil {
		existing.ClientID = *req.ClientID
	}
	if req.AccessRules != nil {
		if err := prepareMcpToolIDs(req.AccessRules, existing.AccessRules); err != nil {
			return err
		}
		existing.AccessRules = req.AccessRules
	}
	if req.State != "" {
		existing.State = req.State
	}
	if req.AIApplicationIDs != nil {
		existing.AIApplicationIDs = *req.AIApplicationIDs
	}
	if !req.applyDownstream(existing) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	existing.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if !existing.UpdatedAt.After(expectedUpdatedAt) {
		existing.UpdatedAt = expectedUpdatedAt.Add(time.Microsecond)
	}
	if err := d.saveValidatedMcpResourceServer(c, existing, &expectedUpdatedAt); err != nil {
		return err
	}
	d.emitPermissionImpact(c, actor.ID, "mcp_resource_server", existing.ID, before, resourceImpact(existing))
	return d.writeMcpResourceServer(c, http.StatusOK, existing)
}

// 同名の公開中ツールは識別を保つ。削除・改名後の再登録には必ず新しい識別を発行し、
// 古い割当を再有効化しない。本文の ID と割当参照は信頼しない。
func prepareMcpToolIDs(rules, previous []oauthdomain.ResourceAccessRule) error {
	ids := map[string]string{}
	for _, rule := range previous {
		if rule.Tool != nil {
			ids[rule.Tool.Name] = rule.Tool.ID
		}
	}
	for i := range rules {
		if rules[i].Tool == nil {
			continue
		}
		id := ids[rules[i].Tool.Name]
		if id == "" {
			var err error
			id, err = spec.NewUUIDv4()
			if err != nil {
				return err
			}
		}
		rules[i].Tool.ID = id
	}
	return nil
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
	// PostgreSQL は外部キーで消すが、メモリの保存先にも同じ結果を保証する。
	// カタログの保存先を配線しない構成には消すカタログもない。
	if d.McpToolCatalogRepo != nil {
		if err := d.McpToolCatalogRepo.Delete(ctx, tenantID, c.Param("id")); err != nil {
			return err
		}
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) saveValidatedMcpResourceServer(c *echo.Context, m *oauthdomain.McpResourceServer, expectedUpdatedAt *time.Time) error {
	// 長さの違反は汎用 API の 422 へ渡し、CEL の構文や組み合わせの 400 と分ける (REQ-OAUTH2-123)。
	if m.Hosting != nil {
		for _, name := range slices.Sorted(maps.Keys(m.Hosting.GatewayRules)) {
			rule := m.Hosting.GatewayRules[name]
			for _, field := range []struct{ name, value string }{
				{"deny_when", rule.DenyWhen},
				{"require_approval_when", rule.RequireApprovalWhen},
			} {
				if err := spec.CheckMaxChars("hosting.gateway_rules.tools."+name+"."+field.name, field.value, mcprules.MaxExpressionChars); err != nil {
					return err
				}
			}
		}
	}
	if err := m.Validate(); err != nil {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", err.Error())
		return support.ErrResponseWritten
	}
	if problem, err := d.resourceServerClientProblem(c.Request().Context(), m); err != nil {
		return err
	} else if problem != "" {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", problem)
		return support.ErrResponseWritten
	}
	if ok, err := d.knownAIApplications(c.Request().Context(), m); err != nil {
		return err
	} else if !ok {
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_resource_server", "ai_application_ids must name OIDC applications of the tenant.")
		return support.ErrResponseWritten
	}
	if m.Hosting != nil {
		if err := d.provisionMcpGatewayKey(c.Request().Context(), m.ID); err != nil {
			_ = support.WriteProblem(c, http.StatusServiceUnavailable, "temporarily_unavailable", "The gateway signing key is unavailable.")
			return support.ErrResponseWritten
		}
	}
	if expectedUpdatedAt == nil {
		return d.McpResourceServerRepo.Save(c.Request().Context(), m)
	}
	saved, err := d.McpResourceServerRepo.SaveIfUnchanged(c.Request().Context(), m, *expectedUpdatedAt)
	if err != nil {
		return err
	}
	if !saved {
		_ = support.WriteProblem(c, http.StatusConflict, "resource_server_conflict", "The resource server changed. Reload and retry.")
		return support.ErrResponseWritten
	}
	return nil
}

// resourceServerClientProblem は、評価用に束縛するクライアントがテナントの機密クライアントで、
// 別の登録に束縛されていないことを確かめる (REQ-OAUTH2-064)。
func (d Deps) resourceServerClientProblem(ctx context.Context, m *oauthdomain.McpResourceServer) (string, error) {
	if m.ClientID == "" {
		return "", nil
	}
	client, err := d.ClientRepo.FindByID(ctx, m.TenantID, m.ClientID)
	if err != nil {
		return "", err
	}
	if client == nil || client.ClientType != spec.ClientConfidential {
		return "client_id must name a confidential client of this tenant.", nil
	}
	bound, err := d.McpResourceServerRepo.FindByClientID(ctx, m.TenantID, m.ClientID)
	if err != nil {
		return "", err
	}
	if bound != nil && bound.ID != m.ID {
		return "client_id is already bound to another resource server.", nil
	}
	if m.Hosting != nil && m.Hosting.Authentication == "token_exchange" {
		if !slices.Contains(client.GrantTypes, spec.GrantType("urn:ietf:params:oauth:grant-type:token-exchange")) {
			return "The evaluation client must declare the token exchange grant.", nil
		}
		upstream, err := d.McpResourceServerRepo.FindByResource(ctx, m.TenantID, m.Hosting.UpstreamURL)
		if err != nil {
			return "", err
		}
		if upstream == nil || !upstream.IsActive() || upstream.ID == m.ID {
			return "upstream_url must name an active resource of this tenant.", nil
		}
	}
	return "", nil
}

func (d Deps) writeMcpResourceServer(c *echo.Context, status int, m *oauthdomain.McpResourceServer) error {
	response, err := d.mcpResourceServerResponse(c.Request().Context(), m)
	if err != nil {
		return support.WriteProblem(c, http.StatusServiceUnavailable, "temporarily_unavailable", "The gateway signing key is unavailable.")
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
	response := toMcpResourceServerResponse(m)
	if m.Hosting != nil {
		key, err := d.mcpGatewayKey(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		response["gateway_dpop_jwk"] = key.PublicJWK
	}
	return response, nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
