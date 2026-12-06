// Package handlers_http は TokenVault の HTTP の入口である。
package handlers_http

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	tokenvaultdomain "github.com/ambi/idmagic/backend/tokenvault/internal/domain"
	tokenvaultports "github.com/ambi/idmagic/backend/tokenvault/internal/ports"
	tokenvaultusecases "github.com/ambi/idmagic/backend/tokenvault/internal/usecases"

	"github.com/labstack/echo/v5"
)

// base64 の膨張と JSON の項目を見込んだ、復号の前の要求本文の上限である。
const maxExecuteEnvelopeBytes = tokenvaultdomain.MaxRequestBodyBytes/3*4 + 64<<10

// Deps は TokenVault の HTTP の依存である。
type Deps struct {
	support.Deps
	*support.Authenticator
	UseCases tokenvaultusecases.Deps
}

// RegisterRoutes は TokenVault の経路を登録する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.POST("/api/admin/v1/token-vault/connectors", d.handleCreateConnector)
	g.GET("/api/admin/v1/token-vault/connectors", d.handleListConnectors)
	g.GET("/api/admin/v1/token-vault/connectors/:id", d.handleGetConnector)
	g.PATCH("/api/admin/v1/token-vault/connectors/:id", d.handleUpdateConnector)
	g.DELETE("/api/admin/v1/token-vault/connectors/:id", d.handleDeleteConnector)
	g.GET("/api/account/v1/token-vault/connections", d.handleListMyConnections)
	g.POST("/api/account/v1/token-vault/connections/:connector_id/authorize", d.handleStartLink)
	g.DELETE("/api/account/v1/token-vault/connections/:connector_id", d.handleUnlink)
	g.GET("/api/token-vault/v1/callback/:connector_id", d.handleCallback)
	g.POST("/api/token-vault/v1/connectors/:connector_id/execute", d.handleExecute)
}

type connectorResponse struct {
	ID                      string                                   `json:"id"`
	TenantID                string                                   `json:"tenant_id"`
	Name                    string                                   `json:"name"`
	Status                  tokenvaultdomain.ConnectorStatus         `json:"status"`
	AuthorizationEndpoint   string                                   `json:"authorization_endpoint"`
	TokenEndpoint           string                                   `json:"token_endpoint"`
	RevocationEndpoint      string                                   `json:"revocation_endpoint,omitempty"`
	ClientID                string                                   `json:"client_id"`
	TokenEndpointAuthMethod tokenvaultdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
	ClientSecretConfigured  bool                                     `json:"client_secret_configured"`
	AllowedScopes           []string                                 `json:"allowed_scopes"`
	Rules                   []executionRuleResponse                  `json:"rules"`
	CreatedAt               time.Time                                `json:"created_at"`
	UpdatedAt               time.Time                                `json:"updated_at"`
}

type executionRuleResponse struct {
	ID             string   `json:"id"`
	Method         string   `json:"method"`
	Origin         string   `json:"origin"`
	PathPrefix     string   `json:"path_prefix"`
	RequiredScopes []string `json:"required_scopes"`
}

func toExecutionRuleResponses(rules []tokenvaultdomain.ExecutionRule) []executionRuleResponse {
	if rules == nil {
		return nil
	}
	out := make([]executionRuleResponse, len(rules))
	for i, rule := range rules {
		out[i] = executionRuleResponse{
			ID: rule.ID, Method: rule.Method, Origin: rule.Origin, PathPrefix: rule.PathPrefix,
			RequiredScopes: rule.RequiredScopes,
		}
	}
	return out
}

