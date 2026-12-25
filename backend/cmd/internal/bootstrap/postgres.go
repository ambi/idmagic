package bootstrap

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/backend/shared/idempotency"
	idempotencypg "github.com/ambi/idmagic/backend/shared/idempotency/db_postgres"

	"github.com/ambi/idmagic/backend/signinpolicy"

	"github.com/ambi/idmagic/backend/apitoken"

	"github.com/ambi/idmagic/backend/application"
	"github.com/ambi/idmagic/backend/audit"

	"github.com/ambi/idmagic/backend/accesscontrol"
	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/datakeys"
	"github.com/ambi/idmagic/backend/idgovernance"
	"github.com/ambi/idmagic/backend/idmanagement"
	"github.com/ambi/idmagic/backend/jobs"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/oauth2"
	"github.com/ambi/idmagic/backend/provisioning"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth"

	"github.com/ambi/idmagic/backend/saml"
	"github.com/ambi/idmagic/backend/seeding"

	"github.com/ambi/idmagic/backend/shared/events/sinks_console"
	ratelimitpostgres "github.com/ambi/idmagic/backend/shared/ratelimit/db_postgres"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/resilience"
	"github.com/ambi/idmagic/backend/shared/security/envelope_crypto"

	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/ambi/idmagic/backend/sharedsignals"
	"github.com/ambi/idmagic/backend/signingkeys"

	"github.com/ambi/idmagic/backend/sourcing"

	"github.com/ambi/idmagic/backend/tenancy"
	"github.com/ambi/idmagic/backend/workloadidentity"

	"github.com/ambi/idmagic/backend/wsfederation"
)

// assemblePostgres は PostgreSQL 単一依存の構成を組み立てる。durable state と
// 揮発性の認証 / OAuth2 一時状態の双方を PostgreSQL に載せる。cfg は呼び出し側が
// LoadSharedConfig + ConfigLoader.Err() で既に検証済み (DATABASE_URL 必須等) である
// ことを前提とする。
func assemblePostgres(ctx context.Context, cfg SharedConfig) (*Dependencies, error) {
	// 1. サーキットブレイカーの構築
	dbBreaker := resilience.NewCircuitBreaker(cfg.DBBreaker) //nolint:contextcheck // Global breaker doesn't rely on request context

	// 2. 接続オープン
	pool, err := postgres.Open(ctx, cfg.DatabaseURL.Value(), cfg.DB)
	if err != nil {
		return nil, err
	}
	resilientDB := postgres.NewResilientDB(pool, dbBreaker, cfg.DB.QueryTimeout)
	tenancyModule := tenancy.NewPostgresModule(resilientDB)
	idmModule := idmanagement.NewPostgresModule(resilientDB).WithPostgresImports(resilientDB, idmanagement.PostgresImportDeps{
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
	if err := tenancyModule.EnsureDefault(ctx, signingKeysModule, time.Now().UTC()); err != nil {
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
	authnModule := authentication.NewPostgresModule(resilientDB, dataKeysModule.FieldCipher(), idmanagement.UserWriterInTx)
	// dataKeysModule.Migrators feeds the data_key_reencryption job:
	// every owning module registers its FieldMigrator here so Rotate can
	// enqueue per-migrator backfill jobs and Destroy's gate can verify no
	// migrator still has pending rows before crypto-shredding a version.
	authnModule.RegisterFieldMigrators(func(name string, migrator authentication.FieldMigrator) {
		dataKeysModule.Migrators.Register(name, migrator)
	})

	userRepo := idmModule.UserRepo
	// 実行の行のロック、Job の投入、使用量の加算、関連付けを一つの Tx で確定する。
	governanceModule := idgovernance.NewPostgresModule(resilientDB, userRepo, idmanagement.UserWriterInTx).
		WithPostgresJobs(func(tx pgx.Tx, emit func(spec.DomainEvent)) jobsports.Enqueuer {
			return jobs.NewEnqueuerInTx(tx, tenancy.QuotaRepositoryInTx(tx), emit)
		})
	applicationModule := application.NewPostgresModule(resilientDB, application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
		CreateEntra:          wsfederation.CreateEntraInTx,
		DeleteOIDC:           deleteApplicationClientInTx, QuotaInTx: tenancy.QuotaRepositoryInTx,
	})
	assignmentRepo := applicationModule.AssignmentRepo
	provisioningModule := provisioning.NewPostgresModule(resilientDB)
	upstreamOAuthModule := upstreamoauth.NewPostgresModule(resilientDB, dataKeysModule.FieldCipher())
	upstreamOAuthModule.RegisterFieldMigrators(func(name string, migrator upstreamoauth.FieldMigrator) {
		dataKeysModule.Migrators.Register(name, migrator)
	})
	// CIMD の解決のイベントの発行先は NewEmitFunc の後で cmd/idmagic/server.go が結ぶ。
	oauth2Module := oauth2.NewPostgresModule(resilientDB).WithClientMetadataDocuments(nil).
		WithPostgresClientDeletion(resilientDB, oauth2.PostgresClientDeletionParticipants{
			DeleteBindingsInTx: idmanagement.DeleteClientBindingsInTx, QuotaInTx: tenancy.QuotaRepositoryInTx,
		})
	oauth2Module.EventSink = sinks_console.NewConsoleSink()
	applicationModule.ProvisioningNotifier = provisioningModule.AssignmentNotifier(assignmentRepo)
	idmModule.UserMutationCommitter = governanceModule.UserMutationCommitter
	idmModule.ProvisioningNotifier = provisioningModule.UserNotifier(assignmentRepo)
	idmModule.GroupProvisioningNotifier = provisioningModule.GroupNotifier(assignmentRepo)

	return &Dependencies{
		Idempotency:      idempotencyLedger,
		SeedRequestLock:  seeding.PostgresRequestLock(pool),
		Tenancy:          tenancyModule,
		IdManagement:     idmModule,
		IdGovernance:     governanceModule,
		Authentication:   authnModule,
		OAuth2:           oauth2Module,
		SigningKeys:      signingKeysModule,
		DataKeys:         dataKeysModule,
		Audit:            audit.NewPostgresModule(resilientDB).WithCapture(captureAuditRecordInTx, nil),
		WsFederation:     wsfederation.NewPostgresModule(resilientDB),
		Saml:             saml.NewPostgresModule(resilientDB),
		Sourcing:         sourcing.NewPostgresModule(resilientDB),
		ApiTokens:        apitoken.NewPostgresModule(resilientDB),
		Jobs:             jobs.NewPostgresModule(resilientDB),
		Application:      applicationModule,
		SignInPolicy:     signinpolicy.NewPostgresModule(resilientDB),
		Provisioning:     provisioningModule,
		UpstreamOAuth:    upstreamOAuthModule,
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
