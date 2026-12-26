package handlers_http

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	mcprules "github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/security/safehttp"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

const (
	hostedMcpRequestLimit  = 1 << 20
	hostedMcpResponseLimit = 16 << 20
	hostedMcpTimeout       = 120 * time.Second
)

var errHostedMcpNotFound = errors.New("managed MCP resource not found")

// HostedMcpRuntime は同じ API のテナントの二つの入口で共有する転送予算を持つ。
type HostedMcpRuntime struct {
	client  *http.Client
	mu      sync.Mutex
	total   int
	tenants map[string]int
	// rules は保存した Gateway の規則を版ごとにコンパイルして保つ (REQ-OAUTH2-123)。
	rules mcprules.Cache
}

func NewHostedMcpRuntime(client *http.Client) *HostedMcpRuntime {
	if client == nil {
		client = safehttp.NewClient(safehttp.Config{DialTimeout: 5 * time.Second, TLSTimeout: 5 * time.Second, RequestTimeout: hostedMcpTimeout, ValidateURL: oauthdomain.ValidateMcpUpstreamURL})
	}
	cloned := *client
	cloned.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cloned.Timeout = hostedMcpTimeout
	return &HostedMcpRuntime{client: &cloned, tenants: make(map[string]int)}
}

// hostedMcpCapacity は、同時に処理する要求の上限に達したかを表す。
type hostedMcpCapacity int

const (
	hostedMcpAvailable hostedMcpCapacity = iota
	// hostedMcpGatewayFull は、ゲートウェイ全体の同時要求が上限に達したことを表す。
	hostedMcpGatewayFull
	// hostedMcpTenantFull は、テナントの同時要求が上限に達したことを表す。
	hostedMcpTenantFull
)

func (r *HostedMcpRuntime) acquire(tenant string) (func(), hostedMcpCapacity) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.total >= 64 {
		return nil, hostedMcpGatewayFull
	}
	if r.tenants[tenant] >= 8 {
		return nil, hostedMcpTenantFull
	}
	r.total++
	r.tenants[tenant]++
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.total--
		r.tenants[tenant]--
		if r.tenants[tenant] == 0 {
			delete(r.tenants, tenant)
		}
	}, hostedMcpAvailable
}

// hostedMcpRoute は公開パスから解決した、マネージド型の Gateway の上流か集約である (REQ-OAUTH2-092)。
type hostedMcpRoute struct {
	gateway *oauthdomain.McpGateway
	// server は公開パスの接続先で、resource が公開 URL である。
	server *oauthdomain.McpResourceServer
	// upstream と aggregation はどちらか一つだけを持つ。
	upstream    *oauthdomain.McpGatewayUpstream
	aggregation *oauthdomain.McpGatewayAggregation
}

func (d Deps) hostedMcpRoute(c *echo.Context) (*hostedMcpRoute, error) {
	if d.McpResourceServerRepo == nil || d.McpGatewayRepo == nil {
		return nil, tokenusecases.ErrResourceAccessNotConfigured
	}
	ctx, tenantID, path := c.Request().Context(), support.RequestTenantID(c), c.Param("path")
	if !oauthdomain.ValidMcpGatewayPath(path) {
		return nil, errHostedMcpNotFound
	}
	gateway, err := d.McpGatewayRepo.FindManagedByPath(ctx, tenantID, path)
	if err != nil {
		return nil, err
	}
	if gateway == nil || !gateway.IsManaged() {
		return nil, errHostedMcpNotFound
	}
	route := &hostedMcpRoute{gateway: gateway}
	var serverID string
	if upstream, ok := gateway.Upstream(path); ok {
		route.upstream, serverID = upstream, upstream.ResourceServerID
	} else if aggregation, ok := gateway.Aggregation(path); ok {
		route.aggregation, serverID = aggregation, aggregation.ResourceServerID
	} else {
		return nil, errHostedMcpNotFound
	}
	server, err := d.McpResourceServerRepo.FindByID(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	if server == nil || !server.IsActive() {
		return nil, errHostedMcpNotFound
	}
	route.server = server
	return route, nil
}

// allowsOrigin は Origin を受け入れるかを返す。集約の要求はどの上流へも届き得るので、載せたすべての上流が
// 許可する Origin だけを受け入れる。
func (r hostedMcpRoute) allowsOrigin(origin string) bool {
	if r.upstream != nil {
		return slices.Contains(r.upstream.AllowedOrigins, origin)
	}
	for _, member := range r.aggregation.Members {
		upstream, ok := r.gateway.Upstream(member.UpstreamPath)
		if !ok || !slices.Contains(upstream.AllowedOrigins, origin) {
			return false
		}
	}
	return true
}

func (d Deps) handleHostedMcpMetadata(c *echo.Context) error {
	route, err := d.hostedMcpRoute(c)
	if errors.Is(err, errHostedMcpNotFound) {
		return hostedMcpError(c, http.StatusNotFound, nil, "not found", nil)
	}
	if err != nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, nil, "metadata is unavailable", nil)
	}
	server := route.server
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"resource": server.Resource, "authorization_servers": []string{support.RequestIssuer(c, d.Issuer)},
		"scopes_supported": server.SupportedScopes(), "bearer_methods_supported": []string{"header"}, "dpop_signing_alg_values_supported": []string{"PS256", "ES256"},
		"dpop_bound_access_tokens_required": server.RequiresDPoP(),
	})
}

