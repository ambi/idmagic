package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
)

const validConfig = `listen: 127.0.0.1:8080
idmagic:
  realm_url: https://id.example.test/realms/default
  client_id: rs
  client_secret_file: SECRET
upstreams:
  - resource: https://mcp.example.test/mcp
    upstream: http://127.0.0.1:9000/mcp
    scopes: [docs.read, docs.write]
    rules:
      tools:
        read:
          deny_when: 'arguments.amount > 100.0'
`

// downstreamOf は最後の上流に下流の宛先を足す設定の断片である。
func downstreamOf(resource, key string) string {
	return "    downstream:\n      resource: " + resource + "\n      dpop_key_file: " + key + "\n"
}

// toolOf は最後の上流の規則にツールを足す設定の断片である。body の各行は規則の項目である。
func toolOf(name string, body ...string) string {
	out := "        " + name + ":\n"
	for _, line := range body {
		out += "          " + line + "\n"
	}
	return out
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	if err := os.WriteFile(secret, []byte("s3cret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(content, "SECRET", secret)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

//spec:covers REQ-MCPGATEWAY-016: 設定ファイルの CEL を起動時にコンパイルし、引数に適用できること
func TestLoadConfigAcceptsTheDocumentedForm(t *testing.T) {
	config, err := LoadConfig(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if config.ClientSecret != "s3cret-value" || config.MaxBodyBytes != defaultMaxBodyBytes || config.Timeout != defaultTimeout {
		t.Fatalf("config = %+v", config)
	}
	if got := config.Upstreams[0].Rules.Evaluate("read", `{"amount":101}`, time.Time{}); got.Outcome != rules.Deny {
		t.Fatalf("rule result = %+v", got)
	}
}

//spec:covers REQ-MCPGATEWAY-023: 正式な YAML から REST の操作を読み、無効な設定は起動前に拒否する。
func TestLoadConfigREST(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	content := strings.ReplaceAll(validConfig, "http://127.0.0.1:9000/mcp", "https://api.example.test/v1")
	rest := `    rest:
      openapi: '{"openapi":"3.1.0","paths":{"/document":{"get":{"operationId":"read"}}}}'
      tools:
        - {operation_id: read, name: read, description: 文書を読む}
`
	content += downstreamOf("https://api.example.test/v1", keyFile) + rest
	if _, err := LoadConfig(writeConfig(t, content)); err != nil {
		t.Fatalf("valid REST configuration: %v", err)
	}
	rawExample, err := os.ReadFile("testdata/rest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	prefix, _, _ := strings.Cut(validConfig, "upstreams:")
	example := prefix + strings.ReplaceAll(string(rawExample), "/etc/idmagic-mcp-gateway/downstream-key.pem", keyFile)
	if _, err := LoadConfig(writeConfig(t, example)); err != nil {
		t.Fatalf("runbook REST configuration: %v", err)
	}
	for name, invalid := range map[string]string{
		"unknown key":                 strings.Replace(content, "operation_id: read", "operation: read", 1),
		"unknown operation":           strings.Replace(content, "operation_id: read", "operation_id: missing", 1),
		"removed impact":              strings.Replace(content, "          deny_when:", "          impact: none\n          deny_when:", 1),
		"no authentication":           strings.Replace(content, downstreamOf("https://api.example.test/v1", keyFile), "", 1),
		"both authentication methods": content + "    connector_id: connector\n",
		"http upstream":               strings.Replace(content, "upstream: https:", "upstream: http:", 1),
		"envoy":                       "mode: envoy_ext_authz\n" + strings.Replace(content, "    upstream: https://api.example.test/v1\n", "", 1),
		"empty tools":                 strings.Replace(content, "        - {operation_id: read, name: read, description: 文書を読む}", "", 1),
		"external reference":          strings.Replace(content, `"get":{"operationId":"read"}`, `"$ref":"https://external.example/path"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadConfig(writeConfig(t, invalid)); err == nil {
				t.Fatal("invalid REST configuration was accepted")
			}
		})
	}
}

func TestLoadConfigAcceptsEnvoyExtAuthzWithoutUpstream(t *testing.T) {
	content := "mode: envoy_ext_authz\n" + strings.ReplaceAll(validConfig, "    upstream: http://127.0.0.1:9000/mcp\n", "")
	config, err := LoadConfig(writeConfig(t, content))
	if err != nil {
		t.Fatal(err)
	}
	if !config.EnvoyExtAuthz || config.Upstreams[0].Upstream != nil {
		t.Fatalf("config = %+v", config)
	}
}

//spec:covers REQ-MCPGATEWAY-001: P-256 の鍵だけを受け、P-384 を拒否する
func TestLoadConfigReadsTheDownstreamKey(t *testing.T) {
	load := func(curve elliptic.Curve) error {
		key, err := ecdsa.GenerateKey(curve, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "key.pem")
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err = LoadConfig(writeConfig(t, validConfig+downstreamOf("https://down.example/mcp", path)))
		return err
	}
	if err := load(elliptic.P256()); err != nil {
		t.Fatalf("P-256: %v", err)
	}
	if err := load(elliptic.P384()); err == nil {
		t.Fatal("P-384 accepted")
	}
}

//spec:covers REQ-MCPGATEWAY-001: 未知のキー、不足、URL の誤り、平文の resource と realm では起動せず、理由にシークレットを含めない
//spec:covers REQ-MCPGATEWAY-001: 上流のスコープの一覧を省くか、規則が一覧にないスコープを求める設定では起動しない
//spec:covers REQ-MCPGATEWAY-016: 不正な式、未知の規則のキー、承認の指定の重複では起動しない
func TestLoadConfigRejectsMistakes(t *testing.T) {
	replace := func(from, to string) string {
		if !strings.Contains(validConfig, from) {
			t.Fatalf("fixture has no %q", from)
		}
		return strings.ReplaceAll(validConfig, from, to)
	}
	_, upstreamConfigPart, ok := strings.Cut(validConfig, "upstreams:")
	if !ok {
		t.Fatal("fixture has no upstreams")
	}
	cases := map[string]string{
		"unknown key":                       validConfig + "surprise: true\n",
		"no listen":                         replace("listen: 127.0.0.1:8080\n", ""),
		"plain resource":                    replace("resource: https://", "resource: http://"),
		"plain realm":                       replace("realm_url: https://", "realm_url: http://"),
		"resource with query":               replace("example.test/mcp", "example.test/mcp?x=1"),
		"bad upstream scheme":               replace("upstream: http://", "upstream: ftp://"),
		"no client":                         replace("  client_id: rs\n", ""),
		"missing secret":                    replace("client_secret_file: SECRET", "client_secret_file: /no/such/file"),
		"removed mapping":                   validConfig + "mapping: {}\n",
		"scopes omitted":                    replace("    scopes: [docs.read, docs.write]\n", ""),
		"scopes null":                       replace("scopes: [docs.read, docs.write]", "scopes:"),
		"repeated scope":                    replace("[docs.read, docs.write]", "[docs.read, docs.read]"),
		"rule with an unregistered scope":   replace("deny_when:", "scopes: [docs.delete]\n          deny_when:"),
		"rule with no scopes":               replace("deny_when:", "scopes: []\n          deny_when:"),
		"unknown rule key":                  replace("deny_when:", "unknown_when:"),
		"invalid expression":                replace("arguments.amount > 100.0", "arguments.amount >"),
		"conflicting approval rules":        replace("deny_when:", "require_approval: true\n      require_approval_when:"),
		"bad timeout":                       replace("  client_id: rs\n", "  client_id: rs\n  timeout: soon\n"),
		"unknown mode":                      "mode: sidecar\n" + validConfig,
		"envoy with upstream":               "mode: envoy_ext_authz\n" + validConfig,
		"proxy no upstream":                 "mode: proxy\n" + replace("    upstream: http://127.0.0.1:9000/mcp\n", ""),
		"downstream without key":            validConfig + "    downstream:\n      resource: https://down.example/mcp\n",
		"plain downstream":                  validConfig + downstreamOf("http://down.example/mcp", "SECRET"),
		"downstream key is not a key":       validConfig + downstreamOf("https://down.example/mcp", "SECRET"),
		"no upstreams":                      replace("upstreams:"+upstreamConfigPart, ""),
		"same path":                         validConfig + sibling("https://other.example.test/mcp"),
		"prefix path":                       validConfig + sibling("https://mcp.example.test/mcp/admin"),
		"root path":                         validConfig + sibling("https://mcp.example.test"),
		"too many upstreams":                validConfig + manySiblings(maxUpstreams),
		"removed catalog":                   validConfig + "catalog: true\n",
		"removed evaluate setting":          replace("  client_id: rs\n", "  evaluate: true\n"),
		"approval without client":           replace("  client_id: rs\n", "") + toolOf("write", "require_approval: true"),
		"approval condition without client": replace("  client_id: rs\n", "") + toolOf("write", `require_approval_when: "arguments.amount > 1.0"`),
		"envoy with downstream":             "mode: envoy_ext_authz\n" + replace("    upstream: http://127.0.0.1:9000/mcp\n", "") + downstreamOf("https://down.example/mcp", "SECRET"),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := LoadConfig(writeConfig(t, content))
			if err == nil {
				t.Fatal("accepted")
			}
			if strings.Contains(err.Error(), "s3cret-value") {
				t.Fatalf("secret in error: %v", err)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-020, REQ-MCPGATEWAY-001: 評価を呼ばない構成は Gateway のクライアントなしで、上限を持っても起動し、下流の交換を持つと起動しない
func TestLoadConfigWithoutEvaluation(t *testing.T) {
	local := strings.ReplaceAll(strings.ReplaceAll(validConfig, "  client_id: rs\n", ""), "  client_secret_file: SECRET\n", "")
	config, err := LoadConfig(writeConfig(t, local))
	if err != nil {
		t.Fatal(err)
	}
	if config.ClientID != "" || config.ClientSecret != "" {
		t.Fatalf("config = %+v", config)
	}
	limited, err := LoadConfig(writeConfig(t, local+toolOf("write", "limits:", "  - {by: [agent], max_requests: 1, window_seconds: 60}")))
	if err != nil || len(limited.Upstreams[0].Rules.Limits("write")) != 1 {
		t.Fatalf("上限を持つ評価のない構成 = %v", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(writeConfig(t, local+downstreamOf("https://down.example/mcp", path))); err == nil {
		t.Fatal("accepted a downstream exchange without evaluation")
	}
}

// sibling は上流の一覧へ resource の上流を一つ足す設定の断片である。
func sibling(resource string) string {
	return "  - resource: " + resource + "\n    upstream: http://127.0.0.1:9001/mcp\n    scopes: []\n"
}

// manySiblings は経路の重ならない n 個の上流を足す。
func manySiblings(n int) string {
	out := ""
	for i := range n {
		out += sibling("https://mcp.example.test/other-" + strconv.Itoa(i))
	}
	return out
}

//spec:covers REQ-MCPGATEWAY-022: 経路の重ならない複数の上流を、それぞれの規則と下流の宛先で読む
func TestLoadConfigReadsSeveralUpstreams(t *testing.T) {
	keyFile := func() string {
		t.Helper()
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "key.pem")
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config, err := LoadConfig(writeConfig(t, validConfig+downstreamOf("https://documents.example/mcp", keyFile())+
		sibling("https://mcp.example.test/files")+"    rules:\n      tools:\n"+toolOf("upload", "require_approval: true")+
		downstreamOf("https://files.example/mcp", keyFile())))
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Upstreams) != 2 || config.Upstreams[1].Resource.Path != "/files" || !config.Upstreams[1].Rules.Has("upload") || config.Upstreams[0].Rules.Has("upload") {
		t.Fatalf("upstreams = %+v", config.Upstreams)
	}
	first, second := config.Upstreams[0], config.Upstreams[1]
	if first.DownstreamResource != "https://documents.example/mcp" || second.DownstreamResource != "https://files.example/mcp" ||
		first.DownstreamKey == nil || second.DownstreamKey == nil || first.DownstreamKey.Equal(second.DownstreamKey) {
		t.Fatal("downstream destinations or keys were not kept separate")
	}
	if _, err := LoadConfig(writeConfig(t, validConfig+manySiblings(maxUpstreams-1))); err != nil {
		t.Fatalf("%d upstreams: %v", maxUpstreams, err)
	}
}
