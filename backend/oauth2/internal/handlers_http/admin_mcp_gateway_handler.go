// Gateway の登録の管理 API (REQ-OAUTH2-127)。接続先とは別の登録で、テナント境界に閉じる。
package handlers_http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	mcprules "github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

// mcpGatewayRequest は作成と更新の本文である。更新で省いた項目は変えない。
type mcpGatewayRequest struct {
	Hosting      *oauthdomain.McpGatewayHosting       `json:"hosting"`
	Name         *string                              `json:"name"`
	ClientID     *string                              `json:"client_id"`
	Upstreams    *[]mcpGatewayUpstreamRequest         `json:"upstreams"`
	Aggregations *[]oauthdomain.McpGatewayAggregation `json:"aggregations"`
}

// mcpGatewayUpstreamRequest は上流の本文である。gateway_rules は API では tools と読み取り専用の version を持ち、
// 保存はツール名から規則への対応だけを持つ (REQ-OAUTH2-123)。
type mcpGatewayUpstreamRequest struct {
	Path             string                     `json:"path"`
	ResourceServerID string                     `json:"resource_server_id"`
	UpstreamURL      string                     `json:"upstream_url"`
	Authentication   string                     `json:"authentication"`
	ConnectorID      string                     `json:"connector_id"`
	REST             *mcp.RESTConfig            `json:"rest"`
	AllowedOrigins   []string                   `json:"allowed_origins"`
	GatewayRules     json.RawMessage            `json:"gateway_rules"`
	Downstream       *oauthdomain.McpDownstream `json:"downstream"`
}

type gatewayRulesRequest struct {
	Tools map[string]json.RawMessage `json:"tools"`
	// Version は応答の値を送り返す画面のために受け、読まない。
	Version string `json:"version"`
}

func (r mcpGatewayUpstreamRequest) domain() (oauthdomain.McpGatewayUpstream, error) {
	upstream := oauthdomain.McpGatewayUpstream{
		Path: r.Path, ResourceServerID: r.ResourceServerID, UpstreamURL: r.UpstreamURL, Authentication: r.Authentication,
		ConnectorID: r.ConnectorID, REST: r.REST, AllowedOrigins: r.AllowedOrigins, Downstream: r.Downstream,
	}
	if len(r.GatewayRules) == 0 || string(r.GatewayRules) == "null" {
		return upstream, nil
	}
	var input gatewayRulesRequest
	decoder := json.NewDecoder(bytes.NewReader(r.GatewayRules))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return upstream, fmt.Errorf("upstream %q gateway_rules: %w", r.Path, err)
	}
	upstream.GatewayRules = make(map[string]mcprules.ToolRule, len(input.Tools))
	for _, name := range slices.Sorted(maps.Keys(input.Tools)) {
		var rule mcprules.ToolRule
		decoder := json.NewDecoder(bytes.NewReader(input.Tools[name]))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&rule); err != nil {
			return upstream, fmt.Errorf("upstream %q gateway_rules.tools[%q]: %w", r.Path, name, err)
		}
		upstream.GatewayRules[name] = rule
	}
	return upstream, nil
}

// authentications は本文の上流の認証の方式を返す。
func (r mcpGatewayRequest) authentications() []string {
	if r.Upstreams == nil {
		return nil
	}
	methods := make([]string, len(*r.Upstreams))
	for i, upstream := range *r.Upstreams {
		methods[i] = upstream.Authentication
	}
	return methods
}

// requireConnectorScope は、外部サービスの資格情報の送信先を決める上流の保存に connectors:write を求める
// (REQ-OAUTH2-127)。コネクタを変えられない API アクセストークンに、送信先だけを変えさせないためである。
func requireConnectorScope(requireScope func(string) error, authentications ...string) error {
	if !slices.Contains(authentications, "upstream_oauth") {
		return nil
	}
	return requireScope("connectors:write")
}

// apply は本文の項目を Gateway へ写す。配置方法は作成でだけ写す。
func (r mcpGatewayRequest) apply(g *oauthdomain.McpGateway) error {
	if r.Name != nil {
		g.Name = *r.Name
	}
	if r.ClientID != nil {
		g.ClientID = *r.ClientID
	}
	if r.Upstreams != nil {
		upstreams := make([]oauthdomain.McpGatewayUpstream, 0, len(*r.Upstreams))
		for _, input := range *r.Upstreams {
			upstream, err := input.domain()
			if err != nil {
				return err
			}
			upstreams = append(upstreams, upstream)
		}
		g.Upstreams = upstreams
	}
	if r.Aggregations != nil {
		g.Aggregations = *r.Aggregations
	}
	return nil
}

