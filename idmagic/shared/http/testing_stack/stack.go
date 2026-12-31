// Package testing_stack は、`server_http.Register` が組み立てるのと同じスタックを
// テストから 1 行で建てるための組み立て器である。
//
// これがある理由は測定にもとづく。94 個のテストファイルが 44 フィールドの `Deps` を
// 手で埋めていて、宣言済みの具体例へテストを対応付ける作業のたびに「必要な配線を持った
// fixture はどれか」を探すところから始まっていた。`EX-OAUTH2-001-01` の対応付けが
// 先送りされた理由も、主張の難しさではなく、認可コードと `/token` と account リソース
// サーバーを同時に配線したスタックが 94 個のどれにも無かったことである。観測したい
// 振る舞いではなく fixture の有無が作業の範囲を決めていた。
//
// **既定は製品の組み立てと一致させる。** 共有化は間違いを 1 箇所へ集める代わり、
// 間違えたときの影響を全呼び出し元へ広げる。とくに `WithApiTokens` が
// `TokenIntrospector` へ渡すのは生の署名検証器ではなく `apitokenusecases` の overlay で
// あり、ここを取り違えると失効したトークンが `/introspect` で有効に見える。それは製品の
// 欠陥ではなく組み立ての違いになる。組み立ての正は idmagic/cmd/idmagic/server.go である。
//
// option は `Deps` のフィールド単位ではなく、**具体例が観測したい入口**の単位で切る。
// 44 フィールドを 44 個の option に置き換えても、呼び出し側が払う費用は変わらない。
//
// 保存先は型付きの field として公開する。応答だけを読むテストは「拒否を書いてから保存
// する」実装を見分けられないので、効果を読み直せることがこの基盤の要件である。
package testing_stack

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/accesscontrol"
	"github.com/ambi/idmagic/idmagic/apitoken"
	"github.com/ambi/idmagic/idmagic/audit"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/shared/idempotency"
	idempotencypg "github.com/ambi/idmagic/idmagic/shared/idempotency/db_postgres"
	authorizationlocal "github.com/ambi/idmagic/idmagic/shared/policy/authorization_local"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	apitokenports "github.com/ambi/idmagic/idmagic/apitoken/ports"

	"github.com/ambi/idmagic/idmagic/application"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/provisioning"

	"github.com/ambi/idmagic/idmagic/saml"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"

	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	testingpasswords "github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"

	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/sourcing"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/workloadidentity"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

// 基盤が用意する主体とレルム。テストが自分で seed しなくても、テナント境界を
// またぐ観測が 1 行で書けるようにしてある。
const (
	Issuer      = "https://idp.example"
	AdminUserID = "00000000-0000-4000-8000-000000000101"
	UserID      = "00000000-0000-4000-8000-000000000102"
	// OtherRealm はレルム越えの提示を観測するための 2 つ目のテナントのレルム。
	OtherRealm = "acme"

	// ResourceServerClientID と ResourceServerSecret は、WithOAuth2Clients が両テナントへ
	// seed する confidential クライアント。`/introspect` と `/revoke` はクライアント認証を
	// 要求するので、これが無いとトークンの状態を製品の入口から読めない。
	ResourceServerClientID = "resource-server"
	ResourceServerSecret   = "resource-server-secret"

	// BrowserClientID から UserPassword までは WithBrowserFlow が置く、ブラウザー経由の
	// 認可を 1 本通すために必要な最小の組である。
	BrowserClientID     = "web-app"
	BrowserClientSecret = "web-app-secret"
	BrowserRedirectURI  = "https://app.example.com/callback"
	UserPassword        = "testing-stack-password-1234"

	// WsFedRealm と WsFedReplyURL は WithWsFederation が登録する RP である。
	WsFedRealm    = "urn:idmagic:testing-stack-rp"
	WsFedReplyURL = "https://rp.example/wsfed"
)

// EventLog は `Deps.Emit` が受けたイベントを発行順に覚える。記録は常時行う。option にすると
// 「イベントを読まないテストでは配線しない」が既定になり、読みたくなったときに配線から
// 書き直すことになる。
type EventLog = testing_http.EventLog

// Stack は建てたスタックと、そこへ配線した保存先をまとめて持つ。
//
// 保存先を公開するのは、拒否が防いだ効果を読み直すためである。nil のままの field は
// その option を渡していないことを意味する。
type Stack struct {
	DB                   postgres.DB
	Idempotency          *idempotency.Ledger
	Echo                 *echo.Echo
	Events               *EventLog
	Tenants              tenantports.TenantRepository
	Users                userports.UserRepository
	UserAttributeSchemas userports.TenantUserAttributeSchemaRepository
	Groups               groupports.GroupRepository
	KeyStore             signingkeys.KeyStore
	Signer               *oauth2.JWTSigner
	Quotas               tenantports.QuotaRepository
	SCIMReferences       scimports.ScimRepository

	Clients                oauthports.OAuth2ClientRepository
	Consents               oauthports.ConsentRepository
	AuthzDetailTypes       oauthports.AuthorizationDetailTypeRepository
	McpResourceServers     oauthports.McpResourceServerRepository
	CrossAppAccessPolicies oauthports.CrossAppAccessPolicyRepository
	Federation             authentication.Module
	ApprovalRequests       oauthports.ApprovalRequestStore
	DeviceCodes            oauthports.DeviceCodeStore
	MfaFactors             totpports.MfaFactorRepository
	Codes                  oauthports.AuthorizationCodeStore
	PAR                    oauthports.PARStore
	Refresh                oauthports.RefreshTokenStore
	ApiTokens              apitokenports.Repository
	Applications           appports.ApplicationRepository
	ApplicationAssignments appports.AssignmentRepository
	ApplicationOrderings   appports.ApplicationOrderingRepository
	ApplicationCategories  appports.ApplicationCategoryRepository
	ApplicationIcons       appports.ApplicationIconStore
	Provisioning           provisioning.Module
	// AppSignInPolicies と DefaultSignInPolicy は、サインインポリシーの具体例が
	// 「保存されたか」を応答ではなく保存先で読み直せるように配る。
	AppSignInPolicies   policyports.SignInPolicyRepository
	DefaultSignInPolicy policyports.DefaultSignInPolicyRepository
	SamlSPs             samlports.SamlServiceProviderRepository
	WsFedRPs            wsfedports.WsFedRelyingPartyRepository
	Sessions            *authentication.SessionManager
	// SessionStore は Sessions の保管先。サインアウトの具体例は「サーバー側の
	// セッションが失効したか」を言っていて、それは応答ではなくここにしか現れない。
	SessionStore sessionports.SessionStore
	// Agents と RevocationEpochs は WithAgentRevocation が配る。
	Agents               agentports.AgentRepository
	WorkloadIdentity     workloadidentity.Module
	SharedSignals        sharedsignals.Module
	RevocationEpochs     ssports.AgentRevocationEpochRepository
	UserRevocationEpochs ssports.UserRevocationEpochRepository
	// AuditEvents は WithAudit が配る監査の保存先である。
	AuditEvents auditports.AuditEventRepository

	apiTokens    *apitoken.Service
	otherAdminID string
	// owner は New を呼んだテストである。HTTP サーバーの後始末はここへ登録する。
	// Browser を呼んだ subtest へ登録すると、その subtest が終わった時点でサーバーが
	// 閉じ、同じスタックを使う次の subtest が接続できなくなる。
	owner  *testing.T
	server *httptest.Server
}

