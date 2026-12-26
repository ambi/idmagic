package handlers_http

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"

	"github.com/labstack/echo/v5"
)

const (
	// aggregatedToolsListPages は集約の一覧で上流ごとにたどるページの上限である (REQ-OAUTH2-130)。
	aggregatedToolsListPages = 10
	// aggregatedToolNameChars は集約で示すツール名の上限で、超える名前のツールは一覧から除く。
	aggregatedToolNameChars = rules.MaxToolNameChars
)

// handleAggregatedMcp は集約の公開 URL への要求を扱う (REQ-OAUTH2-130、REQ-OAUTH2-131)。
func (d Deps) handleAggregatedMcp(c *echo.Context, route *hostedMcpRoute, call hostedMcpCall) error {
	message := call.message
	switch message.Method {
	case mcp.MethodToolsCall:
		return d.relayAggregatedToolsCall(c, route, call)
	case mcp.MethodToolsList, "server/discover", "initialize", "ping":
	default:
		return hostedMcpRPCError(c, http.StatusOK, message.ID, mcp.CodeMethodNotFound, "method not found")
	}
	if message.Method == mcp.MethodToolsList && message.HasCursor {
		return hostedMcpRPCError(c, http.StatusOK, message.ID, mcp.CodeInvalidParams, "the aggregated tool list has no pages")
	}
	// 集約の接続先で方法を評価する。集約は規則を持たないので、規則の結果を添えない。
	ctx, cancel := context.WithTimeout(c.Request().Context(), hostedMcpTimeout)
	defer cancel()
	in := hostedMcpCall{
		gateway: call.gateway, server: route.server, presented: route.server, message: message, parameters: call.parameters,
		token: call.token, proof: call.proof, htu: call.htu,
	}
	decision, set, err := d.evaluateHostedMcp(ctx, in)
	if err != nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, message.ID, "authorization is unavailable", nil)
	}
	if !decision.Permitted {
		return d.writeHostedMcpDenied(c, in, decision, set)
	}
	if message.Method != mcp.MethodToolsList {
		return support.NoStoreJSON(c, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": message.ID, "result": aggregatedLocalResult(message.Method)})
	}
	call.verifiedCaller = decision.Caller
	tools := d.aggregatedToolsList(ctx, route, call)
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": message.ID, "result": map[string]any{
		"tools": tools, "ttlMs": 0, "cacheScope": "private",
	}})
}

// aggregatedLocalResult は集約が上流へ送らずに答える方法の結果である。能力は tools だけを示す。
func aggregatedLocalResult(method string) map[string]any {
	switch method {
	case "server/discover":
		return map[string]any{
			"resultType": "complete", "supportedVersions": []string{mcp.ProtocolVersion},
			"capabilities": map[string]any{"tools": map[string]any{}}, "ttlMs": 0, "cacheScope": "private",
			"_meta": map[string]any{"io.modelcontextprotocol/serverInfo": map[string]any{"name": "idmagic-mcp-aggregation", "version": "1"}},
		}
	case "initialize":
		return map[string]any{
			"protocolVersion": mcp.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "idmagic-mcp-aggregation", "version": "1"},
		}
	}
	return map[string]any{}
}

// aggregatedToolsList は載せた上流の一覧を並行して取得し、名前空間付きの一つの一覧に束ねる。失敗した上流と
// 不許可の上流のツールは除き、除いたことを応答に示さない (REQ-OAUTH2-130)。
func (d Deps) aggregatedToolsList(ctx context.Context, route *hostedMcpRoute, call hostedMcpCall) []json.RawMessage {
	members := slices.Clone(route.aggregation.Members)
	slices.SortFunc(members, func(a, b oauthdomain.McpGatewayAggregationMember) int {
		return strings.Compare(a.UpstreamPath, b.UpstreamPath)
	})
	results := make([][]json.RawMessage, len(members))
	var wg sync.WaitGroup
	for i, member := range members {
		wg.Go(func() {
			tools, err := d.memberToolsList(ctx, route, call, member)
			if err != nil {
				logging.Warn(ctx, "aggregated MCP upstream omitted from tools/list",
					"gateway_id", route.gateway.ID, "upstream_path", member.UpstreamPath, "reason", err.Error())
				return
			}
			results[i] = tools
		})
	}
	wg.Wait()
	tools := []json.RawMessage{}
	for _, listed := range results {
		tools = append(tools, listed...)
	}
	return tools
}

type aggregatedMemberError string

func (e aggregatedMemberError) Error() string { return string(e) }

