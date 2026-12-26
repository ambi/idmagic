package selfhost

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/db_memory"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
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
	store, err := OpenStore(ctx, StoreConfig{DatabaseURLFile: config.DatabaseURLFile, KeysetFile: config.KeysetFile, OpenBao: config.OpenBao})
	if err != nil {
		return upstreamoauth.Module{}, nil, "", nil, err
	}
	pool, cipher := store.Pool, store.Cipher
	// IdMagic の realm ごとに名前空間を分け、同一 realm の配置は共通の DB を使う。
	tenant := NamespaceID(issuer)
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

func (c ConnectorConfig) connector(tenant string) (*upstreamoauthdomain.Connector, error) {
	secret, err := readSecret(c.ClientSecretFile)
	if err != nil {
		return nil, err
	}
	method := c.TokenEndpointAuthMethod
	if method == "" {
		method = upstreamoauthdomain.AuthMethodClientSecretBasic
	}
	connector := &upstreamoauthdomain.Connector{ID: c.ID, TenantID: tenant, Name: c.Name, Status: upstreamoauthdomain.ConnectorActive, AuthorizationEndpoint: c.AuthorizationEndpoint, TokenEndpoint: c.TokenEndpoint, RevocationEndpoint: c.RevocationEndpoint, ClientID: c.ClientID, ClientSecret: secret, TokenEndpointAuthMethod: method, RegistrationMethod: upstreamoauthdomain.RegistrationManual, AllowedScopes: c.AllowedScopes, Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := connector.Validate(); err != nil {
		return nil, err
	}
	return connector, nil
}
