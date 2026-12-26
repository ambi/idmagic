package bootstrap

import (
	"context"

	"github.com/ambi/idmagic/idmagic/shared/idempotency"

	"github.com/ambi/idmagic/idmagic/signinpolicy"

	"github.com/ambi/idmagic/idmagic/apitoken"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/audit"

	"github.com/ambi/idmagic/idmagic/accesscontrol"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/idgovernance"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/provisioning"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/ambi/idmagic/idmagic/saml"
	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"

	"github.com/ambi/idmagic/idmagic/shared/events/sinks_console"
	ratelimitmemory "github.com/ambi/idmagic/idmagic/shared/ratelimit/db_memory"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"

	"github.com/ambi/idmagic/idmagic/sharedsignals"

	"github.com/ambi/idmagic/idmagic/signingkeys"

	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/ambi/idmagic/idmagic/tenancy"
	"github.com/ambi/idmagic/idmagic/workloadidentity"

	"github.com/ambi/idmagic/idmagic/wsfederation"
)

func assembleMemory(cfg SharedConfig) (*Dependencies, error) {
	keyStore, err := signingkeys.NewInMemoryKeyStore()
	if err != nil {
		return nil, err
	}
	masterKeyProvider, err := selectMasterKeyProvider(cfg)
	if err != nil {
		return nil, err
	}
	dataKeysCrypto := envelope_crypto.NewTinkEnvelopeCrypto(masterKeyProvider)
	dataKeysModule := datakeys.NewMemoryModule(dataKeysCrypto)
	idempotencyLedger := idempotency.New(idempotency.NewMemoryStore(), dataKeysModule.FieldCipher())
	dataKeysModule.Migrators.Register("http_idempotency_response", idempotencyLedger)
	// 開発用のメモリ構成では MFA 要素を暗号化しないため、その移行処理は登録しない。
	// 冪等応答はこの構成でも暗号化し、上で登録した処理が鍵を移行する。
	tenancyModule := tenancy.NewMemoryModule()
	sharedSignalsModule := sharedsignals.NewMemoryModule().WithDeliveryEndpointCheck()
	auditModule := audit.NewMemoryModule(0).WithCapture(nil, captureAuditRecordInMemory(sharedSignalsModule))
	idmModule := idmanagement.NewMemoryModule()
	authnModule := authentication.NewMemoryModule(idmModule.UserRepo)
	idmModule = idmModule.WithMemoryImports(authnModule.PasswordHistoryRepo, tenancyModule.QuotaRepo, auditModule.AuditEventRepo)
	userRepo := idmModule.UserRepo
	jobsModule := jobs.NewMemoryModule()
	// 投入は実行の記録の排他の中で行うので、取り消しと投入はどちらか先に確定した側に従う。
	governanceModule := idgovernance.NewMemoryModule(userRepo).WithMemoryJobs(func(emit func(spec.DomainEvent)) jobsports.Enqueuer {
		return jobs.NewEnqueuer(jobsModule.Repo, tenancyModule.QuotaRepo, emit)
	})
	wsFedModule := wsfederation.NewMemoryModule()
	signInPolicyModule := signinpolicy.NewMemoryModule()
	applicationModule := application.NewMemoryModule().WithMemoryMicrosoft365(wsFedModule.CreateMemoryEntra, tenancyModule.QuotaRepo)
	assignmentRepo := applicationModule.AssignmentRepo
	provisioningModule := provisioning.NewMemoryModule()
	applicationModule.ProvisioningNotifier = provisioningModule.AssignmentNotifier(assignmentRepo)
	idmModule.UserMutationCommitter = governanceModule.UserMutationCommitter
	idmModule.ProvisioningNotifier = provisioningModule.UserNotifier(assignmentRepo)
	idmModule.GroupProvisioningNotifier = provisioningModule.GroupNotifier(assignmentRepo)
	// CIMD の解決のイベントの発行先は NewEmitFunc の後で cmd/idmagic/server.go が結ぶ。
	oauth2Module := oauth2.NewMemoryModule().WithClientMetadataDocuments(nil).
		WithMemoryClientDeletion(idmModule.DeleteClientBindings, tenancyModule.QuotaRepo)
	oauth2Module.EventSink = sinks_console.NewConsoleSink()
	return &Dependencies{
		Idempotency: idempotencyLedger,
		SeedRequestLock: func(ctx context.Context, _ seedingdomain.Request, apply func(context.Context) error) error {
			return apply(ctx)
		},
		Tenancy:          tenancyModule,
		IdManagement:     idmModule,
		IdGovernance:     governanceModule,
		Authentication:   authnModule,
		OAuth2:           oauth2Module,
		SigningKeys:      signingkeys.Module{KeyStore: selectKeyStore(cfg, keyStore)},
		DataKeys:         dataKeysModule,
		Audit:            auditModule,
		WsFederation:     wsFedModule,
		Saml:             saml.NewMemoryModule(),
		Sourcing:         sourcing.NewMemoryModule(),
		ApiTokens:        apitoken.NewMemoryModule(),
		Jobs:             jobsModule,
		Application:      applicationModule,
		SignInPolicy:     signInPolicyModule,
		Provisioning:     provisioningModule,
		WorkloadIdentity: workloadidentity.NewMemoryModule(),
		SharedSignals:    sharedSignalsModule,
		AccessControl:    accesscontrol.NewMemoryModule(),
		RateLimit: rlports.Module{
			NewRateLimiter: func(configs rlports.RateLimitConfigs) rlports.RateLimiter {
				return ratelimitmemory.NewRateLimiter(configs)
			},
		},
		Close:  func() {},
		DbPing: func(c context.Context) error { return nil },
	}, nil
}