type mcpGatewayUpstreamResponse struct {
	Path             string                     `json:"path"`
	ResourceServerID string                     `json:"resource_server_id"`
	Resource         string                     `json:"resource"`
	UpstreamURL      string                     `json:"upstream_url,omitempty"`
	Authentication   string                     `json:"authentication,omitempty"`
	ConnectorID      string                     `json:"connector_id,omitempty"`
	REST             *mcp.RESTConfig            `json:"rest,omitempty"`
	AllowedOrigins   []string                   `json:"allowed_origins,omitempty"`
	GatewayRules     *gatewayRulesResponse      `json:"gateway_rules,omitempty"`
	Downstream       *oauthdomain.McpDownstream `json:"downstream,omitempty"`
}

type mcpGatewayAggregationResponse struct {
	oauthdomain.McpGatewayAggregation
	Resource string `json:"resource"`
}

type mcpGatewayResponse struct {
	TenantID       string                          `json:"tenant_id"`
	ID             string                          `json:"id"`
	Name           string                          `json:"name"`
	Hosting        oauthdomain.McpGatewayHosting   `json:"hosting"`
	ClientID       string                          `json:"client_id"`
	Upstreams      []mcpGatewayUpstreamResponse    `json:"upstreams"`
	Aggregations   []mcpGatewayAggregationResponse `json:"aggregations"`
	GatewayDPoPJWK map[string]any                  `json:"gateway_dpop_jwk,omitempty"`
	CreatedAt      time.Time                       `json:"created_at"`
	UpdatedAt      time.Time                       `json:"updated_at"`
}

// toMcpGatewayResponse は Gateway の外部形を返す。resources は接続先の ID から resource への対応で、
// 削除の競合で見つからない接続先の resource は空になる。
func toMcpGatewayResponse(g *oauthdomain.McpGateway, resources map[string]string) mcpGatewayResponse {
	response := mcpGatewayResponse{
		TenantID: g.TenantID, ID: g.ID, Name: g.Name, Hosting: g.Hosting, ClientID: g.ClientID,
		Upstreams:    make([]mcpGatewayUpstreamResponse, len(g.Upstreams)),
		Aggregations: make([]mcpGatewayAggregationResponse, len(g.Aggregations)),
		CreatedAt:    g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
	for i, u := range g.Upstreams {
		out := mcpGatewayUpstreamResponse{
			Path: u.Path, ResourceServerID: u.ResourceServerID, Resource: resources[u.ResourceServerID],
			UpstreamURL: u.UpstreamURL, Authentication: u.Authentication, ConnectorID: u.ConnectorID, REST: u.REST,
			AllowedOrigins: u.AllowedOrigins, Downstream: u.Downstream,
		}
		// 保存した規則は検証を通っている。読めなければ版を示さず、規則も示さない。
		if g.IsManaged() {
			if set, err := u.Rules(); err == nil {
				out.GatewayRules = &gatewayRulesResponse{Tools: set.Tools(), Version: set.Version()}
			}
		}
		response.Upstreams[i] = out
	}
	for i, a := range g.Aggregations {
		response.Aggregations[i] = mcpGatewayAggregationResponse{McpGatewayAggregation: a, Resource: resources[a.ResourceServerID]}
	}
	return response
}

func (d Deps) handleListAdminMcpGateways(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx, tenantID := c.Request().Context(), support.RequestTenantID(c)
	gateways, err := d.McpGatewayRepo.ListAll(ctx, tenantID)
	if err != nil {
		return err
	}
	slices.SortFunc(gateways, func(a, b *oauthdomain.McpGateway) int { return strings.Compare(a.Name, b.Name) })
	resources, err := d.mcpResourcesOf(ctx, tenantID)
	if err != nil {
		return err
	}
	out := make([]mcpGatewayResponse, len(gateways))
	for i, g := range gateways {
		// 一覧は鍵を示さない。鍵の提供元の障害で一覧まで読めなくしない。
		out[i] = toMcpGatewayResponse(g, resources)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"gateways": out})
}

func (d Deps) handleGetAdminMcpGateway(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	g, err := d.McpGatewayRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), c.Param("id"))
	if err != nil {
		return err
	}
	if g == nil {
		return writeMcpGatewayNotFound(c)
	}
	return d.writeMcpGateway(c, http.StatusOK, g)
}

