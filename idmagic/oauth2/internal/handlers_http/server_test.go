package handlers_http_test

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// serverDeps は、OAuth2 の経路だけを組み立てる入力である。
//
// OAuth2 以外のモジュールの経路は組み立てない。相手のモジュールのポートは、保存先なら所有する
// モジュールの保存先の実装を、判断なら決まった判断を返すダブルを渡す。ほかのモジュールと結線した
// 振る舞いは、組み立て地点のテストが確かめる。
type serverDeps struct {
	support.Deps

	OAuth2     oauth2.Module
	TenantRepo tenantports.TenantRepository
	// Tenancy は割り当て量の保存先だけを使う。
	Tenancy tenancy.Module
	// IdManagement は User、Agent、属性スキーマの保存先だけを使う。UserRepo が nil なら
	// 上の UserRepo を使う。
	IdManagement idmanagement.Module
	UserRepo     userports.UserRepository
	// AuthnResolver は、認可要求が読むログインセッションであり、管理 API とアカウント API の
	// 要求を認証するセッションでもある。組み立て地点の Authentication と同じく、一つの解決器が両方を担う。
	AuthnResolver authdomain.AuthenticationContextResolver
	KeyStore      signingports.KeyStore
	// TokenIssuer と TokenIntrospector は、OAuth2 の同じ名前のフィールドが nil のときに使う。
	TokenIssuer       oauthports.TokenIssuer
	TokenIntrospector oauthports.TokenIntrospector
	// ApplicationGate が nil なら、どのクライアントも許可する。
	ApplicationGate oauth2ApplicationGate
	// SignIn が nil なら、テナントのデフォルトのポリシーも第二要素も持たないサインインの手順を使う。
	SignIn signInSteps
	// LoginSessions はログアウトが終わらせるログインセッションである。nil ならセッションを持たない。
	LoginSessions loginSessions
	// RelationChecker は接続先の割当の確認である。permittedRelations を渡す。nil なら確かめない。
	RelationChecker accessports.RelationChecker
	// ApiTokens は管理 API が受ける API アクセストークンと、その主体である。発行と検証は ApiTokens
	// モジュールが持つので、置いたトークンをそのまま受けるダブルを渡す。nil なら、Bearer は OAuth2 の
	// アクセストークンとして読み、API アクセストークンは受けない。
	ApiTokens *testing_http.Identities
}

// unreachableMcpServers は、接続先の登録がメタデータを読みに行く通信をすべて失敗させる。テストを外へ出さない。
func unreachableMcpServers() *http.Client {
	return &http.Client{Transport: mcpServerTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("the MCP server is unreachable in tests")
	})}
}

// oauth2ApplicationGate は、OAuth2 が受け取る Application のアクセスの判定である。
type oauth2ApplicationGate interface {
	EvaluateApplicationAccess(
		ctx context.Context, tenantID string, bindingType appdomain.ApplicationProtocolType,
		bindingKey, sub string, authn policydomain.SignInAuthentication, clientIP string,
	) (appdomain.ApplicationAccessDecision, error)
}

// signInSteps は、認可エンドポイントが既存のセッションに追加の認証を求める Authentication の手順である。
type signInSteps interface {
	EnforceTenantDefault(c *echo.Context, authn *authdomain.AuthenticationContext, allowChallenge bool) (bool, error)
	PendingPath(c *echo.Context, authn *authdomain.AuthenticationContext) string
	CanUseTOTP(c *echo.Context, sub string) bool
	SecondFactorMethods(c *echo.Context, sub string) []string
	RequireSecondFactor(ctx context.Context, c *echo.Context, sessionID string) (*authdomain.AuthenticationContext, error)
	RequirePasswordChange(ctx context.Context, authn *authdomain.AuthenticationContext) (bool, error)
	PendingStep(c *echo.Context, authn *authdomain.AuthenticationContext) (kind string, methods []string, canRememberDevice bool)
	ValidReturnTo(c *echo.Context, returnTo string) bool
	CompleteSignIn(c *echo.Context, user *userdomain.User, authn *authdomain.AuthenticationContext, clientID string, at time.Time) (string, error)
}

