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
	Path           string          `json:"path"`
	UpstreamURL    string          `json:"upstream_url"`
	Authentication string          `json:"authentication"`
	ConnectorID    string          `json:"connector_id"`
	REST           *mcp.RESTConfig `json:"rest"`
	AllowedOrigins []string        `json:"allowed_origins"`
	GatewayRules   json.RawMessage `json:"gateway_rules"`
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
	if unsaved.client {
		created, err := clientusecases.CreateAdminOAuth2Client(ctx, d.adminClientDeps(), clientusecases.CreateAdminOAuth2ClientInput{
			ActorUserID: actorID, Now: now,
			Registration: clientusecases.RegisterClientInput{
				ClientName: relayGatewayName, ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantTokenExchange},
			},
		})
		if err != nil {
			return err
		}
		gateway.ClientID = created.Client.ClientID
	}
	saved, err := d.McpRelayRepo.Save(ctx, oauthports.McpRelayRegistration{
		ResourceServers: unsaved.servers, Gateway: gateway, ExpectedUpdatedAt: expectedUpdatedAt,
	})
	if err == nil && saved {
		return nil
	}
	if unsaved.client {
		// 片付けに失敗したら、残ったクライアントを競合の応答で隠さない。
		if deleteErr := clientusecases.DeleteAdminOAuth2Client(context.WithoutCancel(ctx), d.adminClientDeps(), actorID, gateway.ClientID, now); deleteErr != nil {
			return errors.Join(err, deleteErr)
		}
	}
	// 検証は通っているので、束縛の衝突も同時の変更である。読み直して登録し直せば成功するか、理由が分かる。
	if err != nil && !errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) {
		return err
	}
	_ = support.WriteProblem(c, http.StatusConflict, "mcp_gateway_conflict", "The gateway changed. Retry the registration.")
	return support.ErrResponseWritten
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
