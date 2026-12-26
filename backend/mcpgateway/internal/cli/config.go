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

	"github.com/ambi/idmagic/backend/mcpgateway/internal/verification_http"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/upstreamoauth/selfhost"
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
	// IdMagic と IdentityProvider は、どちらか一方だけを持つ (REQ-MCPGATEWAY-026)。
	IdMagic          *fileIdMagic          `yaml:"idmagic"`
	IdentityProvider *fileIdentityProvider `yaml:"identity_provider"`
	AllowedOrigins   []string              `yaml:"allowed_origins"`
	MaxBodyBytes     *int64                `yaml:"max_body_bytes"`
	UpstreamOAuth    *selfhost.Config      `yaml:"upstream_oauth"`
}

type fileIdMagic struct {
	RealmURL         string `yaml:"realm_url"`
	CAFile           string `yaml:"ca_file"`
	ClientID         string `yaml:"client_id"`
	ClientSecretFile string `yaml:"client_secret_file"`
	Timeout          string `yaml:"timeout"`
}

// fileUpstream は upstreams の一つの項目である (REQ-MCPGATEWAY-022)。
type fileUpstream struct {
	Resource string `yaml:"resource"`
	// Audience は別の IdP のトークンに求める宛先で、省くと Resource になる (REQ-MCPGATEWAY-025)。
	Audience string `yaml:"audience"`
	// Scopes は MCP サーバーの登録のスコープである。省略を空の一覧と区別して拒否するためポインターで持つ。
	Scopes      *[]string       `yaml:"scopes"`
	Upstream    string          `yaml:"upstream"`
	ConnectorID string          `yaml:"connector_id"`
	REST        *mcp.RESTConfig `yaml:"rest"`
	Downstream  struct {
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
	// Scopes は MCP サーバーの登録のスコープで、スコープがなければ空である (REQ-MCPGATEWAY-019)。
	Scopes      []string
	Upstream    *url.URL
	ConnectorID string
	REST        []mcp.RESTTool
	// DownstreamResource が空でなければ、転送ごとに DownstreamKey で束縛したトークンへ差し替える。
	DownstreamResource string
	DownstreamKey      *ecdsa.PrivateKey
	// Rules はツールごとの規則である (REQ-MCPGATEWAY-016)。
	Rules *rules.Set
	// TokenConditions は別の IdP のトークンの条件で、IdMagic の構成では nil である (REQ-MCPGATEWAY-025)。
	TokenConditions *verification_http.TokenConditions
}

// Config は検証済みの設定である。
type Config struct {
	Listen        string
	MetricsListen string
	Upstreams     []UpstreamConfig
	EnvoyExtAuthz bool
	// AuthorizationServer は、IdMagic の realm の URL か、別の IdP の設定どおりの発行者である。
	AuthorizationServer string
	// RealmURL は IdMagic の拡張の API の基底で、別の IdP の構成では空である。
	RealmURL       string
	TLS            *tls.Config
	ClientID       string
	ClientSecret   string
	Timeout        time.Duration
	AllowedOrigins []string
	MaxBodyBytes   int64
	UpstreamOAuth  *selfhost.Config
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
	if (file.IdMagic == nil) == (file.IdentityProvider == nil) {
		return Config{}, errors.New("exactly one of idmagic or identity_provider is required")
	}
	var idmagic fileIdMagic
	if file.IdMagic != nil {
		idmagic = *file.IdMagic
	}
	config := Config{
		Listen: file.Listen, MetricsListen: file.MetricsListen, ClientID: idmagic.ClientID,
		AllowedOrigins: file.AllowedOrigins, MaxBodyBytes: defaultMaxBodyBytes, Timeout: defaultTimeout,
	}
	if config.Listen == "" {
		return Config{}, errors.New("listen is required")
	}
	switch file.Mode {
	case "", modeProxy:
	case modeEnvoyExtAuthz:
		config.EnvoyExtAuthz = true
	default:
		return Config{}, fmt.Errorf("mode must be %s or %s", modeProxy, modeEnvoyExtAuthz)
	}
	section, caFile, timeout := "idmagic", idmagic.CAFile, idmagic.Timeout
	var conditions verification_http.TokenConditions
	if provider := file.IdentityProvider; provider != nil {
		section, caFile, timeout = "identity_provider", provider.CAFile, provider.Timeout
		if conditions, err = provider.conditions(); err != nil {
			return Config{}, err
		}
		if err := rejectIdMagicSettings(file); err != nil {
			return Config{}, err
		}
		config.AuthorizationServer = provider.Issuer
	} else {
		realm, err := absoluteURL("idmagic.realm_url", idmagic.RealmURL, "https")
		if err != nil {
			return Config{}, err
		}
		config.RealmURL = strings.TrimSuffix(realm.String(), "/")
		config.AuthorizationServer = config.RealmURL
		if slices.ContainsFunc(file.Upstreams, func(upstream fileUpstream) bool { return upstream.Audience != "" }) {
			return Config{}, errors.New("upstreams: audience requires identity_provider")
		}
	}
	if config.Upstreams, err = loadUpstreams(file.Upstreams, config.EnvoyExtAuthz); err != nil {
		return Config{}, err
	}
	if file.IdentityProvider != nil {
		if err := assignAudiences(file.Upstreams, config.Upstreams, conditions); err != nil {
			return Config{}, err
		}
	}
	config.UpstreamOAuth = file.UpstreamOAuth
	if config.UpstreamOAuth != nil {
		if config.EnvoyExtAuthz {
			return Config{}, errors.New("upstream_oauth requires proxy mode")
		}
		if err := config.UpstreamOAuth.Validate(); err != nil {
			return Config{}, err
		}
	}
	for _, upstream := range config.Upstreams {
		if config.UpstreamOAuth != nil && (upstream.Resource.Path == selfhost.Path || strings.HasPrefix(upstream.Resource.Path, selfhost.Path+"/")) {
			return Config{}, errors.New("upstream resource overlaps the connection screen")
		}
		if upstream.ConnectorID == "" {
			continue
		}
		if config.UpstreamOAuth == nil || upstream.DownstreamResource != "" || upstream.Upstream.Scheme != "https" {
			return Config{}, errors.New("connector_id requires upstream_oauth and an HTTPS upstream")
		}
		found := slices.ContainsFunc(config.UpstreamOAuth.Connectors, func(c selfhost.ConnectorConfig) bool { return c.ID == upstream.ConnectorID })
		if !found {
			return Config{}, errors.New("upstream references an unknown connector")
		}
	}
	needsClient := false
	for _, upstream := range config.Upstreams {
		needsClient = needsClient || upstream.DownstreamResource != ""
		for _, rule := range upstream.Rules.Tools() {
			needsClient = needsClient || rule.RequireApproval || rule.RequireApprovalWhen != ""
		}
	}
	if needsClient && config.ClientID == "" {
		return Config{}, errors.New("idmagic.client_id is required for approval or token exchange")
	}
	if (config.ClientID == "") != (idmagic.ClientSecretFile == "") {
		return Config{}, errors.New("idmagic.client_id and idmagic.client_secret_file must be configured together")
	}
	if file.MaxBodyBytes != nil {
		if *file.MaxBodyBytes <= 0 {
			return Config{}, errors.New("max_body_bytes must be positive")
		}
		config.MaxBodyBytes = *file.MaxBodyBytes
	}
	if timeout != "" {
		if config.Timeout, err = time.ParseDuration(timeout); err != nil || config.Timeout <= 0 {
			return Config{}, fmt.Errorf("%s.timeout must be a positive duration", section)
		}
	}
	if needsClient || idmagic.ClientSecretFile != "" {
		if config.ClientSecret, err = readSecret(idmagic.ClientSecretFile); err != nil {
			return Config{}, err
		}
	}
	if config.TLS, err = tlsConfig(section+".ca_file", caFile); err != nil {
		return Config{}, err
	}
	return config, nil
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
		upstream.ConnectorID = file.ConnectorID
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
		if file.Scopes == nil {
			return nil, fmt.Errorf("%s.scopes is required; write [] when the MCP server registers no scopes", name)
		}
		if err := rules.ValidateRegisteredScopes(*file.Scopes); err != nil {
			return nil, fmt.Errorf("%s.scopes: %w", name, err)
		}
		upstream.Scopes = *file.Scopes
		if upstream.Rules, err = rules.New(file.Rules.Tools); err != nil {
			return nil, fmt.Errorf("%s.rules: %w", name, err)
		}
		if err := upstream.Rules.CheckScopes(upstream.Scopes); err != nil {
			return nil, fmt.Errorf("%s.%w", name, err)
		}
		if file.REST != nil {
			if envoy || upstream.Upstream.Scheme != "https" || (upstream.ConnectorID == "") == (upstream.DownstreamResource == "") {
				return nil, fmt.Errorf("%s.rest requires proxy mode, an HTTPS upstream and exactly one authentication method", name)
			}
			if upstream.REST, err = file.REST.Compile(); err != nil {
				return nil, fmt.Errorf("%s.rest: %w", name, err)
			}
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

func tlsConfig(name, caFile string) (*tls.Config, error) {
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile == "" {
		return config, nil
	}
	raw, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	config.RootCAs = x509.NewCertPool()
	if !config.RootCAs.AppendCertsFromPEM(raw) {
		return nil, fmt.Errorf("%s has no certificate", name)
	}
	return config, nil
}
