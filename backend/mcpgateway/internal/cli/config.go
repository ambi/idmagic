// Package cli は、設定ファイルを読み、ゲートウェイを組み立てて待ち受ける。
package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

const (
	defaultMaxBodyBytes = 4 << 20
	defaultTimeout      = 5 * time.Second
	modeProxy           = "proxy"
	modeEnvoyExtAuthz   = "envoy_ext_authz"
)

// fileConfig は設定ファイルの形である。未知のキーは読み取りで拒否する (REQ-MCPGATEWAY-001)。
type fileConfig struct {
	Mode          string         `yaml:"mode"`
	Listen        string         `yaml:"listen"`
	MetricsListen string         `yaml:"metrics_listen"`
	Upstreams     []fileUpstream `yaml:"upstreams"`
	IdMagic       struct {
		RealmURL         string `yaml:"realm_url"`
		CAFile           string `yaml:"ca_file"`
		Evaluate         *bool  `yaml:"evaluate"`
		ClientID         string `yaml:"client_id"`
		ClientSecretFile string `yaml:"client_secret_file"`
		Timeout          string `yaml:"timeout"`
	} `yaml:"idmagic"`
	AllowedOrigins []string `yaml:"allowed_origins"`
	MaxBodyBytes   *int64   `yaml:"max_body_bytes"`
}

// fileUpstream は upstreams の一つの項目である (REQ-MCPGATEWAY-022)。
type fileUpstream struct {
	Resource   string `yaml:"resource"`
	Upstream   string `yaml:"upstream"`
	Downstream struct {
		Resource    string `yaml:"resource"`
		DPoPKeyFile string `yaml:"dpop_key_file"`
	} `yaml:"downstream"`
	Rules struct {
		Tools map[string]rules.ToolRule `yaml:"tools"`
	} `yaml:"rules"`
}

// maxUpstreams は一つのゲートウェイが中継する上流の上限で、IdMagic の Gateway の登録と同じである。
const maxUpstreams = 50

// UpstreamConfig は検証済みの一つの上流である。
type UpstreamConfig struct {
	Resource *url.URL
	Upstream *url.URL
	// DownstreamResource が空でなければ、転送ごとに DownstreamKey で束縛したトークンへ差し替える。
	DownstreamResource string
	DownstreamKey      *ecdsa.PrivateKey
	// Rules はツールごとの規則である (REQ-MCPGATEWAY-016)。
	Rules *rules.Set
}

// Config は検証済みの設定である。
type Config struct {
	Listen         string
	MetricsListen  string
	Upstreams      []UpstreamConfig
	EnvoyExtAuthz  bool
	RealmURL       string
	TLS            *tls.Config
	ClientID       string
	ClientSecret   string
	Timeout        time.Duration
	AllowedOrigins []string
	MaxBodyBytes   int64
	// Evaluate が偽なら評価を呼ばず、手元の判定だけで転送する (REQ-MCPGATEWAY-020)。
	Evaluate bool
}

// LoadConfig は設定ファイルを読み、どの誤りも起動前に拒否する。
func LoadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var file fileConfig
	if err := yaml.UnmarshalWithOptions(raw, &file, yaml.DisallowUnknownField()); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	config := Config{
		Listen: file.Listen, MetricsListen: file.MetricsListen, ClientID: file.IdMagic.ClientID,
		AllowedOrigins: file.AllowedOrigins, MaxBodyBytes: defaultMaxBodyBytes, Timeout: defaultTimeout,
	}
	if config.Listen == "" {
		return Config{}, errors.New("listen is required")
	}
	config.Evaluate = file.IdMagic.Evaluate == nil || *file.IdMagic.Evaluate
	if config.Evaluate && config.ClientID == "" {
		return Config{}, errors.New("idmagic.client_id is required when idmagic.evaluate is true")
	}
	switch file.Mode {
	case "", modeProxy:
	case modeEnvoyExtAuthz:
		config.EnvoyExtAuthz = true
	default:
		return Config{}, fmt.Errorf("mode must be %s or %s", modeProxy, modeEnvoyExtAuthz)
	}
	realm, err := absoluteURL("idmagic.realm_url", file.IdMagic.RealmURL, "https")
	if err != nil {
		return Config{}, err
	}
	config.RealmURL = strings.TrimSuffix(realm.String(), "/")
	if config.Upstreams, err = loadUpstreams(file.Upstreams, config.EnvoyExtAuthz); err != nil {
		return Config{}, err
	}
	if file.MaxBodyBytes != nil {
		if *file.MaxBodyBytes <= 0 {
			return Config{}, errors.New("max_body_bytes must be positive")
		}
		config.MaxBodyBytes = *file.MaxBodyBytes
	}
	if file.IdMagic.Timeout != "" {
		if config.Timeout, err = time.ParseDuration(file.IdMagic.Timeout); err != nil || config.Timeout <= 0 {
			return Config{}, errors.New("idmagic.timeout must be a positive duration")
		}
	}
	if config.Evaluate || file.IdMagic.ClientSecretFile != "" {
		if config.ClientSecret, err = readSecret(file.IdMagic.ClientSecretFile); err != nil {
			return Config{}, err
		}
	}
	if config.TLS, err = tlsConfig(file.IdMagic.CAFile); err != nil {
		return Config{}, err
	}
	if !config.Evaluate {
		if err := withoutEvaluation(config); err != nil {
			return Config{}, err
		}
	}
	return config, nil
}