// Option は 1 つの入口を配線へ足す。
type Option func(*builder)

type builder struct {
	t             *testing.T
	deps          httpadapter.Deps
	stack         *Stack
	db            postgres.DB
	otherTenantID string
}

func (b *builder) oauthStores() oauth2.Module {
	return oauth2.NewPostgresModule(b.db)
}

func (b *builder) authnStores() authentication.Module {
	return authentication.NewPostgresModule(b.db, b.deps.DataKeys.FieldCipher(), idmanagement.UserWriterInTx).
		WithAccessRevocation(authentication.AccessRevocation{SessionTokens: oauth2.RevokeSessionTokensInTx, PasswordChanged: sharedsignals.RecordPasswordChangeInTx})
}

func (b *builder) fixtureClientID(tenantID, clientID string) string {
	if tenantID == b.otherTenantID {
		return clientID + "-" + OtherRealm
	}
	return clientID
}

// WithOAuth2ClientRepository は、外部 CIMD を含む実物の解決器を正式な HTTP 入口へ接続する。
// 保存と取得を別の偽物へ分けず、同じ Repository で準備と観測を行う。
func WithOAuth2ClientRepository(repository oauthports.OAuth2ClientRepository) Option {
	return func(b *builder) {
		b.stack.Clients = repository
		b.deps.OAuth2.ClientRepo = repository
	}
}

// WithClientMetadataDocuments は、許可した Client ID Metadata Document を client で取得する製品の解決器を配線する。
// クライアントの保存先を配線する選択肢より後に置く。
func WithClientMetadataDocuments(client *http.Client) Option {
	return func(b *builder) {
		b.deps.OAuth2 = b.deps.OAuth2.WithClientMetadataDocuments(client)
	}
}

// WithOAuth2Clients は OAuth2 クライアントと、その管理 API が読み書きする保存先を配線する。
// 認可詳細タイプと MCP リソースサーバーも同じ管理 API 群に属するので一緒に配る。
// REQ-OAUTH2-003 の粒度スコープは resource ごとに別のスコープを割り当てるため、
// 拒否が防いだ効果は resource ごとに読み直す必要がある。
func WithOAuth2Clients() Option {
	return func(b *builder) {
		stores := b.oauthStores()
		b.stack.Clients = stores.ClientRepo
		b.stack.AuthzDetailTypes = stores.AuthzDetailTypeRepo
		b.stack.McpResourceServers = stores.McpResourceServerRepo
		secretHash := oauthdomain.HashClientSecret(ResourceServerSecret)
		now := pgtest.Now()
		for _, tenantID := range []string{tenancydomain.DefaultTenantID, b.otherTenantID} {
			if err := testing_oauth2.PutClient(b.t.Context(), b.stack.Clients, &oauthdomain.OAuth2Client{
				TenantID: tenantID, ClientID: b.fixtureClientID(tenantID, ResourceServerClientID), ClientSecretHash: &secretHash,
				ClientType:               spec.ClientConfidential,
				TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
				GrantTypes:               []spec.GrantType{spec.GrantClientCredentials},
				IDTokenSignedResponseAlg: signingdomain.SigAlgRS256,
				FapiProfile:              oauthdomain.FapiNone,
				CreatedAt:                now, UpdatedAt: now,
			}); err != nil {
				b.t.Fatalf("seed resource server client for %s: %v", tenantID, err)
			}
		}
		b.deps.OAuth2.ClientRepo = b.stack.Clients
		b.deps.OAuth2.AuthzDetailTypeRepo = b.stack.AuthzDetailTypes
		b.deps.OAuth2.McpResourceServerRepo = b.stack.McpResourceServers
		b.deps.OAuth2.AgentGuardrailPolicies = stores.AgentGuardrailPolicies
		b.stack.ApprovalRequests = stores.ApprovalRequestStore
		b.deps.OAuth2.ApprovalRequestStore = b.stack.ApprovalRequests
	}
}

// WithAuthorizationCodeFlow は `/authorize` から `/token` までを通す配線を足す。
// 認可リクエスト、認可コード、PAR、同意、そしてセッションと認証文脈の解決である。
// クライアントの保存先も要るので WithOAuth2Clients を含む。
func WithAuthorizationCodeFlow() Option {
	return func(b *builder) {
		if b.stack.Clients == nil {
			WithOAuth2Clients()(b)
		}
		stores := b.oauthStores()
		if b.stack.Consents == nil {
			b.stack.Consents = stores.ConsentRepo
			b.deps.OAuth2.ConsentRepo = b.stack.Consents
		}
		b.stack.Codes = stores.CodeStore
		authn := b.authnStores()
		b.stack.MfaFactors = authn.MfaFactorRepo
		b.deps.Authentication.MfaFactorRepo = authn.MfaFactorRepo
		b.deps.Authentication.FactorChanges = authn.FactorChanges
		b.deps.Authentication.UserRiskRepo = authn.UserRiskRepo
		b.deps.Authentication.TrustedDeviceRepo = authn.TrustedDeviceRepo
		b.deps.Authentication.PasswordHistoryRepo = authn.PasswordHistoryRepo
		b.deps.Authentication.PasswordChanges = authn.PasswordChanges
		b.deps.Authentication.MfaEnrollmentBypassRepo = authn.MfaEnrollmentBypassRepo
		b.stack.SessionStore = authn.SessionStore
		b.stack.Sessions = authn.NewSessionManager()
		b.deps.OAuth2.RequestStore = stores.RequestStore
		b.deps.OAuth2.CodeStore = b.stack.Codes
		b.stack.PAR = stores.PARStore
		b.deps.OAuth2.PARStore = b.stack.PAR
		b.deps.Authentication.SessionManager = b.stack.Sessions
		b.deps.Authentication.AuthnResolver = b.stack.Sessions
		b.deps.Authentication.PasswordHasher = testingpasswords.NewHasher()
	}
}

// WithDeviceAuthorization はコードの発行、ブラウザーの承認、トークンへの交換を配線する。
func WithDeviceAuthorization() Option {
	return func(b *builder) {
		if b.stack.Sessions == nil {
			WithAuthorizationCodeFlow()(b)
		}
		if b.stack.Refresh == nil {
			WithTokenIssuance()(b)
		}
		b.stack.DeviceCodes = b.oauthStores().DeviceCodeStore
		b.deps.OAuth2.DeviceCodeStore = b.stack.DeviceCodes
	}
}

// WithTokenIssuance はトークンを発行して提示できるようにする。リフレッシュの保管、
// 失効リスト、DPoP のリプレイ記録である。署名鍵と署名器は基盤が常に持つ。
func WithTokenIssuance() Option {
	return func(b *builder) {
		stores := b.oauthStores()
		b.stack.Refresh = stores.RefreshStore
		b.deps.OAuth2.RefreshStore = b.stack.Refresh
		b.deps.OAuth2.AccessTokenDenylist = stores.AccessTokenDenylist
		b.deps.OAuth2.DpopReplayStore = stores.DpopReplayStore
		b.deps.OAuth2.ClientAssertionReplayStore = stores.ClientAssertionReplayStore
	}
}

