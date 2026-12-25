// Package http: oauth2 コンテキストの HTTP アダプタ。
//
// OAuth 2.0 / OIDC のプロトコルエンドポイント (authorize/token/introspect/revoke/
// userinfo/par/device/discovery/register) と、認可トランザクションの画面 (transaction/
// consent/end_session)、および client/consent/key の管理 API を所有する。
// 管理ロールの表示は Authorization、監査 (audit_event) の管理 API は audit context が
// 所有する。共有基盤 support.Deps を受け取り router から登録される。
package handlers_http

import (
	"context"
	"time"

	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"
	consentusecases "github.com/ambi/idmagic/backend/oauth2/internal/consent/usecases"
	tokenusecases "github.com/ambi/idmagic/backend/oauth2/internal/token/usecases"
	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	logoutports "github.com/ambi/idmagic/backend/oauth2/logout/ports"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/backend/shared/notification/ports"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	ssports "github.com/ambi/idmagic/backend/sharedsignals/ports"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	policyports "github.com/ambi/idmagic/backend/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// Deps は OAuth2 HTTP ハンドラが必要とする依存。
type Deps struct {
	support.Deps
	*support.Authenticator
	ApplicationGate
	// ApplicationUse は、発行済みのトークンの使用時に Application の状態と割り当てを確かめる
	// (REQ-OAUTH2-116)。nil なら確かめない。
	ApplicationUse tokenusecases.ApplicationUse
	// Delegation は、Agent がユーザーの代理で動く認可とトークンを判定する (REQ-OAUTH2-122、REQ-OAUTH2-142)。
	Delegation oauthusecases.AgentDelegation

	AuthzDetailTypeRepo   oauthports.AuthorizationDetailTypeRepository
	McpResourceServerRepo oauthports.McpResourceServerRepository
	// McpGatewayRepo は Gateway の登録である (REQ-OAUTH2-127)。
	McpGatewayRepo oauthports.McpGatewayRepository
	// McpRelayRepo は接続先と Gateway の上流を一体に保存する (REQ-OAUTH2-140)。
	McpRelayRepo oauthports.McpRelayRepository
	// AgentGuardrailPolicies は Agent の発行の上限である (REQ-OAUTH2-073)。
	AgentGuardrailPolicies oauthports.AgentGuardrailPolicyRepository
	// CrossAppAccessPolicies から IDJAGReplayStore までは ID-JAG の発行と償還の依存である。
	CrossAppAccessPolicies     oauthports.CrossAppAccessPolicyRepository
	IDJAGTrust                 oauthports.IDJAGIssuerTrust
	IDTokenAssertionVerifier   oauthports.IDTokenAssertionVerifier
	IDJAGSigner                oauthports.IDJAGSigner
	IDJAGReplayStore           oauthports.ClientAssertionReplayStore
	ClientRepo                 oauthports.OAuth2ClientRepository
	AdminClientRepo            oauthports.OAuth2ClientRepository
	ClientDeletion             clientports.ClientDeletion
	ConsentRepo                oauthports.ConsentRepository
	ClientDisplayNameResolver  ClientDisplayNameResolver
	KeyStore                   signingports.KeyStore
	TenantRepo                 tenantports.TenantRepository
	PARStore                   oauthports.PARStore
	RequestStore               oauthports.AuthorizationRequestStore
	UserRepo                   userports.UserRepository
	GroupRepo                  groupports.GroupRepository
	CodeStore                  oauthports.AuthorizationCodeStore
	JWKResolver                *tokens_jose.JWKResolver
	ClientAssertionReplayStore oauthports.ClientAssertionReplayStore
	ClientSessionStore         logoutports.ClientSessionStore
	LogoutNotificationStore    logoutports.LogoutNotificationStore
	JobEnqueuer                jobsports.Enqueuer
	DeviceCodeStore            oauthports.DeviceCodeStore
	ApprovalRequestStore       oauthports.ApprovalRequestStore
	Notifier                   notificationports.Notifier
	DpopReplayStore            oauthports.DpopReplayStore
	RefreshStore               oauthports.RefreshTokenStore
	TokenIssuer                oauthports.TokenIssuer
	AgentRepo                  agentports.AgentRepository
	// RevocationEpochRepo backs Introspect's fail-closed Agent revocation
	// check. nil skips the check.
	RevocationEpochRepo ssports.AgentRevocationEpochRepository
	// UserRevocationEpochRepo backs the User revocation check (REQ-SHAREDSIGNALS-012).
	UserRevocationEpochRepo ssports.UserRevocationEpochRepository
	// WorkloadVerifier is the composition-root wiring point for workload
	// identity federation.
	// nil rejects subject_token_type=JWT URN token-exchange as unsupported.
	WorkloadVerifier    oauthports.WorkloadTokenVerifier
	WAGTrust            oauthports.WAGTrust
	TokenIntrospector   oauthports.TokenIntrospector
	IDTokenHintVerifier oauthports.IDTokenHintVerifier
	AccessTokenDenylist oauthports.AccessTokenDenylist
	ManagedTokenRevoker tokenusecases.ManagedTokenRevoker
	BuiltinResource     tokenusecases.BuiltinResource
	AttrSchemaRepo      userports.TenantUserAttributeSchemaRepository
	Authorizer          accessports.Authorizer
	// RelationChecker は承認と集約の上流の現在の割当を確かめる。
	RelationChecker accessports.RelationChecker
	HostedMcp       *HostedMcpRuntime
	McpForwarder    oauthports.McpForwarder
	McpConnectors   oauthports.McpConnectorRegistrar
	// McpToolDiscovery は公開された MCP サーバーへの取得の通信である (REQ-OAUTH2-095)。
	McpToolDiscovery oauthports.McpServerFetcher
	// QuotaRepo enforces the tenant's Hard Quota on oauth2_clients (client
	// registration) and consents. nil skips enforcement.
	QuotaRepo tenantports.QuotaRepository

	// AuthnResolver は対話のログインが作ったログインセッションを読む。Authentication が所有し、
	// 組み立て地点が結ぶ。
	AuthnResolver authdomain.AuthenticationContextResolver
	// LoginSessions は /end_session がログインセッションを終わらせる先である。
	LoginSessions LoginSessions
	// SignIn は、既存のセッションに追加の認証を求める先である。
	SignIn SignInSteps

	// ApplicationSignInPolicyRepo と DefaultSignInPolicyRepo は、外部のアプリケーションへの
	// 認可で MFA の登録を始めさせるかの方針を読む。ApplicationGate と同じ保存先を結ぶ。
	ApplicationSignInPolicyRepo policyports.SignInPolicyRepository
	DefaultSignInPolicyRepo     policyports.DefaultSignInPolicyRepository
	AgentSignInPolicyRepo       policyports.AgentSignInPolicyRepository
}

// ResolveAuthentication はリクエストの認証を、AMR や保留の目的まで読める認証の文脈として返す。
func (d Deps) ResolveAuthentication(c *echo.Context) (*authdomain.AuthenticationContext, error) {
	authn, err := d.Authenticate(c)
	if err != nil || authn == nil {
		return nil, err
	}
	return authdomain.ContextOf(authn), nil
}

// ApplicationGate は、フェデレーションの開始を Application の割り当てとサインインポリシーで
// 判定する。判定は Application が所有し、組み立て地点が結ぶ。
type ApplicationGate interface {
	EvaluateApplicationAccess(
		ctx context.Context,
		tenantID string,
		bindingType appdomain.ApplicationProtocolType,
		bindingKey, sub string,
		authn policydomain.SignInAuthentication,
		clientIP string,
	) (appdomain.ApplicationAccessDecision, error)
}

// SignInSteps は、認可エンドポイントが既存のセッションに追加の認証を求める操作である。
// 対話のログインを所有する Authentication が満たし、組み立て地点が結ぶ。
type SignInSteps interface {
	// EnforceTenantDefault は IdMagic 自身の画面への認可にテナントのデフォルトのポリシーを適用する。
	// true は追加の認証の画面へ移すことを表す。拒否の応答を書いたときはそれを表すエラーを返す。
	EnforceTenantDefault(c *echo.Context, authn *authdomain.AuthenticationContext, allowChallenge bool) (bool, error)
	PendingPath(c *echo.Context, authn *authdomain.AuthenticationContext) string
	CanUseTOTP(c *echo.Context, sub string) bool
	SecondFactorMethods(c *echo.Context, sub string) []string
	// RequireSecondFactor はセッションを第二要素の照合の待ちにして Cookie を発行する。
	// セッションが失効していれば nil を返す。
	RequireSecondFactor(ctx context.Context, c *echo.Context, sessionID string) (*authdomain.AuthenticationContext, error)
	PendingStep(c *echo.Context, authn *authdomain.AuthenticationContext) (kind string, methods []string, canRememberDevice bool)
	ValidReturnTo(c *echo.Context, returnTo string) bool
	// CompleteSignIn は、ほかの経路で成立した認証を記録し、認可を続けずに進ませる画面があれば返す。
	CompleteSignIn(c *echo.Context, user *userdomain.User, authn *authdomain.AuthenticationContext, clientID string, at time.Time) (string, error)
}

// ClientDisplayNameResolver は、同意と認可の画面に出す client_id の表示名を解決する。
// 解決の順序は Application が所有し、組み立て地点が結ぶ。
type ClientDisplayNameResolver interface {
	Resolve(ctx context.Context, tenantID, clientID string) string
	ResolveAll(ctx context.Context, tenantID string, clientIDs []string) map[string]string
}

// forbidCaching は、資格情報か利用者の情報を返すプロトコルの入口の応答を、中継と端末に
// 保存させない (RFC6749-TOKEN-NO-STORE ほか、standards.md の *-NO-STORE)。
// ハンドラーより前に付けるので、成功、OAuth のエラー、レート制限、Echo のエラー処理へ
// 返す経路のすべてが同じ指示を持ち、ハンドラーごとの書き忘れが起きない。
func forbidCaching(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		header := c.Response().Header()
		header.Set("Cache-Control", "no-store")
		header.Set("Pragma", "no-cache")
		return next(c)
	}
}

