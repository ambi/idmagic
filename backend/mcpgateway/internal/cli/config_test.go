package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

const validConfig = `listen: 127.0.0.1:8080
resource: https://mcp.example.test/mcp
upstream: http://127.0.0.1:9000/mcp
idmagic:
  realm_url: https://id.example.test/realms/default
  client_id: rs
  client_secret_file: SECRET
rules:
  tools:
    read:
      deny_when: 'arguments.amount > 100.0'
`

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
	if !config.Evaluate {
		t.Fatal("evaluation is off by default")
	}
	if got := config.Rules.Evaluate("read", `{"amount":101}`, time.Time{}); got.Outcome != rules.Deny {
		t.Fatalf("rule result = %+v", got)
	}
}

func TestLoadConfigAcceptsEnvoyExtAuthzWithoutUpstream(t *testing.T) {
	content := "mode: envoy_ext_authz\n" + strings.ReplaceAll(validConfig, "upstream: http://127.0.0.1:9000/mcp\n", "")
	config, err := LoadConfig(writeConfig(t, content))
	if err != nil {
		t.Fatal(err)
	}
	if !config.EnvoyExtAuthz || config.Upstream != nil {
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
		_, err = LoadConfig(writeConfig(t, validConfig+"downstream:\n  resource: https://down.example/mcp\n  dpop_key_file: "+path+"\n"))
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
//spec:covers REQ-MCPGATEWAY-016: 不正な式、未知の規則のキー、承認の指定の重複では起動しない
func TestLoadConfigRejectsMistakes(t *testing.T) {
	replace := func(from, to string) string {
		if !strings.Contains(validConfig, from) {
			t.Fatalf("fixture has no %q", from)
		}
		return strings.ReplaceAll(validConfig, from, to)
	}
	cases := map[string]string{
		"unknown key":                 validConfig + "surprise: true\n",
		"no listen":                   replace("listen: 127.0.0.1:8080\n", ""),
		"plain resource":              replace("resource: https://", "resource: http://"),
		"plain realm":                 replace("realm_url: https://", "realm_url: http://"),
		"resource with query":         replace("example.test/mcp", "example.test/mcp?x=1"),
		"bad upstream scheme":         replace("upstream: http://", "upstream: ftp://"),
		"no client":                   replace("  client_id: rs\n", ""),
		"missing secret":              replace("client_secret_file: SECRET", "client_secret_file: /no/such/file"),
		"removed mapping":             validConfig + "mapping: {}\n",
		"unknown rule key":            replace("deny_when:", "unknown_when:"),
		"invalid expression":          replace("arguments.amount > 100.0", "arguments.amount >"),
		"conflicting approval rules":  replace("deny_when:", "require_approval: true\n      require_approval_when:"),
		"bad timeout":                 replace("  client_id: rs\n", "  client_id: rs\n  timeout: soon\n"),
		"unknown mode":                "mode: sidecar\n" + validConfig,
		"envoy with upstream":         "mode: envoy_ext_authz\n" + validConfig,
		"proxy no upstream":           "mode: proxy\n" + replace("upstream: http://127.0.0.1:9000/mcp\n", ""),
		"downstream without key":      validConfig + "downstream:\n  resource: https://down.example/mcp\n",
		"plain downstream":            validConfig + "downstream:\n  resource: http://down.example/mcp\n  dpop_key_file: SECRET\n",
		"downstream key is not a key": validConfig + "downstream:\n  resource: https://down.example/mcp\n  dpop_key_file: SECRET\n",
		"removed catalog":             validConfig + "catalog: true\n",
		"evaluate without client":     replace("  client_id: rs\n", "  evaluate: true\n"),
		"local approval":              replace("  client_id: rs\n", "  evaluate: false\n  client_id: rs\n") + "    write:\n      require_approval: true\n",
		"local approval condition":    replace("  client_id: rs\n", "  evaluate: false\n  client_id: rs\n") + "    write:\n      require_approval_when: \"arguments.amount > 1.0\"\n",
		"envoy with downstream":       "mode: envoy_ext_authz\n" + replace("upstream: http://127.0.0.1:9000/mcp\n", "") + "downstream:\n  resource: https://down.example/mcp\n  dpop_key_file: SECRET\n",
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

//spec:covers REQ-MCPGATEWAY-020, REQ-MCPGATEWAY-001: 評価を呼ばない構成は評価用のクライアントなしで、上限を持っても起動し、下流の交換を持つと起動しない
func TestLoadConfigWithoutEvaluation(t *testing.T) {
	local := strings.ReplaceAll(strings.ReplaceAll(validConfig, "  client_id: rs\n", "  evaluate: false\n"), "  client_secret_file: SECRET\n", "")
	config, err := LoadConfig(writeConfig(t, local))
	if err != nil {
		t.Fatal(err)
	}
	if config.Evaluate || config.ClientID != "" || config.ClientSecret != "" {
		t.Fatalf("config = %+v", config)
	}
	limited, err := LoadConfig(writeConfig(t, local+"    write:\n      limits:\n        - {by: [agent], max_requests: 1, window_seconds: 60}\n"))
	if err != nil || len(limited.Rules.Limits("write")) != 1 {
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
	if _, err := LoadConfig(writeConfig(t, local+"downstream:\n  resource: https://down.example/mcp\n  dpop_key_file: "+path+"\n")); err == nil {
		t.Fatal("accepted a downstream exchange without evaluation")
	}
}
