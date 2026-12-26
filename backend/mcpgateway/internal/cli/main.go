package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/ambi/idmagic/backend/mcpgateway/internal/approval_http"
	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/proxy_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/verification_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth/selfhost"
)

const shutdownTimeout = 10 * time.Second

// Gateway は組み立てたハンドラーである。
type Gateway struct {
	Config  Config
	Handler http.Handler
	Metrics http.Handler
	Close   func()
}

// Load は設定から組み立てる。HTTP クライアントはプロキシの環境変数を読まず、評価のリダイレクトを追わない。
// idmagic が nil でなければ、IdMagic への通信（Discovery、JWKS、評価、交換）をそれで送る。
func Load(ctx context.Context, path string, audit io.Writer, idmagic http.RoundTripper, upstreamOverride ...http.RoundTripper) (*Gateway, error) {
	config, err := LoadConfig(path)
	if err != nil {
		return nil, err
	}
	var evaluationTransport http.RoundTripper = &http.Transport{TLSClientConfig: config.TLS, ForceAttemptHTTP2: true}
	if idmagic != nil {
		evaluationTransport = idmagic
	}
	var upstreamTransport http.RoundTripper = &http.Transport{ForceAttemptHTTP2: true}
	if len(upstreamOverride) != 0 && upstreamOverride[0] != nil {
		upstreamTransport = upstreamOverride[0]
	}
	metrics := proxy_http.NewMetrics()
	backchannel := &http.Client{
		Transport: evaluationTransport, Timeout: config.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var evaluator proxy_http.Approver
	if config.ClientID != "" && config.ClientSecret != "" {
		evaluator = approval_http.Client{
			ApprovalURL: config.RealmURL + "/resource-access/approval",
			ClientID:    config.ClientID, ClientSecret: config.ClientSecret,
			HTTPClient: backchannel,
		}
	}
	logger := slog.New(slog.NewJSONHandler(audit, nil))
	var connections selfhost.Module
	var browser http.Handler
	var tenant string
	closeConnections := func() {}
	emit := func(event spec.DomainEvent) {
		if raw, err := spec.MarshalDomainEvent(event); err == nil {
			logger.Info("upstream OAuth event", "event", event.EventType(), "payload", json.RawMessage(raw))
		}
	}
	if config.UpstreamOAuth != nil {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		module, cipher, namespace, closeDB, err := selfhost.Open(ctx, *config.UpstreamOAuth, config.RealmURL)
		cancel()
		if err != nil {
			return nil, err
		}
		connections, tenant, closeConnections = module, namespace, closeDB
		if len(upstreamOverride) != 0 && upstreamOverride[0] != nil {
			connections = connections.WithUpstreamHTTPClient(&http.Client{Transport: upstreamOverride[0]})
		}
		verifier := &verification_http.Verifier{RealmURL: config.RealmURL, Client: backchannel}
		ui, err := selfhost.NewBrowser(*config.UpstreamOAuth, config.RealmURL, tenant, connections, cipher, backchannel, verifier.VerifyIDToken, verifier.VerifySecurityEvent, emit)
		if err != nil {
			closeConnections()
			return nil, err
		}
		browser = ui.Handler()
	}
	// 上流ごとに手元の検証、規則、上限の回数、下流の交換を分け、要求の経路で選ぶ (REQ-MCPGATEWAY-022)。
	handlers := make([]*proxy_http.Handler, 0, len(config.Upstreams))
	for _, upstream := range config.Upstreams {
		var downstream proxy_http.Exchanger
		var restExchange func(context.Context, string, string, string, string) (exchange_http.Credential, error)
		if upstream.DownstreamResource != "" {
			client := exchange_http.Client{
				TokenURL: config.RealmURL + "/token", ClientID: config.ClientID, ClientSecret: config.ClientSecret,
				Resource: upstream.DownstreamResource, Key: upstream.DownstreamKey, HTTPClient: backchannel,
			}
			downstream, restExchange = client, client.ExchangeFor
		}
		options := proxy_http.Options{
			Resource: upstream.Resource, Scopes: upstream.Scopes, Upstream: upstream.Upstream, EnvoyExtAuthz: config.EnvoyExtAuthz, AuthorizationServer: config.AuthorizationServer,
			AllowedOrigins: config.AllowedOrigins, MaxBodyBytes: config.MaxBodyBytes, Rules: upstream.Rules, Limits: &mcpgatewaydomain.LimitCounter{},
			Tokens: &verification_http.Verifier{
				RealmURL: config.AuthorizationServer, Resource: upstream.Resource.String(), Client: backchannel, External: upstream.TokenConditions,
			},
			Approver:        evaluator,
			Downstream:      downstream,
			REST:            upstream.REST,
			RESTExchange:    restExchange,
			RequestStateKey: mcpgatewaydomain.RequestStateKey(config.ClientSecret),
			Audit:           logger,
			Metrics:         metrics,
			Transport:       upstreamTransport,
		}
		if upstream.ConnectorID != "" {
			options.ConnectorID = upstream.ConnectorID
			options.ConnectionURL = config.UpstreamOAuth.PublicURL + selfhost.Path
			options.UpstreamOAuth = func(ctx context.Context, caller selfhost.Caller, request *http.Request) (*http.Response, error) {
				defer func() { _ = request.Body.Close() }()
				body, err := io.ReadAll(request.Body)
				if err != nil {
					return nil, err
				}
				return connections.ForwardMCP(ctx, selfhost.ForwardRequest{TenantID: tenant, ConnectorID: upstream.ConnectorID, URL: request.URL.String(), Method: request.Method, Caller: caller, Headers: request.Header, Body: body}, emit)
			}
		}
		handler, err := proxy_http.NewHandler(options)
		if err != nil {
			closeConnections()
			return nil, err
		}
		handlers = append(handlers, handler)
	}
	var handler http.Handler = proxy_http.NewRouter(handlers...)
	if browser != nil {
		mux := http.NewServeMux()
		mux.Handle(selfhost.Path, browser)
		mux.Handle(selfhost.Path+"/", browser)
		mux.Handle("/", handler)
		handler = mux
	}
	return &Gateway{Config: config, Handler: handler, Metrics: metrics.Handler(), Close: closeConnections}, nil
}

// Main は引数の設定で待ち受け、ctx の終了で止まる。
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("idmagic-mcp-gateway", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "path to the YAML configuration file")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *configPath == "" {
		_, _ = fmt.Fprintln(stderr, "--config is required")
		return 2
	}
	gateway, err := Load(ctx, *configPath, stdout, nil)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	defer gateway.Close()
	// 応答には長く開く SSE があるので、書き込みの時間は制限しない。
	servers := []*http.Server{{
		Addr: gateway.Config.Listen, Handler: gateway.Handler,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}}
	if gateway.Config.MetricsListen != "" {
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", gateway.Metrics)
		servers = append(servers, &http.Server{Addr: gateway.Config.MetricsListen, Handler: mux, ReadHeaderTimeout: 10 * time.Second})
	}
	failures := make(chan error, len(servers))
	for _, server := range servers {
		go func() { failures <- server.ListenAndServe() }()
	}
	code := 0
	select {
	case err := <-failures:
		if !errors.Is(err, http.ErrServerClosed) {
			_, _ = fmt.Fprintln(stderr, err)
			code = 1
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	for _, server := range servers {
		_ = server.Shutdown(shutdown)
	}
	return code
}
