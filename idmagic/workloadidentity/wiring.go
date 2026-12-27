package workloadidentity

import (
	"context"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/db_memory"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/github_repository"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/handlers_http"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/issuer_metadata"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/verification_jose"

	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/labstack/echo/v5"
)

func NewMemoryModule() Module {
	return Module{
		TrustBundleRepo: db_memory.NewWorkloadTrustBundleRepository(), BindingRepo: db_memory.NewAgentWorkloadBindingRepository(),
		WAGRepo:       db_memory.NewWAGRepository(),
		WAGRemoteKeys: newWAGRemoteKeys(),
		jwksFallback:  newJWKSFallbackMetrics(),
	}
}

func NewPostgresModule(pool postgres.DB) Module {
	return Module{
		TrustBundleRepo: &db_postgres.WorkloadTrustBundleRepository{Pool: pool}, BindingRepo: &db_postgres.AgentWorkloadBindingRepository{Pool: pool},
		WAGRepo:       &db_postgres.WAGRepository{Pool: pool},
		WAGRemoteKeys: newWAGRemoteKeys(),
		jwksFallback:  newJWKSFallbackMetrics(),
	}
}

type RouteDeps struct {
	support.Deps
	*support.Authenticator
	AgentRepo agentports.AgentRepository
	FetchJWKS func(context.Context, *workloaddomain.WorkloadTrustBundle) ([]map[string]any, error)
}

func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	handlers_http.RegisterRoutes(g, handlers_http.Deps{
		Deps: d.Deps, Authenticator: d.Authenticator, AgentRepo: d.AgentRepo,
		TrustBundleRepo: m.TrustBundleRepo, BindingRepo: m.BindingRepo, FetchJWKS: d.FetchJWKS,
		WAG: m.WAGService(),
	}, handlers_http.Lookups{
		Issuer:           issuer_metadata.NewClient().Discover,
		GitHubRepository: github_repository.NewClient().Find,
	})
}

func (m Module) WAGService() workloadusecases.WAG {
	return workloadusecases.WAG{
		Store: m.WAGRepo, ValidateKeys: verification_jose.ValidateWAGJWKS, ValidateKeyURI: tokens_jose.ValidateWAGKeyURI,
		DiscoverJWKS: m.WAGRemoteKeys.Discover, ResolveJWKS: m.WAGRemoteKeys.Resolve, ReadAssertion: verification_jose.ReadWAGAssertion,
	}
}

func newWAGRemoteKeys() WAGRemoteKeys {
	return WAGRemoteKeys{Discover: issuer_metadata.NewWAGClient().Discover, Resolve: tokens_jose.NewWAGKeyResolver().WithTransport(tracing.Dependency("workload_grant_jwks")).Resolve}
}

// TokenVerifier は管理 API と同じ JWKS 供給元を使う、OAuth2 向けの検証器を組み立てる。
func (m Module) TokenVerifier(agents agentports.AgentRepository, fetch func(context.Context, *workloaddomain.WorkloadTrustBundle) ([]map[string]any, error), emit func(spec.DomainEvent)) workloadusecases.WorkloadTokenVerifierAdapter {
	return workloadusecases.WorkloadTokenVerifierAdapter{Deps: workloadusecases.VerifyWorkloadAttestationDeps{
		TrustBundleRepo: m.TrustBundleRepo, BindingRepo: m.BindingRepo, AgentRepo: agents,
		SVIDVerifier: verification_jose.NewVerifier(m.jwksFallback.observe), FetchJWKS: fetch, Emit: emit,
	}}
}

// SubjectMatcher は、外部の issuer と subject に一致する有効な関連付けの Agent を返す照会である。
// 保存先のない組み立てでは nil を返す。
func (m Module) SubjectMatcher() agentports.WorkloadSubjectMatcher {
	if m.TrustBundleRepo == nil || m.BindingRepo == nil {
		return nil
	}
	return m
}

// AgentsForSubject は、issuer の Enabled の信頼設定にある Enabled の関連付けのうち、subject に
// 一致するものの Agent をすべて返す。トークン交換と異なり、複数の一致も一つの結果である。
func (m Module) AgentsForSubject(ctx context.Context, tenantID, issuer, subject string) ([]string, error) {
	bundle, err := m.TrustBundleRepo.FindByIssuer(ctx, tenantID, issuer)
	if err != nil || bundle == nil || bundle.Status != workloaddomain.WorkloadTrustBundleStatusEnabled {
		return nil, err
	}
	bindings, err := m.BindingRepo.ListByTrustBundle(ctx, tenantID, bundle.ID)
	if err != nil {
		return nil, err
	}
	return workloaddomain.MatchingAgentIDs(bindings, subject), nil
}
