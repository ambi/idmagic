// Package oauth2 は oauth2 モジュールの DI 組立を自前で持つ。
// 中央 server/routes.go の Deps と bootstrap/deps.go の Dependencies から oauth2 由来
// field を Module へ集約していく。client/consent/認可詳細タイプ分から着手し、
// token/grant が Module へフィールドを追加していく。監査 (audit) の repository は
// 独立した audit context の Module へ移設した。
// 全フィールドが揃うまでは oauth2/handlers_http.RegisterRoutes は中央 routes.go から
// 直接呼ばれ続け、Module 自身の Register は持たない。
package oauth2

import (
	"context"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"

	jobsports "github.com/ambi/idmagic/backend/jobs/ports"

	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"
	consentports "github.com/ambi/idmagic/backend/oauth2/consent/ports"
	cimdhttp "github.com/ambi/idmagic/backend/oauth2/internal/client/cimd_http"
	clientusecases "github.com/ambi/idmagic/backend/oauth2/internal/client/usecases"
	consentusecases "github.com/ambi/idmagic/backend/oauth2/internal/consent/usecases"
	oauth2http "github.com/ambi/idmagic/backend/oauth2/internal/handlers_http"
	logoutdomain "github.com/ambi/idmagic/backend/oauth2/internal/logout/domain"
	logoutusecases "github.com/ambi/idmagic/backend/oauth2/internal/logout/usecases"
	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"
	logoutports "github.com/ambi/idmagic/backend/oauth2/logout/ports"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

type JobHandlerDeps struct {
	Notifications     logoutports.LogoutNotificationStore
	TokenSigner       logoutports.LogoutTokenSigner
	BackChannelClient logoutports.BackChannelLogoutClient
	Now               func() time.Time
}

func RegisterJobHandlers(registry jobsports.HandlerRegistrar, deps JobHandlerDeps) {
	registry.Register(logoutdomain.KindBackChannelLogoutDelivery, logoutusecases.BackChannelLogoutHandler(logoutusecases.BackChannelLogoutHandlerDeps{
		Notifications: deps.Notifications, Signer: deps.TokenSigner, Client: deps.BackChannelClient, Now: deps.Now,
	}))
}

// Module は oauth2 context が所有する repository の束。bootstrap は永続化 backend
// (memory / postgres) に応じてこれらを組み立て、Module へ渡すだけでよい。
type Module struct {
	hostedMcp       *oauth2http.HostedMcpRuntime
	metadataClients *cimdhttp.ClientRepositoryWithCIMD
	// mcpDiscovery は公開された MCP サーバーへの取得の通信である (REQ-OAUTH2-095)。nil なら本番の
	// safehttp のクライアントを使う。
	mcpDiscovery oauthports.McpServerFetcher
	// clientDeletion は単独のクライアントの削除の参加者である。組み立て地点が WithPostgresClientDeletion か
	// WithMemoryClientDeletion で設定し、設定がなければ管理 API の削除は失敗する。
	clientDeletion clientDeletionWiring

	ClientRepo             oauthports.OAuth2ClientRepository
	ConsentRepo            oauthports.ConsentRepository
	AuthzDetailTypeRepo    oauthports.AuthorizationDetailTypeRepository
	McpResourceServerRepo  oauthports.McpResourceServerRepository
	McpGatewayRepo         oauthports.McpGatewayRepository
	McpRelayRepo           oauthports.McpRelayRepository
	AgentGuardrailPolicies oauthports.AgentGuardrailPolicyRepository
	CrossAppAccessPolicies oauthports.CrossAppAccessPolicyRepository
	IDJAGReplayStore       oauthports.ClientAssertionReplayStore
	// IDTokenAssertionVerifier と IDJAGSigner は組み立て地点が設定する。
	IDTokenAssertionVerifier oauthports.IDTokenAssertionVerifier
	IDJAGSigner              oauthports.IDJAGSigner
	// IDJAGFetchJWKS は発行者の jwks_uri を読む。nil なら組み立て地点の JWKResolver を使う。
	IDJAGFetchJWKS             func(ctx context.Context, jwksURI string) ([]map[string]any, error)
	RequestStore               oauthports.AuthorizationRequestStore
	CodeStore                  oauthports.AuthorizationCodeStore
	PARStore                   oauthports.PARStore
	RefreshStore               oauthports.RefreshTokenStore
	DeviceCodeStore            oauthports.DeviceCodeStore
	ApprovalRequestStore       oauthports.ApprovalRequestStore
	DpopReplayStore            oauthports.DpopReplayStore
	TokenExchangeGrantStore    oauthports.TokenExchangeGrantStore
	ClientAssertionReplayStore oauthports.ClientAssertionReplayStore
	ClientSessionStore         logoutports.ClientSessionStore
	LogoutNotificationStore    logoutports.LogoutNotificationStore
	AccessTokenDenylist        oauthports.AccessTokenDenylist
	TokenIssuer                oauthports.TokenIssuer
	TokenIntrospector          oauthports.TokenIntrospector
	IDTokenHintVerifier        oauthports.IDTokenHintVerifier
	Authorizer                 accessports.Authorizer
	EventSink                  oauthports.EventSink
	// WorkloadVerifier verifies external workload attestation tokens for the
	// token-exchange grant.
	// nil rejects subject_token_type=JWT URN as unsupported (fail-closed).
	WorkloadVerifier oauthports.WorkloadTokenVerifier
}

// AccountConsents は、利用者本人の同意の一覧と撤回の操作を返す。
func (m Module) AccountConsents(emit func(spec.DomainEvent), quota tenantports.QuotaRepository) consentports.AccountConsents {
	return consentusecases.AccountConsents{ConsentRepo: m.ConsentRepo, Emit: emit, QuotaRepo: quota}
}

// SessionTokenRevoker は、ログインセッション単位でトークンを失効させる操作を返す。
func (m Module) SessionTokenRevoker() tokenusecases.SessionTokenRevoker {
	return tokenusecases.SessionTokenRevoker{RefreshStore: m.RefreshStore}
}

// ClientAdministration は、ほかのモジュールの管理画面が使うクライアントの管理操作を返す。
func (m Module) ClientAdministration(emit func(spec.DomainEvent), quota tenantports.QuotaRepository) clientports.ClientAdministration {
	return clientusecases.ClientAdministration{Deps: clientusecases.AdminOAuth2ClientDeps{
		ClientRepo: m.ClientRepo, Emit: emit, QuotaRepo: quota, DeleteClientState: m.deleteApplicationClientState,
		McpResourceServers: m.McpResourceServerRepo,
	}}
}
