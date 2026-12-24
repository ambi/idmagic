package handlers_http_test

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const relayServersPath = "/api/admin/v1/mcp-resource-servers"

func relayServer(name, path, upstreamURL string) map[string]any {
	return map[string]any{"name": name, "relay": map[string]any{
		"path": path, "upstream_url": upstreamURL, "authentication": "token_exchange",
		"gateway_rules": map[string]any{"tools": map[string]any{"read_document": map[string]any{"impact": "none"}}},
	}}
}

func resourcesByURL(servers []map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, server := range servers {
		resource, _ := server["resource"].(string)
		out[resource] = server
	}
	return out
}

//spec:covers REQ-OAUTH2-140: 一度の作成で接続先、上流の接続先、クライアント、マネージド型の Gateway を保存し、次の中継は同じ Gateway に加え、シークレットを返さない
//verify:operation CreateAdminMcpResourceServer: relay を指定した作成の 201 の応答
func TestAdminMcpRelayRegistersServerAndUpstreamTogether(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	created, body := f.send(t, http.MethodPost, relayServersPath, relayServer("Wiki", "wiki", "https://wiki.example/mcp"))
	if created.Code != http.StatusCreated || body["resource"] != gatewayIssuer+"/mcp/wiki" {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}
	if strings.Contains(created.Body.String(), "secret") {
		t.Fatalf("response exposes a secret: %s", created.Body)
	}
	listed := resourcesByURL(listMcpResourceServers(t, f.e))
	if target := listed["https://wiki.example/mcp"]; target == nil || target["dpop_bound_access_tokens_required"] != true {
		t.Fatalf("upstream resource server = %v", target)
	}
	gateways := f.saved(t)
	if len(gateways) != 1 || !gateways[0].IsManaged() || len(gateways[0].Upstreams) != 1 {
		t.Fatalf("gateways = %+v", gateways)
	}
	upstream := gateways[0].Upstreams[0]
	if upstream.Path != "wiki" || upstream.ResourceServerID != body["id"] || upstream.UpstreamURL != "https://wiki.example/mcp" || upstream.GatewayRules["read_document"].Impact != "none" {
		t.Fatalf("upstream = %+v", upstream)
	}
	client, err := f.clients.FindByID(context.Background(), tenancydomain.DefaultTenantID, gateways[0].ClientID)
	if err != nil || client == nil || client.ClientType != spec.ClientConfidential || len(client.GrantTypes) != 1 || client.GrantTypes[0] != spec.GrantTokenExchange {
		t.Fatalf("gateway client = (%+v, %v)", client, err)
	}

	// 上流の接続先が登録済みなら、そのまま使う。
	second, _ := f.send(t, http.MethodPost, relayServersPath, relayServer("Target", "target", "https://target.example/mcp"))
	if second.Code != http.StatusCreated {
		t.Fatalf("second: %d %s", second.Code, second.Body)
	}
	gateways = f.saved(t)
	if len(gateways) != 1 || len(gateways[0].Upstreams) != 2 {
		t.Fatalf("second relay did not reuse the gateway: %+v", gateways)
	}
	if after := listMcpResourceServers(t, f.e); len(after) != len(listed)+1 {
		t.Fatalf("resource servers = %d, want %d", len(after), len(listed)+1)
	}
}

//spec:covers REQ-OAUTH2-140: 保存の時点で Gateway が変わっていれば 409 で拒否し、中継のために作ったクライアントを残さない
//verify:operation CreateAdminMcpResourceServer: relay の保存が競合したときの 409
func TestAdminMcpRelayConflictRemovesCreatedClient(t *testing.T) {
	for name, cause := range map[string]error{"changed": nil, "binding taken": oauthports.ErrMcpGatewayBindingTaken} {
		t.Run(name, func(t *testing.T) {
			f := newGatewayAdminFixture(t, true)
			f.relays.conflict, f.relays.err = true, cause
			before, err := f.clients.FindAll(context.Background(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			rejected, body := f.send(t, http.MethodPost, relayServersPath, relayServer("Wiki", "wiki", "https://wiki.example/mcp"))
			if kind, _ := body["type"].(string); rejected.Code != http.StatusConflict || !strings.HasSuffix(kind, ":mcp_gateway_conflict") {
				t.Fatalf("= %d %s, want 409 mcp_gateway_conflict", rejected.Code, rejected.Body)
			}
			after, err := f.clients.FindAll(context.Background(), tenancydomain.DefaultTenantID)
			if err != nil || len(after) != len(before) {
				t.Fatalf("clients = (%d, %v), want %d", len(after), err, len(before))
			}
		})
	}
}

//spec:covers REQ-OAUTH2-140: 上限の長さの名前でも、同時に作る上流の接続先の名前を上限に収める
func TestAdminMcpRelayFitsUpstreamNameWithinLimit(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	name := strings.Repeat("文", spec.LengthDisplayName)
	created, _ := f.send(t, http.MethodPost, relayServersPath, relayServer(name, "wiki", "https://wiki.example/mcp"))
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}
	got, _ := resourcesByURL(listMcpResourceServers(t, f.e))["https://wiki.example/mcp"]["name"].(string)
	const suffix = " (upstream)"
	if want := strings.Repeat("文", spec.LengthDisplayName-len(suffix)) + suffix; got != want {
		t.Fatalf("upstream name = %q, want %q", got, want)
	}
}

//spec:covers REQ-OAUTH2-140: 上流が 50 件に達した Gateway と、トークンを交換できない Gateway を避け、残りのうち最も古いマネージド型へ加える
func TestAdminMcpRelayChoosesOldestGatewayWithRoom(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	ctx := context.Background()
	base := &oauthdomain.McpGateway{TenantID: tenancydomain.DefaultTenantID, Hosting: oauthdomain.McpGatewayManaged}
	now := time.Now().UTC()
	save := func(id, client string, minutes, upstreams int) {
		g := base.Clone()
		g.ID, g.Name, g.ClientID = id, id, client
		g.CreatedAt = now.Add(time.Duration(minutes) * time.Minute)
		g.UpdatedAt = g.CreatedAt
		for i := range upstreams {
			suffix := id + "-" + strings.Repeat("x", i+1)
			g.Upstreams = append(g.Upstreams, oauthdomain.McpGatewayUpstream{Path: suffix, ResourceServerID: suffix})
		}
		if err := f.gateways.Create(ctx, &g); err != nil {
			t.Fatal(err)
		}
	}
	second, err := f.clients.FindByID(ctx, tenancydomain.DefaultTenantID, "exchanging")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"exchanging-2", "exchanging-3"} {
		client := *second
		client.ClientID = id
		if err := f.clients.Save(ctx, &client); err != nil {
			t.Fatal(err)
		}
	}
	save("full", "exchanging-2", 0, oauthdomain.MaxMcpGatewayUpstreams)
	save("cannot-exchange", "gateway", 1, 0)
	save("newer", "exchanging-3", 3, 0)
	save("older", "exchanging", 2, 0)
	created, body := f.send(t, http.MethodPost, relayServersPath, relayServer("Wiki", "wiki", "https://wiki.example/mcp"))
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}
	id, _ := body["id"].(string)
	bound, err := f.gateways.FindByResourceServer(ctx, tenancydomain.DefaultTenantID, id)
	if err != nil || bound == nil || bound.ID != "older" {
		t.Fatalf("bound gateway = (%+v, %v), want older", bound, err)
	}
}

