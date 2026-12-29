package cli

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/verification_http"
)

const managementConfig = `listen: 127.0.0.1:0
management:
  public_url: https://gateway.example
  database_url_file: database
  keyset_file: keyset
  tenants:
    - name: acme
      identity_provider: {issuer: "https://idp.example"}
      private_networks: [10.0.0.0/8]
      login: {client_id: screen, client_secret_file: SECRET, admin_claim: roles, admin_values: [admin]}
`

func loadManagementConfig(t *testing.T, content string) (Config, error) {
	t.Helper()
	dir := t.TempDir()
	secret, path := filepath.Join(dir, "secret"), filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(secret, []byte("s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(content, "SECRET", secret)), 0o600); err != nil {
		t.Fatal(err)
	}
	return LoadConfig(path)
}

//spec:covers REQ-MCPGATEWAY-027, REQ-MCPGATEWAY-040: 管理の構成はデフォルト値を補い、設定ファイルの上流との併用と、条件を満たさない項目を起動前に拒否する
func TestManagementConfig(t *testing.T) {
	t.Parallel()
	config, err := loadManagementConfig(t, managementConfig)
	if err != nil {
		t.Fatal(err)
	}
	login := config.Management.Tenants[0].Login
	if login.SigningAlgorithm != "RS256" || login.SubjectClaim != "sub" || len(login.Scopes) != 1 || login.Scopes[0] != "openid" || login.ClientSecret != "s" {
		t.Fatalf("login = %+v", login)
	}
	if m := config.Management; m.MaxConcurrentRequests != 64 || m.Tenants[0].MaxConcurrentRequests != 8 || m.Tenants[0].MaxRequestsPerMinute != 60 {
		t.Fatalf("流量の制限 = %+v", m)
	}
	local := strings.Replace(managementConfig, "https://gateway.example", "http://localhost:8090", 1)
	local = strings.Replace(local, `identity_provider: {issuer: "https://idp.example"}`, `idmagic: {realm_url: "http://localhost:5173/realms/default"}`, 1)
	if config, err := loadManagementConfig(t, local); err != nil || config.Management.PublicURL.Scheme != "http" || config.Management.Tenants[0].RealmURL != "http://localhost:5173/realms/default" {
		t.Fatalf("ループバックの HTTP の構成 = %+v, err = %v", config.Management, err)
	}
	_, tenant, _ := strings.Cut(managementConfig, "  tenants:\n")
	for name, tc := range map[string]struct{ from, to, reason string }{
		"上流との併用":       {"management:", "upstreams: []\nmanagement:", "cannot be combined"},
		"IdP との併用":     {"management:", "idmagic: {realm_url: \"https://idp.example\"}\nmanagement:", "cannot be combined"},
		"Envoy":        {"management:", "mode: envoy_ext_authz\nmanagement:", "requires proxy mode"},
		"経路のある公開 URL":  {"https://gateway.example", "https://gateway.example/x", "without a path"},
		"末尾の /":        {"https://gateway.example", "https://gateway.example/", "without a path"},
		"平文の公開 URL":    {"https://gateway.example", "http://gateway.example", "must use https"},
		"平文の realm":    {`identity_provider: {issuer: "https://idp.example"}`, `idmagic: {realm_url: "http://idp.example/realms/a"}`, "must use https"},
		"別の IdP の平文":   {"https://idp.example", "http://localhost:5173", "identity_provider.issuer must use https"},
		"鍵の提供元なし":      {"  keyset_file: keyset\n", "", "exactly one of keyset_file or openbao"},
		"テナントなし":       {tenant, "    []\n", "1 to 100 entries"},
		"テナントの重複":      {tenant, tenant + tenant, "already used"},
		"テナントの名前":      {"name: acme", "name: Acme", "name must be"},
		"IdP なし":       {`      identity_provider: {issuer: "https://idp.example"}` + "\n", "", "exactly one of idmagic or identity_provider"},
		"別の IdP の下流の鍵": {"      private_networks", "      downstream_dpop_key_file: SECRET\n      private_networks", "requires idmagic.client_id"},
		"範囲のホスト部":      {"10.0.0.0/8", "10.0.0.1/8", "private_networks[0]"},
		"管理者のクレームなし":   {"admin_claim: roles, ", "", "login.admin_claim"},
		"管理者の値なし":      {"admin_values: [admin]", "admin_values: []", "login.admin_claim and login.admin_values"},
		"openid なし":    {"client_id: screen", "client_id: screen, scopes: [profile]", "must include openid"},
		"署名の方式":        {"client_id: screen", "client_id: screen, signing_algorithm: HS256", "login.signing_algorithm"},
		"台の同時の要求":      {"  keyset_file", "  max_concurrent_requests: 0\n  keyset_file", "from 1 to 10000"},
		"テナントの同時の要求":   {"      private_networks", "      max_concurrent_requests: 10001\n      private_networks", "from 1 to 10000"},
		"窓の回数":         {"      private_networks", "      max_requests_per_minute: 0\n      private_networks", "from 1 to 100000"},
		"台を占有できるテナント":  {tenant, tenant + strings.Replace(strings.Replace(tenant, "acme", "beta", 1), "      private_networks", "      max_concurrent_requests: 64\n      private_networks", 1), "must be less than"},
		"未知の項目":        {"client_id: screen", "client_id: screen, admins: [x]", "parse config"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if !strings.Contains(managementConfig, tc.from) {
				t.Fatalf("置き換える %q がない", tc.from)
			}
			if _, err := loadManagementConfig(t, strings.Replace(managementConfig, tc.from, tc.to, 1)); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("err = %v, want %q", err, tc.reason)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-033: 上流のアドレスが一つでも公開アドレスでも許した範囲でもなければ、接続しない
func TestManagedUpstreamAddresses(t *testing.T) {
	t.Parallel()
	networks := []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("fd00:1::/32")}
	for addresses, allowed := range map[string]bool{
		"93.184.216.34":           true,
		"10.1.2.3":                true,
		"::ffff:10.1.2.3":         true,
		"fd00:1::5":               true,
		"93.184.216.34 10.1.2.3":  true,
		"10.2.0.1":                false,
		"93.184.216.34 10.2.0.1":  false,
		"127.0.0.1":               false,
		"::ffff:127.0.0.1":        false,
		"169.254.169.254":         false,
		"100.64.0.1":              false,
		"0.0.0.0":                 false,
		"::1":                     false,
		"64:ff9b::a9fe:a9fe":      false,
		"2002:a00:1::":            false,
		"240.0.0.1":               false,
		"fe80::1%eth0":            false,
		"93.184.216.34 fd00:2::1": false,
		"":                        false,
	} {
		var parsed []netip.Addr
		for text := range strings.FieldsSeq(addresses) {
			parsed = append(parsed, netip.MustParseAddr(text))
		}
		destinations := safehttp.Destinations{Allowed: networks, Lookup: func(context.Context, string) ([]netip.Addr, error) { return parsed, nil }}
		if _, err := destinations.Resolve(t.Context(), "upstream.example"); (err == nil) != allowed {
			t.Errorf("%q: err = %v, want allowed %v", addresses, err, allowed)
		}
	}
	reached := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	t.Cleanup(server.Close)
	for _, tc := range []struct {
		networks []netip.Prefix
		reached  int
	}{{nil, 0}, {[]netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, 1}} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		response, err := managedUpstreamTransport(tc.networks).RoundTrip(request)
		if err == nil {
			_ = response.Body.Close()
		}
		if reached != tc.reached || (err == nil) != (tc.reached == 1) {
			t.Fatalf("networks=%v: reached=%d err=%v", tc.networks, reached, err)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-031: 設定が変わっても、残った公開パスの上限の回数と、使用済みの DPoP の証明を持つ検証器を引き継ぎ、消えたパスのものは捨てる
func TestManagedRoutingKeepsCountersAndReplayMemory(t *testing.T) {
	t.Parallel()
	config, err := loadManagementConfig(t, managementConfig)
	if err != nil {
		t.Fatal(err)
	}
	base := *config.Management.PublicURL
	base.Path = "/t/acme"
	tenant := &managedTenant{
		config: config.Management.Tenants[0], base: &base, identity: config.Management.Tenants[0].Identity, logger: slog.New(slog.DiscardHandler),
		limiters: map[string]*mcpgatewaydomain.LimitCounter{}, verifiers: map[string]*verification_http.Verifier{},
	}
	route := func(paths ...string) {
		t.Helper()
		var settings mcpgatewaydomain.Settings
		for _, path := range paths {
			settings.Upstreams = append(settings.Upstreams, mcpgatewaydomain.UpstreamSettings{Path: path, Upstream: "https://" + path + ".example", Scopes: &[]string{}})
		}
		built, err := tenant.build(settings)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tenant.route(built); err != nil {
			t.Fatal(err)
		}
	}
	route("docs", "chat")
	limiter := tenant.limiters["docs"]
	key := tenant.resource("docs") + "\x00" + tenant.resource("docs")
	verifier := tenant.verifiers[key]
	route("docs")
	if limiter == nil || verifier == nil || tenant.limiters["docs"] != limiter || tenant.verifiers[key] != verifier {
		t.Fatal("残った公開パスの状態を引き継いでいない")
	}
	if len(tenant.limiters) != 1 || len(tenant.verifiers) != 1 {
		t.Fatalf("消えた公開パスの状態が残った: %d %d", len(tenant.limiters), len(tenant.verifiers))
	}
}
