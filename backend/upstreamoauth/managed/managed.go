// Package managed は IdMagic の管理画面と検証済みトークンを上流 OAuth の部品へ結ぶ。
package managed

import (
	"context"
	"errors"
	"net/http"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth"
	upstreamoauthdomain "github.com/ambi/idmagic/backend/upstreamoauth/internal/domain"
	"github.com/ambi/idmagic/backend/upstreamoauth/internal/handlers_http"
	upstreamoauthports "github.com/ambi/idmagic/backend/upstreamoauth/internal/ports"
	upstreamoauthusecases "github.com/ambi/idmagic/backend/upstreamoauth/internal/usecases"
	"github.com/labstack/echo/v5"
)

// McpForwarder は OAuth2 が検証した主体を共通の転送処理へ結ぶ。
func McpForwarder(m upstreamoauth.Module, emit func(spec.DomainEvent)) oauthports.McpForwarder {
	if !m.CanForward(emit) {
		return nil
	}
	return mcpForwarder{module: m, emit: emit}
}

type mcpForwarder struct {
	module upstreamoauth.Module
	emit   func(spec.DomainEvent)
}

func (f mcpForwarder) ForwardMCP(ctx context.Context, in oauthports.McpForwardRequest) (*http.Response, error) {
	if in.Caller == nil || !in.Caller.Active {
		return nil, oauthports.ErrMcpForwardDenied
	}
	caller := upstreamoauth.Caller{Subject: in.Caller.Sub, ClientID: in.Caller.ClientID, PrincipalType: in.Caller.PrincipalType, AgentID: in.Caller.AgentID, AgentChain: in.Caller.AgentChain}
	response, err := f.module.ForwardMCP(ctx, upstreamoauth.ForwardRequest{TenantID: in.TenantID, ConnectorID: in.ConnectorID, URL: in.URL, Method: in.Method, Headers: in.Headers, Body: in.Body, Caller: caller}, f.emit)
	switch {
	case err == nil:
		return response, nil
	case errors.Is(err, upstreamoauth.ErrConnectionRequired):
		return nil, oauthports.ErrMcpConnectionRequired
	case errors.Is(err, upstreamoauth.ErrReauthorizationRequired):
		return nil, oauthports.ErrMcpReauthorizationRequired
	case errors.Is(err, upstreamoauth.ErrAccessDenied):
		return nil, oauthports.ErrMcpForwardDenied
	case errors.Is(err, upstreamoauth.ErrUpstreamCredentialsRejected):
		return nil, oauthports.ErrMcpUpstreamCredentialsRejected
	default:
		return nil, oauthports.ErrMcpForwardUnavailable
	}
}

// McpConnectorRegistrar は、OAuth2 の中継の登録からコネクタを作る口を、管理画面の作成と同じ操作へ結ぶ。
// UpstreamOAuth の保存先がなければ nil を返す。
func McpConnectorRegistrar(m upstreamoauth.Module, emit func(spec.DomainEvent)) oauthports.McpConnectorRegistrar {
	if m.Connectors == nil {
		return nil
	}
	return mcpConnectorRegistrar{deps: upstreamoauthusecases.Deps{Connectors: m.Connectors, Discovery: m.Discovery, Emit: emit}}
}

type mcpConnectorRegistrar struct{ deps upstreamoauthusecases.Deps }

func (r mcpConnectorRegistrar) CreateConnector(ctx context.Context, in oauthports.McpConnectorDefinition) (string, error) {
	connector, err := upstreamoauthusecases.CreateConnector(ctx, r.deps, upstreamoauthdomain.Connector{
		TenantID: in.TenantID, Name: in.Name, AuthorizationEndpoint: in.AuthorizationEndpoint,
		TokenEndpoint: in.TokenEndpoint, RevocationEndpoint: in.RevocationEndpoint, ClientID: in.ClientID,
		TokenEndpointAuthMethod: upstreamoauthdomain.TokenEndpointAuthMethod(in.TokenEndpointAuthMethod),
		ClientSecret:            in.ClientSecret, AllowedScopes: in.AllowedScopes,
	})
	return registrarResult(connector, err)
}

func (r mcpConnectorRegistrar) CreateDiscoveredConnector(ctx context.Context, in oauthports.McpDiscoveredConnectorDefinition) (string, error) {
	connector, err := upstreamoauthusecases.CreateDiscoveredConnector(ctx, r.deps, upstreamoauthusecases.DiscoveredConnectorInput{
		TenantID: in.TenantID, TenantIssuer: in.TenantIssuer, ClientURLs: handlers_http.ClientURLs(in.TenantIssuer), Name: in.Name, UpstreamURL: in.UpstreamURL, ConfirmedIssuer: in.ConfirmedIssuer,
		ClientID: in.ClientID, ClientSecret: in.ClientSecret, AllowedScopes: in.AllowedScopes,
	})
	return registrarResult(connector, err)
}

func registrarResult(connector *upstreamoauthdomain.Connector, err error) (string, error) {
	switch {
	case errors.Is(err, upstreamoauthdomain.ErrInvalidConnector):
		return "", oauthports.ErrMcpConnectorInvalid
	case errors.Is(err, upstreamoauthports.ErrConnectorConflict):
		return "", oauthports.ErrMcpConnectorConflict
	case errors.Is(err, upstreamoauthusecases.ErrAuthorizationServerChanged):
		return "", oauthports.ErrMcpAuthorizationServerChanged
	case errors.Is(err, upstreamoauthusecases.ErrClientRegistrationFailed):
		return "", oauthports.ErrMcpClientRegistrationFailed
	case err != nil:
		return "", err
	}
	return connector.ID, nil
}

func (r mcpConnectorRegistrar) DeleteConnector(ctx context.Context, tenantID, connectorID string) error {
	return upstreamoauthusecases.DeleteConnector(ctx, r.deps, tenantID, connectorID)
}

// Register は経路を登録する。
func Register(m upstreamoauth.Module,
	g *echo.Group, deps support.Deps, authenticator *support.Authenticator,
) {
	handlers_http.RegisterRoutes(g, handlers_http.Deps{
		Deps: deps, Authenticator: authenticator,
		UseCases: upstreamoauthusecases.Deps{
			Connectors: m.Connectors, Connections: m.Connections, Attempts: m.Attempts, Upstream: m.Upstream, Discovery: m.Discovery,
			Emit: deps.Emit,
		},
	})
}