// RegisterHostedMcpPathMetadata は RFC 9728 の origin 直下の経路だけを追加する。
func RegisterHostedMcpPathMetadata(g *echo.Group, d Deps) {
	g.GET("/mcp/:path", d.handleHostedMcpMetadata)
}

// hostedMcpCall は一つの上流への評価と転送の入力である。集約を経た要求では presented が集約の接続先で、
// presentedToolName が MCP クライアントの示した名前空間付きのツール名である (REQ-OAUTH2-131)。
type hostedMcpCall struct {
	gateway           *oauthdomain.McpGateway
	upstream          oauthdomain.McpGatewayUpstream
	server            *oauthdomain.McpResourceServer
	presented         *oauthdomain.McpResourceServer
	presentedToolName string
	message           mcp.Message
	parameters        string
	token, proof      string
	verifiedCaller    *oauthports.IntrospectionResult
	htu               string
	body              []byte
	headers           http.Header
}

func (d Deps) handleHostedMcp(c *echo.Context) error {
	route, err := d.hostedMcpRoute(c)
	if errors.Is(err, errHostedMcpNotFound) {
		return hostedMcpError(c, http.StatusNotFound, nil, "not found", nil)
	}
	if err != nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, nil, "gateway is unavailable", nil)
	}
	server := route.server
	request := c.Request()
	if request.Method != http.MethodPost {
		c.Response().Header().Set("Allow", "POST")
		return hostedMcpError(c, http.StatusMethodNotAllowed, nil, "POST is required", nil)
	}
	if request.URL.RawQuery != "" || request.URL.ForceQuery {
		return hostedMcpError(c, http.StatusBadRequest, nil, "query parameters are not supported", nil)
	}
	if origins := request.Header.Values("Origin"); len(origins) > 1 || (len(origins) == 1 && !route.allowsOrigin(origins[0])) {
		return hostedMcpError(c, http.StatusForbidden, nil, "origin is not allowed", nil)
	}
	content, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	encodings := request.Header.Values("Content-Encoding")
	if err != nil || content != "application/json" || len(encodings) > 1 || (len(encodings) == 1 && !strings.EqualFold(encodings[0], "identity")) {
		return hostedMcpError(c, http.StatusUnsupportedMediaType, nil, "an uncompressed JSON request is required", nil)
	}
	if d.HostedMcp == nil || d.RateLimiter == nil || d.Emit == nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, nil, "gateway is unavailable", nil)
	}
	release, capacity := d.HostedMcp.acquire(server.TenantID)
	switch capacity {
	case hostedMcpGatewayFull:
		c.Response().Header().Set("Retry-After", "1")
		return hostedMcpError(c, http.StatusServiceUnavailable, nil, "gateway capacity exceeded", nil)
	case hostedMcpTenantFull:
		c.Response().Header().Set("Retry-After", "1")
		return hostedMcpError(c, http.StatusTooManyRequests, nil, "gateway capacity exceeded", nil)
	}
	defer release()
	budget, err := d.RateLimiter.AllowWithin(request.Context(), "managed_mcp", fmt.Sprintf("%q:%q", server.TenantID, server.ID), rlports.RateLimitPolicyConfig{MaxRequests: 60, WindowSeconds: 60}, time.Now().UTC())
	if err != nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, nil, "gateway is unavailable", nil)
	}
	if !budget.Allowed {
		c.Response().Header().Set("Retry-After", fmt.Sprint(budget.RetryAfterSeconds))
		return hostedMcpError(c, http.StatusTooManyRequests, nil, "request budget exceeded", nil)
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Response(), request.Body, hostedMcpRequestLimit))
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			return hostedMcpError(c, http.StatusRequestEntityTooLarge, nil, "request body too large", nil)
		}
		return hostedMcpError(c, http.StatusBadRequest, nil, "request body could not be read", nil)
	}
	message, violation := mcp.Inspect(request.Header.Values, body)
	if violation != nil {
		return hostedMcpRPCError(c, http.StatusBadRequest, violation.ID, violation.Code, violation.Message)
	}
	token, ok := hostedMcpToken(request.Header)
	proofs := request.Header.Values("DPoP")
	if !ok || len(proofs) > 1 || (len(proofs) == 1 && strings.Contains(proofs[0], ",")) {
		return d.hostedMcpChallenge(c, server, message.ID)
	}
	parameters, err := json.Marshal(message.Arguments)
	if err != nil {
		return hostedMcpError(c, http.StatusBadRequest, message.ID, "invalid operation arguments", nil)
	}
	if message.Arguments == nil {
		parameters = []byte("{}")
	}
	if len(parameters) > maxOperationParametersLength {
		return hostedMcpError(c, http.StatusForbidden, message.ID, "operation parameters too large", nil)
	}
	headers := http.Header{}
	for _, name := range []string{"Accept", "Content-Type", "Mcp-Protocol-Version", "Mcp-Method", "Mcp-Name", "Mcp-Session-Id"} {
		if value := request.Header.Get(name); value != "" {
			headers.Set(name, value)
		}
	}
	call := hostedMcpCall{
		gateway: route.gateway, server: server, presented: server, message: message, parameters: string(parameters),
		token: token, proof: request.Header.Get("DPoP"), htu: server.Resource, body: body, headers: headers,
	}
	if route.aggregation != nil {
		return d.handleAggregatedMcp(c, route, call)
	}
	if message.Method != mcp.MethodToolsCall && !slices.Contains([]string{"server/discover", "initialize", "notifications/initialized", "ping", "tools/list"}, message.Method) {
		return hostedMcpError(c, http.StatusNotFound, message.ID, "method not found", nil)
	}
	call.upstream = *route.upstream
	return d.relayHostedMcp(c, call)
}

