package tenancy

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/internal/db_postgres"
	tenancyhttp "github.com/ambi/idmagic/idmagic/tenancy/internal/handlers_http"
	tenancyusecases "github.com/ambi/idmagic/idmagic/tenancy/internal/usecases"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// NewPostgresModule は Tenancy が所有する保存先を PostgreSQL で作る。
func NewPostgresModule(pool postgres.DB) Module {
	return Module{
		TenantRepo:            &db_postgres.TenantRepository{Pool: pool},
		BrandingRepo:          &db_postgres.TenantBrandingRepository{Pool: pool},
		BrandingAssetStore:    &db_postgres.TenantBrandingAssetStore{Pool: pool},
		NotificationTemplates: &db_postgres.NotificationTemplateRepository{Pool: pool},
		QuotaRepo:             NewQuotaRepository(pool),
		NewTenantCreator:      TenantCreatorOn(pool),
	}
}

// TenantKeys は、テナントの署名鍵の集合を作る SigningKeys の操作である。
type TenantKeys interface {
	tenantports.TenantKeyProvisioner
	db_postgres.TenantKeyPreparer
}

// TenantCreatorOn は、pool のトランザクションでテナントと keys の記録を一緒に確定する操作の作り方を返す。
func TenantCreatorOn(pool postgres.DB) func(keys TenantKeys) tenantports.TenantCreator {
	return func(keys TenantKeys) tenantports.TenantCreator {
		return &db_postgres.TenantCreator{Pool: pool, Keys: keys}
	}
}

// tenantCreator は、保存先か鍵の提供元が結ばれていなければ nil を返す。nil での作成は失敗する。
func (m Module) tenantCreator(keys TenantKeys) tenantports.TenantCreator {
	if m.NewTenantCreator == nil || keys == nil {
		return nil
	}
	return m.NewTenantCreator(keys)
}

// NewQuotaRepository は db の使用量と上限を読み書きする PostgreSQL のクォータの保存先を返す。
func NewQuotaRepository(db postgres.DB) tenantports.QuotaRepository {
	return db_postgres.NewQuotaRepository(db)
}

// QuotaRepositoryInTx は、呼び出し側のトランザクションで使用量を加減算する QuotaRepository を返す。
// ほかのモジュールの書き込みと使用量を同じトランザクションで確定させるため、組み立て地点が渡す。
func QuotaRepositoryInTx(tx pgx.Tx) tenantports.QuotaRepository {
	return db_postgres.QuotaRepositoryInTx(tx)
}

// EnsureDefault は default テナントがなければ作り、欠けた署名鍵の集合を keys で作る。
func (m Module) EnsureDefault(ctx context.Context, keys TenantKeys, now time.Time) error {
	return tenancyusecases.EnsureDefault(ctx, m.TenantRepo, keys, m.tenantCreator(keys), now)
}

// HTTPMiddleware は公開経路の組み立てにテナントの解決器を渡す。
func (m Module) HTTPMiddleware(issuer, baseDomain string) (host, path echo.MiddlewareFunc) {
	resolver := tenancyhttp.TenantResolver{TenantRepo: m.TenantRepo, Issuer: issuer, TenantBaseDomain: baseDomain}
	return resolver.ResolveHostTenant, resolver.ResolvePathTenant
}

// CanonicalLocation は HTTP と背景の通知に共通の正規ロケーションを返す。
func CanonicalLocation(tenant *tenancydomain.Tenant, issuer, baseDomain string) (string, string) {
	return (tenancyhttp.TenantResolver{Issuer: issuer, TenantBaseDomain: baseDomain}).CanonicalLocation(tenant)
}

// NotificationSource は、通知の既定 locale、製品名、表示名とテンプレートの上書きをテナントから読む。
func (m Module) NotificationSource() notificationports.TenantNotificationSource {
	return tenancyusecases.TenantNotificationSource{
		TenantRepo:   m.TenantRepo,
		BrandingRepo: m.BrandingRepo,
		TemplateRepo: m.NotificationTemplates,
	}
}

// RouteDeps は Tenancy の経路が共通基盤とほかのモジュールから受け取る依存である。
type RouteDeps struct {
	support.Deps
	*support.Authenticator
	TenantRepo tenantports.TenantRepository
	// Notifier はテンプレート編集画面からのテスト送信に使う。
	Notifier              notificationports.Notifier
	TestNotificationActor tenantports.TestNotificationActorReader
	// FederationSigner は要求テナントの有効な公開 XML 資格情報を解決する。
	FederationSigner tenancyhttp.FederationSigner
	// KeyProvisioner はテナントの作成で署名鍵の集合を始める。組み立て地点が SigningKeys を結ぶ。
	KeyProvisioner TenantKeys
}

// RegisterControlPlaneRoutes は、テナントを横断する制御面の経路を登録する。
func (m Module) RegisterControlPlaneRoutes(g *echo.Group, d RouteDeps) {
	tenancyhttp.RegisterControlPlaneRoutes(g, m.httpDeps(d))
}

// RegisterRoutes は、テナント単位の管理設定、branding、通知テンプレートの経路を登録する。
func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	tenancyhttp.RegisterRoutes(g, m.httpDeps(d))
}

func (m Module) httpDeps(d RouteDeps) tenancyhttp.Deps {
	return tenancyhttp.Deps{
		Deps:                     d.Deps,
		Authenticator:            d.Authenticator,
		TenantRepo:               d.TenantRepo,
		BrandingRepo:             m.BrandingRepo,
		BrandingAssetStore:       m.BrandingAssetStore,
		NotificationTemplateRepo: m.NotificationTemplates,
		Notifier:                 d.Notifier,
		TestNotificationActor:    d.TestNotificationActor,
		QuotaRepo:                m.QuotaRepo,
		FederationSigner:         d.FederationSigner,
		TenantCreator:            m.tenantCreator(d.KeyProvisioner),
	}
}