//spec:covers REQ-OAUTH2-140: 拒否した中継は接続先、Gateway、クライアントのどれも残さない
//verify:operation CreateAdminMcpResourceServer: relay の拒否の状態コードとエラーの種類
func TestAdminMcpRelayRejectionLeavesNothing(t *testing.T) {
	relayWith := func(field string, value any) map[string]any {
		body := relayServer("Wiki", "wiki", "https://wiki.example/mcp")
		relay := maps.Clone(body["relay"].(map[string]any))
		relay[field] = value
		body["relay"] = relay
		return body
	}
	withResource := relayServer("Wiki", "wiki", "https://wiki.example/mcp")
	withResource["resource"] = "https://wiki.example/mcp"
	unnamed := relayServer("", "wiki", "https://wiki.example/mcp")
	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		kind   string
		keys   bool
	}{
		"resource and relay":    {withResource, http.StatusBadRequest, "invalid_request", true},
		"unknown field":         {relayWith("resource_server_id", "rs-docs"), http.StatusBadRequest, "invalid_request", true},
		"no name":               {unnamed, http.StatusBadRequest, "invalid_resource_server", true},
		"bad path":              {relayWith("path", "Bad_Path"), http.StatusBadRequest, "invalid_mcp_gateway", true},
		"private upstream":      {relayWith("upstream_url", "https://127.0.0.1/mcp"), http.StatusBadRequest, "invalid_mcp_gateway", true},
		"no authentication":     {relayWith("authentication", ""), http.StatusBadRequest, "invalid_mcp_gateway", true},
		"connector missing":     {relayWith("authentication", "upstream_oauth"), http.StatusBadRequest, "invalid_mcp_gateway", true},
		"bad rule":              {relayWith("gateway_rules", map[string]any{"tools": map[string]any{"x": map[string]any{"deny_when": "("}}}), http.StatusBadRequest, "invalid_mcp_gateway", true},
		"existing public url":   {relayWith("path", "docs"), http.StatusConflict, "resource_exists", true},
		"upstream is itself":    {relayWith("upstream_url", gatewayIssuer+"/mcp/wiki"), http.StatusBadRequest, "invalid_mcp_gateway", true},
		"signing key is absent": {relayServer("Wiki", "wiki", "https://wiki.example/mcp"), http.StatusServiceUnavailable, "temporarily_unavailable", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGatewayAdminFixture(t, tc.keys)
			servers := len(listMcpResourceServers(t, f.e))
			before, err := f.clients.FindAll(context.Background(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			rejected, body := f.send(t, http.MethodPost, relayServersPath, tc.body)
			kind, _ := body["type"].(string)
			if rejected.Code != tc.status || !strings.HasSuffix(kind, ":"+tc.kind) {
				t.Fatalf("= %d %s, want %d %s", rejected.Code, rejected.Body, tc.status, tc.kind)
			}
			after, err := f.clients.FindAll(context.Background(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			if len(listMcpResourceServers(t, f.e)) != servers || len(f.saved(t)) != 0 || len(after) != len(before) {
				t.Fatal("a rejected relay left a registration behind")
			}
		})
	}
	t.Run("update", func(t *testing.T) {
		f := newGatewayAdminFixture(t, true)
		rejected, body := f.send(t, http.MethodPatch, relayServersPath+"/rs-tools", relayServer("Tools", "tools", "https://wiki.example/mcp"))
		if kind, _ := body["type"].(string); rejected.Code != http.StatusBadRequest || !strings.HasSuffix(kind, ":invalid_request") || len(f.saved(t)) != 0 {
			t.Fatalf("update with relay: %d %s", rejected.Code, rejected.Body)
		}
	})
}
