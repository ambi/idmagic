package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	oauth2signing "github.com/ambi/idmagic/idmagic/oauth2"

	"github.com/ambi/idmagic/idmagic/jobs"

	"github.com/ambi/idmagic/idmagic/apitoken"
	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	"github.com/ambi/idmagic/idmagic/tenancy"

	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/http/server_http/sourcingdeps"
	httpsupport "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	metricsPrometheus "github.com/ambi/idmagic/idmagic/shared/observability/metrics_prometheus"
	"github.com/ambi/idmagic/idmagic/shared/observability/telemetry_otlp"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	passwordsArgon2id "github.com/ambi/idmagic/idmagic/shared/security/passwords_argon2id"
	tokensJOSE "github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/version"
	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// Run はサーバ全体を起動する。SIGINT/SIGTERM で graceful shutdown。
func Run() error {
	// 起動時設定は Assemble や listener 起動より前に一括で読み込み検証する。
	// 必須値欠落・型/範囲不正・相互矛盾する組み合わせはここで集約エラーとして
	// 返し、部分起動させない (REQ-SYSTEM-016)。
	loader := bootstrap.NewConfigLoader(os.Getenv)
	shared := bootstrap.LoadSharedConfig(loader)
	api := bootstrap.LoadAPIConfig(loader)
	seed := bootstrap.LoadSeedConfig(loader)
	if err := loader.Err(); err != nil {
		return fmt.Errorf("load startup configuration: %w", err)
	}

	shuttingDown := &atomic.Bool{}
	startupComplete := &atomic.Bool{}

	// アプリケーションログは stdout に構造化 JSON Lines で出力する。
	// 監査ログ (DomainEvent) は EventSink 経由の別経路。
	buildInfo := version.Get()
	serviceName := api.OTelServiceName
	logLevel := logging.ParseLevel(api.LogLevel)
	slogLogger := logging.NewSlog(os.Stdout, logLevel, serviceName, buildInfo.Version)
	logging.SetDefault(logging.New(os.Stdout, logLevel, serviceName, buildInfo.Version))
	logger := logging.Default()
	bootstrap.LogFeatureWarnings(context.Background(), shared.Features)

	telemetry, stopTelemetry, err := bootstrap.StartTelemetry(context.Background(), shared.Observability, serviceName)
	if err != nil {
		return err
	}
	defer stopTelemetry()

	deps, err := bootstrap.Assemble(context.Background(), shared)
	if err != nil {
		return fmt.Errorf("assemble dependencies: %w", err)
	}
	defer deps.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := deps.Tenancy.EnsureDefault(ctx, deps.SigningKeys, clock.Now()); err != nil {
		return fmt.Errorf("ensure default tenant: %w", err)
	}
	if seed.Configured() {
		if _, err := bootstrap.Seed(ctx, deps, seed.Request(), seed.SecretRoot); err != nil {
			return fmt.Errorf("explicit startup seed: %w", err)
		}
	}
	server, err := newAPIServer(ctx, deps, apiServerInput{
		shared: shared, api: api, logger: logger, slogLogger: slogLogger, telemetry: telemetry,
		shuttingDown: shuttingDown, startupComplete: startupComplete,
	})
	if err != nil {
		return err
	}
	return server.serve(ctx)
}

// apiServerInput は、HTTP サーバーの組み立てに要る、依存の外の入力である。
type apiServerInput struct {
	shared          bootstrap.SharedConfig
	api             bootstrap.APIConfig
	logger          logging.Logger
	slogLogger      *slog.Logger
	telemetry       *telemetry_otlp.Provider
	shuttingDown    *atomic.Bool
	startupComplete *atomic.Bool
}

type apiServer struct {
	apiServerInput
	echo    *echo.Echo
	metrics *metricsPrometheus.Metrics
}

