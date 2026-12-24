package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
)

// McpGatewayFixture は契約の検査が使う ID である。PostgreSQL では ID を UUID にし、接続先を先に保存する。
type McpGatewayFixture struct {
	TenantID string
	// NewID は新しい ID を返す。
	NewID func() string
	Now   time.Time
}

// RunMcpGatewayContract は、Gateway の全項目の往復、束縛の一意性、条件付きの更新、参照による検索を両保存先で確かめる。
//
//spec:covers REQ-OAUTH2-127: Gateway の配置方法、Gateway のクライアント、上流と集約の項目をすべて読み戻し、別の Gateway が使う Gateway のクライアント、マネージド型の公開パス、接続先を保存しないこと。
//spec:covers REQ-OAUTH2-129: 集約の公開パス、接続先、載せる上流とツールを保存すること。
func RunMcpGatewayContract(t *testing.T, gateways oauthports.McpGatewayRepository, servers oauthports.McpResourceServerRepository, f McpGatewayFixture) {
	t.Helper()
	ctx := context.Background()
	server := func(path string) string {
		id := f.NewID()
		s := &oauthdomain.McpResourceServer{
			TenantID: f.TenantID, ID: id, Resource: "https://idp.example/mcp/" + path + "-" + id, Name: path,
			Scopes: []string{}, State: oauthdomain.McpResourceServerActive, CreatedAt: f.Now, UpdatedAt: f.Now,
		}
		if err := servers.Save(ctx, s); err != nil {
			t.Fatalf("Save resource server: %v", err)
		}
		return id
	}
	docs, mail, all, selfHostedServer := server("docs"), server("mail"), server("all"), server("files")
	managed := &oauthdomain.McpGateway{
		TenantID: f.TenantID, ID: f.NewID(), Name: "Managed", Hosting: oauthdomain.McpGatewayManaged, ClientID: "client-" + f.NewID(),
		Upstreams: []oauthdomain.McpGatewayUpstream{
			{
				Path: "docs", ResourceServerID: docs, UpstreamURL: "https://docs.example/mcp", Authentication: "upstream_oauth",
				ConnectorID: "connector-1", AllowedOrigins: []string{"https://app.example"},
				REST: &mcp.RESTConfig{
					OpenAPI: `{"openapi":"3.1.0","paths":{"/pay":{"post":{"operationId":"pay"}}}}`,
					Tools:   []mcp.RESTSelection{{OperationID: "pay", Name: "pay", Description: "Pay"}},
				},
				GatewayRules: map[string]rules.ToolRule{
					"pay": {
						Impact:   rules.ImpactIrreversible,
						DenyWhen: "arguments.blocked == true", RequireApprovalWhen: "arguments.amount > 100",
						Limits: []rules.Limit{{By: []rules.LimitUnit{rules.LimitByAgent}, MaxRequests: 3, WindowSeconds: 60}},
					},
				},
			},
			{
				Path: "mail", ResourceServerID: mail, UpstreamURL: "https://mail.example/mcp", Authentication: "upstream_oauth",
				ConnectorID: "connector-2", AllowedOrigins: []string{"https://app.example", "https://mail.example"},
				REST: &mcp.RESTConfig{
					OpenAPI: `{"openapi":"3.0.3","paths":{"/send":{"post":{"operationId":"send","requestBody":{"content":{"application/json":{"schema":{"type":"object"}}}}}}}}`,
					Tools:   []mcp.RESTSelection{{OperationID: "send", Name: "send", Description: "Send mail"}},
				},
				GatewayRules: map[string]rules.ToolRule{"send": {
					Impact: rules.ImpactReversible, DenyWhen: "arguments.to == \"\"", RequireApprovalWhen: "arguments.external == true",
					Limits: []rules.Limit{{By: []rules.LimitUnit{rules.LimitByUser}, MaxRequests: 10, WindowSeconds: 3600}},
				}},
			},
		},
		Aggregations: []oauthdomain.McpGatewayAggregation{{
			Path: "all", ResourceServerID: all,
			Members: []oauthdomain.McpGatewayAggregationMember{{UpstreamPath: "docs", Tools: []string{"search"}}, {UpstreamPath: "mail", Tools: []string{"send", "read"}}},
		}},
		CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Minute),
	}
	testing_roundtrip.RequireFullyPopulated(t, *managed,
		testing_roundtrip.Except("Upstreams[].Downstream", "マネージド型は持たないので、セルフホスト型の Gateway で往復させる"),
		testing_roundtrip.Except("Upstreams[].GatewayRules[].RequireApproval", "条件による承認と併用できないので、下で足す refund の規則で往復させる"))
	managed.Upstreams[0].GatewayRules["refund"] = rules.ToolRule{RequireApproval: true}
	if err := managed.Validate(); err != nil {
		t.Fatalf("契約の入力が検証を通らない: %v", err)
	}
	if err := gateways.Create(ctx, managed); err != nil {
		t.Fatalf("Create managed: %v", err)
	}
	got, err := gateways.FindByID(ctx, f.TenantID, managed.ID)
	if err != nil || got == nil {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *managed, *got)

	selfHosted := &oauthdomain.McpGateway{
		TenantID: f.TenantID, ID: f.NewID(), Name: "Self-hosted", Hosting: oauthdomain.McpGatewaySelfHosted, ClientID: "client-" + f.NewID(),
		Upstreams: []oauthdomain.McpGatewayUpstream{{
			Path: "docs", ResourceServerID: selfHostedServer,
			Downstream: &oauthdomain.McpDownstream{Resource: "https://downstream.example/mcp", Scopes: []string{"files.read", "files.write"}},
		}},
		Aggregations: []oauthdomain.McpGatewayAggregation{},
		CreatedAt:    f.Now, UpdatedAt: f.Now,
	}
	if err := selfHosted.Validate(); err != nil {
		t.Fatalf("セルフホスト型の入力が検証を通らない: %v", err)
	}
	// セルフホスト型の公開パスはテナントの中で一意でなくてよい。公開 URL は配置先が決める。
	if err := gateways.Create(ctx, selfHosted); err != nil {
		t.Fatalf("Create self-hosted: %v", err)
	}
	got, err = gateways.FindByID(ctx, f.TenantID, selfHosted.ID)
	if err != nil || got == nil {
		t.Fatalf("FindByID self-hosted = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *selfHosted, *got)

	for name, find := range map[string]func() (*oauthdomain.McpGateway, error){
		"client": func() (*oauthdomain.McpGateway, error) {
			return gateways.FindByClientID(ctx, f.TenantID, managed.ClientID)
		},
		"managed path":    func() (*oauthdomain.McpGateway, error) { return gateways.FindManagedByPath(ctx, f.TenantID, "docs") },
		"aggregate path":  func() (*oauthdomain.McpGateway, error) { return gateways.FindManagedByPath(ctx, f.TenantID, "all") },
		"upstream server": func() (*oauthdomain.McpGateway, error) { return gateways.FindByResourceServer(ctx, f.TenantID, mail) },
		"aggregate server": func() (*oauthdomain.McpGateway, error) {
			return gateways.FindByResourceServer(ctx, f.TenantID, all)
		},
	} {
		if g, err := find(); err != nil || g == nil || g.ID != managed.ID {
			t.Fatalf("%s = (%+v, %v), want managed", name, g, err)
		}
	}
	if g, err := gateways.FindByResourceServer(ctx, f.TenantID, selfHostedServer); err != nil || g == nil || g.ID != selfHosted.ID {
		t.Fatalf("self-hosted server = (%+v, %v)", g, err)
	}
	if g, err := gateways.FindByClientID(ctx, f.NewID(), managed.ClientID); err != nil || g != nil {
		t.Fatalf("other tenant = (%+v, %v)", g, err)
	}

	spare := server("spare")
	for name, taken := range map[string]func(*oauthdomain.McpGateway){
		"client": func(g *oauthdomain.McpGateway) { g.ClientID = managed.ClientID },
		"path": func(g *oauthdomain.McpGateway) {
			g.Hosting = oauthdomain.McpGatewayManaged
			g.Upstreams = []oauthdomain.McpGatewayUpstream{{Path: "docs", ResourceServerID: spare, UpstreamURL: "https://x.example/mcp", Authentication: "token_exchange"}}
		},
		"resource server": func(g *oauthdomain.McpGateway) { g.Upstreams[0].ResourceServerID = docs },
	} {
		candidate := &oauthdomain.McpGateway{
			TenantID: f.TenantID, ID: f.NewID(), Name: name, Hosting: oauthdomain.McpGatewaySelfHosted, ClientID: "client-" + f.NewID(),
			Upstreams:    []oauthdomain.McpGatewayUpstream{{Path: "spare", ResourceServerID: spare}},
			Aggregations: []oauthdomain.McpGatewayAggregation{}, CreatedAt: f.Now, UpdatedAt: f.Now,
		}
		taken(candidate)
		if err := gateways.Create(ctx, candidate); !errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) {
			t.Fatalf("taken %s: err = %v", name, err)
		}
		if g, _ := gateways.FindByID(ctx, f.TenantID, candidate.ID); g != nil {
			t.Fatalf("taken %s: saved %+v", name, g)
		}
	}

	// 条件付きの更新は上流と集約を置き換え、古い更新を拒む。
	stale := managed.Clone()
	updated := managed.Clone()
	updated.Aggregations = []oauthdomain.McpGatewayAggregation{}
	updated.Upstreams = updated.Upstreams[:1]
	updated.UpdatedAt = managed.UpdatedAt.Add(time.Second)
	if saved, err := gateways.UpdateIfUnchanged(ctx, &updated, managed.UpdatedAt); err != nil || !saved {
		t.Fatalf("update = (%v, %v)", saved, err)
	}
	if g, err := gateways.FindByResourceServer(ctx, f.TenantID, mail); err != nil || g != nil {
		t.Fatalf("removed upstream still bound: (%+v, %v)", g, err)
	}
	if g, err := gateways.FindManagedByPath(ctx, f.TenantID, "all"); err != nil || g != nil {
		t.Fatalf("removed aggregation still routed: (%+v, %v)", g, err)
	}
	stale.Name = "stale"
	stale.UpdatedAt = updated.UpdatedAt.Add(time.Second)
	if saved, err := gateways.UpdateIfUnchanged(ctx, &stale, managed.UpdatedAt); err != nil || saved {
		t.Fatalf("stale update = (%v, %v)", saved, err)
	}
	// 外した接続先は別の Gateway が使える。
	reuse := selfHosted.Clone()
	reuse.Upstreams = append(reuse.Upstreams, oauthdomain.McpGatewayUpstream{Path: "mail", ResourceServerID: mail})
	reuse.UpdatedAt = selfHosted.UpdatedAt.Add(time.Second)
	if saved, err := gateways.UpdateIfUnchanged(ctx, &reuse, selfHosted.UpdatedAt); err != nil || !saved {
		t.Fatalf("reuse = (%v, %v)", saved, err)
	}
	conflicting := reuse.Clone()
	conflicting.Upstreams = append(conflicting.Upstreams, oauthdomain.McpGatewayUpstream{Path: "taken", ResourceServerID: docs})
	conflicting.UpdatedAt = reuse.UpdatedAt.Add(time.Second)
	if saved, err := gateways.UpdateIfUnchanged(ctx, &conflicting, reuse.UpdatedAt); !errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) || saved {
		t.Fatalf("conflicting update = (%v, %v)", saved, err)
	}

	for _, id := range []string{managed.ID, selfHosted.ID} {
		if err := gateways.Delete(ctx, f.TenantID, id); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if g, err := gateways.FindByID(ctx, f.TenantID, id); err != nil || g != nil {
			t.Fatalf("deleted = (%+v, %v)", g, err)
		}
	}
	if g, err := gateways.FindByResourceServer(ctx, f.TenantID, docs); err != nil || g != nil {
		t.Fatalf("deleted gateway still binds: (%+v, %v)", g, err)
	}
}