// relayHostedMcp は一つの上流への要求を評価し、許可した要求を転送して応答を返す (REQ-OAUTH2-092)。
//
//status:follow
func (d Deps) relayHostedMcp(c *echo.Context, call hostedMcpCall) error {
	id := call.message.ID
	ctx, cancel := context.WithTimeout(c.Request().Context(), hostedMcpTimeout)
	defer cancel()
	var restTools []mcp.RESTTool
	var restRequest mcp.RESTRequest
	if call.upstream.REST != nil {
		var err error
		restTools, err = call.upstream.REST.Compile()
		if err != nil {
			return hostedMcpError(c, http.StatusServiceUnavailable, id, "gateway is unavailable", nil)
		}
		if call.message.Method == mcp.MethodToolsCall {
			index := slices.IndexFunc(restTools, func(tool mcp.RESTTool) bool { return tool.Name == call.message.ToolName })
			if index == -1 {
				return hostedMcpRPCError(c, http.StatusOK, id, mcp.CodeInvalidParams, "unknown tool")
			}
			restRequest, err = restTools[index].Request(call.upstream.UpstreamURL, call.message.Arguments)
			if err != nil {
				return hostedMcpRPCError(c, http.StatusOK, id, mcp.CodeInvalidParams, "invalid tool arguments")
			}
		}
	}
	decision, set, err := d.evaluateHostedMcp(ctx, call)
	if err != nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, id, "authorization is unavailable", nil)
	}
	if !decision.Permitted || (decision.ApprovedOperation != nil && decision.ApprovedOperation.Replayed) {
		return d.writeHostedMcpDenied(c, call, decision, set)
	}
	if call.upstream.REST != nil && call.message.Method != mcp.MethodToolsCall {
		if call.message.Method == mcp.MethodToolsList {
			if call.message.HasCursor {
				return hostedMcpRPCError(c, http.StatusOK, id, mcp.CodeInvalidParams, "the REST tool list has no pages")
			}
			tools := []map[string]any{}
			for _, tool := range restTools {
				if set.Permits(tool.Name, call.server.Scopes, strings.Fields(decision.Scope)) {
					tools = append(tools, tool.Definition())
				}
			}
			return support.NoStoreJSON(c, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"tools": tools, "ttlMs": 0, "cacheScope": "private"}})
		}
		return support.NoStoreJSON(c, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": aggregatedLocalResult(call.message.Method)})
	}
	var upstream *http.Response
	if call.upstream.REST != nil {
		upstream, err = d.sendHostedREST(ctx, call, decision, restRequest)
	} else {
		var send hostedMcpSend
		send, err = d.hostedMcpSender(ctx, call, decision)
		if err == nil {
			upstream, err = send(call.body, call.headers)
		}
	}
	switch {
	case errors.Is(err, oauthports.ErrMcpConnectionRequired):
		return d.hostedMcpConnectionError(c, call.upstream, id, "connection_required", "Link your upstream service in External services, then try again.")
	case errors.Is(err, oauthports.ErrMcpReauthorizationRequired):
		return d.hostedMcpConnectionError(c, call.upstream, id, "reauthorization_required", "Link your upstream service again in External services, then try again.")
	case errors.Is(err, oauthports.ErrMcpUpstreamCredentialsRejected):
		return d.hostedMcpConnectionError(c, call.upstream, id, "upstream_credentials_rejected", "The upstream rejected its credentials. You can link the service again in External services, or ask an administrator to check its connection settings.")
	case errors.Is(err, oauthports.ErrMcpForwardDenied):
		return hostedMcpError(c, http.StatusForbidden, id, "forbidden", nil)
	case errors.Is(err, errHostedMcpCredentialsUnavailable):
		return hostedMcpError(c, http.StatusServiceUnavailable, id, "credentials are unavailable", nil)
	}
	// 上流宛ての交換がトークンを受け付けないとき (同意や付与の取り消しなど) は、認可をやり直させる。
	if oauthErr, ok := errors.AsType[*tokenusecases.OAuthError](err); ok && oauthErr.Code == "invalid_grant" {
		return d.hostedMcpChallenge(c, call.presented, id)
	}
	if err != nil || upstream == nil {
		return hostedMcpError(c, http.StatusServiceUnavailable, id, "upstream is unavailable", nil)
	}
	defer func() { _ = upstream.Body.Close() }()
	if call.upstream.REST != nil {
		body, err := io.ReadAll(io.LimitReader(upstream.Body, hostedMcpResponseLimit+1))
		if err != nil || len(body) > hostedMcpResponseLimit {
			return hostedMcpError(c, http.StatusBadGateway, id, "upstream response exceeded its budget", nil)
		}
		result := map[string]any{"content": []map[string]string{{"type": "text", "text": string(body)}}, "isError": upstream.StatusCode < 200 || upstream.StatusCode >= 300}
		return support.NoStoreJSON(c, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	if call.message.Method == mcp.MethodToolsList {
		// 評価が返したスコープで呼び出せるツールだけに絞る (REQ-MCPGATEWAY-015)。
		usable := strings.Fields(decision.Scope)
		keep := func(name string) bool { return set.Permits(name, call.server.Scopes, usable) }
		if err := mcp.FilterToolsListResponse(upstream, id, keep); err != nil {
			return hostedMcpError(c, http.StatusBadGateway, id, "upstream tool list is not supported", nil)
		}
	}
	return streamHostedMcp(c, upstream, id, hostedMcpResponseLimit)
}

// evaluateHostedMcp は上流の規則を評価し、結果を添えて既存の資源アクセスの評価を一回行う (REQ-OAUTH2-092)。
func (d Deps) evaluateHostedMcp(ctx context.Context, call hostedMcpCall) (tokenusecases.ResourceAccessDecision, *mcprules.Set, error) {
	message := call.message
	in := tokenusecases.ResourceAccessRequest{
		TenantID: call.server.TenantID, ClientID: call.gateway.ClientID, Resource: call.server.Resource, Token: call.token,
		DPoPProof: call.proof, HTM: http.MethodPost, HTU: call.htu, OperationKey: rand.Text(), OperationParameters: call.parameters,
		RequestID:           logging.RequestIDFromContext(ctx),
		LocalGateway:        true,
		AggregateListCaller: call.verifiedCaller,
	}
	if call.presented.ID != call.server.ID {
		in.AggregateResource, in.AggregateToolName = call.presented.Resource, call.presentedToolName
	}
	// 保存した規則をセルフホスト型と同じ計算で評価し、結果と必要なスコープを評価に添える (REQ-MCPGATEWAY-017)。
	set, err := d.HostedMcp.rules.Get(call.upstream.GatewayRules)
	if err != nil {
		// 保存時に検証した規則が読めないのは保存後の改変であり、許可へ倒さない。
		return tokenusecases.ResourceAccessDecision{}, nil, err
	}
	if message.Method == mcp.MethodToolsCall {
		in.ResourceType, in.Relation, in.ResourceID = spec.ResourceTypeMcpOperation, spec.RelationMcpInvoke, message.ToolName
		result := set.Evaluate(message.ToolName, call.parameters, time.Now().UTC())
		in.GatewayRule, in.RequiredScopes = &result, set.DeclaredScopes(message.ToolName)
		// マネージド型の Gateway の上限は、評価の途中、承認の使用権の記録の前に数える (REQ-OAUTH2-092)。
		in.Limits = set.Limits(message.ToolName)
	} else {
		in.ResourceType, in.Relation, in.ResourceID = spec.ResourceTypeMcpMethod, "access", message.Method
	}
	in.ExchangeRequested = call.upstream.TokenExchangeResource() != "" && (call.upstream.REST == nil || message.Method == mcp.MethodToolsCall)
	decision, err := d.evaluateResourceAccess(ctx, in)
	return decision, set, err
}

func (d Deps) evaluateResourceAccess(ctx context.Context, in tokenusecases.ResourceAccessRequest) (tokenusecases.ResourceAccessDecision, error) {
	tokens := d.TokenIntrospector
	// 上流宛ての交換は失効したトークンを受け付けないので、先に確かめて無効なトークンとして 401 を返す。
	if in.ExchangeRequested || in.ApprovalRequired || (in.GatewayRule != nil && in.GatewayRule.Outcome == mcprules.RequireApproval) {
		tokens = tokenusecases.RevocationCheckingIntrospector{Deps: d.introspectDeps()}
	}
	return tokenusecases.EvaluateResourceAccess(ctx, tokenusecases.ResourceAccessDeps{
		Servers: d.McpResourceServerRepo, Gateways: d.McpGatewayRepo, Tokens: tokens,
		Clients: d.ClientRepo, Relations: d.RelationChecker, Replay: d.DpopReplayStore, Approvals: d.ApprovalRequestStore,
		Limiter: d.RateLimiter, Emit: d.Emit,
	}, in, time.Now().UTC())
}

// writeHostedMcpDenied は不許可の評価を REQ-OAUTH2-092 の状態とエラーで返す。
func (d Deps) writeHostedMcpDenied(c *echo.Context, call hostedMcpCall, decision tokenusecases.ResourceAccessDecision, set *mcprules.Set) error {
	id := call.message.ID
	if slices.Contains(decision.Reasons, oauthdomain.ReasonTokenRejected) || slices.Contains(decision.Reasons, oauthdomain.ReasonSenderProofInvalid) {
		return d.hostedMcpChallenge(c, call.presented, id)
	}
	if slices.Contains(decision.Reasons, "insufficient_scope") {
		required := call.presented.Scopes
		if call.message.Method == mcp.MethodToolsCall {
			required = set.RequiredScopes(call.message.ToolName, call.server.Scopes)
		}
		return d.hostedMcpInsufficientScope(c, call.presented, id, required)
	}
	var data any
	if len(decision.Remediation) > 0 {
		data = map[string]any{"authorization_remediation": map[string]any{"authorization_details": decision.Remediation}}
	}
	return hostedMcpError(c, http.StatusForbidden, id, "forbidden", data)
}

var errHostedMcpCredentialsUnavailable = errors.New("managed MCP credentials are unavailable")

// hostedMcpSend は許可した上流へ本文を一つ送る。一覧のページをたどるときは同じ資格情報で何度も送る。
type hostedMcpSend func(body []byte, headers http.Header) (*http.Response, error)

// hostedMcpSender は上流の認証の方式で資格情報を得て、送る関数を返す。上流へは上流ごとの資格情報だけを渡し、
// 公開 URL へ提示されたトークンを渡さない (REQ-OAUTH2-131)。
func (d Deps) hostedMcpSender(ctx context.Context, call hostedMcpCall, decision tokenusecases.ResourceAccessDecision) (hostedMcpSend, error) {
	upstream := call.upstream
	if upstream.Authentication == "upstream_oauth" {
		if d.McpForwarder == nil {
			return nil, errHostedMcpCredentialsUnavailable
		}
		return func(body []byte, headers http.Header) (*http.Response, error) {
			return d.McpForwarder.ForwardMCP(ctx, oauthports.McpForwardRequest{
				TenantID: call.server.TenantID, ConnectorID: upstream.ConnectorID, URL: upstream.UpstreamURL,
				Caller: decision.Caller, Headers: headers, Body: body,
			})
		}, nil
	}
	return d.openHostedMcpExchange(ctx, call)
}

func (d Deps) hostedMcpConnectionError(c *echo.Context, upstream oauthdomain.McpGatewayUpstream, id json.RawMessage, reason, message string) error {
	return hostedMcpError(c, http.StatusForbidden, id, message, map[string]any{
		"upstream_connection": map[string]string{
			"reason": reason, "connector_id": upstream.ConnectorID,
			"uri": support.RequestIssuer(c, d.Issuer) + "/account/connections",
		},
	})
}

func hostedMcpToken(headers http.Header) (string, bool) {
	values := headers.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(values[0], " ")
	return token, found && token != "" && !strings.ContainsAny(token, ", \t\r\n") && (strings.EqualFold(scheme, "Bearer") || strings.EqualFold(scheme, "DPoP"))
}

func (d Deps) hostedMcpChallenge(c *echo.Context, server *oauthdomain.McpResourceServer, id json.RawMessage) error {
	resource, _ := url.Parse(server.Resource)
	metadata := resource.Scheme + "://" + resource.Host + "/.well-known/oauth-protected-resource" + resource.Path
	c.Response().Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer resource_metadata=%q", metadata))
	return hostedMcpError(c, http.StatusUnauthorized, id, "unauthorized", nil)
}

// hostedMcpInsufficientScope は REQ-MCPGATEWAY-019 と同じく、求めるスコープを scope に載せた 403 を返す。
func (d Deps) hostedMcpInsufficientScope(c *echo.Context, server *oauthdomain.McpResourceServer, id json.RawMessage, required []string) error {
	resource, _ := url.Parse(server.Resource)
	metadata := resource.Scheme + "://" + resource.Host + "/.well-known/oauth-protected-resource" + resource.Path
	c.Response().Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer error=\"insufficient_scope\", scope=%q, resource_metadata=%q", strings.Join(required, " "), metadata))
	return hostedMcpError(c, http.StatusForbidden, id, "insufficient_scope", nil)
}