// loginSessions は、ログアウトが読む Authentication のログインセッションである。
type loginSessions interface {
	SessionIDFromCookie(ctx context.Context, cookieHeader string) string
	Owner(ctx context.Context, sid string) (sub string, ok bool, err error)
	End(ctx context.Context, sid, issuer string, now time.Time) (subject string, found bool, err error)
}

// registerOAuth2Server は、組み立て地点と同じ Echo の設定とテナントの解決の上に、OAuth2 の経路だけを載せる。
func registerOAuth2Server(e *echo.Echo, d serverDeps) {
	module := d.OAuth2
	if module.TokenIssuer == nil {
		module.TokenIssuer = d.TokenIssuer
	}
	if module.TokenIntrospector == nil {
		module.TokenIntrospector = d.TokenIntrospector
	}
	idm := d.IdManagement
	if idm.UserRepo == nil {
		idm.UserRepo = d.UserRepo
	}
	gate := d.ApplicationGate
	if gate == nil {
		gate = fixedApplicationGate{decision: appdomain.ApplicationAccessDecision{Allowed: true}}
	}
	steps := d.SignIn
	if steps == nil {
		steps = noSignInSteps{}
	}

	authenticator := &support.Authenticator{Sessions: resolvedSessions{resolver: d.AuthnResolver}}
	if module.TokenIntrospector != nil {
		authenticator.AccessTokens = module.ResourceAccessTokens(idm.AgentRepo, nil, idm.UserRepo, nil, nil)
	}
	if idm.UserRepo != nil {
		authenticator.Principals = idm.Principals()
	}
	if d.ApiTokens != nil {
		authenticator.AccessTokens = d.ApiTokens
		authenticator.ApiTokens = d.ApiTokens
		authenticator.Principals = d.ApiTokens
	}

	routes := oauth2.RouteDeps{
		Deps:                      d.Deps,
		Authenticator:             authenticator,
		ApplicationGate:           gate,
		ApplicationUse:            assignedApplicationUse{},
		ClientDisplayNameResolver: clientNames{module: module},
		KeyStore:                  d.KeyStore,
		TenantRepo:                d.TenantRepo,
		UserRepo:                  idm.UserRepo,
		AgentRepo:                 idm.AgentRepo,
		AttrSchemaRepo:            idm.AttrSchemaRepo,
		QuotaRepo:                 d.Tenancy.QuotaRepo,
		BuiltinResource: oauth2.BuiltinResource{
			Scopes:             apitokendomain.AllScopes(),
			RevocationClientID: apitokendomain.BuiltinClientID,
		},
		AuthnResolver:    d.AuthnResolver,
		RelationChecker:  d.RelationChecker,
		SignIn:           steps,
		WorkloadVerifier: module.WorkloadVerifier,
	}
	// nil のインターフェースの値だけを渡し、nil を包んだ値で確認をすり抜けさせない。
	if d.LoginSessions != nil {
		routes.LoginSessions = d.LoginSessions
	}

	support.ConfigureServer(e, support.ServerConfig{Contract: d.Contract})
	hostTenant, pathTenant := tenancy.Module{TenantRepo: d.TenantRepo}.HTTPMiddleware(d.Issuer, d.TenantBaseDomain)
	support.RegisterTenantRoutes(e, hostTenant, pathTenant, func(g *echo.Group) { module.RegisterRoutes(g, routes) })
}

// fixedApplicationGate は、Application のアクセスの判定として決まった判断を返す。
// 割り当てとサインインポリシーから判断を導く規則は Application のテストが、その判断が
// 認可要求に効く結線は組み立て地点のテストが確かめる。
type fixedApplicationGate struct {
	decision appdomain.ApplicationAccessDecision
}

