package oauth2

import (
	"context"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	signinports "github.com/ambi/idmagic/backend/authentication/signin/ports"
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	cimdhttp "github.com/ambi/idmagic/backend/oauth2/internal/client/cimd_http"
	clientpostgres "github.com/ambi/idmagic/backend/oauth2/internal/client/db_postgres"
	consentpostgres "github.com/ambi/idmagic/backend/oauth2/internal/consent/db_postgres"
	"github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	"github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/backend/oauth2/internal/discovery_http"
	oauth2http "github.com/ambi/idmagic/backend/oauth2/internal/handlers_http"
	logoutmemory "github.com/ambi/idmagic/backend/oauth2/internal/logout/db_memory"
	logoutpostgres "github.com/ambi/idmagic/backend/oauth2/internal/logout/db_postgres"
	logoutpush "github.com/ambi/idmagic/backend/oauth2/internal/logout/push_http"
	tokenpostgres "github.com/ambi/idmagic/backend/oauth2/internal/token/db_postgres"
	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"
	tokensjose "github.com/ambi/idmagic/backend/oauth2/internal/tokens_jose"
	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	logoutports "github.com/ambi/idmagic/backend/oauth2/logout/ports"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/backend/shared/notification/ports"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"
	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	ssports "github.com/ambi/idmagic/backend/sharedsignals/ports"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	policyports "github.com/ambi/idmagic/backend/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// JWTSigner は起動時に組み立てる OAuth2 の署名器である。
type JWTSigner = tokensjose.JWTSigner

// NewJWTSigner は OAuth2 のトークンの組み立てと署名を行うアダプターを返す。
func NewJWTSigner(issuer string, ks signingports.KeyStore) *JWTSigner {
	return tokensjose.NewJWTSigner(issuer, ks)
}

// NewMemoryModule は OAuth2 が所有する保存先をメモリで作る。トークンの発行器、検証器、
// イベントの出力先は組み立て地点が設定する。
func NewMemoryModule() Module {
	servers, gateways := db_memory.NewMcpResourceServerRepository(), db_memory.NewMcpGatewayRepository()
	return Module{
		ClientRepo:                 db_memory.NewClientRepository(),
		ConsentRepo:                db_memory.NewConsentRepository(),
		AuthzDetailTypeRepo:        oauthusecases.BuiltinAuthorizationDetailTypes{},
		McpResourceServerRepo:      servers,
		McpGatewayRepo:             gateways,
		McpRelayRepo:               db_memory.NewMcpRelayRepository(servers, gateways),
		AgentGuardrailPolicies:     db_memory.NewAgentGuardrailPolicyRepository(),
		CrossAppAccessPolicies:     db_memory.NewCrossAppAccessPolicyRepository(),
		IDJAGReplayStore:           db_memory.NewClientAssertionReplayStore(),
		RequestStore:               db_memory.NewAuthorizationRequestStore(),
		CodeStore:                  db_memory.NewAuthorizationCodeStore(),
		PARStore:                   db_memory.NewPARStore(),
		RefreshStore:               db_memory.NewRefreshTokenStore(),
		DeviceCodeStore:            db_memory.NewDeviceCodeStore(),
		ApprovalRequestStore:       db_memory.NewApprovalRequestStore(),
		DpopReplayStore:            db_memory.NewDpopReplayStore(),
		TokenExchangeGrantStore:    db_memory.NewTokenExchangeGrantStore(),
		ClientAssertionReplayStore: db_memory.NewClientAssertionReplayStore(),
		ClientSessionStore:         logoutmemory.NewClientSessionStore(),
		LogoutNotificationStore:    logoutmemory.NewLogoutNotificationStore(),
		AccessTokenDenylist:        db_memory.NewAccessTokenDenylist(),
	}
}

// NewPostgresModule は OAuth2 が所有する保存先を PostgreSQL で作る。トークンの発行器、検証器、
// イベントの出力先は組み立て地点が設定する。
func NewPostgresModule(pool postgres.DB) Module {
	return Module{
		ClientRepo:                 &clientpostgres.OAuth2ClientRepository{Pool: pool},
		ConsentRepo:                &consentpostgres.ConsentRepository{Pool: pool},
		AuthzDetailTypeRepo:        oauthusecases.BuiltinAuthorizationDetailTypes{},
		McpResourceServerRepo:      &db_postgres.McpResourceServerRepository{Pool: pool},
		McpGatewayRepo:             &db_postgres.McpGatewayRepository{Pool: pool},
		McpRelayRepo:               &db_postgres.McpRelayRepository{Pool: pool},
		AgentGuardrailPolicies:     &db_postgres.AgentGuardrailPolicyRepository{Pool: pool},
		CrossAppAccessPolicies:     &db_postgres.CrossAppAccessPolicyRepository{Pool: pool},
		IDJAGReplayStore:           &db_postgres.ReplayStore{Pool: pool, Kind: "id_jag"},
		RequestStore:               &db_postgres.AuthorizationRequestStore{Pool: pool},
		CodeStore:                  &db_postgres.AuthorizationCodeStore{Pool: pool},
		PARStore:                   &db_postgres.PARStore{Pool: pool},
		RefreshStore:               &tokenpostgres.RefreshTokenStore{Pool: pool},
		DeviceCodeStore:            &db_postgres.DeviceCodeStore{Pool: pool},
		ApprovalRequestStore:       &db_postgres.ApprovalRequestStore{Pool: pool},
		DpopReplayStore:            &db_postgres.ReplayStore{Pool: pool, Kind: "dpop"},
		TokenExchangeGrantStore:    &db_postgres.TokenExchangeGrantStore{Pool: pool},
		ClientAssertionReplayStore: &db_postgres.ReplayStore{Pool: pool, Kind: "client_assertion"},
		ClientSessionStore:         &logoutpostgres.ClientSessionStore{Pool: pool},
		LogoutNotificationStore:    &logoutpostgres.NotificationStore{Pool: pool},
		AccessTokenDenylist:        &db_postgres.AccessTokenDenylist{Pool: pool},
	}
}

// WithClientMetadataDocuments は、プロトコルの要求を処理するときに管理者が許可した文書を解決する。
// client が nil なら、公開アドレスだけへ接続する既定の HTTP クライアントで取得する。
func (m Module) WithClientMetadataDocuments(client *http.Client) Module {
	fetcher := cimdhttp.NewFetcher()
	if client != nil {
		fetcher = cimdhttp.NewFetcherWithClient(client)
	}
	m.metadataClients = &cimdhttp.ClientRepositoryWithCIMD{OAuth2ClientRepository: m.ClientRepo, Fetcher: fetcher}
	return m
}

// BindClientMetadataEmit は、Client ID Metadata Document の解決と拒否のイベントの発行先を設定する。
// 発行先は保存先より後に組み立てられるので、組み立て地点が後から結ぶ。
// WithClientMetadataDocuments で包んでいなければ何もしない。
func (m Module) BindClientMetadataEmit(emit func(spec.DomainEvent)) {
	if m.metadataClients != nil {
		m.metadataClients.Emit = emit
	}
}

// NewBackChannelLogoutClient は、RP の back-channel logout の宛先へログアウトトークンを送る
// クライアントを返す。httpClient が nil なら既定の HTTP クライアントを使う。
func NewBackChannelLogoutClient(httpClient *http.Client) logoutports.BackChannelLogoutClient {
	return logoutpush.NewBackChannelLogoutClient(httpClient)
}

// BuiltinResource は、組み立て地点が管理発行トークンの所有者から作って RouteDeps へ渡す、
// realm の API の公開スコープと失効用の組み込みクライアントである。
type BuiltinResource = tokenusecases.BuiltinResource

// RouteDeps は OAuth2 の経路が共通基盤とほかのモジュールから受け取る依存である。
type RouteDeps struct {
	McpForwarder oauthports.McpForwarder
	// McpConnectors は中継の登録と同時にコネクタを作る。UpstreamOAuth が実装する (REQ-OAUTH2-140)。
	McpConnectors oauthports.McpConnectorRegistrar
	support.Deps
	*support.Authenticator
	// RelationChecker は承認と集約の上流の現在の割当を確かめる。AccessControl が実装する。
	RelationChecker accessports.RelationChecker
	ApplicationGate oauth2http.ApplicationGate
	// ApplicationUse は、発行済みのトークンの使用時に Application の状態と割り当てを確かめる
	// (REQ-OAUTH2-116)。nil なら確かめない。
	ApplicationUse            ApplicationUse
	ClientDisplayNameResolver oauth2http.ClientDisplayNameResolver
	KeyStore                  signingports.KeyStore
	TenantRepo                tenantports.TenantRepository
	UserRepo                  userports.UserRepository
	GroupRepo                 groupports.GroupRepository
	JWKResolver               *tokens_jose.JWKResolver
	JobEnqueuer               jobsports.Enqueuer
	Notifier                  notificationports.Notifier
	AgentRepo                 agentports.AgentRepository
	RevocationEpochRepo       ssports.AgentRevocationEpochRepository
	UserRevocationEpochRepo   ssports.UserRevocationEpochRepository
	// WorkloadVerifier は token exchange の外部ワークロードのトークンを検証する。nil は拒否する。
	WorkloadVerifier oauthports.WorkloadTokenVerifier
	WAGTrust         oauthports.WAGTrust
	// IDJAGTrust は ID-JAG の発行者と主体を Authentication の接続から解決する。
	IDJAGTrust          oauthports.IDJAGIssuerTrust
	ManagedTokenRevoker tokenusecases.ManagedTokenRevoker
	BuiltinResource     BuiltinResource
	AttrSchemaRepo      userports.TenantUserAttributeSchemaRepository
	QuotaRepo           tenantports.QuotaRepository

	AuthnResolver authdomain.AuthenticationContextResolver
	LoginSessions oauth2http.LoginSessions
	SignIn        oauth2http.SignInSteps

	ApplicationSignInPolicyRepo policyports.SignInPolicyRepository
	DefaultSignInPolicyRepo     policyports.DefaultSignInPolicyRepository
	// AgentSignInPolicyRepo は、Agent を使うユーザーのサインインに適用する規則を持つ (REQ-OAUTH2-142)。
	AgentSignInPolicyRepo policyports.AgentSignInPolicyRepository
}

// RegisterRoutes は OAuth 2.0 と OIDC のプロトコル、認可トランザクションの画面、
// クライアントと同意の管理 API の経路を登録する。
func (m Module) RegisterRoutes(g *echo.Group, d RouteDeps) {
	m = m.WithManagedMcpRuntime()
	oauth2http.RegisterRoutes(g, m.httpDeps(d))
}

// WithManagedMcpRuntime は二つのテナントの入口へ登録する前に、プロセス共通の予算を作る。
func (m Module) WithManagedMcpRuntime() Module {
	if m.hostedMcp == nil {
		m.hostedMcp = oauth2http.NewHostedMcpRuntime(nil)
	}
	return m
}

// WithManagedMcpHTTPClient は上流だけの通信を差し替える。テストも同じ実行予算を使う。
func (m Module) WithManagedMcpHTTPClient(client *http.Client) Module {
	m.hostedMcp = oauth2http.NewHostedMcpRuntime(client)
	return m
}

// WithMcpToolDiscoveryHTTPClient は公開された MCP サーバーへの取得の通信だけを差し替える。
// リダイレクトを追わないことと期限は本番と同じ部品が付ける。
func (m Module) WithMcpToolDiscoveryHTTPClient(client *http.Client) Module {
	m.mcpDiscovery = discovery_http.NewFetcher(client)
	return m
}

func (m Module) mcpToolDiscoveryFetcher() oauthports.McpServerFetcher {
	if m.mcpDiscovery == nil {
		return discovery_http.NewFetcher(nil)
	}
	return m.mcpDiscovery
}

// RegisterMcpPathMetadata は経路形式の resource の RFC 9728 メタデータを公開する。
func (m Module) RegisterMcpPathMetadata(g *echo.Group, deps support.Deps) {
	oauth2http.RegisterHostedMcpPathMetadata(g, oauth2http.Deps{Deps: deps, McpResourceServerRepo: m.McpResourceServerRepo, McpGatewayRepo: m.McpGatewayRepo})
}

// RegisteredClientScopes は、登録済みのクライアントにいま許可しているスコープを返す。クライアントがなければ
// nil を返す。Client ID Metadata Document のクライアントは管理者が許可していないので引かない。
func (m Module) RegisteredClientScopes(ctx context.Context, tenantID, clientID string) ([]string, error) {
	client, err := m.ClientRepo.FindByID(ctx, tenantID, clientID)
	if err != nil || client == nil {
		return nil, err
	}
	return strings.Fields(client.Scope), nil
}

// SignInContinuation は、Authentication の対話のログインが認証を終えたあとに、認可要求を
// 続ける操作を返す。経路と同じ依存で組み立てる。
func (m Module) SignInContinuation(d RouteDeps) signinports.PendingAuthorizations {
	return oauth2http.NewSignInContinuation(m.httpDeps(d))
}

// ApplicationUse は、発行済みのトークンの利用者がクライアントの Application を使い続けてよいかを
// 答える (REQ-APPLICATION-022)。Application の AccessGate が実装し、組み立て地点が結ぶ。
type ApplicationUse = tokenusecases.ApplicationUse

// ResourceAccessTokens は、管理 API と account API の Bearer 認証へ、/introspect と同じ
// 失効の判定と DPoP の検証を渡す検証器を返す。
func (m Module) ResourceAccessTokens(
	agents agentports.AgentRepository, epochs ssports.AgentRevocationEpochRepository,
	users userports.UserRepository, userEpochs ssports.UserRevocationEpochRepository,
	apps ApplicationUse,
) support.AccessTokenVerifier {
	return oauth2http.ResourceAccessTokens{
		Introspector:    m.TokenIntrospector,
		Revocation:      m.revocationDeps(agents, epochs, users, userEpochs, apps),
		DpopReplayStore: m.DpopReplayStore,
	}
}

func (m Module) revocationDeps(
	agents agentports.AgentRepository, epochs ssports.AgentRevocationEpochRepository,
	users userports.UserRepository, userEpochs ssports.UserRevocationEpochRepository,
	apps ApplicationUse,
) tokenusecases.IntrospectDeps {
	return tokenusecases.IntrospectDeps{
		AccessTokenDenylist: m.AccessTokenDenylist,
		AgentRepo:           agents,
		RevocationEpochRepo: epochs,
		Consents:            m.ConsentRepo,
		Clients:             m.ClientRepo,
		Users:               users,
		UserEpochs:          userEpochs,
		Applications:        apps,
		// 管理 API と account API は MCP サーバー宛てのトークンを宛先で拒否するので、MCP サーバーの割当は確かめない。
		Delegation: oauthusecases.AgentDelegation{Agents: agents, Users: users, Applications: apps},
	}
}

func (m Module) httpDeps(d RouteDeps) oauth2http.Deps {
	clients := m.ClientRepo
	if m.metadataClients != nil {
		// 発行先は後から結ばれるので、写しは要求のときに元の値を読む。
		bound := *m.metadataClients
		bound.Emit = func(event spec.DomainEvent) {
			if m.metadataClients.Emit != nil {
				m.metadataClients.Emit(event)
			}
		}
		bound.AgentBound = func(ctx context.Context, tenantID, clientID string) (bool, error) {
			agent, err := oauthusecases.AgentDelegation{Agents: d.AgentRepo}.Agent(ctx, tenantID, clientID)
			return agent != nil, err
		}
		clients = &bound
	}
	return oauth2http.Deps{
		Deps:            d.Deps,
		Authenticator:   d.Authenticator,
		ApplicationGate: d.ApplicationGate,
		ApplicationUse:  d.ApplicationUse,
		Delegation: oauthusecases.AgentDelegation{
			Agents: d.AgentRepo, Users: d.UserRepo, Groups: d.GroupRepo, Applications: d.ApplicationUse,
			Servers: m.McpResourceServerRepo, Relations: d.RelationChecker,
			Policies: d.AgentSignInPolicyRepo, Defaults: d.DefaultSignInPolicyRepo,
		},
		AgentSignInPolicyRepo:      d.AgentSignInPolicyRepo,
		AuthzDetailTypeRepo:        m.AuthzDetailTypeRepo,
		McpResourceServerRepo:      m.McpResourceServerRepo,
		McpGatewayRepo:             m.McpGatewayRepo,
		McpRelayRepo:               m.McpRelayRepo,
		HostedMcp:                  m.hostedMcp,
		McpToolDiscovery:           m.mcpToolDiscoveryFetcher(),
		McpForwarder:               d.McpForwarder,
		McpConnectors:              d.McpConnectors,
		AgentGuardrailPolicies:     m.AgentGuardrailPolicies,
		CrossAppAccessPolicies:     m.CrossAppAccessPolicies,
		IDJAGTrust:                 d.IDJAGTrust,
		IDTokenAssertionVerifier:   m.IDTokenAssertionVerifier,
		IDJAGSigner:                m.IDJAGSigner,
		IDJAGReplayStore:           m.IDJAGReplayStore,
		ClientRepo:                 clients,
		AdminClientRepo:            m.ClientRepo,
		ClientDeletion:             m.StandaloneClientDeletion(),
		ConsentRepo:                m.ConsentRepo,
		ClientDisplayNameResolver:  d.ClientDisplayNameResolver,
		KeyStore:                   d.KeyStore,
		TenantRepo:                 d.TenantRepo,
		PARStore:                   m.PARStore,
		RequestStore:               m.RequestStore,
		UserRepo:                   d.UserRepo,
		GroupRepo:                  d.GroupRepo,
		CodeStore:                  m.CodeStore,
		JWKResolver:                d.JWKResolver,
		ClientAssertionReplayStore: m.ClientAssertionReplayStore,
		ClientSessionStore:         m.ClientSessionStore,
		LogoutNotificationStore:    m.LogoutNotificationStore,
		JobEnqueuer:                d.JobEnqueuer,
		DeviceCodeStore:            m.DeviceCodeStore,
		ApprovalRequestStore:       m.ApprovalRequestStore,
		Notifier:                   d.Notifier,
		DpopReplayStore:            m.DpopReplayStore,
		RefreshStore:               m.RefreshStore,
		// User の失効と同じ秒の発行を次の秒へずらし、失効の前のトークンと見分けられるようにする
		// (REQ-SHAREDSIGNALS-012)。トークンエンドポイントのすべてのグラントがこの発行器を通る。
		TokenIssuer: tokenusecases.IssuerAfterUserRevocation(
			oauthusecases.IssuerWithMcpEntitlements(m.TokenIssuer, oauthusecases.TierScopeNarrower{Servers: m.McpResourceServerRepo, Relations: d.RelationChecker}),
			d.UserRevocationEpochRepo, tokenusecases.SystemIssuanceClock(),
		),
		AgentRepo:                   d.AgentRepo,
		RevocationEpochRepo:         d.RevocationEpochRepo,
		UserRevocationEpochRepo:     d.UserRevocationEpochRepo,
		WorkloadVerifier:            d.WorkloadVerifier,
		WAGTrust:                    d.WAGTrust,
		TokenIntrospector:           m.TokenIntrospector,
		IDTokenHintVerifier:         m.IDTokenHintVerifier,
		AccessTokenDenylist:         m.AccessTokenDenylist,
		ManagedTokenRevoker:         d.ManagedTokenRevoker,
		BuiltinResource:             d.BuiltinResource,
		AttrSchemaRepo:              d.AttrSchemaRepo,
		Authorizer:                  m.Authorizer,
		RelationChecker:             d.RelationChecker,
		QuotaRepo:                   d.QuotaRepo,
		AuthnResolver:               d.AuthnResolver,
		LoginSessions:               d.LoginSessions,
		SignIn:                      d.SignIn,
		ApplicationSignInPolicyRepo: d.ApplicationSignInPolicyRepo,
		DefaultSignInPolicyRepo:     d.DefaultSignInPolicyRepo,
	}
}
