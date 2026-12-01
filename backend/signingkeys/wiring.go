package signingkeys

import (
	"context"
	"errors"
	"time"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/security/tokens_saml"
	"github.com/ambi/idmagic/backend/shared/spec"
	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/internal/db_postgres"
	"github.com/ambi/idmagic/backend/signingkeys/internal/handlers_http"
	"github.com/ambi/idmagic/backend/signingkeys/internal/keys_memory"
	"github.com/ambi/idmagic/backend/signingkeys/internal/keys_vault"
	"github.com/ambi/idmagic/backend/signingkeys/internal/signers_saml"
	signingusecases "github.com/ambi/idmagic/backend/signingkeys/internal/usecases"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// KeyStore は組み立て地点が選択する署名鍵の契約である。
type KeyStore = signingports.KeyStore

func NewInMemoryKeyStore() (*keys_memory.InMemoryKeyStore, error) {
	return keys_memory.NewInMemoryKeyStore()
}

// NewMemoryModule は鍵素材をプロセスのメモリに置く SigningKeys を作る。
func NewMemoryModule() Module {
	store, _ := keys_memory.NewInMemoryKeyStore() // メモリの鍵ストアの作成は失敗しない。
	return Module{KeyStore: store}
}

// NewDefaultTenantKeyStore は、default テナントと otherTenantIDs のテナントの鍵の集合を作った
// メモリの鍵ストアを返す。テナントの作成を経ずに署名器を組み立てるテストが、テナントの作成と
// 同じ操作で鍵を用意する。
func NewDefaultTenantKeyStore(otherTenantIDs ...string) (*keys_memory.InMemoryKeyStore, error) {
	store, err := keys_memory.NewInMemoryKeyStore()
	if err != nil {
		return nil, err
	}
	for _, tenantID := range append([]string{tenancydomain.DefaultTenantID}, otherTenantIDs...) {
		if err := (Module{KeyStore: store}).ProvisionTenantKeys(context.Background(), tenantID, time.Now().UTC()); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func NewKeyStore(ctx context.Context, pool postgres.DB) (signingports.KeyStore, error) {
	return db_postgres.NewKeyStore(ctx, pool)
}

func NewVaultKeyStore(address, token, mount, prefix string) signingports.KeyStore {
	return keys_vault.NewVaultKeyStore(keys_vault.NewHTTPTransitEngine(address, token, mount), prefix)
}

// NewPostgresVaultKeyStore は秘密鍵を Vault に保ったまま、XML と OIDC の公開と選択を永続化する。
func NewPostgresVaultKeyStore(pool postgres.DB, address, token, mount, prefix string) signingports.KeyStore {
	return keys_vault.NewVaultKeyStoreWithState(keys_vault.NewHTTPTransitEngine(address, token, mount), prefix, db_postgres.VaultKeyStateStore{Pool: pool})
}

type RouteDeps struct {
	support.Deps
	*support.Authenticator
	TenantRepo tenantports.TenantRepository
}

func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	handlers_http.RegisterRoutes(g, handlers_http.Deps{Deps: d.Deps, Authenticator: d.Authenticator, KeyStore: m.KeyStore, TenantRepo: d.TenantRepo})
}

// RunLifecycle は ctx のテナントの鍵の集合すべてに、定期実行のローテーション、XML 鍵の準備、
// アーカイブを 1 回適用する。
func (m Module) RunLifecycle(ctx context.Context, emit func(spec.DomainEvent), now time.Time, cadence, grace time.Duration) error {
	return signingusecases.RunSigningKeyLifecycle(ctx, signingusecases.SigningKeyLifecycleDeps{KeyStore: m.KeyStore, Emit: emit}, now, cadence, grace)
}

// FederationSigner は、要求の鍵のスコープで有効な XML 連携署名の鍵から SAML assertion の署名器を
// 解決する。WS-Federation、SAML、テナントのメタデータが使う。
func (m Module) FederationSigner() tokens_saml.SignerProvider {
	return signers_saml.KeyStoreSignerProvider{KeyStore: m.KeyStore}
}

// ProvisionTenantKeys は、テナントがデフォルトのスコープに持つすべての鍵の集合を始める。
// 作成済みの集合は変えないので、同じテナントで何度呼んでもよい (REQ-SIGNINGKEYS-016)。
// Tenancy がテナントを保存する前に、組み立て地点で結んだポートを通じて呼ぶ。
func (m Module) ProvisionTenantKeys(ctx context.Context, tenantID string, now time.Time) error {
	if m.KeyStore == nil {
		return errors.New("signing key store is not configured")
	}
	ctx = tenantports.WithTenantID(ctx, tenantID)
	for _, usage := range signingdomain.TenantKeyUsages {
		if _, err := m.KeyStore.Provision(signingports.WithKeyUsage(ctx, usage), now); err != nil {
			return err
		}
	}
	return nil
}