// WithBrowserFlow は `/authorize` からブラウザーのログインと同意を経て `/token` まで
// 通せる状態にする。配線だけでは通らないので、confidential クライアントと、パスワードを
// 持つ利用者も一緒に置く。
//
// `EX-OAUTH2-001-01` の対応付けが先送りされた理由がここだった。認可コードと
// `/token` を同時に配線した fixture は 94 個のどれかにあっても、そこへ「ログインできる
// 利用者」と「リダイレクト先を登録したクライアント」が揃っているものは無く、具体例を
// 1 件消化するたびに seed から書き直していた。
func WithBrowserFlow() Option {
	return func(b *builder) {
		WithAuthorizationCodeFlow()(b)
		if b.stack.Refresh == nil {
			WithTokenIssuance()(b)
		}
		secretHash := oauthdomain.HashClientSecret(BrowserClientSecret)
		now := pgtest.Now()
		for _, tenantID := range []string{tenancydomain.DefaultTenantID, b.otherTenantID} {
			if err := testing_oauth2.PutClient(b.t.Context(), b.stack.Clients, &oauthdomain.OAuth2Client{
				TenantID: tenantID, ClientID: b.fixtureClientID(tenantID, BrowserClientID), ClientSecretHash: &secretHash,
				ClientType:   spec.ClientConfidential,
				RedirectURIs: []string{BrowserRedirectURI},
				GrantTypes: []spec.GrantType{
					spec.GrantAuthorizationCode, spec.GrantRefreshToken,
				},
				ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
				TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
				// account スコープまで許可しておく。REQ-OAUTH2-001 の具体例は、利用者に
				// 紐づくグラントが account リソースサーバーへ通ることを言っていて、
				// 許可スコープに無いクライアントではその経路そのものを作れない。
				Scope:                    "openid profile email offline_access account:read account:write",
				IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
				FapiProfile:              oauthdomain.FapiNone,
				CreatedAt:                now,
				UpdatedAt:                now,
			}); err != nil {
				b.t.Fatalf("seed browser client for %s: %v", tenantID, err)
			}
		}
		hasher := testingpasswords.NewHasher()
		hash, err := hasher.Hash(UserPassword)
		if err != nil {
			b.t.Fatalf("seed password: %v", err)
		}
		user, err := b.stack.Users.FindBySub(b.t.Context(), UserID)
		if err != nil || user == nil {
			b.t.Fatalf("seed user %s: user=%v err=%v", UserID, user, err)
		}
		user.PasswordHash = hash
		if err := testing_put.User(b.t.Context(), b.stack.Users, user); err != nil {
			b.t.Fatalf("save browser user %s: %v", UserID, err)
		}
	}
}

