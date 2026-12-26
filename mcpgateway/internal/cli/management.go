package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	mcpgatewaypg "github.com/ambi/idmagic/mcpgateway/internal/db_postgres"
	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/management_http"
	"github.com/ambi/idmagic/mcpgateway/internal/proxy_http"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/events"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
	"github.com/ambi/idmagic/mcpgateway/internal/verification_http"
)

const (
	// settingsCheckInterval は設定の版を確かめる間隔で、保存から反映までの上限になる (REQ-MCPGATEWAY-031)。
	settingsCheckInterval = time.Second
	settingsReadTimeout   = 3 * time.Second
	startupTimeout        = 15 * time.Second
)

// managedTenant は一つのテナントの中継、管理、接続の画面を持つ。
type managedTenant struct {
	assembly
	config TenantConfig
	id     string
	base   *url.URL
	store  mcpgatewaypg.Repository
	admin  selfhost.Management

	gateway, slots *mcpgatewaydomain.Slots
	requests       *mcpgatewaydomain.RequestWindow

	mu        sync.Mutex
	checkedAt time.Time
	// failure は最後の確認が失敗した理由で、次の確認まで中継を止める。
	failure   error
	loaded    bool
	version   int64
	router    *proxy_http.Router
	limiters  map[string]*mcpgatewaydomain.LimitCounter
	verifiers map[string]*verification_http.Verifier
}

// loadManagement は管理の構成のゲートウェイを組み立てる (REQ-MCPGATEWAY-027)。
func loadManagement(ctx context.Context, config Config, logger *slog.Logger, metrics *proxy_http.Metrics, idp, upstream http.RoundTripper) (http.Handler, func(), error) {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	store, err := selfhost.OpenStore(ctx, config.Management.Store)
	if err != nil {
		return nil, nil, err
	}
	module := store.Module()
	if upstream != nil {
		module = module.WithUpstreamHTTPClient(&http.Client{Transport: upstream})
	}
	mux := http.NewServeMux()
	gateway := mcpgatewaydomain.NewSlots(config.Management.MaxConcurrentRequests)
	for _, tenant := range config.Management.Tenants {
		transport := upstream
		if transport == nil {
			transport = managedUpstreamTransport(tenant.PrivateNetworks)
		}
		base := &url.URL{Scheme: config.Management.PublicURL.Scheme, Host: config.Management.PublicURL.Host, Path: "/t/" + tenant.Name}
		t := &managedTenant{
			config: tenant, id: selfhost.NamespaceID("tenant:" + tenant.Name), base: base,
			limiters: map[string]*mcpgatewaydomain.LimitCounter{}, verifiers: map[string]*verification_http.Verifier{},
			gateway: gateway, slots: mcpgatewaydomain.NewSlots(tenant.MaxConcurrentRequests),
			requests: &mcpgatewaydomain.RequestWindow{Max: tenant.MaxRequestsPerMinute, Window: time.Minute},
		}
		emit := eventLogger(logger.With("tenant", tenant.Name))
		t.store = mcpgatewaypg.Repository{DB: store.Pool, TenantID: t.id}
		t.admin = selfhost.NewManagement(module, t.id, tenant.AuthorizationServer, base.String()+selfhost.Path, emit)
		t.assembly = assembly{
			identity: tenant.Identity, allowedOrigins: config.AllowedOrigins, maxBodyBytes: config.MaxBodyBytes,
			backchannel: newBackchannel(tenant.Identity, idp), transport: transport, logger: logger, metrics: metrics,
			connections: connectionForwarder{module: module, tenant: t.id, url: base.String() + selfhost.Path, caller: t.caller, emit: emit},
		}
		if err := t.checkSchema(ctx); err != nil {
			store.Pool.Close()
			return nil, nil, err
		}
		t.register(mux, module, store.Cipher, config.Management.PublicURL.String(), emit) //nolint:contextcheck // 管理 API の処理は、起動時ではなく要求の context を使う。
	}
	return mux, store.Pool.Close, nil
}

func eventLogger(logger *slog.Logger) func(events.Event) {
	return func(event events.Event) { logEvent(logger, event) }
}

