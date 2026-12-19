package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/evaluation_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/exchange_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/proxy_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/verification_http"
)

const shutdownTimeout = 10 * time.Second

// Gateway は組み立てたハンドラーである。
type Gateway struct {
	Config  Config
	Handler http.Handler
	Metrics http.Handler
}

// Load は設定から組み立てる。HTTP クライアントはプロキシの環境変数を読まず、評価のリダイレクトを追わない。
// idmagic が nil でなければ、IdMagic への通信（Discovery、JWKS、評価、交換）をそれで送る。
func Load(path string, audit io.Writer, idmagic http.RoundTripper) (*Gateway, error) {
	config, err := LoadConfig(path)
	if err != nil {
		return nil, err
	}
	var evaluationTransport http.RoundTripper = &http.Transport{TLSClientConfig: config.TLS, ForceAttemptHTTP2: true}
	if idmagic != nil {
		evaluationTransport = idmagic
	}
	upstreamTransport := &http.Transport{ForceAttemptHTTP2: true}
	metrics := proxy_http.NewMetrics()
	backchannel := &http.Client{
		Transport: evaluationTransport, Timeout: config.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var evaluator proxy_http.Evaluator
	if config.Evaluate {
		evaluator = evaluation_http.Client{
			EvaluateURL: config.RealmURL + "/resource-access/evaluate",
			ClientID:    config.ClientID, ClientSecret: config.ClientSecret,
			HTTPClient: backchannel,
		}
	}
	logger := slog.New(slog.NewJSONHandler(audit, nil))
	// 上流ごとに手元の検証、規則、上限の回数、下流の交換を分け、要求の経路で選ぶ (REQ-MCPGATEWAY-022)。
	handlers := make([]*proxy_http.Handler, 0, len(config.Upstreams))
	for _, upstream := range config.Upstreams {
		var downstream proxy_http.Exchanger
		if upstream.DownstreamResource != "" {
			downstream = exchange_http.Client{
				TokenURL: config.RealmURL + "/token", ClientID: config.ClientID, ClientSecret: config.ClientSecret,
				Resource: upstream.DownstreamResource, Key: upstream.DownstreamKey, HTTPClient: backchannel,
			}
		}
		handler, err := proxy_http.NewHandler(proxy_http.Options{
			Resource: upstream.Resource, Upstream: upstream.Upstream, EnvoyExtAuthz: config.EnvoyExtAuthz, RealmURL: config.RealmURL,
			AllowedOrigins: config.AllowedOrigins, MaxBodyBytes: config.MaxBodyBytes, Rules: upstream.Rules, Limits: &mcpgatewaydomain.LimitCounter{},
			Tokens:             &verification_http.Verifier{RealmURL: config.RealmURL, Resource: upstream.Resource.String(), Client: backchannel},
			Evaluator:          evaluator,
			DownstreamResource: upstream.DownstreamResource, Downstream: downstream,
			RequestStateKey: mcpgatewaydomain.RequestStateKey(config.ClientSecret),
			Audit:           logger,
			Metrics:         metrics,
			Transport:       upstreamTransport,
		})
		if err != nil {
			return nil, err
		}
		handlers = append(handlers, handler)
	}
	return &Gateway{Config: config, Handler: proxy_http.NewRouter(handlers...), Metrics: metrics.Handler()}, nil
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
	gateway, err := Load(*configPath, stdout, nil)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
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
