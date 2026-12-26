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

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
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
	var upstreamTransport http.RoundTripper
	if len(upstreamOverride) != 0 {
		upstreamTransport = upstreamOverride[0]
	}
	metrics := proxy_http.NewMetrics()
	logger := slog.New(slog.NewJSONHandler(audit, nil))
	if config.Management != nil {
		handler, closeManagement, err := loadManagement(ctx, config, logger, metrics, idmagic, upstreamTransport)
		if err != nil {
			return nil, err
		}
		return &Gateway{Config: config, Handler: handler, Metrics: metrics.Handler(), Close: closeManagement}, nil
	}
	backchannel := newBackchannel(config.Identity, idmagic)
	shared := assembly{
		identity: config.Identity, envoyExtAuthz: config.EnvoyExtAuthz, allowedOrigins: config.AllowedOrigins, maxBodyBytes: config.MaxBodyBytes,
		backchannel: backchannel, transport: upstreamTransport, logger: logger, metrics: metrics,
	}
	if shared.transport == nil {
		shared.transport = &http.Transport{ForceAttemptHTTP2: true}
	}
	var browser http.Handler
	closeConnections := func() {}
	if config.UpstreamOAuth != nil {
		ctx, cancel := context.WithTimeout(ctx, startupTimeout)
		module, cipher, tenant, closeDB, err := selfhost.Open(ctx, *config.UpstreamOAuth, config.RealmURL)
		cancel()
		if err != nil {
			return nil, err
		}
		closeConnections = closeDB
		if upstreamTransport != nil {
			module = module.WithUpstreamHTTPClient(&http.Client{Transport: upstreamTransport})
		}
		emit := eventLogger(logger)
		verifier := &verification_http.Verifier{RealmURL: config.RealmURL, Client: backchannel}
		ui, err := selfhost.NewBrowser(*config.UpstreamOAuth, config.RealmURL, tenant, module, cipher, backchannel, verifier.VerifyIDToken, verifier.VerifySecurityEvent, emit)
		if err != nil {
			closeConnections()
			return nil, err
		}
		browser = ui.Handler()
		shared.connections = connectionForwarder{module: module, tenant: tenant, url: config.UpstreamOAuth.PublicURL + selfhost.Path, caller: directCaller, emit: emit}
	}
	// 上流ごとに手元の検証、規則、上限の回数、下流の交換を分け、要求の経路で選ぶ (REQ-MCPGATEWAY-022)。
	handlers := make([]*proxy_http.Handler, 0, len(config.Upstreams))
	for _, upstream := range config.Upstreams {
		options := shared.options(upstream)
		options.Limits = &mcpgatewaydomain.LimitCounter{}
		options.Tokens = &verification_http.Verifier{
			RealmURL: config.AuthorizationServer, Resource: upstream.Resource.String(), Client: backchannel, External: upstream.TokenConditions,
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

func logEvent(logger *slog.Logger, event spec.DomainEvent) {
	if raw, err := spec.MarshalDomainEvent(event); err == nil {
		logger.Info("upstream OAuth event", "event", event.EventType(), "payload", json.RawMessage(raw))
	}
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
