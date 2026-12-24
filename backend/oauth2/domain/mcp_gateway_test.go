package domain

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

func validManagedGateway() McpGateway {
	now := time.Now().UTC()
	return McpGateway{
		TenantID: "tenant-1", ID: "gateway-1", Name: "Gateway", Hosting: McpGatewayManaged, ClientID: "evaluator",
		Upstreams: []McpGatewayUpstream{
			{Path: "docs", ResourceServerID: "rs-docs", UpstreamURL: "https://docs.example/mcp", Authentication: "token_exchange"},
			{Path: "mail", ResourceServerID: "rs-mail", UpstreamURL: "https://mail.example/mcp", Authentication: "upstream_oauth", ConnectorID: "c"},
		},
		Aggregations: []McpGatewayAggregation{{
			Path: "all", ResourceServerID: "rs-all",
			Members: []McpGatewayAggregationMember{{UpstreamPath: "docs"}, {UpstreamPath: "mail", Tools: []string{"send"}}},
		}},
		CreatedAt: now, UpdatedAt: now,
	}
}

func validSelfHostedGateway() McpGateway {
	g := validManagedGateway()
	g.Hosting = McpGatewaySelfHosted
	g.Aggregations = nil
	g.Upstreams = []McpGatewayUpstream{{
		Path: "files", ResourceServerID: "rs-files",
		Downstream: &McpDownstream{Resource: "https://storage.example/mcp", Scopes: []string{"files.read", "files.write"}},
	}}
	return g
}

