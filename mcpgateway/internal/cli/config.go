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

	mcpgatewaydomain "github.com/ambi/idmagic/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
	"github.com/ambi/idmagic/mcpgateway/internal/verification_http"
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
	// Management があれば、上流と規則を DB から読み、ほかの節を持たない (REQ-MCPGATEWAY-027)。
	Management *fileManagement `yaml:"management"`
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

// Identity は、検証済みの IdP とのつなぎ方である。
type Identity struct {
	// AuthorizationServer は、IdMagic の realm の URL か、別の IdP の設定どおりの発行者である。
	AuthorizationServer string
	// RealmURL は IdMagic の拡張の API の基底で、別の IdP の構成では空である。
	RealmURL     string
	TLS          *tls.Config
	ClientID     string
	ClientSecret string
	Timeout      time.Duration
	// Conditions は別の IdP のトークンの条件で、宛先を持たない。IdMagic の構成では nil である。
	Conditions *verification_http.TokenConditions
}

// Config は検証済みの設定である。
type Config struct {
	Identity
	Listen         string
	MetricsListen  string
	Upstreams      []UpstreamConfig
	EnvoyExtAuthz  bool
	AllowedOrigins []string
	MaxBodyBytes   int64
	UpstreamOAuth  *selfhost.Config
	// Management があれば、Identity と Upstreams は空である。
	Management *ManagementConfig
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
	config := Config{Listen: file.Listen, MetricsListen: file.MetricsListen, AllowedOrigins: file.AllowedOrigins, MaxBodyBytes: defaultMaxBodyBytes}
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
	if file.MaxBodyBytes != nil {
		if *file.MaxBodyBytes <= 0 {
			return Config{}, errors.New("max_body_bytes must be positive")
		}
		config.MaxBodyBytes = *file.MaxBodyBytes
	}
	if file.Management != nil {
		if file.Upstreams != nil || file.IdMagic != nil || file.IdentityProvider != nil || file.UpstreamOAuth != nil || config.EnvoyExtAuthz {
			return Config{}, errors.New("management requires proxy mode and cannot be combined with upstreams, idmagic, identity_provider or upstream_oauth")
		}
		config.Management, err = file.Management.load()
		return config, err
	}
	if file.IdentityProvider != nil {
		if file.IdentityProvider.SubjectClaim != "" {
			return Config{}, errors.New("identity_provider.subject_claim requires management")
		}
		if err := rejectIdMagicSettings(file); err != nil {
			return Config{}, err
		}
	}
	if config.Identity, err = loadIdentity(file.IdMagic, file.IdentityProvider); err != nil {
		return Config{}, err
	}
	if config.Upstreams, err = loadUpstreams(file.Upstreams, config.EnvoyExtAuthz); err != nil {
		return Config{}, err
	}
	if err := config.assignAudiences(file.Upstreams, config.Upstreams); err != nil {
		return Config{}, err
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
		if config.UpstreamOAuth == nil || !upstream.acceptsConnector() {
			return Config{}, errors.New("connector_id requires upstream_oauth and an HTTPS upstream")
		}
		found := slices.ContainsFunc(config.UpstreamOAuth.Connectors, func(c selfhost.ConnectorConfig) bool { return c.ID == upstream.ConnectorID })
		if !found {
			return Config{}, errors.New("upstream references an unknown connector")
		}
	}
	if err := config.checkClient(config.Upstreams); err != nil {
		return Config{}, err
	}
	return config, nil
}

// acceptsConnector は、本人の接続で転送できる上流かを返す。
func (u UpstreamConfig) acceptsConnector() bool {
	return u.DownstreamResource == "" && u.Upstream.Scheme == "https"
}

// loadIdentity は IdMagic か別の IdP の、どちらか一方の設定を検証する (REQ-MCPGATEWAY-026)。
func loadIdentity(idmagic *fileIdMagic, provider *fileIdentityProvider) (Identity, error) {
	if (idmagic == nil) == (provider == nil) {
		return Identity{}, errors.New("exactly one of idmagic or identity_provider is required")
	}
	identity := Identity{Timeout: defaultTimeout}
	var section, caFile, timeout string
	var err error
	if provider != nil {
		section, caFile, timeout = "identity_provider", provider.CAFile, provider.Timeout
		conditions, err := provider.conditions()
		if err != nil {
			return Identity{}, err
		}
		identity.AuthorizationServer, identity.Conditions = provider.Issuer, &conditions
	} else {
		section, caFile, timeout = "idmagic", idmagic.CAFile, idmagic.Timeout
		realm, err := protectedURL("idmagic.realm_url", idmagic.RealmURL)
		if err != nil {
			return Identity{}, err
		}
		identity.RealmURL = strings.TrimSuffix(realm.String(), "/")
		identity.AuthorizationServer, identity.ClientID = identity.RealmURL, idmagic.ClientID
		if (idmagic.ClientID == "") != (idmagic.ClientSecretFile == "") {
			return Identity{}, errors.New("idmagic.client_id and idmagic.client_secret_file must be configured together")
		}
		if idmagic.ClientSecretFile != "" {
			if identity.ClientSecret, err = readSecret("idmagic.client_secret_file", idmagic.ClientSecretFile); err != nil {
				return Identity{}, err
			}
		}
	}
	if timeout != "" {
		if identity.Timeout, err = time.ParseDuration(timeout); err != nil || identity.Timeout <= 0 {
			return Identity{}, fmt.Errorf("%s.timeout must be a positive duration", section)
		}
	}
	identity.TLS, err = tlsConfig(section+".ca_file", caFile)
	return identity, err
}

// checkClient は、承認か下流の交換を使う上流があれば、IdMagic のクライアントがあることを確かめる。
func (i Identity) checkClient(upstreams []UpstreamConfig) error {
	if i.ClientID != "" {
		return nil
	}
	for _, upstream := range upstreams {
		needsClient := upstream.DownstreamResource != ""
		for _, rule := range upstream.Rules.Tools() {
			needsClient = needsClient || rule.RequireApproval || rule.RequireApprovalWhen != ""
		}
		if needsClient {
			return errors.New("idmagic.client_id is required for approval or token exchange")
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
		upstream.ConnectorID = file.ConnectorID
		var err error
		if upstream.Resource, err = protectedURL(name+".resource", file.Resource); err != nil {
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

// protectedURL は、トークンや cookie を運ぶ URL に、HTTPS かループバック宛ての HTTP だけを受ける。
func protectedURL(name, value string) (*url.URL, error) {
	parsed, err := absoluteURL(name, value, "http", "https")
	if err != nil {
		return nil, err
	}
	if !mcpgatewaydomain.ProtectedTransport(parsed) {
		return nil, fmt.Errorf("%s must use https, or http to a loopback host", name)
	}
	return parsed, nil
}

func readSecret(name, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%s could not be read", name)
	}
	secret := strings.TrimRight(string(raw), "\r\n")
	if secret == "" {
		return "", fmt.Errorf("%s is empty", name)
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
