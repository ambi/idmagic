package signingkeys

import (
	"context"
	"errors"
	"time"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/handlers_http"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_vault"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/signers_saml"
	signingusecases "github.com/ambi/idmagic/idmagic/signingkeys/internal/usecases"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

// KeyStore は組み立て地点が選択する署名鍵の契約である。
type KeyStore = signingports.KeyStore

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

// transactionalKeyStore は、鍵を先に用意し、その記録を呼び出し側のトランザクションで書ける鍵ストアである。
type transactionalKeyStore interface {
	PrepareProvision(ctx context.Context, now time.Time) (record func(context.Context, pgx.Tx) error, err error)
}

// PrepareTenantKeys は、まだ保存していないテナントの鍵の集合をすべて用意し、その記録を tx で書く操作を返す。
// テナントの行と鍵の記録を一緒に確定するために使う (REQ-SIGNINGKEYS-016)。
func (m Module) PrepareTenantKeys(ctx context.Context, tenantID string, now time.Time) (func(context.Context, pgx.Tx) error, error) {
	store, ok := m.KeyStore.(transactionalKeyStore)
	if !ok {
		return nil, errors.New("signing key store cannot join a transaction")
	}
	scoped := func(ctx context.Context, usage signingdomain.KeyUsage) context.Context {
		return signingports.WithKeyUsage(tenantports.WithTenantID(ctx, tenantID), usage)
	}
	records := make([]func(context.Context, pgx.Tx) error, len(signingdomain.TenantKeyUsages))
	for i, usage := range signingdomain.TenantKeyUsages {
		record, err := store.PrepareProvision(scoped(ctx, usage), now)
		if err != nil {
			return nil, err
		}
		records[i] = record
	}
	return func(ctx context.Context, tx pgx.Tx) error {
		for i, usage := range signingdomain.TenantKeyUsages {
			if err := records[i](scoped(ctx, usage), tx); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// ProvisionTenantKeys は、テナントがデフォルトのスコープに持つすべての鍵の集合を始める。
// 作成済みの集合は変えないので、同じテナントで何度呼んでもよい (REQ-SIGNINGKEYS-016)。
// 保存済みのテナントに欠けた集合を補うときに使い、新しいテナントには PrepareTenantKeys を使う。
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