// memberToolsList は一つの上流の一覧を、上流の評価と転送でページをたどって取得する。
func (d Deps) memberToolsList(ctx context.Context, route *hostedMcpRoute, call hostedMcpCall, member oauthdomain.McpGatewayAggregationMember) ([]json.RawMessage, error) {
	upstream, ok := route.gateway.Upstream(member.UpstreamPath)
	if !ok {
		return nil, aggregatedMemberError("upstream is not configured")
	}
	server, err := d.McpResourceServerRepo.FindByID(ctx, route.gateway.TenantID, upstream.ResourceServerID)
	if err != nil || server == nil || !server.IsActive() {
		return nil, aggregatedMemberError("upstream resource server is unavailable")
	}
	memberCall := call
	memberCall.upstream, memberCall.server, memberCall.presented = *upstream, server, route.server
	decision, set, err := d.evaluateHostedMcp(ctx, memberCall)
	if err != nil {
		return nil, aggregatedMemberError("authorization is unavailable")
	}
	if !decision.Permitted {
		return nil, aggregatedMemberError("authorization denied")
	}
	usable := strings.Fields(decision.Scope)
	keep := func(name string) bool {
		return member.Includes(name) && set.Permits(name, server.Scopes, usable) &&
			utf8.RuneCountInString(oauthdomain.McpGatewayToolName(member.UpstreamPath, name)) <= aggregatedToolNameChars
	}
	if upstream.REST != nil {
		selected, err := upstream.REST.Compile()
		if err != nil {
			return nil, aggregatedMemberError("REST tools are unavailable")
		}
		var tools []json.RawMessage
		for _, tool := range selected {
			if !keep(tool.Name) {
				continue
			}
			definition := tool.Definition()
			definition["name"] = oauthdomain.McpGatewayToolName(member.UpstreamPath, tool.Name)
			encoded, err := json.Marshal(definition)
			if err != nil {
				return nil, aggregatedMemberError("REST tool is invalid")
			}
			tools = append(tools, encoded)
		}
		return tools, nil
	}
	send, err := d.hostedMcpSender(ctx, memberCall, decision)
	if err != nil {
		return nil, aggregatedMemberError("upstream credentials are unavailable")
	}
	var tools []json.RawMessage
	body := call.body
	for range aggregatedToolsListPages {
		response, err := send(body, call.headers) //nolint:bodyclose // ToolsListPage が応答本文を読み取り、閉じる。
		if err != nil {
			return nil, aggregatedMemberError("upstream is unavailable")
		}
		listed, next, err := mcp.ToolsListPage(response, call.message.ID, keep)
		if err != nil {
			return nil, aggregatedMemberError("upstream tool list is not supported")
		}
		for _, definition := range listed {
			renamed, err := mcp.RenameTool(definition, oauthdomain.McpGatewayToolName(member.UpstreamPath, mcp.ToolName(definition)))
			if err != nil {
				return nil, aggregatedMemberError("upstream tool list is not supported")
			}
			tools = append(tools, renamed)
		}
		if next == nil {
			break
		}
		if body, err = mcp.WithToolsListCursor(call.body, *next); err != nil {
			return nil, aggregatedMemberError("upstream cursor is invalid")
		}
	}
	return tools, nil
}

// relayAggregatedToolsCall は名前空間から上流を決め、元の名前の要求を上流の評価と転送へ渡す (REQ-OAUTH2-131)。
func (d Deps) relayAggregatedToolsCall(c *echo.Context, route *hostedMcpRoute, call hostedMcpCall) error {
	message := call.message
	invalid := func() error {
		return hostedMcpRPCError(c, http.StatusOK, message.ID, mcp.CodeInvalidParams, "unknown tool")
	}
	path, tool, ok := oauthdomain.SplitMcpGatewayToolName(message.ToolName)
	if !ok {
		return invalid()
	}
	member, ok := route.aggregation.Member(path)
	if !ok || !member.Includes(tool) {
		return invalid()
	}
	upstream, ok := route.gateway.Upstream(path)
	if !ok {
		return invalid()
	}
	server, err := d.McpResourceServerRepo.FindByID(c.Request().Context(), route.gateway.TenantID, upstream.ResourceServerID)
	if err != nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, message.ID, "gateway is unavailable", nil)
	}
	if server == nil || !server.IsActive() {
		return invalid()
	}
	body, err := mcp.WithToolName(call.body, tool)
	if err != nil {
		return hostedMcpError(c, http.StatusBadRequest, message.ID, "invalid tool call", nil)
	}
	headers := call.headers.Clone()
	headers.Set("Mcp-Name", mcp.MirroredHeaderValue(tool))
	call.presentedToolName = message.ToolName
	call.message.ToolName = tool
	call.upstream, call.server, call.presented = *upstream, server, route.server
	call.body, call.headers = body, headers
	return d.relayHostedMcp(c, call)
}
