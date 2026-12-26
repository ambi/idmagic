package cli

import (
	"context"
	"io"
	"log/slog"
	"net/http"

	"github.com/ambi/idmagic/backend/mcpgateway/internal/approval_http"
	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/proxy_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth/selfhost"
)

// assembly は、一つの IdP を使う上流のハンドラーに共通の依存である。
type assembly struct {
	identity       Identity
	envoyExtAuthz  bool
	allowedOrigins []string
	maxBodyBytes   int64
	backchannel    *http.Client
	transport      http.RoundTripper
	logger         *slog.Logger
	metrics        proxy_http.Recorder
	connections    connectionForwarder
}

// connectionForwarder は本人の接続で上流を呼ぶための依存である。
type connectionForwarder struct {
	module selfhost.Module
	tenant string
	url    string
	// caller は検証済みの主体を接続の本人へ対応付ける。対応する本人がなければ偽を返す。
	caller func(mcpgatewaydomain.Principal) (selfhost.Caller, bool)
	emit   func(spec.DomainEvent)
}

// newBackchannel は IdP への通信を作る。プロキシの環境変数を読まず、リダイレクトを追わない。
func newBackchannel(identity Identity, override http.RoundTripper) *http.Client {
	var transport http.RoundTripper = &http.Transport{TLSClientConfig: identity.TLS, ForceAttemptHTTP2: true}
	if override != nil {
		transport = override
	}
	return &http.Client{
		Transport: transport, Timeout: identity.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// options は一つの上流のハンドラーの依存を組み立てる。トークンの検証と上限の回数は、保つ期間を呼び出し元が決める。
func (a assembly) options(upstream UpstreamConfig) proxy_http.Options {
	identity := a.identity
	options := proxy_http.Options{
		Resource: upstream.Resource, Scopes: upstream.Scopes, Upstream: upstream.Upstream, EnvoyExtAuthz: a.envoyExtAuthz, AuthorizationServer: identity.AuthorizationServer,
		AllowedOrigins: a.allowedOrigins, MaxBodyBytes: a.maxBodyBytes, Rules: upstream.Rules,
		REST:            upstream.REST,
		RequestStateKey: mcpgatewaydomain.RequestStateKey(identity.ClientSecret),
		Audit:           a.logger,
		Metrics:         a.metrics,
		Transport:       a.transport,
	}
	if identity.ClientID != "" && identity.ClientSecret != "" {
		options.Approver = approval_http.Client{
			ApprovalURL: identity.RealmURL + "/resource-access/approval",
			ClientID:    identity.ClientID, ClientSecret: identity.ClientSecret,
			HTTPClient: a.backchannel,
		}
	}
	if upstream.DownstreamResource != "" {
		client := exchange_http.Client{
			TokenURL: identity.RealmURL + "/token", ClientID: identity.ClientID, ClientSecret: identity.ClientSecret,
			Resource: upstream.DownstreamResource, Key: upstream.DownstreamKey, HTTPClient: a.backchannel,
		}
		options.Downstream, options.RESTExchange = client, client.ExchangeFor
	}
	if upstream.ConnectorID != "" {
		options.ConnectorID = upstream.ConnectorID
		options.ConnectionURL = a.connections.url
		options.UpstreamOAuth = a.connections.forward(upstream.ConnectorID) //nolint:bodyclose // 応答は受け取った中継が閉じる。
	}
	return options
}

func (c connectionForwarder) forward(connectorID string) func(context.Context, mcpgatewaydomain.Principal, *http.Request) (*http.Response, error) {
	return func(ctx context.Context, principal mcpgatewaydomain.Principal, request *http.Request) (*http.Response, error) {
		defer func() { _ = request.Body.Close() }()
		caller, ok := c.caller(principal)
		if !ok {
			return nil, selfhost.ErrAccessDenied
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		return c.module.ForwardMCP(ctx, selfhost.ForwardRequest{TenantID: c.tenant, ConnectorID: connectorID, URL: request.URL.String(), Method: request.Method, Caller: caller, Headers: request.Header, Body: body}, c.emit)
	}
}

// directCaller は IdMagic の主体をそのまま接続の本人にする。
func directCaller(p mcpgatewaydomain.Principal) (selfhost.Caller, bool) {
	return selfhost.Caller{Subject: p.Subject, ClientID: p.ClientID, PrincipalType: p.Type, AgentID: p.AgentID, AgentChain: p.AgentChain}, true
}
