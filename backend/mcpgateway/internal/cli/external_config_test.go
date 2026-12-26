package cli

import (
	"slices"
	"strings"
	"testing"
)

const externalConfig = `listen: 127.0.0.1:8080
identity_provider:
  issuer: https://idp.example.test/tenant/
upstreams:
  - resource: https://mcp.example.test/mcp
    upstream: http://127.0.0.1:9000/mcp
    scopes: [docs.read, docs.write]
    rules:
      tools:
        read:
          scopes: [docs.read]
`

//spec:covers REQ-MCPGATEWAY-025: 省いた条件は at+jwt、RS256、scope、resource になり、書いた条件は上流ごとの宛先とともに読まれる
func TestLoadConfigReadsAnotherIdentityProvider(t *testing.T) {
	config, err := LoadConfig(writeConfig(t, externalConfig))
	if err != nil {
		t.Fatal(err)
	}
	conditions := config.Upstreams[0].TokenConditions
	if config.AuthorizationServer != "https://idp.example.test/tenant/" || conditions == nil ||
		!slices.Equal(conditions.TokenTypes, []string{"at+jwt"}) || !slices.Equal(conditions.Algorithms, []string{"RS256"}) ||
		conditions.ScopeClaim != "scope" || conditions.Audience != "https://mcp.example.test/mcp" {
		t.Fatalf("server = %q, conditions = %+v", config.AuthorizationServer, conditions)
	}

	explicit := strings.Replace(externalConfig, "tenant/\n", "tenant/\n  timeout: 2s\n  token_types: [JWT, none]\n  signing_algorithms: [PS256, ES256]\n  scope_claim: scp\n", 1)
	explicit = strings.Replace(explicit, "    scopes:", "    audience: api-1\n    scopes:", 1)
	config, err = LoadConfig(writeConfig(t, explicit+sibling("https://mcp.example.test/other")))
	if err != nil {
		t.Fatal(err)
	}
	conditions = config.Upstreams[0].TokenConditions
	if config.Timeout.Seconds() != 2 || !slices.Equal(conditions.TokenTypes, []string{"JWT", "none"}) || !slices.Equal(conditions.Algorithms, []string{"PS256", "ES256"}) ||
		conditions.ScopeClaim != "scp" || conditions.Audience != "api-1" || config.Upstreams[1].TokenConditions.Audience != "https://mcp.example.test/other" {
		t.Fatalf("conditions = %+v, %+v", conditions, config.Upstreams[1].TokenConditions)
	}
}

//spec:covers REQ-MCPGATEWAY-026: 接続先の曖昧な構成、範囲外の条件、IdMagic の拡張を要する設定を、理由を示して拒否する
func TestLoadConfigRejectsWhatAnotherIdentityProviderCannotDo(t *testing.T) {
	provider := func(line string) string {
		return strings.Replace(externalConfig, "tenant/\n", "tenant/\n  "+line+"\n", 1)
	}
	second := "  - resource: https://mcp.example.test/other\n    upstream: http://127.0.0.1:9001/mcp\n    scopes: []\n"
	for _, test := range []struct{ name, content, reason string }{
		{"両方", validConfig + "identity_provider:\n  issuer: https://idp.example.test\n", "exactly one of idmagic or identity_provider"},
		{"どちらもない", strings.Replace(externalConfig, "identity_provider:\n  issuer: https://idp.example.test/tenant/\n", "", 1), "exactly one of idmagic or identity_provider"},
		{"平文の issuer", strings.Replace(externalConfig, "issuer: https://", "issuer: http://", 1), "identity_provider.issuer must use https"},
		{"未知の typ", provider("token_types: [id_token]"), "identity_provider.token_types"},
		{"空の typ", provider("token_types: []"), "identity_provider.token_types"},
		{"署名なし", provider("signing_algorithms: [none]"), "identity_provider.signing_algorithms"},
		{"空の署名の方式", provider("signing_algorithms: []"), "identity_provider.signing_algorithms"},
		{"共有鍵の署名", provider("signing_algorithms: [HS256]"), "identity_provider.signing_algorithms"},
		{"ほかのスコープのクレーム", provider("scope_claim: roles"), "identity_provider.scope_claim"},
		{"期限が不正", provider("timeout: soon"), "identity_provider.timeout"},
		{"常に承認", externalConfig + toolOf("write", "require_approval: true"), "rules.tools.write requires human approval, which needs idmagic"},
		{"条件つきの承認", externalConfig + toolOf("write", `require_approval_when: "arguments.amount > 1.0"`), "rules.tools.write requires human approval, which needs idmagic"},
		{"Agent の上限", externalConfig + toolOf("write", "limits:", "  - {by: [user, agent], max_requests: 1, window_seconds: 60}"), "rules.tools.write limits by agent, which needs idmagic"},
		{"トークンの差し替え", externalConfig + downstreamOf("https://down.example/mcp", "SECRET"), "downstream needs idmagic"},
		{"上流 OAuth", externalConfig + "upstream_oauth:\n  public_url: https://gateway.example\n", "upstream_oauth needs idmagic"},
		{"コネクタ", externalConfig + "    connector_id: c1\n", "connector_id needs idmagic"},
		{"REST", externalConfig + "    rest:\n      openapi: '{}'\n", "rest needs idmagic"},
		{"省略した宛先と同じ", externalConfig + strings.Replace(second, "    scopes", "    audience: https://mcp.example.test/mcp\n    scopes", 1), "must not share an audience"},
		{"IdMagic の構成の宛先", strings.Replace(validConfig, "    scopes:", "    audience: api-1\n    scopes:", 1), "audience requires identity_provider"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := LoadConfig(writeConfig(t, test.content))
			if err == nil || !strings.Contains(err.Error(), test.reason) {
				t.Fatalf("err = %v, want %q", err, test.reason)
			}
		})
	}
}