func hostedMcpError(c *echo.Context, status int, id json.RawMessage, message string, data any) error {
	rpcError := map[string]any{"code": -32000, "message": message}
	if data != nil {
		rpcError["data"] = data
	}
	return support.NoStoreJSON(c, status, map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError})
}

func hostedMcpRPCError(c *echo.Context, status int, id json.RawMessage, code int, message string) error {
	return support.NoStoreJSON(c, status, map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}})
}

// openHostedMcpExchange は単回使用の交換許可で上流の URL 宛ての DPoP トークンを一度だけ得て、送るたびに
// Gateway 専用の鍵の新しい証明を付ける関数を返す (REQ-OAUTH2-092)。
func (d Deps) openHostedMcpExchange(ctx context.Context, call hostedMcpCall) (hostedMcpSend, error) {
	return d.openHostedMcpExchangeFor(ctx, call, http.MethodPost, call.upstream.UpstreamURL)
}

func (d Deps) sendHostedREST(ctx context.Context, call hostedMcpCall, decision tokenusecases.ResourceAccessDecision, request mcp.RESTRequest) (*http.Response, error) {
	if call.upstream.Authentication == "upstream_oauth" {
		if d.McpForwarder == nil {
			return nil, errHostedMcpCredentialsUnavailable
		}
		return d.McpForwarder.ForwardMCP(ctx, oauthports.McpForwardRequest{
			TenantID: call.server.TenantID, ConnectorID: call.upstream.ConnectorID, URL: request.URL, Method: request.Method,
			Caller: decision.Caller, Headers: request.Headers, Body: request.Body,
		})
	}
	send, err := d.openHostedMcpExchangeFor(ctx, call, request.Method, request.URL)
	if err != nil {
		return nil, err
	}
	return send(request.Body, request.Headers)
}

