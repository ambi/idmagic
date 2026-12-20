package selfhost

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/backend/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/backend/shared/security/envelope_openbao"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/ambi/idmagic/backend/upstreamoauth"
	"github.com/ambi/idmagic/backend/upstreamoauth/internal/db_memory"
	upstreamoauthdomain "github.com/ambi/idmagic/backend/upstreamoauth/internal/domain"
)

// Config はセルフホスト型の上流 OAuth と本人の Web ログインの設定である。
type Config struct {
	DatabaseURLFile       string            `yaml:"database_url_file"`
	KeysetFile            string            `yaml:"keyset_file"`
	OpenBao               *OpenBaoConfig    `yaml:"openbao"`
	PublicURL             string            `yaml:"public_url"`
	LoginClientID         string            `yaml:"login_client_id"`
	LoginClientSecretFile string            `yaml:"login_client_secret_file"`
	Connectors            []ConnectorConfig `yaml:"connectors"`
}

type OpenBaoConfig struct {
	Address   string `yaml:"address"`
	TokenFile string `yaml:"token_file"`
	Mount     string `yaml:"mount"`
	KeyPrefix string `yaml:"key_prefix"`
}

type ConnectorConfig struct {
	ID                      string                                      `yaml:"id"`
	Name                    string                                      `yaml:"name"`
	AuthorizationEndpoint   string                                      `yaml:"authorization_endpoint"`
	TokenEndpoint           string                                      `yaml:"token_endpoint"`
	RevocationEndpoint      string                                      `yaml:"revocation_endpoint"`
	ClientID                string                                      `yaml:"client_id"`
	ClientSecretFile        string                                      `yaml:"client_secret_file"`
	TokenEndpointAuthMethod upstreamoauthdomain.TokenEndpointAuthMethod `yaml:"token_endpoint_auth_method"`
	AllowedScopes           []string                                    `yaml:"allowed_scopes"`
	Rules                   []RuleConfig                                `yaml:"rules"`
}

type RuleConfig struct {
	ID             string   `yaml:"id"`
	Method         string   `yaml:"method"`
	Origin         string   `yaml:"origin"`
	PathPrefix     string   `yaml:"path_prefix"`
	RequiredScopes []string `yaml:"required_scopes"`
}

func (c Config) Validate() error {
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("upstream_oauth.public_url must be an HTTPS origin")
	}
	if c.DatabaseURLFile == "" || c.LoginClientID == "" || c.LoginClientSecretFile == "" || len(c.Connectors) == 0 || (c.KeysetFile == "") == (c.OpenBao == nil) {
		return errors.New("upstream_oauth requires database, one key provider, login client and connectors")
	}
	ids := map[string]bool{}
	for _, connector := range c.Connectors {
		if !sharedpg.IsUUIDText(connector.ID) || ids[connector.ID] {
			return errors.New("connector ids must be unique UUIDs")
		}
		ids[connector.ID] = true
		if connector.ClientSecretFile == "" {
			return errors.New("connector client_secret_file is required")
		}
	}
	return nil
}

func readSecret(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return "", errors.New("cannot read upstream OAuth secret file")
	}
	return strings.TrimSpace(string(raw)), nil
}

// Open は配置先の DB と鍵を使う接続の部品を組み立てる。スキーマは運用者が適用する。
func Open(ctx context.Context, config Config, issuer string) (upstreamoauth.Module, upstreamoauth.SecretCipher, string, func(), error) {
	if err := config.Validate(); err != nil {
		return upstreamoauth.Module{}, nil, "", nil, err
	}
	provider, err := config.keyProvider()
	if err != nil {
		return upstreamoauth.Module{}, nil, "", nil, err
	}
	cipher := fieldCipher{crypto: envelope_crypto.NewTinkEnvelopeCrypto(provider)}
	// IdMagic の realm ごとに名前空間を分け、同一 realm の配置は共通の DB を使う。
	hash := sha256.Sum256([]byte(issuer))
	hash[6] = hash[6]&0x0f | 0x50
	hash[8] = hash[8]&0x3f | 0x80
	tenant := fmt.Sprintf("%x-%x-%x-%x-%x", hash[:4], hash[4:6], hash[6:8], hash[8:10], hash[10:16])
	dsn, err := readSecret(config.DatabaseURLFile)
	if err != nil {
		return upstreamoauth.Module{}, nil, "", nil, err
	}
	pool, err := sharedpg.Open(ctx, dsn, sharedpg.DBConfig{MaxConns: 10, ConnectTimeout: 5 * time.Second})
	if err != nil {
		return upstreamoauth.Module{}, nil, "", nil, errors.New("cannot open upstream OAuth database")
	}
	module := upstreamoauth.NewPostgresModule(pool, cipher)
	// セルフホスト型のコネクタの設定は配布したファイルから読む。
	module.Connectors = db_memory.NewStore().Connectors()
	for _, definition := range config.Connectors {
		connector, err := definition.connector(tenant)
		if err == nil {
			err = module.Connectors.Create(ctx, connector)
		}
		if err != nil {
			pool.Close()
			return upstreamoauth.Module{}, nil, "", nil, errors.New("invalid upstream OAuth connector")
		}
	}
	// 接続テーブルの存在と読み取りの配線を起動時に確認する。
	if _, err := module.Connections.ListByUser(ctx, tenant, tenant); err != nil {
		pool.Close()
		return upstreamoauth.Module{}, nil, "", nil, errors.New("upstream OAuth schema is unavailable")
	}
	return module, cipher, tenant, pool.Close, nil
}

func (c Config) keyProvider() (envelope_crypto.MasterKeyProvider, error) {
	if c.OpenBao != nil {
		settings := c.OpenBao
		address, err := url.Parse(settings.Address)
		if err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil {
			return nil, errors.New("openbao.address must be HTTPS")
		}
		prefix := settings.KeyPrefix
		if prefix == "" {
			prefix = "gateway-upstream-oauth"
		}
		if !envelope_openbao.ValidKeyNamePrefix(prefix) {
			return nil, errors.New("invalid OpenBao key prefix")
		}
		token, err := readSecret(settings.TokenFile)
		if err != nil {
			return nil, err
		}
		return envelope_openbao.NewOpenBaoMasterKeyProvider(envelope_openbao.NewHTTPTransitEngine(settings.Address, token, settings.Mount), prefix), nil
	}
	raw, err := os.ReadFile(c.KeysetFile)
	if err != nil {
		return nil, errors.New("cannot read upstream OAuth keyset")
	}
	return envelope_cleartext.NewKeysetMasterKeyProvider(raw)
}

func (c ConnectorConfig) connector(tenant string) (*upstreamoauthdomain.Connector, error) {
	secret, err := readSecret(c.ClientSecretFile)
	if err != nil {
		return nil, err
	}
	method := c.TokenEndpointAuthMethod
	if method == "" {
		method = upstreamoauthdomain.AuthMethodClientSecretBasic
	}
	connector := &upstreamoauthdomain.Connector{ID: c.ID, TenantID: tenant, Name: c.Name, Status: upstreamoauthdomain.ConnectorActive, AuthorizationEndpoint: c.AuthorizationEndpoint, TokenEndpoint: c.TokenEndpoint, RevocationEndpoint: c.RevocationEndpoint, ClientID: c.ClientID, ClientSecret: secret, TokenEndpointAuthMethod: method, AllowedScopes: c.AllowedScopes, Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	for _, rule := range c.Rules {
		connector.Rules = append(connector.Rules, upstreamoauthdomain.ExecutionRule(rule))
	}
	if err := connector.Validate(); err != nil {
		return nil, err
	}
	return connector, nil
}