func (g fixedApplicationGate) EvaluateApplicationAccess(
	context.Context, string, appdomain.ApplicationProtocolType, string, string, policydomain.SignInAuthentication, string,
) (appdomain.ApplicationAccessDecision, error) {
	return g.decision, nil
}

// assignedApplicationUse は、どのクライアントにも有効な Application が関連付き、利用者に割り当ててある状態を返す。
// 関連付けのないクライアントの拒否は、組み立て地点のテストが確かめる (REQ-OAUTH2-147)。
type assignedApplicationUse struct{}

func (assignedApplicationUse) AllowsContinuedUse(context.Context, string, appdomain.ApplicationProtocolType, string, string) (bool, error) {
	return true, nil
}

func (assignedApplicationUse) BoundApplicationActive(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return true, nil
}

func (assignedApplicationUse) HasApplication(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return true, nil
}

// clientNames は、同意と承認の画面に出すクライアントの表示名を、クライアントの名前から引く。
// Application のアプリ名で補う規則は Application のテストが確かめる。
type clientNames struct {
	module oauth2.Module
}

func (n clientNames) Resolve(ctx context.Context, tenantID, clientID string) string {
	if n.module.ClientRepo == nil {
		return clientID
	}
	client, err := n.module.ClientRepo.FindByID(ctx, tenantID, clientID)
	if err != nil || client == nil || client.ClientName == nil || *client.ClientName == "" {
		return clientID
	}
	return *client.ClientName
}

func (n clientNames) ResolveAll(ctx context.Context, tenantID string, clientIDs []string) map[string]string {
	names := make(map[string]string, len(clientIDs))
	for _, clientID := range clientIDs {
		names[clientID] = n.Resolve(ctx, tenantID, clientID)
	}
	return names
}

// noSignInSteps は、テナントのデフォルトのポリシーも第二要素も持たない Authentication の手順である。
// 追加の認証の判断と照合は Authentication が持ち、認可要求と結線した振る舞いは組み立て地点のテストが確かめる。
type noSignInSteps struct{}

func (noSignInSteps) EnforceTenantDefault(*echo.Context, *authdomain.AuthenticationContext, bool) (bool, error) {
	return false, nil
}

func (noSignInSteps) PendingPath(*echo.Context, *authdomain.AuthenticationContext) string { return "" }

func (noSignInSteps) CanUseTOTP(*echo.Context, string) bool { return false }

func (noSignInSteps) SecondFactorMethods(*echo.Context, string) []string { return nil }

func (noSignInSteps) RequireSecondFactor(context.Context, *echo.Context, string) (*authdomain.AuthenticationContext, error) {
	return nil, nil //nolint:nilnil // 第二要素を持たないので、待ちにするセッションはない。
}

func (noSignInSteps) RequirePasswordChange(context.Context, *authdomain.AuthenticationContext) (bool, error) {
	return false, nil
}

func (noSignInSteps) PendingStep(*echo.Context, *authdomain.AuthenticationContext) (string, []string, bool) {
	return "", nil, false
}

func (noSignInSteps) ValidReturnTo(*echo.Context, string) bool { return false }

func (noSignInSteps) CompleteSignIn(*echo.Context, *userdomain.User, *authdomain.AuthenticationContext, string, time.Time) (string, error) {
	return "", nil
}

// resolvedSessions は、管理 API とアカウント API の要求を、AuthnResolver が解決するログインセッションで認証する。
type resolvedSessions struct {
	resolver authdomain.AuthenticationContextResolver
}

func (s resolvedSessions) ResolveSession(ctx context.Context, header http.Header) (support.Authentication, error) {
	if s.resolver == nil {
		return nil, nil //nolint:nilnil // 解決器がなければ Cookie は未認証のまま。
	}
	authn, err := s.resolver.Resolve(ctx, authdomain.HTTPHeadersAdapter{H: header})
	if err != nil || authn == nil {
		// nil の *AuthenticationContext を包むと、呼び出し元の nil 判定を素通りする。
		return nil, err
	}
	return authn, nil
}

func (resolvedSessions) EndSession(context.Context, string) error { return nil }
