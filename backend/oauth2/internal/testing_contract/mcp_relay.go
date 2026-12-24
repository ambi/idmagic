package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

// RunMcpRelayContract は、接続先と Gateway の上流を一体に保存し、競合したときにどちらも残さないことを両保存先で確かめる。
//
//spec:covers REQ-OAUTH2-140: 接続先と Gateway の作成または条件付きの更新を一体に確定し、古い更新と束縛の衝突では接続先も保存しないこと。
func RunMcpRelayContract(t *testing.T, relays oauthports.McpRelayRepository, gateways oauthports.McpGatewayRepository, servers oauthports.McpResourceServerRepository, f McpGatewayFixture) {
	t.Helper()
	ctx := context.Background()
	server := func(path string) *oauthdomain.McpResourceServer {
		id := f.NewID()
		return &oauthdomain.McpResourceServer{
			TenantID: f.TenantID, ID: id, Resource: "https://idp.example/mcp/" + path + "-" + id, Name: path,
			Scopes: []string{}, State: oauthdomain.McpResourceServerActive, CreatedAt: f.Now, UpdatedAt: f.Now,
		}
	}
	upstream := func(path string, s *oauthdomain.McpResourceServer) oauthdomain.McpGatewayUpstream {
		return oauthdomain.McpGatewayUpstream{Path: path, ResourceServerID: s.ID, UpstreamURL: "https://" + path + ".example/mcp", Authentication: "token_exchange"}
	}
	gateway := func(upstreams ...oauthdomain.McpGatewayUpstream) *oauthdomain.McpGateway {
		return &oauthdomain.McpGateway{
			TenantID: f.TenantID, ID: f.NewID(), Name: "Managed", Hosting: oauthdomain.McpGatewayManaged, ClientID: "client-" + f.NewID(),
			Upstreams: upstreams, Aggregations: []oauthdomain.McpGatewayAggregation{}, CreatedAt: f.Now, UpdatedAt: f.Now,
		}
	}
	stored := func(s *oauthdomain.McpResourceServer) bool {
		t.Helper()
		got, err := servers.FindByID(ctx, f.TenantID, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got != nil
	}
	bound := func(s *oauthdomain.McpResourceServer) string {
		t.Helper()
		got, err := gateways.FindByResourceServer(ctx, f.TenantID, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil {
			return ""
		}
		return got.ID
	}

	wiki, target := server("wiki"), server("target")
	created := gateway(upstream("relay-wiki", wiki))
	if saved, err := relays.Save(ctx, oauthports.McpRelayRegistration{ResourceServers: []*oauthdomain.McpResourceServer{wiki, target}, Gateway: created}); err != nil || !saved {
		t.Fatalf("create = (%v, %v)", saved, err)
	}
	if !stored(wiki) || !stored(target) || bound(wiki) != created.ID {
		t.Fatal("create did not save the servers and the gateway together")
	}

	mail := server("mail")
	updated := created.Clone()
	updated.Upstreams = append(updated.Upstreams, upstream("relay-mail", mail))
	updated.UpdatedAt = f.Now.Add(time.Second)
	if saved, err := relays.Save(ctx, oauthports.McpRelayRegistration{ResourceServers: []*oauthdomain.McpResourceServer{mail}, Gateway: &updated, ExpectedUpdatedAt: &created.UpdatedAt}); err != nil || !saved {
		t.Fatalf("update = (%v, %v)", saved, err)
	}
	if !stored(mail) || bound(mail) != created.ID || bound(wiki) != created.ID {
		t.Fatal("update did not add the upstream")
	}

	late := server("late")
	stale := created.Clone()
	stale.Upstreams = append(stale.Upstreams, upstream("relay-late", late))
	stale.UpdatedAt = f.Now.Add(2 * time.Second)
	if saved, err := relays.Save(ctx, oauthports.McpRelayRegistration{ResourceServers: []*oauthdomain.McpResourceServer{late}, Gateway: &stale, ExpectedUpdatedAt: &created.UpdatedAt}); err != nil || saved {
		t.Fatalf("stale update = (%v, %v)", saved, err)
	}
	if stored(late) || bound(mail) != created.ID {
		t.Fatal("a stale relay left a change behind")
	}

	taken := server("taken")
	conflicting := gateway(upstream("relay-wiki", taken))
	if saved, err := relays.Save(ctx, oauthports.McpRelayRegistration{ResourceServers: []*oauthdomain.McpResourceServer{taken}, Gateway: conflicting}); !errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) || saved {
		t.Fatalf("taken path = (%v, %v)", saved, err)
	}
	duplicate := server("duplicate")
	duplicate.Resource = wiki.Resource
	unsaved := gateway(upstream("relay-duplicate", duplicate))
	if saved, err := relays.Save(ctx, oauthports.McpRelayRegistration{ResourceServers: []*oauthdomain.McpResourceServer{duplicate}, Gateway: unsaved}); !errors.Is(err, oauthports.ErrMcpGatewayBindingTaken) || saved {
		t.Fatalf("taken resource = (%v, %v)", saved, err)
	}
	for _, s := range []*oauthdomain.McpResourceServer{taken, duplicate} {
		if stored(s) {
			t.Fatalf("a rejected relay saved resource server %q", s.Name)
		}
	}
	for _, g := range []*oauthdomain.McpGateway{conflicting, unsaved} {
		if got, err := gateways.FindByID(ctx, f.TenantID, g.ID); err != nil || got != nil {
			t.Fatalf("a rejected relay saved the gateway: (%+v, %v)", got, err)
		}
	}
}
