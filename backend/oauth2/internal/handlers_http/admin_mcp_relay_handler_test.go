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
		"gateway_rules": map[string]any{"tools": map[string]any{"read_document": map[string]any{"deny_when": "false"}}},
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
	if upstream.Path != "wiki" || upstream.ResourceServerID != body["id"] || upstream.UpstreamURL != "https://wiki.example/mcp" || upstream.GatewayRules["read_document"].DenyWhen != "false" {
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

func connectorDefinition(name string) map[string]any {
	return map[string]any{
		"name": name, "authorization_endpoint": "https://drive.example/authorize", "token_endpoint": "https://drive.example/token",
		"client_id": "drive-client", "client_secret": "drive-secret", "allowed_scopes": []string{"files.read"},
	}
}

func connectorRelay(connector map[string]any) map[string]any {
	return map[string]any{"name": "Drive", "relay": map[string]any{
		"path": "drive", "upstream_url": "https://drive.example/mcp", "authentication": "upstream_oauth", "connector": connector,
	}}
}

func discoveredRelay(changes map[string]any) map[string]any {
	relay := map[string]any{
		"path": "drive", "upstream_url": "https://drive.example/mcp", "authentication": "upstream_oauth",
		"discovered_connector": map[string]any{"name": "Drive", "issuer": "https://login.example", "allowed_scopes": []string{"files.read"}},
	}
	maps.Copy(relay, changes)
	return map[string]any{"name": "Drive", "relay": relay}
}

//spec:covers REQ-OAUTH2-140: 検出した認可サーバーを指定した中継は、確かめた発行者と中継先の URL をコネクタの所有者へ渡し、作ったコネクタに上流を結ぶ
//verify:operation CreateAdminMcpResourceServer: relay.discovered_connector を指定した作成の 201 の応答
func TestAdminMcpRelayCreatesADiscoveredConnector(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	created, _ := f.send(t, http.MethodPost, relayServersPath, discoveredRelay(nil))
	gateways := f.saved(t)
	if created.Code != http.StatusCreated || len(gateways) != 1 || len(f.connectors.discovered) != 1 {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}
	definition := f.connectors.discovered[0]
	if gateways[0].Upstreams[0].ConnectorID != "connector-1" || definition.ConfirmedIssuer != "https://login.example" || definition.UpstreamURL != "https://drive.example/mcp" ||
		definition.TenantID != tenancydomain.DefaultTenantID || definition.TenantIssuer == "" || len(definition.AllowedScopes) != 1 {
		t.Fatalf("upstream = %+v, connector = %+v", gateways[0].Upstreams[0], definition)
	}
}

//spec:covers REQ-OAUTH2-140: 外部サービスの OAuth を使う中継は、コネクタと接続先と上流を一度に保存し、クライアントシークレットを返さない
//verify:operation CreateAdminMcpResourceServer: relay.connector を指定した作成の 201 の応答
func TestAdminMcpRelayCreatesItsConnector(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	created, body := f.send(t, http.MethodPost, relayServersPath, connectorRelay(connectorDefinition("Drive")))
	if created.Code != http.StatusCreated || body["dpop_bound_access_tokens_required"] != false {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}
	if strings.Contains(created.Body.String(), "secret") {
		t.Fatalf("response exposes a secret: %s", created.Body)
	}
	gateways := f.saved(t)
	if len(gateways) != 1 || len(gateways[0].Upstreams) != 1 || len(f.connectors.saved) != 1 {
		t.Fatalf("gateways = %+v, connectors = %v", gateways, f.connectors.saved)
	}
	upstream := gateways[0].Upstreams[0]
	definition, found := f.connectors.saved[upstream.ConnectorID]
	if !found || upstream.Authentication != "upstream_oauth" || definition.TenantID != tenancydomain.DefaultTenantID ||
		definition.ClientSecret != "drive-secret" || definition.TokenEndpoint != "https://drive.example/token" || len(definition.AllowedScopes) != 1 {
		t.Fatalf("upstream = %+v, connector = %+v", upstream, definition)
	}
}

//spec:covers REQ-OAUTH2-140: コネクタを伴う中継の拒否と保存の失敗は、コネクタ、クライアント、接続先、Gateway のどれも残さない
//verify:operation CreateAdminMcpResourceServer: relay.connector の拒否の状態コードとエラーの種類
func TestAdminMcpRelayRejectionLeavesNoConnector(t *testing.T) {
	relayWith := func(field string, value any) map[string]any {
		body := connectorRelay(connectorDefinition("Drive"))
		body["relay"].(map[string]any)[field] = value
		return body
	}
	for name, tc := range map[string]struct {
		body    map[string]any
		prepare func(*gatewayAdminFixture)
		status  int
		kind    string
	}{
		"with a registered connector": {body: relayWith("connector_id", "connector-9"), status: http.StatusBadRequest, kind: "invalid_request"},
		"with token exchange":         {body: relayWith("authentication", "token_exchange"), status: http.StatusBadRequest, kind: "invalid_request"},
		"unknown connector field":     {body: relayWith("connector", map[string]any{"rules": []any{}}), status: http.StatusBadRequest, kind: "invalid_request"},
		"private upstream":            {body: relayWith("upstream_url", "https://127.0.0.1/mcp"), status: http.StatusBadRequest, kind: "invalid_mcp_gateway"},
		"invalid connector": {
			body: relayWith("name", "x"), status: http.StatusBadRequest, kind: "invalid_request",
			prepare: func(f *gatewayAdminFixture) { f.connectors.err = oauthports.ErrMcpConnectorInvalid },
		},
		"with a discovered connector": {body: relayWith("discovered_connector", map[string]any{"name": "Drive"}), status: http.StatusBadRequest, kind: "invalid_request"},
		"discovered with a registered connector": {
			body: discoveredRelay(map[string]any{"connector_id": "connector-9"}), status: http.StatusBadRequest, kind: "invalid_request",
		},
		"discovered with token exchange": {
			body: discoveredRelay(map[string]any{"authentication": "token_exchange"}), status: http.StatusBadRequest, kind: "invalid_request",
		},
		"authorization server changed": {
			body: discoveredRelay(nil), status: http.StatusConflict, kind: "authorization_server_changed",
			prepare: func(f *gatewayAdminFixture) { f.connectors.err = oauthports.ErrMcpAuthorizationServerChanged },
		},
		"registration failed": {
			body: discoveredRelay(nil), status: http.StatusConflict, kind: "client_registration_failed",
			prepare: func(f *gatewayAdminFixture) { f.connectors.err = oauthports.ErrMcpClientRegistrationFailed },
		},
		"discovered but gateway changed": {
			body: discoveredRelay(nil), status: http.StatusConflict, kind: "mcp_gateway_conflict",
			prepare: func(f *gatewayAdminFixture) { f.relays.conflict = true },
		},
		"connector name taken": {
			body: connectorRelay(connectorDefinition("Taken")), status: http.StatusConflict, kind: "connector_conflict",
			prepare: func(f *gatewayAdminFixture) { f.connectors.err = oauthports.ErrMcpConnectorConflict },
		},
		"gateway changed": {
			body: connectorRelay(connectorDefinition("Drive")), status: http.StatusConflict, kind: "mcp_gateway_conflict",
			prepare: func(f *gatewayAdminFixture) { f.relays.conflict = true },
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGatewayAdminFixture(t, true)
			if tc.prepare != nil {
				tc.prepare(f)
			}
			servers := len(listMcpResourceServers(t, f.e))
			before, err := f.clients.FindAll(context.Background(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			rejected, body := f.send(t, http.MethodPost, relayServersPath, tc.body)
			if kind, _ := body["type"].(string); rejected.Code != tc.status || !strings.HasSuffix(kind, ":"+tc.kind) {
				t.Fatalf("= %d %s, want %d %s", rejected.Code, rejected.Body, tc.status, tc.kind)
			}
			after, err := f.clients.FindAll(context.Background(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			if len(f.connectors.saved) != 0 || len(after) != len(before) || len(listMcpResourceServers(t, f.e)) != servers || len(f.saved(t)) != 0 {
				t.Fatalf("a rejected relay left a registration behind: connectors=%v", f.connectors.saved)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-127, REQ-OAUTH2-140: 外部サービスの資格情報の送信先を決める上流は、connectors:write を持つ API アクセストークンでだけ保存できる
//verify:operation CreateAdminMcpResourceServer: upstream_oauth の relay に connectors:write を求める 403
//verify:operation CreateAdminMcpGateway: upstream_oauth の上流に connectors:write を求める 403
//verify:operation UpdateAdminMcpGateway: upstream_oauth の上流に connectors:write を求める 403
func TestAdminMcpUpstreamOAuthRequiresTheConnectorScope(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	existing, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", managedGateway("gateway"))
	if existing.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", existing.Code, existing.Body)
	}
	saved, _ := body["id"].(string)
	upstreams := func(authentication string) []any {
		upstream := map[string]any{"path": "files", "resource_server_id": "rs-files", "upstream_url": "https://drive.example/mcp", "authentication": authentication}
		if authentication == "upstream_oauth" {
			upstream["connector_id"] = "connector-9"
		}
		return []any{upstream}
	}
	limited := f.apiTokens.IssueApiToken("admin", "mcp-resource-servers:write")
	full := f.apiTokens.IssueApiToken("admin", "mcp-resource-servers:write", "connectors:write")
	for _, request := range []struct {
		name, method, path string
		body               map[string]any
	}{
		{"relay", http.MethodPost, relayServersPath, connectorRelay(connectorDefinition("Drive"))},
		{"create", http.MethodPost, "/api/admin/v1/mcp-gateways", map[string]any{"name": "Other", "hosting": "managed", "client_id": "gateway-2", "upstreams": upstreams("upstream_oauth")}},
		{"update", http.MethodPatch, "/api/admin/v1/mcp-gateways/" + saved, map[string]any{"upstreams": upstreams("upstream_oauth")}},
	} {
		t.Run(request.name, func(t *testing.T) {
			before := len(listMcpResourceServers(t, f.e)) + len(f.saved(t)) + len(f.connectors.saved)
			rejected := f.sendWithToken(t, limited, request.method, request.path, request.body)
			if rejected.Code != http.StatusForbidden || !strings.Contains(rejected.Header().Get("WWW-Authenticate"), `scope="connectors:write"`) {
				t.Fatalf("limited token: %d %s %v", rejected.Code, rejected.Body, rejected.Header())
			}
			if after := len(listMcpResourceServers(t, f.e)) + len(f.saved(t)) + len(f.connectors.saved); after != before {
				t.Fatal("a rejected request saved something")
			}
		})
	}
	// コネクタを使わない上流の保存には、追加のスコープを求めない。
	if renamed := f.sendWithToken(t, limited, http.MethodPatch, "/api/admin/v1/mcp-gateways/"+saved, map[string]any{"name": "Renamed"}); renamed.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", renamed.Code, renamed.Body)
	}
	if created := f.sendWithToken(t, full, http.MethodPost, relayServersPath, connectorRelay(connectorDefinition("Drive"))); created.Code != http.StatusCreated {
		t.Fatalf("full token: %d %s", created.Code, created.Body)
	}
}
