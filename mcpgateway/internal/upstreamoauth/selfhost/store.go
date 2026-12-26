package selfhost

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_openbao"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StoreConfig は配置先の PostgreSQL と鍵の設定である。
type StoreConfig struct {
	DatabaseURLFile string         `yaml:"database_url_file"`
	KeysetFile      string         `yaml:"keyset_file"`
	OpenBao         *OpenBaoConfig `yaml:"openbao"`
}

// SecretCipher は項目の暗号化である。
type SecretCipher = upstreamoauth.SecretCipher

// Store は配置先の PostgreSQL と、項目の暗号化である。
type Store struct {
	Pool   *pgxpool.Pool
	Cipher SecretCipher
}

// Module はコネクタも DB に保存する接続の部品を返す。
func (s Store) Module() Module { return upstreamoauth.NewPostgresModule(s.Pool, s.Cipher) }

// OpenStore は配置先の DB と鍵を開く。スキーマは運用者が適用する。
func OpenStore(ctx context.Context, config StoreConfig) (Store, error) {
	provider, err := config.keyProvider()
	if err != nil {
		return Store{}, err
	}
	dsn, err := readSecret(config.DatabaseURLFile)
	if err != nil {
		return Store{}, err
	}
	pool, err := sharedpg.Open(ctx, dsn, sharedpg.DBConfig{MaxConns: 10, ConnectTimeout: 5 * time.Second})
	if err != nil {
		return Store{}, errors.New("cannot open upstream OAuth database")
	}
	return Store{Pool: pool, Cipher: fieldCipher{crypto: envelope_crypto.NewTinkEnvelopeCrypto(provider)}}, nil
}

// NamespaceID は名前から決定的に UUID を導く。名前を変えると別の UUID になる。
func NamespaceID(name string) string {
	hash := sha256.Sum256([]byte(name))
	hash[6] = hash[6]&0x0f | 0x50
	hash[8] = hash[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", hash[:4], hash[4:6], hash[6:8], hash[8:10], hash[10:16])
}

func (c StoreConfig) keyProvider() (envelope_crypto.MasterKeyProvider, error) {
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
