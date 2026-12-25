// 接続先の登録と同時に、マネージド型の Gateway の上流を保存する (REQ-OAUTH2-140)。
package handlers_http

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	clientusecases "github.com/ambi/idmagic/backend/oauth2/internal/client/usecases"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

// relayGatewayName は、中継の登録が作る Gateway とそのクライアントの名前である。管理者は後から変えられる。
const relayGatewayName = "Managed gateway"

// mcpRelayRequest は接続先の登録に添える上流の本文である。接続先は登録そのものが決めるので受け取らない。
type mcpRelayRequest struct {
	Path           string `json:"path"`
	UpstreamURL    string `json:"upstream_url"`
	Authentication string `json:"authentication"`
	ConnectorID    string `json:"connector_id"`
	// Connector は中継と同時に作るコネクタの定義である。登録済みのコネクタを指す ConnectorID とは排他である。
	Connector *mcpRelayConnectorRequest `json:"connector"`
	// DiscoveredConnector は、検出した認可サーバーに登録するコネクタである。ほかの二つとは排他である。
	DiscoveredConnector *mcpRelayDiscoveredConnectorRequest `json:"discovered_connector"`
	REST                *mcp.RESTConfig                     `json:"rest"`
	AllowedOrigins      []string                            `json:"allowed_origins"`
	GatewayRules        json.RawMessage                     `json:"gateway_rules"`
}

type mcpRelayDiscoveredConnectorRequest struct {
	Name          string   `json:"name"`
	Issuer        string   `json:"issuer"`
	AllowedScopes []string `json:"allowed_scopes"`
	ClientID      string   `json:"client_id"`
	ClientSecret  string   `json:"client_secret"`
}