// newAPIServer は、待ち受けを始める前の HTTP サーバーを組み立てる。全経路に不正な入力を送る検査も
// これを呼ぶので、経路、保存先、ミドルウェアの配線はすべてここに置く。
//
//nolint:contextcheck // ミドルウェアとイベントの配線は要求より長く生きるので、組み立ての ctx を引き継がない。
func newAPIServer(ctx context.Context, deps *bootstrap.Dependencies, in apiServerInput) (*apiServer, error) {
	shared, api, logger := in.shared, in.api, in.logger
	runtime := bootstrap.LoadRuntimeConfig(shared)
	issuer := shared.Issuer
	hasher := passwordsArgon2id.NewArgon2idPasswordHasher()
	federationSigner := deps.SigningKeys.FederationSigner()
	runtimeContract := spec.CurrentRuntimeContract()
	sentinelPasswordHash, err := hasher.Hash("idmagic-invalid-user-password")
	if err != nil {
		return nil, fmt.Errorf("create sentinel password hash: %w", err)
	}
	breachedChecker := bootstrap.ResolveBreachedPasswordChecker(shared)
	loginThrottle := deps.Authentication.NewLoginAttemptThrottle(sessionports.LoginThrottleConfigs{
		Account: sessionports.LoginThrottleConfig{
			MaxFailures:    10,
			WindowSeconds:  900,
			LockoutSeconds: 900,
		},
		IP: sessionports.LoginThrottleConfig{
			MaxFailures:    30,
			WindowSeconds:  900,
			LockoutSeconds: 900,
		},
	})
	rateLimiter := deps.RateLimit.NewRateLimiter(api.RateLimits)
	authorizer := bootstrap.AssembleAuthorizer(shared)
	sessionManager := deps.Authentication.NewSessionManager()
	tokenSigner := oauth2signing.NewJWTSigner(issuer, deps.SigningKeys.KeyStore)
	jwkResolver := tokensJOSE.NewJWKResolver().WithTransport(tracing.Dependency("jwks"))
	managedTokenIntrospector := apitoken.New(
		deps.ApiTokens.Repo,
		apitoken.WithTokenIntrospector(tokenSigner),
	)
	deps.ApiTokens.TokenIssuer = tokenSigner
	deps.ApiTokens.TokenIntrospector = tokenSigner
	deps.OAuth2.TokenIssuer = tokenSigner
	deps.OAuth2.TokenIntrospector = managedTokenIntrospector
	deps.OAuth2.IDTokenHintVerifier = tokenSigner
	deps.OAuth2.IDTokenAssertionVerifier = tokenSigner
	deps.OAuth2.IDJAGSigner = tokenSigner
	deps.OAuth2.Authorizer = authorizer
	deps.WsFederation.RealmDiscovery = api.EntraRealmDiscovery
	deps.Authentication.PasswordHasher = hasher
	deps.Authentication.BreachedPasswordChecker = breachedChecker
	deps.Authentication.LoginAttemptThrottle = loginThrottle
	deps.RateLimit.RateLimiter = rateLimiter
	deps.Authentication.SentinelPasswordHash = sentinelPasswordHash
	deps.Authentication.SessionManager = sessionManager
	deps.Authentication.AuthnResolver = sessionManager
	if fingerprint, err := deps.Authentication.ConfigureNegotiate(api.NegotiateConfigFile, deps.IdManagement.UserRepo, deps.Sourcing.ResolveKerberosUser); err != nil {
		return nil, fmt.Errorf("configure Kerberos authentication: %w", err)
	} else if fingerprint != "" {
		logger.Info(context.Background(), "Kerberos trust configured", "configuration_sha256", fingerprint)
	}
	if watch, err := deps.Authentication.ConfigureIPIntelligence(api.IPIntelligenceDatabases, api.TorExitListFile); err != nil {
		return nil, fmt.Errorf("configure IP intelligence: %w", err)
	} else if watch != nil {
		logger.Info(context.Background(), "IP intelligence loaded",
			"databases", len(api.IPIntelligenceDatabases), "tor_exit_list", api.TorExitListFile != "")
		go watch(ctx)
	}

	e := echo.New()

	// MetricsExposition objective: pull-based /metrics は OTLP collector の有無に
	// 依存しないため、OBSERVABILITY 設定 (OTLP push tracing/metrics) とは独立に
	// 常時構築する。RED middleware はここで組み立てた Meter へ記録する。
	appMetrics, err := metricsPrometheus.NewMetrics(api.OTelServiceName, version.Get().Version)
	if err != nil {
		return nil, fmt.Errorf("initialize metrics: %w", err)
	}
	deps.AuditFailures = appMetrics
	if err := appMetrics.RegisterCollector(deps.Audit.ExportCollector()); err != nil {
		return nil, fmt.Errorf("register audit export metrics: %w", err)
	}
	if err := appMetrics.RegisterCollector(deps.WorkloadIdentity.JWKSFallbackCollector()); err != nil {
		return nil, fmt.Errorf("register workload JWKS fallback metrics: %w", err)
	}

	// Echo フレームワークのログも同じ構造化ハンドラ (field 規約) に載せる。
	e.Logger = in.slogLogger
	// RequestFaultIsolation objective: request_id を最外で付与し、その内側で
	// panic を捕捉して 500 に局所化する。以降の otel / ハンドラの panic とログは
	// 同じ request_id 配下に入る。受信 X-Request-ID は secure-by-default で無視し
	// 自前生成する。信頼できる境界プロキシが所有・消毒している構成でのみ
	// REQUEST_ID_TRUST_INBOUND=true で受信値の再利用を許可する。
	e.Use(httpsupport.RequestIDMiddleware(api.RequestIDTrustInbound))
	if in.telemetry != nil {
		e.Use(in.telemetry.Middleware)
	}
	e.Use(httpsupport.LoggingMiddleware())
	e.Use(httpsupport.RecoverMiddleware(logger))
	// SecurityResponseHeaders / FrameAncestorsPolicy objectives:
	// backend レスポンスへ CSP (nonce ベース) / frame-ancestors 'none' / nosniff 等を
	// 一元付与する。HSTS は TLS 終端層が所有するため既定は無効 (開発 http では抑制)。
	e.Use(httpsupport.SecurityHeadersMiddleware(api.SecurityHeaders))
	// HTTPServerHardening objective: ボディ上限を全リクエストに課し、超過は 413 で拒否する。
	// request_id 付与と panic recover の内側に置き、拒否レスポンスも相関/回復対象にする。
	e.Use(httpsupport.MetricsMiddleware(appMetrics))
	hardening := api.Hardening
	e.Use(middleware.BodyLimit(hardening.MaxBodyBytes))
	// セキュリティ通知の本文に載せるアカウント画面の URL は、テナントの正規ロケーション
	// 配下でなければならない。正規ロケーションの組み立ては HTTP 層が所有するので、
	// issuer と親ドメインを知っているこのプロセスが解決器を差し込む。
	// NewEmitFunc がこの配線を読むため、必ずその前に行う。
	deps.SecurityNotifications.IssuerResolver = func(ctx context.Context, tenantID string) string {
		tenant, err := deps.Tenancy.TenantRepo.FindByID(ctx, tenantID)
		if err != nil || tenant == nil {
			return issuer
		}
		tenantIssuer, _ := tenancy.CanonicalLocation(tenant, issuer, shared.TenantBaseDomain)
		return tenantIssuer
	}
	emit := deps.NewEmitFunc(logger)
	sessionManager.QuotaRepo = deps.Tenancy.QuotaRepo
	sessionManager.Emit = emit
	// ClientRepo is wrapped with CIMD resolution in bootstrap; Emit can only
	// be wired here, after NewEmitFunc exists (same reason as sessionManager.Emit above).
	deps.OAuth2.BindClientMetadataEmit(emit)
	// 投入器と取り消しも JobEnqueued と JobCanceled の発行先を必要とするので、NewEmitFunc の後で組み立てる。
	jobsModule := deps.Jobs
	jobsModule.Enqueuer = jobs.NewEnqueuer(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)
	jobsModule.Canceler = jobs.NewCanceler(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)
	httpadapter.Register(e, httpadapter.Deps{
		Idempotency:               deps.Idempotency,
		MetricsHandler:            appMetrics.Handler(),
		Admission:                 api.Admission,
		Issuer:                    issuer,
		Contract:                  runtimeContract,
		TenantBaseDomain:          shared.TenantBaseDomain,
		TrustedProxies:            api.TrustedProxies,
		RateLimiter:               deps.RateLimit.RateLimiter,
		OperationTimeout:          0, // 必要なら設定
		DetachedCompletionTimeout: 0,
		AbortMetrics:              appMetrics,
		Metrics:                   appMetrics,
		Emit:                      emit,
		DbPing:                    deps.DbPing,
		ShuttingDown:              in.shuttingDown,
		StartupComplete:           in.startupComplete,
		TenantRepo:                deps.Tenancy.TenantRepo,
		PaginationCodec:           httpsupport.NewCursorCodec(bootstrap.PaginationCursorSecret(api.PaginationCursorSecret)),
		HealthInfo: httpsupport.HealthInfo{
			Persistence:   "postgres",
			Observability: runtime.Observability,
			AuthZEN:       runtime.AuthZEN,
			Features:      healthFeatureMetadata(runtime.Features),
		},
		Tenancy:          deps.Tenancy,
		IdManagement:     deps.IdManagement,
		Authentication:   deps.Authentication,
		Notification:     deps.Notification,
		OAuth2:           deps.OAuth2,
		SigningKeys:      deps.SigningKeys,
		DataKeys:         deps.DataKeys,
		Audit:            deps.Audit,
		JWKResolver:      jwkResolver,
		WsFederation:     deps.WsFederation,
		Saml:             deps.Saml,
		Sourcing:         sourcingModule(deps, emit),
		FederationSigner: federationSigner,
		Application:      deps.Application,
		SignInPolicy:     deps.SignInPolicy,
		ApiTokens:        deps.ApiTokens,
		Jobs:             jobsModule,
		Provisioning:     deps.Provisioning,
		WorkloadIdentity: deps.WorkloadIdentity,
		SharedSignals:    deps.SharedSignals,
		AccessControl:    deps.AccessControl,
	})

	// Register が入れた既定のエラーハンドラを、ログとメトリクスを持つ版へ差し替える。
	// echo の DefaultHTTPErrorHandler は仕様上エラーをログに残さないので、ハンドラが
	// 返す生エラー (panic ではないもの) が 500 になったとき原因を追えるようにする。
	e.HTTPErrorHandler = httpsupport.ErrorHandler(logger, appMetrics)

	return &apiServer{apiServerInput: in, echo: e, metrics: appMetrics}, nil
}

