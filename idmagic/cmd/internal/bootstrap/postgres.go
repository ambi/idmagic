package bootstrap

import (
	"context"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/idempotency"
	idempotencypg "github.com/ambi/idmagic/idmagic/shared/idempotency/db_postgres"

	"github.com/ambi/idmagic/idmagic/signinpolicy"

	"github.com/ambi/idmagic/idmagic/apitoken"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/audit"

	"github.com/ambi/idmagic/idmagic/accesscontrol"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/jobs"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/provisioning"

	"github.com/ambi/idmagic/idmagic/saml"
	"github.com/ambi/idmagic/idmagic/seeding"

	"github.com/ambi/idmagic/idmagic/shared/events/sinks_console"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing_postgres"
	ratelimitpostgres "github.com/ambi/idmagic/idmagic/shared/ratelimit/db_postgres"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/ambi/idmagic/idmagic/shared/resilience"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"

	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	"github.com/ambi/idmagic/idmagic/signingkeys"

	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/ambi/idmagic/idmagic/tenancy"
	"github.com/ambi/idmagic/idmagic/workloadidentity"

	"github.com/ambi/idmagic/idmagic/wsfederation"
)

// assemblePostgres は PostgreSQL 単一依存の構成を組み立てる。durable state と
// 揮発性の認証 / OAuth2 一時状態の双方を PostgreSQL に載せる。cfg は呼び出し側が
// LoadSharedConfig + ConfigLoader.Err() で既に検証済み (DATABASE_URL 必須等) である
// ことを前提とする。
func assemblePostgres(ctx context.Context, cfg SharedConfig) (*Dependencies, error) {
	// 1. サーキットブレイカーの構築
	dbBreaker := resilience.NewCircuitBreaker(cfg.DBBreaker) //nolint:contextcheck // Global breaker doesn't rely on request context

	// 2. 接続オープン
	dbConfig := cfg.DB
	dbConfig.Tracer = tracing_postgres.QueryTracer{}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL.Value(), dbConfig)
	if err != nil {
		return nil, err
	}
	resilientDB := postgres.NewResilientDB(pool, dbBreaker, cfg.DB.QueryTimeout)
	tenancyModule := tenancy.NewPostgresModule(resilientDB)
	idmModule := idmanagement.NewPostgresModule(resilientDB).WithStopRevocation(sharedsignals.RecordStopInTx).WithPasswordHistory(authentication.PasswordHistoryWriterInTx).WithPostgresImports(resilientDB, idmanagement.PostgresImportDeps{
		QuotasInTx:  tenancy.QuotaRepositoryInTx,
		AuditInTx:   audit.RecordWriterInTxCapturing(captureAuditRecordInTx),
		HistoryInTx: authentication.PasswordHistoryWriterInTx,
	})
	keyStore, err := signingkeys.NewKeyStore(ctx, resilientDB)
	if err != nil {
		pool.Close()
		return nil, err
	}
	selectedKeyStore := keyStore
	if cfg.KeyProvider == "vault" {
		selectedKeyStore = signingkeys.NewPostgresVaultKeyStore(resilientDB, cfg.VaultAddr, cfg.VaultToken.Value(), cfg.VaultTransitMount, cfg.VaultKeyPrefix)
	}
	signingKeysModule := signingkeys.Module{KeyStore: selectedKeyStore}
	// The default tenant is the root aggregate that tenant-scoped rows reference, and its
	// signing keys reference the tenant row. Fresh databases (including `mise run dev`) must
	// establish both before assembling dependent adapters (REQ-SIGNINGKEYS-016).
	if err := tenancyModule.EnsureDefault(ctx, signingKeysModule, clock.Now()); err != nil {
		pool.Close()
		return nil, err
	}

	masterKeyProvider, err := selectMasterKeyProvider(cfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	dataKeysCrypto := envelope_crypto.NewTinkEnvelopeCrypto(masterKeyProvider)
	dataKeysModule, err := datakeys.NewPostgresModule(ctx, resilientDB, dataKeysCrypto)
	if err != nil {
		pool.Close()
		return nil, err
	}
	idempotencyLedger := idempotency.New(&idempotencypg.Store{Pool: resilientDB}, dataKeysModule.FieldCipher())
	dataKeysModule.Migrators.Register("http_idempotency_response", idempotencyLedger)
	authnModule := authentication.NewPostgresModule(resilientDB, dataKeysModule.FieldCipher(), idmanagement.UserWriterInTx).
		WithAccessRevocation(authentication.AccessRevocation{
			SessionTokens: oauth2.RevokeSessionTokensInTx, PasswordChanged: sharedsignals.RecordPasswordChangeInTx,
		}).
		WithLogoutRecord(recordLogoutInTx)
	// dataKeysModule.Migrators feeds the data_key_reencryption job:
	// every owning module registers its FieldMigrator here so Rotate can
	// enqueue per-migrator backfill jobs and Destroy's gate can verify no
	// migrator still has pending rows before crypto-shredding a version.
	authnModule.RegisterFieldMigrators(func(name string, migrator authentication.FieldMigrator) {
		dataKeysModule.Migrators.Register(name, migrator)
	})

	applicationModule := application.NewPostgresModule(resilientDB, application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
		CreateEntra:          wsfederation.CreateEntraInTx,
		DeleteOIDC:           deleteApplicationClientInTx, QuotaInTx: tenancy.QuotaRepositoryInTx,
	})
	assignmentRepo := applicationModule.AssignmentRepo
	provisioningModule := provisioning.NewPostgresModule(resilientDB)
	// CIMD の解決のイベントの発行先は NewEmitFunc の後で cmd/idmagic/server.go が結ぶ。
	oauth2Module := oauth2.NewPostgresModule(resilientDB).WithClientMetadataDocuments(nil).
		WithPostgresClientDeletion(resilientDB, oauth2.PostgresClientDeletionParticipants{
			DeleteBindingsInTx: idmanagement.DeleteClientBindingsInTx, QuotaInTx: tenancy.QuotaRepositoryInTx,
		})
	oauth2Module.EventSink = sinks_console.NewConsoleSink()
	applicationModule.ProvisioningNotifier = provisioningModule.AssignmentNotifier(assignmentRepo)
	idmModule.ProvisioningNotifier = provisioningModule.UserNotifier(assignmentRepo)
	idmModule.GroupProvisioningNotifier = provisioningModule.GroupNotifier(assignmentRepo)

	return &Dependencies{
		Idempotency:      idempotencyLedger,
		SeedRequestLock:  seeding.PostgresRequestLock(pool),
		Tenancy:          tenancyModule,
		IdManagement:     idmModule,
		Authentication:   authnModule,
		OAuth2:           oauth2Module,
		SigningKeys:      signingKeysModule,
		DataKeys:         dataKeysModule,
		Audit:            audit.NewPostgresModule(resilientDB).WithCapture(captureAuditRecordInTx),
		WsFederation:     wsfederation.NewPostgresModule(resilientDB),
		Saml:             saml.NewPostgresModule(resilientDB),
		Sourcing:         sourcing.NewPostgresModule(resilientDB),
		ApiTokens:        apitoken.NewPostgresModule(resilientDB),
		Jobs:             jobs.NewPostgresModule(resilientDB),
		Application:      applicationModule,
		SignInPolicy:     signinpolicy.NewPostgresModule(resilientDB),
		Provisioning:     provisioningModule,
		WorkloadIdentity: workloadidentity.NewPostgresModule(resilientDB),
		SharedSignals:    sharedsignals.NewPostgresModule(resilientDB).WithDeliveryEndpointCheck(),
		AccessControl:    accesscontrol.NewPostgresModule(resilientDB),
		RateLimit: rlports.Module{
			NewRateLimiter: func(configs rlports.RateLimitConfigs) rlports.RateLimiter {
				return &ratelimitpostgres.RateLimiter{Pool: resilientDB, Configs: configs}
			},
		},
		Close: func() {
			pool.Close()
		},
		DbPing: func(c context.Context) error {
			return pool.Ping(c)
		},
	}, nil
}