// withoutEvaluation は、評価を呼ばない構成が IdMagic に依る規則を持たないことを確かめる。承認は IdMagic が
// 使用を記録し、下流の交換は評価の許可に依るので、黙って無視すると規則が効かない。上限はゲートウェイが数えるので
// この構成でも持てる (REQ-MCPGATEWAY-020、REQ-MCPGATEWAY-021)。
func withoutEvaluation(config Config) error {
	for i, upstream := range config.Upstreams {
		if upstream.DownstreamResource != "" {
			return fmt.Errorf("upstreams[%d]: downstream must not be set when idmagic.evaluate is false", i)
		}
		for name, rule := range upstream.Rules.Tools() {
			if rule.RequireApproval || rule.RequireApprovalWhen != "" {
				return fmt.Errorf("upstreams[%d] rules tools %q: require_approval and require_approval_when need idmagic.evaluate", i, name)
			}
		}
	}
	return nil
}

// loadUpstreams は上流の一覧を検証する。経路が同じか、一方がもう一方の / 区切りの前方にある上流は、要求を
// 一つの上流へ決められないので拒否する (REQ-MCPGATEWAY-001、REQ-MCPGATEWAY-022)。
func loadUpstreams(files []fileUpstream, envoy bool) ([]UpstreamConfig, error) {
	if len(files) == 0 || len(files) > maxUpstreams {
		return nil, fmt.Errorf("upstreams must have 1 to %d entries", maxUpstreams)
	}
	upstreams := make([]UpstreamConfig, 0, len(files))
	for i, file := range files {
		name := fmt.Sprintf("upstreams[%d]", i)
		var upstream UpstreamConfig
		var err error
		if upstream.Resource, err = absoluteURL(name+".resource", file.Resource, "https"); err != nil {
			return nil, err
		}
		if envoy {
			// 転送の先を持つと、Envoy を通らない経路があるように読める。
			if file.Upstream != "" {
				return nil, fmt.Errorf("%s.upstream must not be set when mode is envoy_ext_authz", name)
			}
		} else if upstream.Upstream, err = absoluteURL(name+".upstream", file.Upstream, "http", "https"); err != nil {
			return nil, err
		}
		if file.Downstream.Resource != "" || file.Downstream.DPoPKeyFile != "" {
			if envoy {
				return nil, fmt.Errorf("%s.downstream must not be set when mode is envoy_ext_authz", name)
			}
			resource, err := absoluteURL(name+".downstream.resource", file.Downstream.Resource, "https")
			if err != nil {
				return nil, err
			}
			upstream.DownstreamResource = resource.String()
			if upstream.DownstreamKey, err = readP256Key(file.Downstream.DPoPKeyFile); err != nil {
				return nil, fmt.Errorf("%s.%w", name, err)
			}
		}
		if upstream.Rules, err = rules.New(file.Rules.Tools); err != nil {
			return nil, fmt.Errorf("%s.rules: %w", name, err)
		}
		for j, other := range upstreams {
			if pathsOverlap(upstreamPath(upstream.Resource), upstreamPath(other.Resource)) {
				return nil, fmt.Errorf("%s.resource and upstreams[%d].resource must not share a path or a path prefix", name, j)
			}
		}
		upstreams = append(upstreams, upstream)
	}
	return upstreams, nil
}

// upstreamPath は resource の経路を、末尾の / を除いて返す。経路のない resource は空になる。
func upstreamPath(resource *url.URL) string {
	return strings.TrimSuffix(resource.EscapedPath(), "/")
}

func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func readP256Key(path string) (*ecdsa.PrivateKey, error) {
	invalid := errors.New("downstream.dpop_key_file must hold a P-256 private key")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, invalid
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, invalid
	}
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		parsed, pkcs8Err := x509.ParsePKCS8PrivateKey(block.Bytes)
		var ok bool
		if key, ok = parsed.(*ecdsa.PrivateKey); pkcs8Err != nil || !ok {
			return nil, invalid
		}
	}
	if key.Curve != elliptic.P256() {
		return nil, invalid
	}
	return key, nil
}

func absoluteURL(name, value string, schemes ...string) (*url.URL, error) {
	if value == "" {
		return nil, fmt.Errorf("%s is required", name)
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return nil, fmt.Errorf("%s must be an absolute URL without credentials, query or fragment", name)
	}
	if slices.Contains(schemes, parsed.Scheme) {
		return parsed, nil
	}
	return nil, fmt.Errorf("%s must use %s", name, strings.Join(schemes, " or "))
}

func readSecret(path string) (string, error) {
	if path == "" {
		return "", errors.New("idmagic.client_secret_file is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("idmagic.client_secret_file could not be read")
	}
	secret := strings.TrimRight(string(raw), "\r\n")
	if secret == "" {
		return "", errors.New("idmagic.client_secret_file is empty")
	}
	return secret, nil
}

func tlsConfig(caFile string) (*tls.Config, error) {
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile == "" {
		return config, nil
	}
	raw, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read idmagic.ca_file: %w", err)
	}
	config.RootCAs = x509.NewCertPool()
	if !config.RootCAs.AppendCertsFromPEM(raw) {
		return nil, errors.New("idmagic.ca_file has no certificate")
	}
	return config, nil
}