// RegisterRoutes はテナント解決済みグループに oauth2 コンテキストのエンドポイントを
// 登録する。パス・メソッド・middleware は分割前と一致する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/authorize", d.handleAuthorize)
	g.POST("/authorize", d.handleAuthorize)
	g.GET("/authorize/resume", d.handleFederatedResume)
	g.GET("/authorize/response", d.handleDeliverAuthorizationResponse)
	g.GET("/end_session", d.handleEndSession)
	g.POST("/end_session", d.handleEndSession)
	g.GET("/api/auth/transaction", d.handleTransaction)
	g.POST("/api/auth/consent", d.handleConsentAPI)
	g.GET("/api/auth/device", d.handleDeviceContext)
	g.POST("/api/auth/device", d.handleDeviceAPI)
	g.POST("/token", d.handleToken, forbidCaching)
	g.POST("/revoke", d.handleRevoke, forbidCaching)
	g.POST("/introspect", d.handleIntrospect, forbidCaching)
	g.POST("/resource-access/approval", d.handleApproveResourceAccess)
	g.POST("/mcp/:path", d.handleHostedMcp)
	g.GET("/.well-known/oauth-protected-resource/mcp/:path", d.handleHostedMcpMetadata)
	g.GET("/userinfo", d.handleUserInfo, forbidCaching)
	g.POST("/userinfo", d.handleUserInfo, forbidCaching)
	g.POST("/register", d.handleRegisterClient, forbidCaching)
	g.POST("/par", d.handlePAR, forbidCaching)
	g.POST("/device_authorization", d.handleDeviceAuthorization, forbidCaching)
	g.POST("/bc-authorize", d.handleBackchannelAuthenticate, forbidCaching)
	g.GET("/api/account/v1/consents", d.handleListMyConsents)
	g.POST("/api/account/v1/consents/:client_id/revoke", d.handleRevokeMyConsent)
	g.GET("/api/account/v1/delegable-agents", d.handleListDelegableAgents)
	g.GET("/api/account/v1/agent-delegations", d.handleListMyAgentDelegations)
	g.POST("/api/account/v1/agent-delegations", d.handleGrantMyAgentDelegation)
	g.POST("/api/account/v1/agent-delegations/:agent_id/revoke", d.handleRevokeMyAgentDelegation)
	g.GET("/api/account/v1/approval-requests", d.handleListMyApprovalRequests)
	g.POST("/api/account/v1/approval-requests/:id/decision", d.handleDecideMyApprovalRequest)
	g.GET("/.well-known/openid-configuration", d.handleDiscovery)
	g.GET("/.well-known/oauth-authorization-server", d.handleDiscovery)
	g.GET("/session/check", d.handleCheckSessionIframe)
	g.GET("/api/admin/v1/clients", d.handleListAdminOAuth2Clients)
	g.GET("/api/admin/v1/clients/:client_id", d.handleGetAdminOAuth2Client)
	g.POST("/api/admin/v1/clients", d.handleCreateAdminOAuth2Client)
	g.PATCH("/api/admin/v1/clients/:client_id", d.handleUpdateAdminOAuth2Client)
	g.DELETE("/api/admin/v1/clients/:client_id", d.handleDeleteAdminOAuth2Client)
	g.GET("/api/admin/v1/agent-delegations", d.handleListAdminAgentDelegations)
	g.GET("/api/admin/v1/consents", d.handleListAdminConsents)
	g.GET("/api/admin/v1/consents/:sub/:client_id", d.handleGetAdminConsent)
	g.DELETE("/api/admin/v1/consents/:sub/:client_id", d.handleRevokeAdminConsent)
	g.GET("/api/admin/v1/mcp-resource-servers", d.handleListAdminMcpResourceServers)
	g.GET("/api/admin/v1/mcp-resource-servers/:id", d.handleGetAdminMcpResourceServer)
	g.POST("/api/admin/v1/mcp-resource-servers", d.handleCreateAdminMcpResourceServer)
	g.PATCH("/api/admin/v1/mcp-resource-servers/:id", d.handleUpdateAdminMcpResourceServer)
	g.DELETE("/api/admin/v1/mcp-resource-servers/:id", d.handleDeleteAdminMcpResourceServer)
	g.GET("/api/admin/v1/mcp-gateways", d.handleListAdminMcpGateways)
	g.GET("/api/admin/v1/mcp-gateways/:id", d.handleGetAdminMcpGateway)
	g.POST("/api/admin/v1/mcp-gateways", d.handleCreateAdminMcpGateway)
	g.PATCH("/api/admin/v1/mcp-gateways/:id", d.handleUpdateAdminMcpGateway)
	g.DELETE("/api/admin/v1/mcp-gateways/:id", d.handleDeleteAdminMcpGateway)
	g.POST("/api/admin/v1/mcp-gateways/:id/upstreams/:path/tool-discovery", d.handleDiscoverAdminMcpTools)
	g.GET("/api/admin/v1/agents/:agent_id/guardrail-policy", d.handleGetAdminAgentGuardrailPolicy)
	g.PUT("/api/admin/v1/agents/:agent_id/guardrail-policy", d.handlePutAdminAgentGuardrailPolicy)
	g.DELETE("/api/admin/v1/agents/:agent_id/guardrail-policy", d.handleDeleteAdminAgentGuardrailPolicy)
	g.GET("/api/admin/v1/agents/:agent_id/sign-in-policy", d.handleGetAdminAgentSignInPolicy)
	g.PUT("/api/admin/v1/agents/:agent_id/sign-in-policy", d.handleUpdateAdminAgentSignInPolicy)
	g.GET("/api/admin/v1/agent-guardrail-default", d.handleGetAdminAgentGuardrailDefault)
	g.PUT("/api/admin/v1/agent-guardrail-default", d.handlePutAdminAgentGuardrailDefault)
	g.DELETE("/api/admin/v1/agent-guardrail-default", d.handleDeleteAdminAgentGuardrailDefault)
	g.GET("/api/admin/v1/cross-app-access/issue-policies", d.handleListAdminCrossAppAccessIssuePolicies)
	g.POST("/api/admin/v1/cross-app-access/issue-policies", d.handleCreateAdminCrossAppAccessIssuePolicy)
	g.DELETE("/api/admin/v1/cross-app-access/issue-policies/:id", d.handleDeleteAdminCrossAppAccessIssuePolicy)
	g.GET("/api/admin/v1/cross-app-access/redeem-policies", d.handleListAdminCrossAppAccessRedeemPolicies)
	g.POST("/api/admin/v1/cross-app-access/redeem-policies", d.handleCreateAdminCrossAppAccessRedeemPolicy)
	g.DELETE("/api/admin/v1/cross-app-access/redeem-policies/:id", d.handleDeleteAdminCrossAppAccessRedeemPolicy)
	g.GET("/.well-known/oauth-protected-resource", d.handleProtectedResourceMetadata)
}

func (d Deps) ConsentDeps() consentusecases.ConsentDeps {
	return consentusecases.ConsentDeps{ConsentRepo: d.ConsentRepo, Emit: d.Emit, QuotaRepo: d.QuotaRepo}
}