//spec:covers REQ-OAUTH2-091: 上流の方式と URL は登録の所有者でも検証する。
func TestManagedMcpUpstreamRejectsUnsafeTargets(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"exchange", `{"upstream_url":"https://upstream.example/mcp","authentication":"token_exchange"}`, true},
		{"vault", `{"upstream_url":"https://upstream.example/mcp","authentication":"upstream_oauth","connector_id":"external"}`, true},
		{"unknown authentication", `{"upstream_url":"https://upstream.example/mcp","authentication":"password"}`, false},
		{"missing authentication", `{"upstream_url":"https://upstream.example/mcp"}`, false},
		{"missing upstream", `{"authentication":"token_exchange"}`, false},
		{"missing connector", `{"upstream_url":"https://upstream.example/mcp","authentication":"upstream_oauth"}`, false},
		{"irrelevant connector", `{"upstream_url":"https://upstream.example/mcp","authentication":"token_exchange","connector_id":"external"}`, false},
		{"http", `{"upstream_url":"http://upstream.example/mcp","authentication":"token_exchange"}`, false},
		{"userinfo", `{"upstream_url":"https://user:secret@upstream.example/mcp","authentication":"token_exchange"}`, false},
		{"query", `{"upstream_url":"https://upstream.example/mcp?token=secret","authentication":"token_exchange"}`, false},
		{"fragment", `{"upstream_url":"https://upstream.example/mcp#x","authentication":"token_exchange"}`, false},
		{"loopback", `{"upstream_url":"https://127.0.0.1/mcp","authentication":"token_exchange"}`, false},
		{"private ipv6", `{"upstream_url":"https://[fd00::1]/mcp","authentication":"token_exchange"}`, false},
		{"dot segment", `{"upstream_url":"https://upstream.example/a/../mcp","authentication":"token_exchange"}`, false},
		{"encoded path", `{"upstream_url":"https://upstream.example/%2fadmin","authentication":"token_exchange"}`, false},
		{"origin path", `{"upstream_url":"https://upstream.example/mcp","authentication":"token_exchange","allowed_origins":["https://agent.example/path"]}`, false},
		{"downstream", `{"upstream_url":"https://upstream.example/mcp","authentication":"token_exchange","downstream":{"resource":"https://s.example/mcp","scopes":["a"]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := validManagedGateway()
			g.Aggregations = nil
			upstream := McpGatewayUpstream{Path: "docs", ResourceServerID: "rs-docs"}
			if err := json.Unmarshal([]byte(tc.config), &upstream); err != nil {
				t.Fatal(err)
			}
			g.Upstreams = []McpGatewayUpstream{upstream}
			if err := g.Validate(); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, validation error=%v", tc.valid, err)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-117: 上流の宛先は、セルフホスト型の Gateway の上流だけが、https の別の宛先と交換に使えるスコープで持てる
func TestMcpGatewayDownstreamValidation(t *testing.T) {
	validate := func(edit func(*McpGatewayUpstream)) error {
		g := validSelfHostedGateway()
		edit(&g.Upstreams[0])
		return g.Validate()
	}
	if err := validate(func(*McpGatewayUpstream) {}); err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, maxDownstreamScopes+1)
	for i := range tooMany {
		tooMany[i] = "s" + strconv.Itoa(i)
	}
	for name, edit := range map[string]func(*McpGatewayUpstream){
		"upstream url":    func(u *McpGatewayUpstream) { u.UpstreamURL = "https://upstream.example/mcp" },
		"authentication":  func(u *McpGatewayUpstream) { u.Authentication = "token_exchange" },
		"allowed origins": func(u *McpGatewayUpstream) { u.AllowedOrigins = []string{"https://app.example"} },
		"http":            func(u *McpGatewayUpstream) { u.Downstream.Resource = "http://storage.example/mcp" },
		"relative":        func(u *McpGatewayUpstream) { u.Downstream.Resource = "/mcp" },
		"fragment":        func(u *McpGatewayUpstream) { u.Downstream.Resource = "https://storage.example/mcp#x" },
		"no scopes":       func(u *McpGatewayUpstream) { u.Downstream.Scopes = nil },
		"too many scopes": func(u *McpGatewayUpstream) { u.Downstream.Scopes = tooMany },
		"duplicate scope": func(u *McpGatewayUpstream) { u.Downstream.Scopes = []string{"files.read", "files.read"} },
		"empty scope":     func(u *McpGatewayUpstream) { u.Downstream.Scopes = []string{""} },
		"spaced scope":    func(u *McpGatewayUpstream) { u.Downstream.Scopes = []string{"files.read files.write"} },
		"offline_access":  func(u *McpGatewayUpstream) { u.Downstream.Scopes = []string{"files.read", OfflineAccessScope} },
		"account scope":   func(u *McpGatewayUpstream) { u.Downstream.Scopes = []string{"account:profile"} },
	} {
		if err := validate(edit); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	g := validSelfHostedGateway()
	own := map[string]*McpResourceServer{"rs-files": {ID: "rs-files", Resource: "https://storage.example/mcp"}}
	if err := g.ValidateResourceServers("https://idp.example", own); err == nil {
		t.Error("downstream equal to the resource server accepted")
	}
}

//spec:covers REQ-OAUTH2-079: 交換先はセルフホスト型の上流の宛先か、マネージド型の token_exchange の上流 URL だけである
func TestTokenExchangeResourceFollowsTheUpstream(t *testing.T) {
	if got := (McpGatewayUpstream{}).TokenExchangeResource(); got != "" {
		t.Errorf("self-hosted without a destination = %q", got)
	}
	if got := validSelfHostedGateway().Upstreams[0].TokenExchangeResource(); got != "https://storage.example/mcp" {
		t.Errorf("self-hosted with a destination = %q", got)
	}
	managed := validManagedGateway()
	if got := managed.Upstreams[0].TokenExchangeResource(); got != "https://docs.example/mcp" {
		t.Errorf("managed token_exchange = %q", got)
	}
	if got := managed.Upstreams[1].TokenExchangeResource(); got != "" {
		t.Errorf("managed upstream_oauth = %q", got)
	}
}

//spec:covers REQ-OAUTH2-095: 取得の宛先はセルフホスト型の接続先の resource か token_exchange の上流 URL で、ほかのマネージド型は取得しない。
func TestDiscoveryTargetFollowsTheUpstream(t *testing.T) {
	selfHosted := validSelfHostedGateway()
	if target, ok := selfHosted.DiscoveryTarget(selfHosted.Upstreams[0], McpResourceServer{Resource: "https://mcp.example/"}); !ok || target != "https://mcp.example/" {
		t.Fatalf("self-hosted = %q %v", target, ok)
	}
	managed := validManagedGateway()
	server := McpResourceServer{Resource: "https://idp.example/mcp/docs"}
	if target, ok := managed.DiscoveryTarget(managed.Upstreams[0], server); !ok || target != "https://docs.example/mcp" {
		t.Fatalf("token_exchange = %q %v", target, ok)
	}
	if _, ok := managed.DiscoveryTarget(managed.Upstreams[1], server); ok {
		t.Fatal("upstream_oauth is discoverable")
	}
}

//spec:covers REQ-OAUTH2-127: 公開パスの形と重複、接続先の重複、上流の件数、配置方法と Gateway のクライアントを確かめる
//spec:covers REQ-OAUTH2-129: 集約はマネージド型だけが持ち、同じ Gateway の上流を重複なく 1 件以上載せる
func TestMcpGatewayValidate(t *testing.T) {
	if err := validManagedGateway().Validate(); err != nil {
		t.Fatal(err)
	}
	tooManyUpstreams := make([]McpGatewayUpstream, MaxMcpGatewayUpstreams+1)
	for i := range tooManyUpstreams {
		tooManyUpstreams[i] = McpGatewayUpstream{Path: "p" + strconv.Itoa(i), ResourceServerID: "rs" + strconv.Itoa(i), UpstreamURL: "https://u.example/mcp", Authentication: "token_exchange"}
	}
	tooManyTools := make([]string, MaxMcpGatewayAggregationTools+1)
	for i := range tooManyTools {
		tooManyTools[i] = "t" + strconv.Itoa(i)
	}
	for name, edit := range map[string]func(*McpGateway){
		"hosting":                func(g *McpGateway) { g.Hosting = "elsewhere" },
		"client":                 func(g *McpGateway) { g.ClientID = " " },
		"name":                   func(g *McpGateway) { g.Name = "" },
		"underscore path":        func(g *McpGateway) { g.Upstreams[0].Path = "my_docs" },
		"uppercase path":         func(g *McpGateway) { g.Upstreams[0].Path = "Docs" },
		"leading hyphen":         func(g *McpGateway) { g.Upstreams[0].Path = "-docs" },
		"long path":              func(g *McpGateway) { g.Upstreams[0].Path = strings.Repeat("a", 64) },
		"duplicate path":         func(g *McpGateway) { g.Aggregations[0].Path = "docs" },
		"duplicate server":       func(g *McpGateway) { g.Aggregations[0].ResourceServerID = "rs-docs" },
		"missing server":         func(g *McpGateway) { g.Upstreams[0].ResourceServerID = "" },
		"too many upstreams":     func(g *McpGateway) { g.Upstreams, g.Aggregations = tooManyUpstreams, nil },
		"empty aggregation":      func(g *McpGateway) { g.Aggregations[0].Members = nil },
		"foreign member":         func(g *McpGateway) { g.Aggregations[0].Members[0].UpstreamPath = "other" },
		"repeated member":        func(g *McpGateway) { g.Aggregations[0].Members[1].UpstreamPath = "docs" },
		"empty tool":             func(g *McpGateway) { g.Aggregations[0].Members[1].Tools = []string{""} },
		"repeated tool":          func(g *McpGateway) { g.Aggregations[0].Members[1].Tools = []string{"a", "a"} },
		"too many tools":         func(g *McpGateway) { g.Aggregations[0].Members[1].Tools = tooManyTools },
		"self-hosted aggregates": func(g *McpGateway) { g.Hosting = McpGatewaySelfHosted },
	} {
		g := validManagedGateway()
		g.Upstreams = append([]McpGatewayUpstream(nil), g.Upstreams...)
		g.Aggregations = []McpGatewayAggregation{{
			Path: "all", ResourceServerID: "rs-all",
			Members: []McpGatewayAggregationMember{{UpstreamPath: "docs"}, {UpstreamPath: "mail", Tools: []string{"send"}}},
		}}
		edit(&g)
		if err := g.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

//spec:covers REQ-OAUTH2-091: マネージド型の上流と集約の接続先の resource は issuer に /mcp/{公開パス} を継いだ URL である
func TestMcpGatewayValidateResourceServers(t *testing.T) {
	g := validManagedGateway()
	servers := map[string]*McpResourceServer{
		"rs-docs": {ID: "rs-docs", Resource: "https://idp.example/realms/t/mcp/docs"},
		"rs-mail": {ID: "rs-mail", Resource: "https://idp.example/realms/t/mcp/mail"},
		"rs-all":  {ID: "rs-all", Resource: "https://idp.example/realms/t/mcp/all"},
	}
	if err := g.ValidateResourceServers("https://idp.example/realms/t/", servers); err != nil {
		t.Fatal(err)
	}
	servers["rs-all"] = &McpResourceServer{ID: "rs-all", Resource: "https://idp.example/realms/t/mcp/everything"}
	if err := g.ValidateResourceServers("https://idp.example/realms/t", servers); err == nil {
		t.Error("mismatched aggregate resource accepted")
	}
	delete(servers, "rs-all")
	if err := g.ValidateResourceServers("https://idp.example/realms/t", servers); err == nil {
		t.Error("missing resource server accepted")
	}
}

//spec:covers REQ-OAUTH2-131: 集約のツール名は最初の _ で上流の公開パスと元の名前に分ける
func TestSplitMcpGatewayToolName(t *testing.T) {
	for name, want := range map[string][2]string{
		"docs_search":        {"docs", "search"},
		"docs_search_recent": {"docs", "search_recent"},
	} {
		path, tool, ok := SplitMcpGatewayToolName(name)
		if !ok || path != want[0] || tool != want[1] {
			t.Errorf("%s = (%q, %q, %v)", name, path, tool, ok)
		}
		if McpGatewayToolName(path, tool) != name {
			t.Errorf("%s does not round-trip", name)
		}
	}
	for _, name := range []string{"search", "_search", "docs_"} {
		if _, _, ok := SplitMcpGatewayToolName(name); ok {
			t.Errorf("%s split", name)
		}
	}
}