// checkSchema は、使うテーブルをすべて読めることを起動時に確かめる。
func (t *managedTenant) checkSchema(ctx context.Context) error {
	_, settingsErr := t.store.Version(ctx)
	_, subjectsErr := t.store.Subjects(ctx)
	_, connectorsErr := t.admin.Connectors(ctx)
	_, connectionsErr := t.admin.Connections(ctx)
	if errors.Join(settingsErr, subjectsErr, connectorsErr, connectionsErr) != nil {
		return errors.New("gateway management schema is unavailable")
	}
	return nil
}

func (t *managedTenant) register(mux *http.ServeMux, module selfhost.Module, cipher selfhost.SecretCipher, public string, emit func(events.Event)) {
	base := t.base.Path
	idTokens := &verification_http.Verifier{RealmURL: t.identity.AuthorizationServer, Client: t.backchannel, External: t.identity.Conditions}
	login := func(path, cookie string, admit func(claims map[string]any) (selfhost.Identity, error)) *selfhost.Login {
		return &selfhost.Login{
			TenantID: t.id, Issuer: t.identity.AuthorizationServer, PublicURL: public, BasePath: base + path,
			ClientID: t.config.Login.ClientID, ClientSecret: t.config.Login.ClientSecret, Scopes: t.config.Login.Scopes,
			SessionCookie: "__Host-gateway-" + cookie + "-" + t.config.Name, LoginCookie: "__Host-gateway-" + cookie + "-login-" + t.config.Name,
			Cipher: cipher, Client: t.backchannel,
			Endpoints: func(ctx context.Context) (string, string, error) {
				if t.identity.Conditions == nil {
					return t.identity.RealmURL + "/authorize", t.identity.RealmURL + "/token", nil
				}
				return idTokens.LoginEndpoints(ctx)
			},
			Admit: func(ctx context.Context, token, nonce string) (selfhost.Identity, error) {
				claims, err := idTokens.IDTokenClaims(ctx, token, t.config.Login.ClientID, nonce, t.config.Login.SigningAlgorithm)
				if errors.Is(err, verification_http.ErrUnavailable) {
					return selfhost.Identity{}, err
				}
				if err != nil || (t.identity.Conditions == nil && claims["token_use"] != "id_token") {
					return selfhost.Identity{}, selfhost.ErrLoginDenied
				}
				return admit(claims)
			},
		}
	}
	browser := selfhost.BrowserOptions{
		TenantID: t.id, Issuer: t.identity.AuthorizationServer, PublicURL: public, BasePath: base + selfhost.Path, Module: module,
		Login: login(selfhost.Path, "connections", t.admitOwner), UserID: t.userID, Emit: emit, Owners: t.store,
	}
	if t.identity.Conditions == nil {
		browser.VerifyEvent = idTokens.VerifySecurityEvent
	}
	connections := selfhost.NewConnectionScreen(browser).Handler()
	mux.Handle(browser.BasePath, connections)
	mux.Handle(browser.BasePath+"/", connections)

	admin := management_http.New(management_http.Options{
		Tenant: t.config.Name, PublicURL: public, BasePath: base + "/admin",
		Login: login("/admin", "admin", t.admitAdministrator), Store: t.store, Save: t.save, Management: t.admin, Log: t.logger, ListTools: t.listTools,
		Features: management_http.Features{
			Audience: t.identity.Conditions != nil, Approval: t.identity.ClientID != "", Agent: t.identity.Conditions == nil,
			Downstream: t.config.DownstreamDPoPKeyFile != "",
		},
	})
	mux.Handle(base+"/admin", admin)
	mux.Handle(base+"/admin/", admin)
	mux.HandleFunc(base+"/mcp/", t.serveMCP)
	mux.HandleFunc("/.well-known/oauth-protected-resource"+base+"/mcp/", t.serveMCP)
}