type mcpRelayConnectorRequest struct {
	Name                    string   `json:"name"`
	AuthorizationEndpoint   string   `json:"authorization_endpoint"`
	TokenEndpoint           string   `json:"token_endpoint"`
	RevocationEndpoint      string   `json:"revocation_endpoint"`
	ClientID                string   `json:"client_id"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	ClientSecret            string   `json:"client_secret"`
	AllowedScopes           []string `json:"allowed_scopes"`
}

func (r mcpRelayConnectorRequest) definition(tenantID string) oauthports.McpConnectorDefinition {
	return oauthports.McpConnectorDefinition{
		TenantID: tenantID, Name: r.Name, AuthorizationEndpoint: r.AuthorizationEndpoint, TokenEndpoint: r.TokenEndpoint,
		RevocationEndpoint: r.RevocationEndpoint, ClientID: r.ClientID, ClientSecret: r.ClientSecret,
		TokenEndpointAuthMethod: r.TokenEndpointAuthMethod, AllowedScopes: r.AllowedScopes,
	}
}

// createsConnector は、中継と同時にコネクタを作るかを返す。
func (r mcpRelayRequest) createsConnector() bool {
	return r.Connector != nil || r.DiscoveredConnector != nil
}

// connectorProblem は、同時に作るコネクタと組み合わせられない指定の理由を返す。なければ空文字列を返す。
func (r mcpRelayRequest) connectorProblem() string {
	switch {
	case !r.createsConnector():
		return ""
	case r.Connector != nil && r.DiscoveredConnector != nil:
		return "relay.connector cannot be combined with relay.discovered_connector."
	case r.ConnectorID != "":
		return "A new connector cannot be combined with relay.connector_id."
	case r.Authentication == "token_exchange":
		return "A new connector requires upstream_oauth authentication."
	default:
		return ""
	}
}

func (r mcpRelayRequest) domain(resourceServerID string) (oauthdomain.McpGatewayUpstream, error) {
	return mcpGatewayUpstreamRequest{
		Path: r.Path, ResourceServerID: resourceServerID, UpstreamURL: r.UpstreamURL, Authentication: r.Authentication,
		ConnectorID: r.ConnectorID, REST: r.REST, AllowedOrigins: r.AllowedOrigins, GatewayRules: r.GatewayRules,
	}.domain()
}

// unsavedMcpRelay は、Gateway と同じ保存で初めて作る対象である。Gateway の検証は、これらを保存済みとして扱う。
type unsavedMcpRelay struct {
	servers []*oauthdomain.McpResourceServer
	// client は、検証を通った後に Token Exchange のグラントを持つクライアントを作ることを表す。
	client bool
}

func (u unsavedMcpRelay) find(match func(*oauthdomain.McpResourceServer) bool) *oauthdomain.McpResourceServer {
	if i := slices.IndexFunc(u.servers, match); i >= 0 {
		return u.servers[i]
	}
	return nil
}

// saveMcpRelay は検証済みの接続先を、中継する上流と一体に保存する。応答を書いたときは
// support.ErrResponseWritten を返す。
//
//status:follow
func (d Deps) saveMcpRelay(c *echo.Context, actorID string, server *oauthdomain.McpResourceServer, relay mcpRelayRequest) error {
	ctx := c.Request().Context()
	if relay.createsConnector() {
		relay.ConnectorID = unsavedMcpConnectorID
	}
	upstream, err := relay.domain(server.ID)
	if err != nil {
		return writeInvalidMcpGateway(c, err.Error())
	}
	existing, err := d.mcpGatewayForRelay(ctx, server.TenantID, upstream.Authentication)
	if err != nil {
		return err
	}
	unsaved := unsavedMcpRelay{servers: []*oauthdomain.McpResourceServer{server}, client: existing == nil}
	target, err := d.unregisteredMcpRelayTarget(ctx, server, upstream)
	if err != nil {
		return err
	}
	if target != nil {
		unsaved.servers = append(unsaved.servers, target)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	gateway, expectedUpdatedAt, err := mcpGatewayWithRelay(existing, server.TenantID, now)
	if err != nil {
		return err
	}
	gateway.Upstreams = append(gateway.Upstreams, upstream)
	if err := d.validateMcpGateway(c, gateway, unsaved); err != nil {
		return err
	}
	if target != nil {
		if err := target.Validate(); err != nil {
			return writeInvalidMcpGateway(c, err.Error())
		}
	}
	var cleanup mcpRelayCleanup
	if relay.createsConnector() {
		connectorID, err := d.createMcpRelayConnector(c, server.TenantID, relay)
		if err != nil {
			return err
		}
		cleanup.add(func(ctx context.Context) error {
			return d.McpConnectors.DeleteConnector(ctx, server.TenantID, connectorID)
		})
		gateway.Upstreams[len(gateway.Upstreams)-1].ConnectorID = connectorID
	}
	if unsaved.client {
		created, err := clientusecases.CreateAdminOAuth2Client(ctx, d.adminClientDeps(), clientusecases.CreateAdminOAuth2ClientInput{
			ActorUserID: actorID, Now: now,
			Registration: clientusecases.RegisterClientInput{
				ClientName: relayGatewayName, ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantTokenExchange},
			},
		})
		if err != nil {
			return errors.Join(err, cleanup.run(ctx))
		}
		gateway.ClientID = created.Client.ClientID
		cleanup.add(func(ctx context.Context) error {
			return clientusecases.DeleteAdminOAuth2Client(ctx, d.adminClientDeps(), actorID, gateway.ClientID, now)
		})
	}
	saved, err := d.McpRelayRepo.Save(ctx, oauthports.McpRelayRegistration{
		ResourceServers: unsaved.servers, Gateway: gateway, ExpectedUpdatedAt: expectedUpdatedAt,
	})
	if err == nil && saved {
		return nil
	}
	// 片付けに失敗したら、残ったクライアントとコネクタを競合の応答で隠さない。
	if cleanupErr := cleanup.run(ctx); cleanupErr != nil {
		return errors.Join(err, cleanupErr)
	}
	// 検証は通っているので、束縛の衝突も同時の変更である。読み直して登録し直せば成功するか、理由が分かる。
	if err != nil && !errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) {
		return err
	}
	_ = support.WriteProblem(c, http.StatusConflict, "mcp_gateway_conflict", "The gateway changed. Retry the registration.")
	return support.ErrResponseWritten
}

// unsavedMcpConnectorID は、検証を通った後に作るコネクタの ID の代わりに、上流の検証へ渡す値である。
const unsavedMcpConnectorID = "unsaved"

// mcpRelayCleanup は、中継の保存の前に作ったものを、保存が失敗したときに消す操作である。
type mcpRelayCleanup []func(context.Context) error

func (m *mcpRelayCleanup) add(remove func(context.Context) error) { *m = append(*m, remove) }

// run は要求が取り消されていても、作ったものを新しい順にすべて消す。
func (m mcpRelayCleanup) run(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	var failed error
	for _, remove := range slices.Backward(m) {
		failed = errors.Join(failed, remove(ctx))
	}
	return failed
}

// createMcpRelayConnector は中継の上流が使うコネクタを作る。応答を書いたときは support.ErrResponseWritten を返す。
//
//status:follow
func (d Deps) createMcpRelayConnector(c *echo.Context, tenantID string, relay mcpRelayRequest) (string, error) {
	if d.McpConnectors == nil {
		return "", errors.New("upstream OAuth connectors are not configured")
	}
	var id string
	var err error
	if discovered := relay.DiscoveredConnector; discovered != nil {
		id, err = d.McpConnectors.CreateDiscoveredConnector(c.Request().Context(), oauthports.McpDiscoveredConnectorDefinition{
			TenantID: tenantID, TenantIssuer: support.RequestIssuer(c, d.Issuer), Name: discovered.Name, UpstreamURL: relay.UpstreamURL,
			ConfirmedIssuer: discovered.Issuer, ClientID: discovered.ClientID, ClientSecret: discovered.ClientSecret, AllowedScopes: discovered.AllowedScopes,
		})
	} else {
		id, err = d.McpConnectors.CreateConnector(c.Request().Context(), relay.Connector.definition(tenantID))
	}
	switch {
	case errors.Is(err, oauthports.ErrMcpConnectorInvalid):
		_ = support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The connector definition is invalid.")
		return "", support.ErrResponseWritten
	case errors.Is(err, oauthports.ErrMcpConnectorConflict):
		_ = support.WriteProblem(c, http.StatusConflict, "connector_conflict", "The connector conflicts with an existing one.")
		return "", support.ErrResponseWritten
	case errors.Is(err, oauthports.ErrMcpAuthorizationServerChanged):
		_ = support.WriteProblem(c, http.StatusConflict, "authorization_server_changed", "The upstream no longer declares the confirmed authorization server.")
		return "", support.ErrResponseWritten
	case errors.Is(err, oauthports.ErrMcpClientRegistrationFailed):
		_ = support.WriteProblem(c, http.StatusConflict, "client_registration_failed", "The authorization server did not register the client automatically.")
		return "", support.ErrResponseWritten
	}
	return id, err
}

// mcpGatewayForRelay は、上流を加えられるマネージド型の Gateway のうち最も古いものを返す。なければ nil を返す。
func (d Deps) mcpGatewayForRelay(ctx context.Context, tenantID, authentication string) (*oauthdomain.McpGateway, error) {
	gateways, err := d.McpGatewayRepo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(gateways, func(a, b *oauthdomain.McpGateway) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	for _, g := range gateways {
		if !g.IsManaged() || len(g.Upstreams) >= oauthdomain.MaxMcpGatewayUpstreams {
			continue
		}
		client, err := d.ClientRepo.FindByID(ctx, tenantID, g.ClientID)
		if err != nil {
			return nil, err
		}
		if client != nil && (authentication != "token_exchange" || slices.Contains(client.GrantTypes, spec.GrantTokenExchange)) {
			return g, nil
		}
	}
	return nil, nil //nolint:nilnil // 加えられる Gateway がないことは誤りでなく、呼び出し側が新しく作る。
}

// mcpGatewayWithRelay は、上流を加える Gateway の写しと、条件付きの更新に使う更新時刻を返す。existing が nil なら
// 新しい Gateway を返す。その ClientID は検証を通った後に決まる。
func mcpGatewayWithRelay(existing *oauthdomain.McpGateway, tenantID string, now time.Time) (*oauthdomain.McpGateway, *time.Time, error) {
	if existing != nil {
		g, expected := existing.Clone(), existing.UpdatedAt
		g.UpdatedAt = now
		if !now.After(expected) {
			g.UpdatedAt = expected.Add(time.Microsecond)
		}
		return &g, &expected, nil
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, nil, err
	}
	return &oauthdomain.McpGateway{
		TenantID: tenantID, ID: id, Name: relayGatewayName, Hosting: oauthdomain.McpGatewayManaged, ClientID: "unsaved",
		Upstreams: []oauthdomain.McpGatewayUpstream{}, Aggregations: []oauthdomain.McpGatewayAggregation{},
		CreatedAt: now, UpdatedAt: now,
	}, nil, nil
}

// unregisteredMcpRelayTarget は、トークン交換の宛先がまだ登録されていなければ、その接続先を返す。
func (d Deps) unregisteredMcpRelayTarget(ctx context.Context, server *oauthdomain.McpResourceServer, upstream oauthdomain.McpGatewayUpstream) (*oauthdomain.McpResourceServer, error) {
	if upstream.Authentication != "token_exchange" || upstream.UpstreamURL == server.Resource {
		return nil, nil //nolint:nilnil // 作る接続先がないことを表す。自分自身を指す上流は Gateway の検証が拒む。
	}
	registered, err := d.McpResourceServerRepo.FindByResource(ctx, server.TenantID, upstream.UpstreamURL)
	if err != nil || registered != nil {
		return nil, err
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	const suffix = " (upstream)"
	name := []rune(server.Name)
	name = name[:min(len(name), spec.LengthDisplayName-len(suffix))]
	required := true
	return &oauthdomain.McpResourceServer{
		TenantID: server.TenantID, ID: id, Resource: upstream.UpstreamURL, Name: string(name) + suffix, Scopes: []string{},
		State: oauthdomain.McpResourceServerActive, CreatedAt: server.CreatedAt, UpdatedAt: server.UpdatedAt,
		AccessTokenTTLSeconds: oauthdomain.DefaultMcpAccessTokenTTLSeconds, DPoPRequired: &required,
	}, nil
}