// WithCrossAppAccess は ID-JAG の発行と償還を配線する。発行者の JWKS は、配信先を HTTP で
// 読む代わりに同じ Echo の `/jwks` を読む。SSRF の防御がループバックを拒否するためである。
func WithCrossAppAccess() Option {
	return func(b *builder) {
		if b.stack.Sessions == nil {
			WithBrowserFlow()(b)
		}
		stores := b.oauthStores()
		b.stack.CrossAppAccessPolicies = stores.CrossAppAccessPolicies
		b.deps.OAuth2.CrossAppAccessPolicies = stores.CrossAppAccessPolicies
		b.deps.OAuth2.IDJAGReplayStore = stores.IDJAGReplayStore
		b.deps.OAuth2.IDJAGSigner = b.stack.Signer
		b.deps.OAuth2.IDTokenAssertionVerifier = b.stack.Signer
		federation := b.authnStores()
		b.deps.Authentication.FederationConnectionRepo = federation.FederationConnectionRepo
		b.deps.Authentication.FederationIdentityRepo = federation.FederationIdentityRepo
		b.deps.Authentication.LinkInTransaction = federation.LinkInTransaction
		b.stack.Federation = federation
		stack := b.stack
		b.deps.OAuth2.IDJAGFetchJWKS = func(ctx context.Context, jwksURI string) ([]map[string]any, error) {
			request := httptest.NewRequestWithContext(ctx, http.MethodGet, jwksURI, http.NoBody)
			recorder := httptest.NewRecorder()
			stack.Echo.ServeHTTP(recorder, request)
			var document struct {
				Keys []map[string]any `json:"keys"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &document); err != nil {
				return nil, err
			}
			return document.Keys, nil
		}
	}
}

// WithLoginThrottle はアカウント単位と IP 単位のログイン失敗の計数を配線する。
//
// 既定では配線しない。宣言済みの具体例が言う閾値 (900 秒で 10 回) をそのまま使うと、
// 1 件の観測に 10 往復かかる。閾値は呼び出し側が決め、時間枠と締め出しは具体例と同じ
// 900 秒に固定する。締め出しが「失敗を数えた結果」であることは、閾値までの試行が
// 通ることで示す。
func WithLoginThrottle(accountFailures, ipFailures int) Option {
	return func(b *builder) {
		b.deps.Authentication.LoginAttemptThrottle = b.authnStores().NewLoginAttemptThrottle(
			sessionports.LoginThrottleConfigs{
				Account: sessionports.LoginThrottleConfig{
					MaxFailures: accountFailures, WindowSeconds: 900, LockoutSeconds: 900,
				},
				IP: sessionports.LoginThrottleConfig{
					MaxFailures: ipFailures, WindowSeconds: 900, LockoutSeconds: 900,
				},
			})
		WithTrustedProxies("127.0.0.1/32", TrustedProxyIP+"/32")(b)
	}
}

// WithTrustedProxies は送信元の解決で信頼する代理を指定する。
func WithTrustedProxies(cidrs ...string) Option {
	return func(b *builder) {
		b.deps.TrustedProxies = make([]netip.Prefix, len(cidrs))
		for i, cidr := range cidrs {
			b.deps.TrustedProxies[i] = netip.MustParsePrefix(cidr)
		}
	}
}

// TenantBaseDomain は、WithTenantBaseDomain がサブドメイン形式のテナントを載せる親ドメインである。
const TenantBaseDomain = "idp.example"

// WithTenantBaseDomain は、サブドメイン形式のテナントを Host から解決できるようにする。
func WithTenantBaseDomain() Option {
	return func(b *builder) { b.deps.TenantBaseDomain = TenantBaseDomain }
}

// blockingRateLimiter は名指したポリシーだけを閾値超過として拒否する。
//
// `EndpointRateLimitPolicy` の時間枠そのものは Tenancy の設定であり、この具体例が
// 言っているのは「上限に達しているとき何が起きるか」である。実際に時間枠を埋めると、
// 観測したい拒否ではなく設定の再現に費用がかかる。
// 上限に達しているのは名指したポリシーと鍵の組だけである。鍵まで見るのは、
// 「同一 IP からの要求が」という具体例の主語を観測に残すためである。ポリシーだけで
// 拒否すると、送信元 IP が要求から読めていない実装でも同じ拒否が起きてしまう。
type blockingRateLimiter struct {
	policy string
	key    string
}

func (l *blockingRateLimiter) AllowWithin(ctx context.Context, policyID, key string, _ rlports.RateLimitPolicyConfig, now time.Time) (rlports.RateLimitResult, error) {
	return l.Allow(ctx, policyID, key, now)
}

func (l *blockingRateLimiter) Allow(
	_ context.Context, policyID, key string, _ time.Time,
) (rlports.RateLimitResult, error) {
	if policyID == l.policy && key == l.key {
		return rlports.RateLimitResult{Allowed: false, RetryAfterSeconds: 30}, nil
	}
	return rlports.RateLimitResult{Allowed: true}, nil
}

// WithEndpointRateLimitReached は、名指したエンドポイントの流量制限が、名指した鍵
// (ログインなら送信元 IP) について上限に達している状態にする。ほかの鍵は通る。
func WithEndpointRateLimitReached(policy, key string) Option {
	return func(b *builder) {
		b.deps.RateLimiter = &blockingRateLimiter{policy: policy, key: key}
		WithTrustedProxies("127.0.0.1/32", TrustedProxyIP+"/32")(b)
	}
}

// WithRateLimiter は実物のカウンターまたは到達不能のストアを、正式な HTTP 経路へ配線する。
func WithRateLimiter(limiter rlports.RateLimiter) Option {
	return func(b *builder) { b.deps.RateLimiter = limiter }
}

// WithIdempotency は本番と同じ DEK の暗号化を受付記録へ結ぶ。
func WithIdempotency() Option {
	return func(b *builder) {
		keys := b.deps.DataKeys
		store := &idempotencypg.Store{Pool: b.db}
		ledger := idempotency.New(store, keys.FieldCipher())
		keys.Migrators.Register("http_idempotency_response", ledger)
		b.deps.DataKeys, b.deps.Idempotency = keys, ledger
		b.stack.Idempotency = ledger
	}
}

// WithApiTokens は管理発行の API アクセストークンを配線する。
//
// `OAuth2.TokenIntrospector` へ渡すのは生の署名検証器ではなく、管理発行トークンの
// ライフサイクル記録を重ねた `apitokenusecases` の overlay である。組み立ての正は
// idmagic/cmd/idmagic/server.go であり、そこがこの形で渡している。生の検証器にすると、
// 管理コンソールからの失効が記録にしか載らないため、失効したトークンが `/introspect` で
// 有効に見える。入口を通すことに意味があるのは、入口の組み立てが製品と同じときだけである。
func WithApiTokens() Option {
	return func(b *builder) {
		repo := apitoken.NewPostgresModule(b.db).Repo
		b.stack.ApiTokens = repo
		b.stack.apiTokens = apitoken.New(repo,
			apitoken.WithTokenIssuer(b.stack.Signer),
			apitoken.WithTokenIntrospector(b.stack.Signer))
		b.deps.ApiTokens = apitoken.Module{
			Repo: repo, TokenIssuer: b.stack.Signer, TokenIntrospector: b.stack.Signer,
		}
		b.deps.OAuth2.TokenIntrospector = apitoken.New(repo,
			apitoken.WithTokenIntrospector(b.stack.Signer))
	}
}

// WithSCIM は正式なルーターへ取り込み、API トークンと使用量の確認を結ぶ。
func WithSCIM() Option {
	return func(b *builder) {
		WithApiTokens()(b)
		b.deps.Sourcing = sourcing.NewPostgresModule(b.db)
		b.deps.Tenancy.QuotaRepo = tenancy.NewQuotaRepository(b.db)
		b.stack.Quotas = b.deps.Tenancy.QuotaRepo
		b.stack.SCIMReferences = b.deps.Sourcing.ScimRepo
	}
}

// WithAccountApi は利用者が自分の同意を参照し撤回する `/api/account/v1/` を配線する。
func WithAccountApi() Option {
	return func(b *builder) {
		if b.stack.Consents == nil {
			b.stack.Consents = b.oauthStores().ConsentRepo
			b.deps.OAuth2.ConsentRepo = b.stack.Consents
		}
	}
}

// WithAgentRevocation は Agent の保存先と、SharedSignals の失効エポックの保存先を配線する。
//
// 2 つを 1 つの option にするのは、片方だけでは失効の経路が成立しないためである。
// 利用者の無効化が Agent の失効へ届くのは、`Register` が組み立てる反応器が所有 Agent を
// Agent の保存先から引き、エポックを進めるからであり、`/introspect` もこの 2 つを読んで
// 発行済みトークンを無効と判定する。エポックの保存先が nil だと反応器は何もしない。
func WithAgentRevocation() Option {
	return func(b *builder) {
		idmModule := idmanagement.NewPostgresModule(b.db).WithStopRevocation(sharedsignals.RecordStopInTx).WithPasswordHistory(authentication.PasswordHistoryWriterInTx)
		b.stack.WorkloadIdentity = workloadidentity.NewPostgresModule(b.db)
		b.stack.SharedSignals = sharedsignals.NewPostgresModule(b.db)
		b.stack.Agents = idmModule.AgentRepo
		b.stack.RevocationEpochs = b.stack.SharedSignals.RevocationEpochRepo
		b.stack.UserRevocationEpochs = b.stack.SharedSignals.UserRevocationEpochRepo
		b.deps.IdManagement.AgentRepo = b.stack.Agents
		b.deps.IdManagement.AgentObservationRepo = idmModule.AgentObservationRepo
		b.deps.WorkloadIdentity = b.stack.WorkloadIdentity
		b.deps.SharedSignals = b.stack.SharedSignals
	}
}

// WithWAGRemoteKeys は WAG の外向き接続をテストの発行元に差し替える。
func WithWAGRemoteKeys(keys workloadidentity.WAGRemoteKeys) Option {
	return func(b *builder) {
		b.stack.WorkloadIdentity.WAGRemoteKeys = keys
		b.deps.WorkloadIdentity = b.stack.WorkloadIdentity
	}
}

// WithAccessControl は関係タプルの保存先と、製品のローカル評価器を配線する。
func WithAccessControl() Option {
	return func(b *builder) {
		b.deps.AccessControl = accesscontrol.NewPostgresModule(b.db)
		b.deps.OAuth2.Authorizer = authorizationlocal.Local{}
		// 割当を読む Agent の代理の判定は、サインインポリシーも読む (REQ-OAUTH2-142)。
		if b.deps.SignInPolicy.AgentRepo == nil {
			b.deps.SignInPolicy = signinpolicy.NewPostgresModule(b.db)
		}
	}
}

// WithAudit は監査の保存先を配線し、`Deps.Emit` が受けたイベントを製品と同じ変換
// (audit.NewEventRecord) で監査へ追記する。製品では cmd/internal/bootstrap の
// NewEmitFunc が同じことをする。検索属性から読む機能 (Agent の棚卸しの最終発行など) は、
// この追記が無いと何も記録されていない状態しか観測できない。
func WithAudit() Option {
	return func(b *builder) {
		module := audit.NewPostgresModule(b.db)
		b.stack.AuditEvents = module.AuditEventRepo
		b.deps.Audit = module
		record := b.deps.Emit
		b.deps.Emit = func(event spec.DomainEvent) {
			record(event)
			rec, err := audit.NewEventRecord(event)
			if err != nil {
				b.t.Fatalf("audit record for %s: %v", event.EventType(), err)
			}
			ctx := context.Background()
			if rec.TenantID != "" {
				ctx = tenantports.WithTenantID(ctx, rec.TenantID)
			}
			if err := module.AuditEventRepo.Append(ctx, rec); err != nil {
				b.t.Fatalf("append audit %s: %v", event.EventType(), err)
			}
		}
	}
}

// WithApplicationApi は Application の admin / account API と、拒否後に読み直す保存先を配線する。
func WithApplicationApi() Option {
	return func(b *builder) {
		module := application.NewPostgresModule(b.db, application.ProtocolLinkers{
			OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
			PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
			CreateEntra:          wsfederation.CreateEntraInTx,
			QuotaInTx:            tenancy.QuotaRepositoryInTx,
			DeleteOIDC: func(ctx context.Context, tx pgx.Tx, tenantID, clientID string) (int, error) {
				count, err := oauth2.PrepareApplicationDeletionInTx(ctx, tx, tenantID, clientID)
				if err != nil {
					return 0, err
				}
				return count, idmanagement.DeleteClientBindingsInTx(ctx, tx, tenantID, clientID)
			},
		})
		policies := signinpolicy.NewPostgresModule(b.db)
		b.stack.Applications = module.Repo
		b.stack.ApplicationAssignments = module.AssignmentRepo
		b.stack.ApplicationOrderings = module.OrderingRepo
		b.stack.ApplicationCategories = module.CategoryRepo
		b.stack.ApplicationIcons = module.IconStore
		b.stack.AppSignInPolicies = policies.ApplicationRepo
		b.stack.DefaultSignInPolicy = policies.DefaultRepo
		b.deps.Application = module
		b.deps.SignInPolicy = policies
	}
}

// WithProvisioning は Provisioning の管理 API と、接続・プロビジョニングタスクを読み直す保存先を配線する。
func WithProvisioning() Option {
	return func(b *builder) {
		if b.stack.ApplicationAssignments == nil {
			WithApplicationApi()(b)
		}
		b.stack.Provisioning = provisioning.NewPostgresModule(b.db)
		b.deps.Provisioning = b.stack.Provisioning
	}
}

// WithMcpMetadataHTTPClient は公開された MCP サーバーのメタデータの取得の通信を client へ向ける。
func WithMcpMetadataHTTPClient(client *http.Client) Option {
	return func(b *builder) { b.deps.OAuth2 = b.deps.OAuth2.WithMcpMetadataHTTPClient(client) }
}

type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("the MCP server is unreachable in tests")
}

func WithAdmissionBudget(budget support.AdmissionBudget) Option {
	return func(b *builder) { b.deps.Admission = budget }
}

// WithSaml は SAML の保存先と管理 API を配線する。
func WithSaml() Option {
	return func(b *builder) {
		b.deps.Saml = saml.NewPostgresModule(b.db)
		b.stack.SamlSPs = b.deps.Saml.SPRepo
		b.deps.FederationSigner = signingkeys.Module{KeyStore: b.stack.KeyStore}.FederationSigner()
	}
}

// WithWsFederation は WS-Federation の保存先を配線し、返信先を登録した RP を 1 つ置く。
// サインアウトはその RP を名指しで呼ぶので、登録が無いと入口そのものが無い。
func WithWsFederation() Option {
	return func(b *builder) {
		b.deps.WsFederation = wsfederation.NewPostgresModule(b.db)
		b.stack.WsFedRPs = b.deps.WsFederation.RPRepo
		now := pgtest.Now()
		if err := b.stack.WsFedRPs.Create(b.t.Context(), &wsfeddomain.WsFedRelyingParty{
			TenantID: tenancydomain.DefaultTenantID,
			Wtrealm:  WsFedRealm, ReplyURLs: []string{WsFedReplyURL},
			TokenType: wsfeddomain.TokenTypeSAML11,
			CreatedAt: now, UpdatedAt: now,
			ClaimPolicy: claimdomain.ClaimMappingPolicy{
				NameID: claimdomain.NameIdConfiguration{
					Format:          "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",
					SourceAttribute: "user_id",
				},
			},
		}); err != nil {
			b.t.Fatalf("seed WS-Federation relying party: %v", err)
		}
		if b.deps.FederationSigner == nil {
			b.deps.FederationSigner = signingkeys.Module{KeyStore: b.stack.KeyStore}.FederationSigner()
		}
	}
}

// WithRateLimiterOn は、スタックのデータベースを使うカウンターを配線する。
func WithRateLimiterOn(build func(postgres.DB) rlports.RateLimiter) Option {
	return func(b *builder) { b.deps.RateLimiter = build(b.db) }
}

// New は既定のテナントと利用者を持つスタックを建て、渡された option の配線を足す。
//
// 基盤が常に持つのはテナント、利用者、署名鍵、署名器、そして `Register` である。
// この 5 つはどの入口も前提にしていて、外しても呼び出し側が同じものを建て直すだけになる。
// スタックごとに PostgreSQL のデータベースを用意し、同じパッケージのテストから分離する。
func New(t *testing.T, options ...Option) *Stack {
	t.Helper()
	return newStack(t, pgtest.NewDatabase(t), options...)
}

func newStack(t *testing.T, db postgres.DB, options ...Option) *Stack {
	t.Helper()
	ctx := t.Context()
	created := pgtest.Now()

	keyStore := testing_keys.NewPostgresKeyStore(db)
	tenants := tenancy.NewPostgresModule(db).TenantRepo
	idmModule := idmanagement.NewPostgresModule(db).WithStopRevocation(sharedsignals.RecordStopInTx).WithPasswordHistory(authentication.PasswordHistoryWriterInTx)
	const otherTenantID = "00000000-0000-4000-8000-000000000103"
	provider, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	dataKeys, err := datakeys.NewPostgresModule(ctx, db, envelope_crypto.NewTinkEnvelopeCrypto(provider))
	if err != nil {
		t.Fatalf("compose data keys: %v", err)
	}
	for _, tenant := range []*tenancydomain.Tenant{
		{
			ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
			DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: created, UpdatedAt: created,
		},
		{
			ID: otherTenantID, Realm: OtherRealm,
			DisplayName: "Acme", Status: tenancydomain.TenantStatusActive, CreatedAt: created, UpdatedAt: created,
		},
	} {
		if err := testing_tenant.Put(ctx, tenants, tenant); err != nil {
			t.Fatalf("seed tenant %s: %v", tenant.Realm, err)
		}
		// 本番のテナントの作成と同じ SigningKeys の操作で、テナントの鍵の集合を始める。
		if err := (signingkeys.Module{KeyStore: keyStore}).ProvisionTenantKeys(ctx, tenant.ID, created); err != nil {
			t.Fatalf("seed tenant %s keys: %v", tenant.Realm, err)
		}
	}

	users := idmModule.UserRepo
	const otherAdminID = "00000000-0000-4000-8000-000000000104"
	type actorFixture struct{ id, tenantID, name string }
	actors := []actorFixture{
		{AdminUserID, tenancydomain.DefaultTenantID, "admin"},
		{UserID, tenancydomain.DefaultTenantID, "user"},
		{otherAdminID, otherTenantID, "admin"},
	}
	for _, actor := range actors {
		if err := testing_put.User(ctx, users, &userdomain.User{
			ID: actor.id, TenantID: actor.tenantID, PreferredUsername: actor.name,
			PasswordHash: "unused", Roles: []string{actor.name},
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
			CreatedAt: created, UpdatedAt: created,
		}); err != nil {
			t.Fatalf("seed user %s: %v", actor.name, err)
		}
	}
	groups := idmModule.GroupRepo

	signer := oauth2.NewJWTSigner(Issuer, keyStore)

	stack := &Stack{
		DB: db, Echo: echo.New(), Events: &EventLog{}, owner: t, otherAdminID: otherAdminID,
		Tenants: tenants, Users: users, UserAttributeSchemas: idmModule.AttrSchemaRepo, Groups: groups, KeyStore: keyStore, Signer: signer,
	}
	b := &builder{
		t: t, stack: stack, db: db, otherTenantID: otherTenantID,
		// 渡すのは module だけである。`Deps` は移行期の互換入力として `UserRepo`、
		// `KeyStore`、`TokenIssuer` を平置きでも受けるが、bootstrap は module しか設定
		// しない。互換入力を使うと、この基盤を共有する全テストが製品と違う経路の
		// 組み立てを観測することになる。
		deps: httpadapter.Deps{
			Issuer: Issuer, Contract: spec.CurrentRuntimeContract(),
			Emit:         stack.Events.Record,
			TenantRepo:   tenants,
			IdManagement: idmanagement.Module{UserRepo: users, GroupRepo: groups, AttrSchemaRepo: idmModule.AttrSchemaRepo},
			DataKeys:     dataKeys,
			SigningKeys:  signingkeys.Module{KeyStore: keyStore},
			OAuth2: oauth2.Module{TokenIssuer: signer, TokenIntrospector: signer}.
				// 接続先の登録は公開された MCP サーバーのメタデータを読む。テストを外へ出さないように通信を失敗させる。
				WithMcpMetadataHTTPClient(&http.Client{Transport: unreachableTransport{}}),
		},
	}
	for _, option := range options {
		option(b)
	}
	if b.deps.WsFederation.RPRepo != nil {
		// 本番の組み立てと同じく、Microsoft 365 のアプリの登録が Entra の連携を作れるようにする。
		if b.stack.Applications == nil {
			WithApplicationApi()(b)
		}
		if b.deps.Tenancy.QuotaRepo == nil {
			b.deps.Tenancy.QuotaRepo = tenancy.NewQuotaRepository(db)
			b.stack.Quotas = b.deps.Tenancy.QuotaRepo
		}
	}
	if b.deps.Sourcing.ScimRepo != nil {
		// 本番の sourcingModule と同じく、オプションがそろった後に所有者の操作と失効を接続する。
		lifecycle := idmanagement.LifecycleDeps{
			AttrSchemaRepo: b.deps.IdManagement.AttrSchemaRepo, QuotaRepo: b.deps.Tenancy.QuotaRepo,
			ConsentRepo: b.deps.OAuth2.ConsentRepo, RefreshStore: b.deps.OAuth2.RefreshStore,
			DeviceCodeStore: b.deps.OAuth2.DeviceCodeStore, ApprovalRequestStore: b.deps.OAuth2.ApprovalRequestStore,
			UserCredentials: b.deps.Authentication.UserCredentials(), TrustedDevices: b.deps.Authentication.UserDeviceRevoker(),
			ValidateInitialPassword: authentication.ValidateInitialPassword,
			PasswordHasher:          b.deps.Authentication.PasswordHasher,
		}
		if b.stack.Sessions != nil {
			lifecycle.SessionStore = b.stack.Sessions.Store
		}
		reactor := b.deps.SharedSignals.AgentRevocationReactor(b.deps.IdManagement.AgentRepo, b.deps.Emit)
		b.deps.Sourcing.UserLifecycle = b.deps.IdManagement.UserLifecycleCommands(lifecycle, func(event spec.DomainEvent) error {
			b.deps.Emit(event)
			return nil
		}, reactor, "scim")
	}
	httpadapter.Register(stack.Echo, b.deps)
	return stack
}

// RealmContext は middleware が組み立てるのと同じテナント文脈を返す。署名鍵も audience も
// テナントごとなので、この文脈を通さずに発行したトークンは製品が発行するものと別物になる。
func (s *Stack) RealmContext(t *testing.T, realm string) context.Context {
	t.Helper()
	tenant, err := s.Tenants.FindByRealm(context.Background(), realm)
	if err != nil || tenant == nil {
		t.Fatalf("realm %q: tenant=%v err=%v", realm, tenant, err)
	}
	prefix := "/realms/" + realm
	return tenantports.WithTenant(context.Background(), tenant, Issuer+prefix, prefix)
}

// TenantID はレルムに対応するテナント id を返す。
func (s *Stack) TenantID(t *testing.T, realm string) string {
	t.Helper()
	tenant, err := s.Tenants.FindByRealm(context.Background(), realm)
	if err != nil || tenant == nil {
		t.Fatalf("realm %q: tenant=%v err=%v", realm, tenant, err)
	}
	return tenant.ID
}

// IssueApiToken は管理コンソールと同じ Service を通して API アクセストークンを 1 本発行する。
// 発行のエンドポイントは対話セッション限定なので、テストは HTTP からトークンを作れない。
func (s *Stack) IssueApiToken(
	t *testing.T, realm string, scopes ...apitokendomain.Scope,
) (string, apitokendomain.Metadata) {
	t.Helper()
	if s.apiTokens == nil {
		t.Fatal("IssueApiToken には WithApiTokens が要る")
	}
	adminID := AdminUserID
	if realm == OtherRealm && s.otherAdminID != "" {
		adminID = s.otherAdminID
	}
	literal, metadata, err := s.apiTokens.Issue(
		s.RealmContext(t, realm), s.TenantID(t, realm), adminID, "testing_stack",
		apitokendomain.Scopes(scopes).Strings(), 1, "",
	)
	if err != nil {
		t.Fatalf("issue api token: %v", err)
	}
	return literal, metadata
}

// AdminSessionCookie は realm のテナントに属する管理者のログインセッションを作り、その
// セッション Cookie を返す。管理コンソールの操作は API トークンではなくこのセッションで
// 認証されるので、管理者を主語にする具体例は API トークンでは観測できない。
//
// セッションは製品と同じ SessionManager で作る。テナントの照合は Resolve が
// セッションのテナントと要求先テナントを比べて行うので、ここで作ったセッションは
// 作った realm の要求でだけ管理者として解決される。default 以外の realm には、その
// テナントに属する管理者を置く。利用者の保存先は id で引くため、id は realm ごとに変える。
func (s *Stack) AdminSessionCookie(t *testing.T, realm string) *http.Cookie {
	t.Helper()
	if s.Sessions == nil {
		t.Fatal("AdminSessionCookie には WithAuthorizationCodeFlow が要る")
	}
	userID := s.FixtureAdminID(realm)
	if realm != tenancydomain.DefaultRealm && userID != s.otherAdminID {
		now := time.Now().UTC()
		_ = testing_put.User(context.Background(), s.Users, &userdomain.User{
			ID: userID, TenantID: s.TenantID(t, realm), PreferredUsername: "admin",
			PasswordHash: "unused", Roles: []string{"admin"},
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
			CreatedAt: now, UpdatedAt: now,
		})
	}
	// 制御面の操作は MFA で成立した直近の認証を求める (REQ-SYSTEM-033)。管理者を主語にする
	// 具体例がその条件で止まらないよう、パスワードと TOTP で認証したセッションにする。
	authn, err := s.Sessions.Create(s.RealmContext(t, realm), userID, []string{"pwd", "otp"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("admin session for realm %q: %v", realm, err)
	}
	// 要求へ載せるときに送られるのは名前と値だけである。属性は製品が発行する
	// セッション Cookie にそろえておく。
	return &http.Cookie{
		Name: "__Secure-" + authentication.SessionCookie, Value: authn.SessionID,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
}

// FixtureAdminID は AdminSessionCookie が使う利用者の ID を返す。
func (s *Stack) FixtureAdminID(realm string) string {
	if realm == tenancydomain.DefaultRealm {
		return AdminUserID
	}
	if realm == OtherRealm && s.otherAdminID != "" {
		return s.otherAdminID
	}
	return AdminUserID + "@" + realm
}

// Introspect は `/introspect` へ 1 回問い合わせ、応答を復号して返す。
//
// クライアント認証は WithOAuth2Clients が seed する confidential クライアントで行う。
// トークンの状態を製品の入口から読むための経路であり、保存先を直接読むのとは別物である。
// 失効が記録にしか載らない管理発行トークンでは、この差が組み立ての正しさそのものになる。
func (s *Stack) Introspect(t *testing.T, realm, token string) map[string]any {
	t.Helper()
	form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
	request := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, Issuer+"/realms/"+realm+"/introspect",
		strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(s.FixtureClientID(realm, ResourceServerClientID), ResourceServerSecret)
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("introspect status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("introspect body %s: %v", recorder.Body.String(), err)
	}
	return body
}

// Browser はブラウザー経由の認可を 1 本通すための、cookie を持つクライアントである。
//
// `s.Echo.ServeHTTP` を直接呼ぶ形にしないのは、この経路が cookie に依存しているため
// である。認可トランザクション、CSRF、ログインセッションの 3 つが cookie で運ばれ、
// 手で付け替える fixture は「どの cookie を運ぶか」を毎回書き直すことになる。
type Browser struct {
	base     string
	clientID string
	client   *http.Client
}

// FixtureClientID は WithOAuth2Clients または WithBrowserFlow が realm に登録したクライアントの ID を返す。
func (s *Stack) FixtureClientID(realm, clientID string) string {
	if realm == OtherRealm && s.otherAdminID != "" {
		return clientID + "-" + OtherRealm
	}
	return clientID
}

// Browser は realm の入口を指す browser を返す。スタックごとに 1 つの HTTP サーバーを
// 立て、テストの終了で閉じる。
func (s *Stack) Browser(t *testing.T, realm string) *Browser {
	t.Helper()
	if s.server == nil {
		s.server = httptest.NewServer(s.Echo)
		s.owner.Cleanup(s.server.Close)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &Browser{
		base: s.server.URL + "/realms/" + realm, clientID: s.FixtureClientID(realm, BrowserClientID),
		client: &http.Client{
			Jar: jar,
			// リダイレクトは追わない。Location そのものが観測対象だからである。
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// AuthorizationQuery は 1 本通る認可リクエストを返す。個々のテストはここから 1 か所だけを
// 崩す。崩していない事例が通ることを対照に置けるので、拒否の理由が崩した 1 か所であると
// 読める。
func AuthorizationQuery(verifier string, overrides map[string]string) url.Values {
	challenge := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"client_id":             {BrowserClientID},
		"redirect_uri":          {BrowserRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"state":                 {"opaque-state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	for key, value := range overrides {
		if value == "" {
			query.Del(key)
			continue
		}
		query.Set(key, value)
	}
	return query
}

// Authorize は `/authorize` を 1 回叩く。応答は閉じずに返すので、呼び出し側が
// Location も本文も読める。
func (b *Browser) Authorize(t *testing.T, query url.Values) *http.Response {
	t.Helper()
	return b.AuthorizeRawQuery(t, query.Encode())
}

// AuthorizeRawQuery は問い合わせの文字列をそのまま送る。url.Values.Encode はキーを並べ替えるので、
// パラメーターの順序に依存しないことを確かめる要求は、この入口でしか作れない。
func (b *Browser) AuthorizeRawQuery(t *testing.T, rawQuery string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, b.base+"/authorize?"+rawQuery, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// AuthorizePost は `/authorize` へ本文つきの POST を 1 回送る。rawQuery が空でなければ
// 問い合わせ文字列として添えるので、POST が本文だけを読むことを確かめられる。
func (b *Browser) AuthorizePost(t *testing.T, contentType, body, rawQuery string) *http.Response {
	t.Helper()
	target := b.base + "/authorize"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", contentType)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST /authorize: %v", err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// AuthorizeForm は認可要求をフォームの本文で `/authorize` へ POST する（OIDC Core §3.1.2.1）。
func (b *Browser) AuthorizeForm(t *testing.T, form url.Values) *http.Response {
	t.Helper()
	return b.AuthorizePost(t, "application/x-www-form-urlencoded", form.Encode(), "")
}

// Transaction は現在の認可トランザクションを返す。`kind` が login と consent のどちらで
// あるかが、同意画面を出し分ける規則の観測点になる。
func (b *Browser) Transaction(t *testing.T) map[string]any {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, b.base+"/api/auth/transaction", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("GET /api/auth/transaction: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auth/transaction status=%d body=%s", response.StatusCode, raw)
	}
	transaction := map[string]any{}
	if err := json.Unmarshal(raw, &transaction); err != nil {
		t.Fatalf("transaction が JSON ではない body=%s: %v", raw, err)
	}
	return transaction
}

// Get は browser の cookie を載せて realm 配下の path を GET し、状態行と復号した本文を
// 返す。既存セッションが認証必須 API を通るかどうかは、この経路でしか観測できない。
func (b *Browser) Get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, b.base+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

// SignIn はトランザクションの利用者を認証する。
func (b *Browser) SignIn(t *testing.T, username, password string) map[string]any {
	t.Helper()
	transaction := b.Transaction(t)
	csrf, _ := transaction["csrf_token"].(string)
	return b.postJSON(t, "/api/auth/login", csrf,
		map[string]string{"username": username, "password": password})
}

// TrustedProxyIP はテスト基盤の転送ヘッダーに付ける、信頼する代理のアドレスである。
const TrustedProxyIP = "10.0.0.1"

// SignInAttempt は SignIn と同じ要求を送り、拒否された応答もそのまま返す。
// 流量制限と失敗回数の具体例は、成立しない応答そのものが観測対象である。
// clientIP が空でなければ、信頼する代理を 1 つ挟んだ連なりとしてその値を名乗る。
func (b *Browser) SignInAttempt(
	t *testing.T, username, password, clientIP string,
) (int, map[string]any) {
	t.Helper()
	transaction := b.Transaction(t)
	csrf, _ := transaction["csrf_token"].(string)
	forwardedFor := ""
	if clientIP != "" {
		forwardedFor = clientIP + ", " + TrustedProxyIP
	}
	return b.postJSONAttempt(t, "/api/auth/login", csrf, forwardedFor,
		map[string]string{"username": username, "password": password})
}

// SignInAttemptForwardedFor は転送ヘッダーの連なりをそのまま送る。
func (b *Browser) SignInAttemptForwardedFor(t *testing.T, username, password, forwardedFor string) (int, map[string]any) {
	t.Helper()
	transaction := b.Transaction(t)
	csrf, _ := transaction["csrf_token"].(string)
	return b.postJSONAttempt(t, "/api/auth/login", csrf, forwardedFor,
		map[string]string{"username": username, "password": password})
}

// Consent は同意画面の判断を送り、リダイレクト先を返す。
func (b *Browser) Consent(t *testing.T, action string) string {
	t.Helper()
	transaction := b.Transaction(t)
	csrf, _ := transaction["csrf_token"].(string)
	result := b.postJSON(t, "/api/auth/consent", csrf, map[string]string{"action": action})
	redirect, _ := result["redirect_to"].(string)
	if redirect == "" {
		t.Fatalf("同意の応答がリダイレクト先を運んでいない: %v", result)
	}
	return redirect
}

// AuthorizationCode は `/authorize` からログインと同意までを通し、発行された認可コードを
// 返す。2 つ目の戻り値はリダイレクト先そのもので、`state` や `iss` の観測に使う。
func (b *Browser) AuthorizationCode(t *testing.T, query url.Values) (string, *url.URL) {
	t.Helper()
	_ = b.Authorize(t, query).Body.Close()
	b.SignIn(t, "user", UserPassword)
	redirect, err := url.Parse(b.Consent(t, "allow"))
	if err != nil {
		t.Fatalf("リダイレクト先を URL として読めない: %v", err)
	}
	code := redirect.Query().Get("code")
	if code == "" {
		t.Fatalf("リダイレクト先が認可コードを運んでいない: %s", redirect)
	}
	return code, redirect
}

// ExchangeCode は認可コードを `/token` で交換し、状態行と復号した本文を返す。
func (b *Browser) ExchangeCode(t *testing.T, code, verifier string) (int, map[string]any) {
	t.Helper()
	return b.PostToken(t, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {BrowserRedirectURI},
	})
}

// UserInfo は `/userinfo` へ、アクセストークンを Authorization ヘッダーの Bearer で送る。
// method は GET か POST で、OIDC Core §5.3 はどちらも受け付けることを求める。
func (b *Browser) UserInfo(t *testing.T, method, accessToken string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, b.base+"/userinfo", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("%s /userinfo: %v", method, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

// PostToken は `/token` へフォームを 1 通送る。クライアント認証は WithBrowserFlow が
// seed した confidential クライアントで行う。
func (b *Browser) PostToken(t *testing.T, form url.Values) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, b.base+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(b.clientID, BrowserClientSecret)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

func (b *Browser) postJSON(t *testing.T, path, csrf string, payload any) map[string]any {
	t.Helper()
	status, result := b.postJSONAttempt(t, path, csrf, "", payload)
	if status != http.StatusOK {
		t.Fatalf("POST %s status=%d body=%v", path, status, result)
	}
	return result
}

// postJSONAttempt は成立しない応答も返す。csrf を空にすると二重送信が成立しない要求になる。
func (b *Browser) postJSONAttempt(
	t *testing.T, path, csrf, forwardedFor string, payload any,
) (int, map[string]any) {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return b.postBody(t, path, csrf, forwardedFor, encoded)
}

// PostRawJSON は body をそのまま送る。不正な JSON のように、値として組み立てられない
// body を渡すための入口である。json.Marshal を通す postJSONAttempt では、復号が失敗する
// 要求そのものを作れない。
func (b *Browser) PostRawJSON(t *testing.T, path, csrf, body string) (int, map[string]any) {
	t.Helper()
	return b.postBody(t, path, csrf, "", []byte(body))
}

func (b *Browser) postBody(
	t *testing.T, path, csrf, forwardedFor string, encoded []byte,
) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, b.base+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		request.Header.Set("X-Csrf-Token", csrf)
	}
	request.Header.Set("Origin", Issuer)
	if forwardedFor != "" {
		request.Header.Set("X-Forwarded-For", forwardedFor)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	result := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &result)
	}
	return response.StatusCode, result
}

// SignInWithBadCSRF は CSRF の二重送信が成立しないログイン要求を送る。
func (b *Browser) SignInWithBadCSRF(t *testing.T, username, password string) (int, map[string]any) {
	t.Helper()
	_ = b.Transaction(t)
	return b.postJSONAttempt(t, "/api/auth/login", "tampered-csrf-token", "",
		map[string]string{"username": username, "password": password})
}

// SessionCookie は browser が保持しているセッション Cookie の値を返す。無ければ空文字。
func (b *Browser) SessionCookie(t *testing.T) string {
	t.Helper()
	base, err := url.Parse(b.base)
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range b.client.Jar.Cookies(base) {
		if cookie.Name == "__Secure-"+authentication.SessionCookie {
			return cookie.Value
		}
	}
	return ""
}

// PushAuthorizationRequest は `/par` へクライアント認証付きで 1 回送り、状態行と
// 復号した本文を返す。事前送信は認可の前段なので、browser の cookie は関係しない。
func (b *Browser) PushAuthorizationRequest(t *testing.T, query url.Values) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, b.base+"/par", strings.NewReader(query.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(b.clientID, BrowserClientSecret)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST /par: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

// WithBackedAdminWrites は、ほかの option が結ばない書き込みの保存先を製品と同じ形で結ぶ。
// クライアントの削除、通知の受信設定、サインインと利用者のリスク、CSV の取り込み、監査エクスポートが対象で、WithAudit の後に指定する。
// 結ばないと、これらの経路は入力を読む前に「未配線」の応答を返す。
func WithBackedAdminWrites() Option {
	return func(b *builder) {
		b.deps.OAuth2 = b.deps.OAuth2.WithPostgresClientDeletion(b.db, oauth2.PostgresClientDeletionParticipants{
			DeleteBindingsInTx: idmanagement.DeleteClientBindingsInTx, QuotaInTx: tenancy.QuotaRepositoryInTx,
		})
		stores := b.authnStores()
		b.deps.Authentication.NotificationPreferenceRepo = stores.NotificationPreferenceRepo
		b.deps.Authentication.SignInRiskRepo = stores.SignInRiskRepo
		b.deps.Authentication.UserRiskRepo = stores.UserRiskRepo
		idm := idmanagement.NewPostgresModule(b.db)
		b.deps.IdManagement.CSVArtifacts = idm.CSVArtifacts
		b.deps.IdManagement.RoleDefinitions = idm.RoleDefinitions
		b.deps.IdManagement = b.deps.IdManagement.WithPostgresImports(b.db, idmanagement.PostgresImportDeps{
			QuotasInTx: tenancy.QuotaRepositoryInTx, AuditInTx: audit.RecordWriterInTxCapturing(nil),
			HistoryInTx: authentication.PasswordHistoryWriterInTx,
		})
		module := jobs.NewPostgresModule(b.db)
		quotas := tenancy.NewQuotaRepository(b.db)
		module.Enqueuer = jobs.NewEnqueuer(module.Repo, quotas, b.deps.Emit)
		module.Canceler = jobs.NewCanceler(module.Repo, quotas, b.deps.Emit)
		b.deps.Jobs = module
	}
}