// admitAdministrator は、管理者を表すクレームを持つ本人だけを通す (REQ-MCPGATEWAY-028)。
func (t *managedTenant) admitAdministrator(claims map[string]any) (selfhost.Identity, error) {
	subject, _ := claims["sub"].(string)
	if subject == "" || !holdsAny(claims[t.config.Login.AdminClaim], t.config.Login.AdminValues) {
		t.logger.Warn("gateway administrator login denied", "event", "mcp_gateway_admin_login_denied", "tenant", t.config.Name)
		return selfhost.Identity{}, selfhost.ErrLoginDenied
	}
	// ツール名の取得で、管理者自身の接続を選ぶために持つ (REQ-MCPGATEWAY-039)。
	owner, _ := claims[t.config.Login.SubjectClaim].(string)
	return selfhost.Identity{Subject: subject, Claim: owner}, nil
}

func holdsAny(claim any, accepted []string) bool {
	switch value := claim.(type) {
	case string:
		return slices.Contains(accepted, value)
	case []any:
		return slices.ContainsFunc(value, func(item any) bool {
			text, ok := item.(string)
			return ok && slices.Contains(accepted, text)
		})
	}
	return false
}

// admitOwner は、本人を表すクレームから接続の本人を決める (REQ-MCPGATEWAY-036)。
func (t *managedTenant) admitOwner(claims map[string]any) (selfhost.Identity, error) {
	claim, _ := claims[t.config.Login.SubjectClaim].(string)
	userID, ok := t.userID(claim)
	if !ok {
		return selfhost.Identity{}, selfhost.ErrLoginDenied
	}
	return selfhost.Identity{Subject: userID, Claim: claim}, nil
}

// userID は発行者とクレームの値の組から、接続の本人の UUID を導く。
func (t *managedTenant) userID(claim string) (string, bool) {
	if claim == "" {
		return "", false
	}
	return selfhost.NamespaceID("subject:" + t.identity.AuthorizationServer + "\x00" + claim), true
}

// caller は、検証済みの主体を接続の本人へ対応付ける。クライアント自身の主体は同じ変換を通し、本人と区別し続ける。
func (t *managedTenant) caller(p mcpgatewaydomain.Principal) (selfhost.Caller, bool) {
	subject, ok := t.userID(p.ConnectionSubject)
	if !ok {
		return selfhost.Caller{}, false
	}
	client, _ := t.userID(p.ClientID)
	return selfhost.Caller{Subject: subject, ClientID: client, PrincipalType: p.Type, AgentID: p.AgentID, AgentChain: p.AgentChain}, true
}

// serveMCP は反映済みの設定で中継する。設定を確かめられなければ、古い設定で続けずに 503 を返す (REQ-MCPGATEWAY-031)。
func (t *managedTenant) serveMCP(w http.ResponseWriter, r *http.Request) {
	router, err := t.current(r.Context())
	if err != nil {
		proxy_http.WriteUnavailable(w)
		return
	}
	router.ServeHTTP(w, r)
}

func (t *managedTenant) current(ctx context.Context) (*proxy_http.Router, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if started := time.Now(); started.Sub(t.checkedAt) >= settingsCheckInterval {
		// 待っている要求が一つずつ確認をやり直さないよう、失敗も次の確認まで覚える。
		t.failure = t.refresh(ctx)
		t.checkedAt = started
		if t.failure != nil {
			t.checkedAt = time.Now()
			t.logger.Error("gateway settings are unavailable", "tenant", t.config.Name, "error", t.failure.Error())
		}
	}
	return t.router, t.failure
}

func (t *managedTenant) refresh(ctx context.Context) error {
	// 最初に来た要求の切断で、待っているほかの要求を失敗させない。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settingsReadTimeout)
	defer cancel()
	version, err := t.store.Version(ctx)
	if err != nil {
		return err
	}
	if t.loaded && version == t.version {
		return nil
	}
	settings, version, err := t.store.Find(ctx)
	if err != nil {
		return err
	}
	built, err := t.build(settings)
	if err != nil {
		return fmt.Errorf("stored settings are invalid: %w", err)
	}
	router, err := t.route(built)
	if err != nil {
		return err
	}
	t.router, t.version, t.loaded = router, version, true
	return nil
}

