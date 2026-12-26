package upstreamoauth

import (
	"context"
	"errors"
	"net/http"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/events"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
	upstreamoauthusecases "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/usecases"
)

var (
	ErrConnectionRequired          = upstreamoauthusecases.ErrConnectionNotFound
	ErrReauthorizationRequired     = upstreamoauthusecases.ErrReauthorizationRequired
	ErrAccessDenied                = upstreamoauthusecases.ErrAccessDenied
	ErrUnavailable                 = upstreamoauthusecases.ErrTemporarilyUnavailable
	ErrUpstreamCredentialsRejected = errors.New("upstream credentials rejected")
)

// Caller は Gateway が検証したトークンの主体である。
type Caller = upstreamoauthdomain.CallerToken

// ForwardRequest は Gateway が許可した上流への要求である。
type ForwardRequest struct {
	TenantID, ConnectorID, URL string
	Method                     string
	Caller                     Caller
	Headers                    http.Header
	Body                       []byte
}

// CanForward は資格情報を利用するために必要な依存がそろっていることを表す。
func (m Module) CanForward(emit func(events.Event)) bool {
	_, ok := m.Upstream.(upstreamoauthports.McpUpstreamClient)
	return ok && m.Connectors != nil && m.Connections != nil && m.Lifecycle != nil && emit != nil
}

// ForwardMCP は本人の接続で上流を呼び、資格情報を含まない HTTP 応答を開く。
func (m Module) ForwardMCP(ctx context.Context, in ForwardRequest, emit func(events.Event)) (*http.Response, error) {
	if !m.CanForward(emit) {
		return nil, ErrUnavailable
	}
	active, err := m.Lifecycle.Active(ctx, in.TenantID, in.Caller.Subject)
	if err != nil {
		return nil, ErrUnavailable
	}
	if !active {
		return nil, ErrAccessDenied
	}
	upstream, ok := m.Upstream.(upstreamoauthports.McpUpstreamClient)
	if !ok {
		return nil, ErrUnavailable
	}
	headers := make(map[string]string, len(in.Headers))
	for name := range in.Headers {
		headers[name] = in.Headers.Get(name)
	}
	deps := upstreamoauthusecases.Deps{Connectors: m.Connectors, Connections: m.Connections, Upstream: m.Upstream, Emit: emit}
	method := in.Method
	if method == "" {
		method = http.MethodPost
	}
	response, err := upstreamoauthusecases.ExecuteMCP(ctx, deps, upstream, upstreamoauthusecases.ExecuteInput{
		TenantID: in.TenantID, ConnectorID: in.ConnectorID, Method: method, URL: in.URL, Headers: headers, Body: in.Body,
	}, in.Caller)
	if errors.Is(err, upstreamoauthusecases.ErrConnectorNotFound) {
		return nil, ErrAccessDenied
	}
	if err != nil {
		return nil, err
	}
	if response != nil && response.StatusCode == http.StatusUnauthorized {
		_ = response.Body.Close()
		return nil, ErrUpstreamCredentialsRejected
	}
	return response, nil
}