func (d Deps) openHostedMcpExchangeFor(ctx context.Context, call hostedMcpCall, method, target string) (hostedMcpSend, error) {
	gateway, upstreamURL := call.gateway, call.upstream.UpstreamURL
	client, err := d.ClientRepo.FindByID(ctx, gateway.TenantID, gateway.ClientID)
	if err != nil || client == nil {
		return nil, oauthports.ErrMcpForwardUnavailable
	}
	d, _, err = d.prepareTokenIssuance(ctx, client, "urn:ietf:params:oauth:grant-type:token-exchange")
	if err != nil {
		return nil, err
	}
	key, err := d.mcpGatewayKey(ctx, gateway.ID)
	if err != nil {
		return nil, err
	}
	jkt, err := tokens_jose.ValidatePublicSigningJWK(key.PublicJWK)
	if err != nil {
		return nil, err
	}
	result, err := tokenusecases.ExchangeToken(ctx, d.tokenExchangeDeps(""), tokenusecases.ExchangeTokenInput{ClientID: gateway.ClientID, SubjectToken: call.token, SubjectTokenType: "urn:ietf:params:oauth:token-type:access_token", Resource: []string{upstreamURL}, ProofJKT: jkt}, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(result.TokenType, "DPoP") {
		return nil, oauthports.ErrMcpForwardUnavailable
	}
	sum := sha256.Sum256([]byte(result.AccessToken))
	ath := base64.RawURLEncoding.EncodeToString(sum[:])
	return func(body []byte, headers http.Header) (*http.Response, error) {
		proof, err := tokens_jose.SignJWT(key.PrivateKey, string(key.Alg), map[string]any{"typ": "dpop+jwt", "jwk": key.PublicJWK}, map[string]any{"htm": method, "htu": strings.SplitN(target, "?", 2)[0], "iat": time.Now().Unix(), "jti": rand.Text(), "ath": ath})
		if err != nil {
			return nil, err
		}
		request, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		request.GetBody = nil
		request.Header = headers.Clone()
		request.Header.Set("Authorization", "DPoP "+result.AccessToken)
		request.Header.Set("DPoP", proof)
		return d.HostedMcp.client.Do(request)
	}, nil
}

func streamHostedMcp(c *echo.Context, upstream *http.Response, id json.RawMessage, limit int64) error {
	content, _, err := mime.ParseMediaType(upstream.Header.Get("Content-Type"))
	if upstream.StatusCode != http.StatusOK || err != nil || (content != "application/json" && content != "text/event-stream") {
		return hostedMcpError(c, http.StatusBadGateway, id, "upstream response is not supported", nil)
	}
	writer := c.Response()
	controller := http.NewResponseController(writer)
	_ = controller.SetWriteDeadline(time.Now().Add(hostedMcpTimeout))
	writer.Header().Set("Content-Type", content)
	writer.Header().Set("Cache-Control", "no-store")
	if session := upstream.Header.Get("Mcp-Session-Id"); session != "" {
		writer.Header().Set("Mcp-Session-Id", session)
	}
	writer.WriteHeader(http.StatusOK)
	buffer := make([]byte, 32<<10)
	remaining := limit
	for {
		n, readErr := upstream.Body.Read(buffer[:min(int64(len(buffer)), remaining+1)])
		if int64(n) > remaining {
			panic(http.ErrAbortHandler)
		}
		if n > 0 {
			if _, err := writer.Write(buffer[:n]); err != nil {
				panic(http.ErrAbortHandler)
			}
			remaining -= int64(n)
			if content == "text/event-stream" {
				if err := controller.Flush(); err != nil {
					panic(http.ErrAbortHandler)
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			panic(http.ErrAbortHandler)
		}
	}
}