func (d Deps) handleCreateAdminMcpGateway(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	_, requireScope, err := d.RequireAdminWithScopeCheck(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req mcpGatewayRequest
	if err := support.DecodeStrictJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if err := requireConnectorScope(requireScope, req.authentications()...); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if req.Hosting == nil || req.ClientID == nil {
		return writeInvalidMcpGateway(c, "hosting and client_id are required.")
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	g := &oauthdomain.McpGateway{
		TenantID: support.RequestTenantID(c), ID: id, Hosting: *req.Hosting,
		Upstreams: []oauthdomain.McpGatewayUpstream{}, Aggregations: []oauthdomain.McpGatewayAggregation{},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := req.apply(g); err != nil {
		return writeInvalidMcpGateway(c, err.Error())
	}
	if err := d.validateMcpGateway(c, g, unsavedMcpRelay{}); err != nil {
		return err
	}
	if err := d.McpGatewayRepo.Create(c.Request().Context(), g); errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) {
		return writeInvalidMcpGateway(c, mcpGatewayBindingTakenMessage)
	} else if err != nil {
		return err
	}
	return d.writeMcpGateway(c, http.StatusCreated, g)
}

func (d Deps) handleUpdateAdminMcpGateway(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	_, requireScope, err := d.RequireAdminWithScopeCheck(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	existing, err := d.McpGatewayRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), c.Param("id"))
	if err != nil {
		return err
	}
	if existing == nil {
		return writeMcpGatewayNotFound(c)
	}
	var req mcpGatewayRequest
	if err := support.DecodeStrictJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if err := requireConnectorScope(requireScope, req.authentications()...); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if req.Hosting != nil && *req.Hosting != existing.Hosting {
		return writeInvalidMcpGateway(c, "hosting is immutable.")
	}
	g := existing.Clone()
	if err := req.apply(&g); err != nil {
		return writeInvalidMcpGateway(c, err.Error())
	}
	expectedUpdatedAt := existing.UpdatedAt
	g.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if !g.UpdatedAt.After(expectedUpdatedAt) {
		g.UpdatedAt = expectedUpdatedAt.Add(time.Microsecond)
	}
	if err := d.validateMcpGateway(c, &g, unsavedMcpRelay{}); err != nil {
		return err
	}
	saved, err := d.McpGatewayRepo.UpdateIfUnchanged(c.Request().Context(), &g, expectedUpdatedAt)
	switch {
	case errors.Is(err, oauthports.ErrMcpGatewayBindingTaken):
		return writeInvalidMcpGateway(c, mcpGatewayBindingTakenMessage)
	case err != nil:
		return err
	case !saved:
		return support.WriteProblem(c, http.StatusConflict, "mcp_gateway_conflict", "The gateway changed. Reload and retry.")
	}
	return d.writeMcpGateway(c, http.StatusOK, &g)
}

func (d Deps) handleDeleteAdminMcpGateway(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if err := d.McpGatewayRepo.Delete(c.Request().Context(), support.RequestTenantID(c), c.Param("id")); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

const mcpGatewayBindingTakenMessage = "client_id, a managed path, or a resource server is already used by another gateway."

// validateMcpGateway は登録を検証し、マネージド型の専用鍵を用意する。応答を書いたときは support.ErrResponseWritten を返す。
//
//status:follow
func (d Deps) validateMcpGateway(c *echo.Context, g *oauthdomain.McpGateway, unsaved unsavedMcpRelay) error {
	// 長さの違反は汎用 API の 422 へ渡し、CEL の構文や組み合わせの 400 と分ける (REQ-OAUTH2-123)。
	for i, upstream := range g.Upstreams {
		for _, name := range slices.Sorted(maps.Keys(upstream.GatewayRules)) {
			rule := upstream.GatewayRules[name]
			for _, field := range []struct{ name, value string }{
				{"deny_when", rule.DenyWhen},
				{"require_approval_when", rule.RequireApprovalWhen},
			} {
				contractField := fmt.Sprintf("upstreams[%d].gateway_rules.tools.%s.%s", i, name, field.name)
				if err := spec.CheckMaxChars(contractField, field.value, mcprules.MaxExpressionChars); err != nil {
					return err
				}
			}
		}
	}
	if err := g.Validate(); err != nil {
		return writeInvalidMcpGateway(c, err.Error())
	}
	ctx := c.Request().Context()
	if problem, err := d.mcpGatewayBindingProblem(ctx, support.RequestIssuer(c, d.Issuer), g, unsaved); err != nil {
		return err
	} else if problem != "" {
		return writeInvalidMcpGateway(c, problem)
	}
	if g.IsManaged() {
		if err := d.provisionMcpGatewayKey(ctx, g.ID); err != nil {
			return writeGatewayKeyUnavailable(c)
		}
	}
	return nil
}

// mcpGatewayBindingProblem は、テナントの中で決まる条件を確かめ、満たさなければ理由を返す (REQ-OAUTH2-091、
// REQ-OAUTH2-127)。同時の保存が破る一意性は保存が拒む。
func (d Deps) mcpGatewayBindingProblem(ctx context.Context, issuer string, g *oauthdomain.McpGateway, unsaved unsavedMcpRelay) (string, error) {
	canExchange := unsaved.client
	if !unsaved.client {
		client, err := d.ClientRepo.FindByID(ctx, g.TenantID, g.ClientID)
		if err != nil {
			return "", err
		}
		if client == nil || client.ClientType != spec.ClientConfidential {
			return "client_id must name a confidential client of this tenant.", nil
		}
		if bound, err := d.McpGatewayRepo.FindByClientID(ctx, g.TenantID, g.ClientID); err != nil {
			return "", err
		} else if bound != nil && bound.ID != g.ID {
			return "client_id is already bound to another gateway.", nil
		}
		canExchange = slices.Contains(client.GrantTypes, spec.GrantTokenExchange)
	}
	servers := map[string]*oauthdomain.McpResourceServer{}
	for _, id := range g.ResourceServerIDs() {
		if server := unsaved.find(func(s *oauthdomain.McpResourceServer) bool { return s.ID == id }); server != nil {
			servers[id] = server
			continue
		}
		server, err := d.McpResourceServerRepo.FindByID(ctx, g.TenantID, id)
		if err != nil {
			return "", err
		}
		if server != nil {
			servers[id] = server
		}
		if other, err := d.McpGatewayRepo.FindByResourceServer(ctx, g.TenantID, id); err != nil {
			return "", err
		} else if other != nil && other.ID != g.ID {
			return fmt.Sprintf("resource server %q is already used by another gateway.", id), nil
		}
	}
	if err := g.ValidateResourceServers(issuer, servers); err != nil {
		return err.Error(), nil //nolint:nilerr // 入力の検証結果を管理 API の 400 応答へ写す。
	}
	if !g.IsManaged() {
		return "", nil
	}
	for _, path := range g.Paths() {
		if other, err := d.McpGatewayRepo.FindManagedByPath(ctx, g.TenantID, path); err != nil {
			return "", err
		} else if other != nil && other.ID != g.ID {
			return fmt.Sprintf("path %q is already used by another managed gateway.", path), nil
		}
	}
	for _, upstream := range g.Upstreams {
		if upstream.Authentication != "token_exchange" {
			continue
		}
		if !canExchange {
			return "The gateway client must declare the token exchange grant.", nil
		}
		target := unsaved.find(func(s *oauthdomain.McpResourceServer) bool { return s.Resource == upstream.UpstreamURL })
		if target == nil {
			var err error
			if target, err = d.McpResourceServerRepo.FindByResource(ctx, g.TenantID, upstream.UpstreamURL); err != nil {
				return "", err
			}
		}
		if target == nil || !target.IsActive() || slices.Contains(g.ResourceServerIDs(), target.ID) {
			return fmt.Sprintf("upstream %q: upstream_url must name an active resource of this tenant.", upstream.Path), nil
		}
	}
	return "", nil
}

// mcpResourcesOf はテナントの接続先の ID から resource への対応を返す。
func (d Deps) mcpResourcesOf(ctx context.Context, tenantID string) (map[string]string, error) {
	servers, err := d.McpResourceServerRepo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	resources := make(map[string]string, len(servers))
	for _, server := range servers {
		resources[server.ID] = server.Resource
	}
	return resources, nil
}

func (d Deps) writeMcpGateway(c *echo.Context, status int, g *oauthdomain.McpGateway) error {
	ctx := c.Request().Context()
	resources, err := d.mcpResourcesOf(ctx, g.TenantID)
	if err != nil {
		return err
	}
	response := toMcpGatewayResponse(g, resources)
	if g.IsManaged() {
		key, err := d.mcpGatewayKey(ctx, g.ID)
		if err != nil {
			return writeGatewayKeyUnavailable(c)
		}
		response.GatewayDPoPJWK = key.PublicJWK
	}
	return support.NoStoreJSON(c, status, response)
}

func writeInvalidMcpGateway(c *echo.Context, detail string) error {
	_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_mcp_gateway", detail)
	return support.ErrResponseWritten
}

func writeMcpGatewayNotFound(c *echo.Context) error {
	return support.WriteProblem(c, http.StatusNotFound, "mcp_gateway_not_found", "The MCP gateway does not exist.")
}

func writeGatewayKeyUnavailable(c *echo.Context) error {
	_ = support.WriteProblem(c, http.StatusServiceUnavailable, "temporarily_unavailable", "The gateway signing key is unavailable.")
	return support.ErrResponseWritten
}