// save は設定を検証して保存し、この台へすぐに反映する。ほかの台は次の版の確認で反映する。
func (t *managedTenant) save(ctx context.Context, settings mcpgatewaydomain.Settings, version int64, actor string) (int64, error) {
	built, err := t.build(settings)
	if err != nil {
		return 0, mcpgatewaydomain.InvalidSettingsError{Reason: err}
	}
	connectors, err := t.admin.Connectors(ctx)
	if err != nil {
		return 0, err
	}
	for i, upstream := range built.upstreams {
		if upstream.ConnectorID != "" && !slices.ContainsFunc(connectors, func(c selfhost.ConnectorView) bool { return c.ID == upstream.ConnectorID }) {
			return 0, mcpgatewaydomain.InvalidSettingsError{Reason: fmt.Errorf("upstreams[%d].connector_id does not name a connector", i)}
		}
	}
	saved, err := t.store.Save(ctx, settings, version, actor, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	t.mu.Lock()
	t.checkedAt = time.Time{}
	t.mu.Unlock()
	return saved, nil
}

// builtSettings は検証済みの設定である。upstreams と aggregations は設定の順に並ぶ。
type builtSettings struct {
	upstreams    []UpstreamConfig
	aggregations []builtAggregation
}

type builtAggregation struct {
	// UpstreamConfig は集約の公開 URL、導いたスコープ、トークンの条件だけを持つ。
	UpstreamConfig
	members []mcpgatewaydomain.MemberSettings
}

// build は、設定ファイルの上流と同じ検証を文書に適用する (REQ-MCPGATEWAY-030、REQ-MCPGATEWAY-032)。
func (t *managedTenant) build(settings mcpgatewaydomain.Settings) (builtSettings, error) {
	var built builtSettings
	if err := settings.Validate(); err != nil {
		return built, err
	}
	files := make([]fileUpstream, 0, len(settings.Upstreams)+len(settings.Aggregations))
	for i, upstream := range settings.Upstreams {
		file := fileUpstream{
			Resource: t.resource(upstream.Path), Audience: upstream.Audience, Scopes: upstream.Scopes, Upstream: upstream.Upstream,
			ConnectorID: upstream.ConnectorID, REST: upstream.REST,
		}
		file.Rules.Tools = upstream.Tools
		if upstream.DownstreamResource != "" {
			if t.config.DownstreamDPoPKeyFile == "" {
				return built, fmt.Errorf("upstreams[%d].downstream_resource needs idmagic with downstream_dpop_key_file", i)
			}
			file.Downstream.Resource, file.Downstream.DPoPKeyFile = upstream.DownstreamResource, t.config.DownstreamDPoPKeyFile
		}
		if t.identity.Conditions != nil {
			if err := rejectIdMagicRules(i, upstream.Tools); err != nil {
				return built, err
			}
		}
		files = append(files, file)
	}
	var err error
	if len(files) != 0 {
		if built.upstreams, err = loadUpstreams(files, false); err != nil {
			return built, err
		}
	}
	for i, upstream := range built.upstreams {
		if upstream.ConnectorID != "" && !upstream.acceptsConnector() {
			return built, fmt.Errorf("upstreams[%d].connector_id requires an HTTPS upstream without downstream_resource", i)
		}
	}
	if err := t.identity.checkClient(built.upstreams); err != nil {
		return built, err
	}
	// 集約の宛先も上流と同じ一覧で比べ、一方のトークンがもう一方で通らないようにする。
	public := slices.Clone(built.upstreams)
	for _, aggregation := range settings.Aggregations {
		resource, err := url.Parse(t.resource(aggregation.Path))
		if err != nil {
			return built, err
		}
		public = append(public, UpstreamConfig{Resource: resource, Scopes: aggregatedScopes(aggregation, settings.Upstreams)})
		files = append(files, fileUpstream{Audience: aggregation.Audience})
	}
	if err := t.identity.assignAudiences(files, public); err != nil {
		return built, err
	}
	built.upstreams = public[:len(built.upstreams)]
	for i, aggregation := range settings.Aggregations {
		built.aggregations = append(built.aggregations, builtAggregation{UpstreamConfig: public[len(built.upstreams)+i], members: aggregation.Members})
	}
	return built, nil
}

func (t *managedTenant) resource(path string) string { return t.base.String() + "/mcp/" + path }

// aggregatedScopes は載せた上流のスコープの和を、名前の順に返す。
func aggregatedScopes(aggregation mcpgatewaydomain.AggregationSettings, upstreams []mcpgatewaydomain.UpstreamSettings) []string {
	scopes := []string{}
	for _, member := range aggregation.Members {
		for _, upstream := range upstreams {
			if upstream.Path == member.UpstreamPath && upstream.Scopes != nil {
				scopes = append(scopes, *upstream.Scopes...)
			}
		}
	}
	slices.Sort(scopes)
	return slices.Compact(scopes)
}

// route は検証済みの設定からハンドラーを作る。呼び出しは mu を持つ。
// 上限の回数と使用済みの DPoP の証明は、残った公開パスのものを引き継ぐ (REQ-MCPGATEWAY-031)。
func (t *managedTenant) route(built builtSettings) (*proxy_http.Router, error) {
	limiters, verifiers := map[string]*mcpgatewaydomain.LimitCounter{}, map[string]*verification_http.Verifier{}
	verifier := func(upstream UpstreamConfig) *verification_http.Verifier {
		key := upstream.Resource.String()
		if upstream.TokenConditions != nil {
			key += "\x00" + upstream.TokenConditions.Audience
		}
		if verifiers[key] = t.verifiers[key]; verifiers[key] == nil {
			verifiers[key] = &verification_http.Verifier{
				RealmURL: t.identity.AuthorizationServer, Resource: upstream.Resource.String(), Client: t.backchannel, External: upstream.TokenConditions,
			}
		}
		return verifiers[key]
	}
	options := map[string]proxy_http.Options{}
	handlers := make([]*proxy_http.Handler, 0, len(built.upstreams)+len(built.aggregations))
	for _, upstream := range built.upstreams {
		path := publicPath(upstream)
		if limiters[path] = t.limiters[path]; limiters[path] == nil {
			limiters[path] = &mcpgatewaydomain.LimitCounter{}
		}
		own := t.options(upstream)
		own.Admission = t.admission(path)
		own.Limits, own.Tokens, own.Tenant, own.PublicPath = limiters[path], verifier(upstream), t.config.Name, path
		handler, err := proxy_http.NewHandler(own)
		if err != nil {
			return nil, err
		}
		options[path] = own
		handlers = append(handlers, handler)
	}
	for _, aggregation := range built.aggregations {
		own := t.options(aggregation.UpstreamConfig)
		own.Admission = t.admission(publicPath(aggregation.UpstreamConfig))
		own.Limits, own.Tokens, own.Tenant, own.PublicPath = &mcpgatewaydomain.LimitCounter{}, verifier(aggregation.UpstreamConfig), t.config.Name, publicPath(aggregation.UpstreamConfig)
		for _, member := range aggregation.members {
			// 規則、上限、資格情報は上流のものを使い、公開 URL とトークンの検証だけを集約のものにする。
			inner := options[member.UpstreamPath]
			inner.Resource, inner.Tokens, inner.PublicPath, inner.Admission = own.Resource, own.Tokens, own.PublicPath, own.Admission
			handler, err := proxy_http.NewHandler(inner)
			if err != nil {
				return nil, err
			}
			included := proxy_http.Member{Path: member.UpstreamPath, Handler: handler}
			if member.Tools != nil {
				included.Tools = *member.Tools
			}
			own.Members = append(own.Members, included)
		}
		slices.SortFunc(own.Members, func(a, b proxy_http.Member) int { return strings.Compare(a.Path, b.Path) })
		handler, err := proxy_http.NewHandler(own)
		if err != nil {
			return nil, err
		}
		handlers = append(handlers, handler)
	}
	t.limiters, t.verifiers = limiters, verifiers
	return proxy_http.NewRouter(handlers...), nil
}

func (t *managedTenant) admission(path string) proxy_http.Admission {
	return mcpgatewaydomain.Admission{Gateway: t.gateway, Tenant: t.slots, Requests: t.requests, PublicPath: path}
}

func publicPath(upstream UpstreamConfig) string {
	return upstream.Resource.Path[strings.LastIndex(upstream.Resource.Path, "/")+1:]
}