// serve は待ち受けを始め、SIGINT か SIGTERM を受けたら接続を流しきって止める。
//
//nolint:contextcheck // 受け取った ctx はシグナルで取り消されるので、停止処理は別の context で行う。
func (s *apiServer) serve(ctx context.Context) error {
	api, logger, e := s.api, s.logger, s.echo
	issuer, addr, hardening := s.shared.Issuer, api.Addr, api.Hardening
	buildInfo := version.Get()

	// 起動準備がすべて完了したので、startupComplete を true に設定する
	s.startupComplete.Store(true)

	logger.Info(ctx, "server listening",
		"commit", buildInfo.GitCommit, "build_date", buildInfo.BuildDate,
		"addr", addr, "issuer", issuer,
		"read_header_timeout", hardening.ReadHeaderTimeout, "read_timeout", hardening.ReadTimeout,
		"write_timeout", hardening.WriteTimeout, "idle_timeout", hardening.IdleTimeout,
		"max_body_bytes", hardening.MaxBodyBytes)

	serverCtx, serverCancel := context.WithCancel(context.Background())
	defer serverCancel()

	serverErrChan := make(chan error, 1)
	startConfig := echo.StartConfig{
		Address: addr,
		// HTTPServerHardening objective: 基盤 http.Server にタイムアウトを設定する。
		BeforeServeFunc: func(s *http.Server) error {
			hardening.Apply(s)
			return nil
		},
	}
	go func() {
		if err := startConfig.Start(serverCtx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrChan <- err
		} else {
			serverErrChan <- nil
		}
	}()

	// シグナルを明示的に待ち受ける
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	var runErr error
	select {
	case sig := <-sigChan:
		logger.Info(context.Background(), "received signal, starting graceful drain", "signal", sig.String())
		// 1. readiness probe を unready に落とす
		s.shuttingDown.Store(true)

		// 2. ドレイン猶予待機
		drainGracePeriod := time.Duration(api.DrainGracePeriod) * time.Second
		logger.Info(context.Background(), "waiting for connection drain", "duration", drainGracePeriod.String())
		time.Sleep(drainGracePeriod)

		// 3. サーバシャットダウン
		logger.Info(context.Background(), "stopping server")
		serverCancel()
		runErr = <-serverErrChan

	case err := <-serverErrChan:
		runErr = err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.metrics.Shutdown(shutdownCtx); err != nil {
		logger.Error(shutdownCtx, "shutdown metrics failed", "error", err)
	}
	return runErr
}

func healthFeatureMetadata(metadata bootstrap.FeatureRuntimeMetadata) httpsupport.FeatureRuntimeMetadata {
	enabled := make([]httpsupport.RuntimeFeatureMetadata, 0, len(metadata.Enabled))
	for _, feature := range metadata.Enabled {
		enabled = append(enabled, httpsupport.RuntimeFeatureMetadata{
			ID: string(feature.ID), Version: string(feature.Version), Maturity: string(feature.Maturity), UpdatePolicy: string(feature.UpdatePolicy),
		})
	}
	return httpsupport.FeatureRuntimeMetadata{SchemaVersion: metadata.SchemaVersion, Enabled: enabled}
}

// sourcingModule は、SCIM と Directory Connector の取り込みが User を書く、止めるときに通す IdManagement の
// 操作を、Sourcing へ渡す。イベントの出力先は NewEmitFunc の後でしか決まらないので、ここで組み立てる。
func sourcingModule(deps *bootstrap.Dependencies, emit func(spec.DomainEvent)) sourcing.Module {
	module := deps.Sourcing
	module.UserLifecycle = deps.UserLifecycleCommands(emit, scimActor)
	module.DirectoryUserLifecycle = deps.UserLifecycleCommands(emit, directoryConnectorActor)
	module.Writes = sourcingdeps.NewWrites(deps.IdManagement, deps.UserLifecycleDeps(), module, emit)
	module.DirectoryWrites = sourcingdeps.NewDirectoryWrites(deps.IdManagement, deps.UserLifecycleDeps(), module, emit)
	return module
}

// 取り込みが止めた User と Agent の監査イベントに actor として記録する名前。
const (
	scimActor               = "scim"
	directoryConnectorActor = "directory_connector"
)