func toConnectorResponse(c *tokenvaultdomain.Connector) connectorResponse {
	return connectorResponse{
		ID: c.ID, TenantID: c.TenantID, Name: c.Name, Status: c.Status, AuthorizationEndpoint: c.AuthorizationEndpoint,
		TokenEndpoint: c.TokenEndpoint, RevocationEndpoint: c.RevocationEndpoint, ClientID: c.ClientID,
		TokenEndpointAuthMethod: c.TokenEndpointAuthMethod, ClientSecretConfigured: c.ClientSecret != "",
		AllowedScopes: c.AllowedScopes, Rules: toExecutionRuleResponses(c.Rules), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

type connectorCreateRequest struct {
	Name                    string                                   `json:"name"`
	AuthorizationEndpoint   string                                   `json:"authorization_endpoint"`
	TokenEndpoint           string                                   `json:"token_endpoint"`
	RevocationEndpoint      string                                   `json:"revocation_endpoint"`
	ClientID                string                                   `json:"client_id"`
	TokenEndpointAuthMethod tokenvaultdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
	ClientSecret            string                                   `json:"client_secret"`
	AllowedScopes           []string                                 `json:"allowed_scopes"`
	Rules                   []tokenvaultdomain.ExecutionRule         `json:"rules"`
}

// invalidConnector、connectorConflict、connectorMissing は、Connector の管理の操作が返すエラーを
// 分類して本文を返す。どの状態コードで書くかは、操作が宣言した型のメソッドで選ぶ。
func invalidConnector(err error) (contract.Body, bool) {
	if errors.Is(err, tokenvaultdomain.ErrInvalidConnector) {
		return contract.Problem("invalid_request", "The connector definition is invalid."), true
	}
	return contract.Body{}, false
}

func connectorConflict(err error) (contract.Body, bool) {
	if errors.Is(err, tokenvaultports.ErrConnectorConflict) {
		return contract.Problem("connector_conflict", "The connector conflicts with an existing one."), true
	}
	return contract.Body{}, false
}

func connectorMissing(err error) (contract.Body, bool) {
	if errors.Is(err, tokenvaultusecases.ErrConnectorNotFound) {
		return contract.Problem("connector_not_found", "The connector does not exist."), true
	}
	return contract.Body{}, false
}

func (d Deps) handleCreateConnector(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.CreateTokenVaultConnector{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req connectorCreateRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	connector, err := tokenvaultusecases.CreateConnector(c.Request().Context(), d.UseCases, tokenvaultdomain.Connector{
		TenantID: support.RequestTenantID(c), Name: req.Name, AuthorizationEndpoint: req.AuthorizationEndpoint,
		TokenEndpoint: req.TokenEndpoint, RevocationEndpoint: req.RevocationEndpoint, ClientID: req.ClientID,
		TokenEndpointAuthMethod: req.TokenEndpointAuthMethod, ClientSecret: req.ClientSecret,
		AllowedScopes: req.AllowedScopes, Rules: req.Rules,
	})
	if body, ok := invalidConnector(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := connectorConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toConnectorResponse(connector)))
}

func (d Deps) handleListConnectors(c *echo.Context) error {
	r := contract.ListTokenVaultConnectors{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	connectors, err := d.UseCases.Connectors.List(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	items := make([]connectorResponse, len(connectors))
	for i, connector := range connectors {
		items[i] = toConnectorResponse(connector)
	}
	return r.Status200(c, contract.JSON(map[string]any{"items": items}))
}

func (d Deps) handleGetConnector(c *echo.Context) error {
	r := contract.GetTokenVaultConnector{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	connector, err := tokenvaultusecases.GetConnector(c.Request().Context(), d.UseCases, support.RequestTenantID(c), c.Param("id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toConnectorResponse(connector)))
}

type connectorUpdateRequest struct {
	Name                    *string                                   `json:"name"`
	Status                  *tokenvaultdomain.ConnectorStatus         `json:"status"`
	AuthorizationEndpoint   *string                                   `json:"authorization_endpoint"`
	TokenEndpoint           *string                                   `json:"token_endpoint"`
	RevocationEndpoint      *string                                   `json:"revocation_endpoint"`
	ClientID                *string                                   `json:"client_id"`
	TokenEndpointAuthMethod *tokenvaultdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
	ClientSecret            *string                                   `json:"client_secret"`
	AllowedScopes           *[]string                                 `json:"allowed_scopes"`
	Rules                   *[]tokenvaultdomain.ExecutionRule         `json:"rules"`
}

func (d Deps) handleUpdateConnector(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateTokenVaultConnector{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req connectorUpdateRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	connector, err := tokenvaultusecases.UpdateConnector(c.Request().Context(), d.UseCases, support.RequestTenantID(c), c.Param("id"), tokenvaultusecases.ConnectorChanges{
		Name: req.Name, Status: req.Status, AuthorizationEndpoint: req.AuthorizationEndpoint, TokenEndpoint: req.TokenEndpoint,
		RevocationEndpoint: req.RevocationEndpoint, ClientID: req.ClientID, TokenEndpointAuthMethod: req.TokenEndpointAuthMethod,
		ClientSecret: req.ClientSecret, AllowedScopes: req.AllowedScopes, Rules: req.Rules,
	})
	if body, ok := invalidConnector(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := connectorConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toConnectorResponse(connector)))
}

func (d Deps) handleDeleteConnector(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.DeleteTokenVaultConnector{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err := tokenvaultusecases.DeleteConnector(c.Request().Context(), d.UseCases, support.RequestTenantID(c), c.Param("id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (d Deps) requireAccountSub(c *echo.Context) (string, error) {
	authn, err := d.Authenticate(c)
	if err != nil {
		return "", err
	}
	if authn == nil || authn.Pending() {
		return "", support.ErrAdminAuthenticationRequired
	}
	return authn.Subject(), nil
}

type myConnectionResponse struct {
	ConnectorID     string                            `json:"connector_id"`
	ConnectorName   string                            `json:"connector_name"`
	ConnectorStatus tokenvaultdomain.ConnectorStatus  `json:"connector_status"`
	Status          tokenvaultdomain.ConnectionStatus `json:"status,omitempty"`
	GrantedScopes   []string                          `json:"granted_scopes"`
	LastUsedAt      *time.Time                        `json:"last_used_at,omitempty"`
}

func (d Deps) handleListMyConnections(c *echo.Context) error {
	r := contract.ListMyTokenVaultConnections{}
	sub, err := d.requireAccountSub(c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	mine, err := tokenvaultusecases.ListMyConnections(c.Request().Context(), d.UseCases, support.RequestTenantID(c), sub)
	if err != nil {
		return err
	}
	items := make([]myConnectionResponse, len(mine))
	for i, entry := range mine {
		items[i] = myConnectionResponse{
			ConnectorID: entry.Connector.ID, ConnectorName: entry.Connector.Name,
			ConnectorStatus: entry.Connector.Status, GrantedScopes: []string{},
		}
		if connection := entry.Connection; connection != nil {
			items[i].Status, items[i].GrantedScopes, items[i].LastUsedAt = connection.Status, connection.GrantedScopes, connection.LastUsedAt
		}
	}
	return r.Status200(c, contract.JSON(map[string]any{"items": items}))
}

// トークンで連携、解除できると、account:write を持つ Agent が自分で接続を作れる (REQ-TOKENVAULT-005)。
// ブラウザーの検証はトークンを素通しするので、先に拒否する。
func refuseTokenAuthorization(c *echo.Context, r contract.Refusals) error {
	return r.Status403(c, contract.Problem("access_denied", "This operation requires a browser session."))
}

func hasTokenAuthorization(c *echo.Context) bool {
	return c.Request().Header.Get("Authorization") != ""
}

func (d Deps) callbackURI(c *echo.Context, connectorID string) string {
	return support.TenantURL(c, "/api/token-vault/v1/callback/"+url.PathEscape(connectorID), d.Issuer)
}

func (d Deps) handleStartLink(c *echo.Context) error {
	r := contract.AuthorizeMyTokenVaultConnection{}
	if hasTokenAuthorization(c) {
		return refuseTokenAuthorization(c, r)
	}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, err := d.requireAccountSub(c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	var req struct {
		Scopes []string `json:"scopes"`
	}
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	connectorID := c.Param("connector_id")
	authorizationURL, err := tokenvaultusecases.StartLink(c.Request().Context(), d.UseCases, tokenvaultusecases.StartLinkInput{
		TenantID: support.RequestTenantID(c), ConnectorID: connectorID, UserID: sub,
		RedirectURI: d.callbackURI(c, connectorID), Scopes: req.Scopes,
	})
	switch {
	case errors.Is(err, tokenvaultusecases.ErrInvalidScope):
		return r.Status400(c, contract.Problem("invalid_scope", "The connector does not allow the requested scope."))
	case errors.Is(err, tokenvaultusecases.ErrConnectorNotFound):
		return r.Status404(c, contract.Problem("connector_not_found", "The connector does not exist."))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(map[string]string{"authorization_url": authorizationURL}))
}

func (d Deps) handleUnlink(c *echo.Context) error {
	r := contract.UnlinkMyTokenVaultConnection{}
	if hasTokenAuthorization(c) {
		return refuseTokenAuthorization(c, r)
	}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, err := d.requireAccountSub(c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	err = tokenvaultusecases.Unlink(c.Request().Context(), d.UseCases, support.RequestTenantID(c), c.Param("connector_id"), sub)
	if errors.Is(err, tokenvaultusecases.ErrConnectionNotFound) {
		return r.Status404(c, contract.Problem("connection_not_found", "The connection does not exist."))
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// handleCallback は上流からの戻りを処理する。セッションの本人を連携の本人と照合するので、
// Authorization は読まない。
func (d Deps) handleCallback(c *echo.Context) error {
	connectorID := c.Param("connector_id")
	userID := ""
	if !hasTokenAuthorization(c) {
		if sub, err := d.requireAccountSub(c); err == nil {
			userID = sub
		}
	}
	result, err := tokenvaultusecases.CompleteLink(c.Request().Context(), d.UseCases, tokenvaultusecases.CompleteLinkInput{
		TenantID: support.RequestTenantID(c), ConnectorID: connectorID, UserID: userID,
		State: c.QueryParam("state"), Code: c.QueryParam("code"), UpstreamError: c.QueryParam("error"),
		RedirectURI: d.callbackURI(c, connectorID),
	})
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "token vault callback failed", "connector_id", connectorID, "error", err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Redirect(http.StatusFound, support.TenantURL(c, "/account/connections?result="+result, d.Issuer))
}

type executeRequest struct {
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"body_base64"`
}

func (d Deps) handleExecute(c *echo.Context) error {
	r := contract.ExecuteTokenVaultRequest{}
	raw, scheme := bearerOrDPoP(c)
	if raw == "" {
		return writeInvalidToken(c)
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Response(), c.Request().Body, maxExecuteEnvelopeBytes))
	if err != nil {
		return r.Status413(c, contract.Problem("request_too_large", "The request body is too large."))
	}
	var req executeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	decoded, err := base64.StdEncoding.DecodeString(req.BodyBase64)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "body_base64 is invalid."))
	}
	response, err := tokenvaultusecases.Execute(c.Request().Context(), d.UseCases, tokenvaultusecases.ExecuteInput{
		TenantID: support.RequestTenantID(c), ConnectorID: c.Param("connector_id"),
		Method: req.Method, URL: req.URL, Headers: req.Headers, Body: decoded,
		Credential: tokenvaultports.CallerCredential{
			Token: raw, Scheme: scheme, DPoPProof: c.Request().Header.Get("DPoP"),
			Method: c.Request().Method, HTU: support.RequestHTU(c, d.Issuer),
			Resource: support.TenantURL(c, "/api/token-vault/v1", d.Issuer),
		},
	})
	if err != nil {
		return writeExecuteError(c, r, err)
	}
	return r.Status200(c, contract.JSON(map[string]any{
		"status": response.Status, "content_type": response.ContentType,
		"body_base64": base64.StdEncoding.EncodeToString(response.Body),
	}))
}

func bearerOrDPoP(c *echo.Context) (token, scheme string) {
	header := c.Request().Header.Get("Authorization")
	for _, candidate := range []string{"bearer", "dpop"} {
		prefix := candidate + " "
		if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
			return strings.TrimSpace(header[len(prefix):]), candidate
		}
	}
	return "", ""
}

func writeInvalidToken(c *echo.Context) error {
	support.SetBearerChallenge(c, "invalid_token", "")
	return support.WriteProblem(c, http.StatusUnauthorized, "invalid_token", "The access token is invalid.")
}

// writeExecuteError は、実行の失敗を ExecuteTokenVaultRequest の宣言した状態コードで書く。分類しないエラーは、
// 上流の呼び出しを再試行できる 503 にする。
func writeExecuteError(c *echo.Context, r contract.ExecuteTokenVaultRequest, err error) error {
	switch {
	case errors.Is(err, tokenvaultusecases.ErrInvalidToken):
		return writeInvalidToken(c)
	case errors.Is(err, tokenvaultdomain.ErrInvalidExecutionRequest):
		return r.Status400(c, contract.Problem("invalid_request", "The request is invalid."))
	case errors.Is(err, tokenvaultusecases.ErrRequestTooLarge):
		return r.Status413(c, contract.Problem("request_too_large", "The request body is too large."))
	case errors.Is(err, tokenvaultusecases.ErrAccessDenied):
		return r.Status403(c, contract.Problem("connector_access_denied", "The request is not permitted."))
	case errors.Is(err, tokenvaultusecases.ErrConnectorNotFound):
		return r.Status404(c, contract.Problem("connector_not_found", "The connector does not exist."))
	case errors.Is(err, tokenvaultusecases.ErrConnectionNotFound):
		return r.Status404(c, contract.Problem("connection_not_found", "The connection does not exist."))
	case errors.Is(err, tokenvaultusecases.ErrReauthorizationRequired):
		return r.Status409(c, contract.Problem("connection_reauthorization_required", "The connection must be linked again."))
	case errors.Is(err, tokenvaultports.ErrUpstreamUnreachable):
		return r.Status502(c, contract.Problem("upstream_unreachable", "The upstream could not be reached."))
	case errors.Is(err, tokenvaultports.ErrUpstreamResponseTooLarge):
		return r.Status502(c, contract.Problem("upstream_response_too_large", "The upstream response is too large."))
	default:
		return r.Status503(c, contract.Problem("temporarily_unavailable", "The request cannot be processed now."))
	}
}
