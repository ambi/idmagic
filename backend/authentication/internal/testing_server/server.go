// Package testing_server は、Authentication の経路だけを、組み立て地点と同じ Echo の設定で
// 組み立てるテスト用の部品である。
//
// Authentication 以外のモジュールの経路は組み立てない。相手のモジュールのポートは、
// docs/development/testing.md の「組み立て地点のテスト」に従い、保存先なら所有するモジュールの
// メモリ実装を、判断や作用だけのポートなら決まった結果を返すダブルを渡す。
// セッションの失効が OAuth2 のトークンまで届くこと、ログインが認可要求を続けることのように、
// ほかのモジュールと結線した振る舞いは組み立て地点のテストが確かめる。
package testing_server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/backend/authentication"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	signinports "github.com/ambi/idmagic/backend/authentication/signin/ports"
	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	"github.com/ambi/idmagic/backend/shared/notification/template"
	"github.com/ambi/idmagic/backend/shared/spec"
	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
	"github.com/ambi/idmagic/backend/tenancy"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// DefaultIssuer は、Server の Issuer が空のときの発行者である。
const DefaultIssuer = "http://idp.test"

// Server は、Authentication の経路だけを組み立てる入力である。
type Server struct {
	support.Deps

	// Module は Authentication が所有する保存先と部品である。SessionManager が nil で SessionStore が
	// あれば、その保存先で SessionManager を作る。AuthnResolver が nil なら SessionManager を使う。
	Module     authentication.Module
	TenantRepo tenantports.TenantRepository
	// Routes は、経路が共通基盤とほかのモジュールから受け取る依存である。Deps、Authenticator、
	// TenantRepo は New が埋める。Notifier が nil で EmailSender があれば、組み立て地点と同じく
	// 通知テンプレートのカタログを通して送る。
	Routes authentication.RouteDeps
	// Identities は、管理 API とアカウント API に提示するアクセストークンと API アクセストークンである。
	// nil ならトークンは認証されない。
	Identities *testing_http.Identities
	// SessionTokens は、ログインセッションの失効に伴う OAuth2 のトークンの失効の依頼を記録する。
	// nil なら New が作る。
	SessionTokens *SessionTokens
	// Authorizations は、ログインが認証を終えたあとに続ける認可要求である。nil なら、認可要求の
	// ないログインとして扱う。
	Authorizations signinports.PendingAuthorizations
	// ProvisionUser は、外部の IdP で初めてログインした利用者を作る。nil なら作らずに失敗する。
	ProvisionUser func(context.Context, authentication.FederatedClaims, time.Time) (*userdomain.User, error)
}

// New は、Authentication の経路だけを載せたサーバーを返す。
func New(s *Server) *echo.Echo {
	deps := s.Deps
	if deps.Issuer == "" {
		deps.Issuer = DefaultIssuer
	}
	if deps.Contract == nil {
		deps.Contract = spec.CurrentRuntimeContract()
	}
	if deps.Emit == nil {
		deps.Emit = func(spec.DomainEvent) {}
	}
	module := s.Module
	if module.SessionManager == nil && module.SessionStore != nil {
		module.SessionManager = module.NewSessionManager()
	}
	if module.AuthnResolver == nil && module.SessionManager != nil {
		module.AuthnResolver = module.SessionManager
	}

	authenticator := &support.Authenticator{
		Sessions:   module.SessionAuthentications(),
		Privileged: module.PrivilegedAuthentications(),
	}
	if s.Routes.UserRepo != nil {
		// 主体とロールは、組み立て地点と同じく IdManagement の User から引く。
		authenticator.Principals = idmanagement.Module{UserRepo: s.Routes.UserRepo}.Principals()
	}
	if s.Identities != nil {
		authenticator.AccessTokens = s.Identities
		authenticator.ApiTokens = s.Identities
	}

	routes := s.Routes
	routes.Deps = deps
	routes.Authenticator = authenticator
	routes.TenantRepo = s.TenantRepo
	if routes.Notifier == nil && routes.EmailSender != nil {
		routes.Notifier = &template.Notifier{Sender: routes.EmailSender}
	}
	if s.SessionTokens == nil {
		s.SessionTokens = &SessionTokens{}
	}
	authorizations := s.Authorizations
	if authorizations == nil {
		authorizations = NoPendingAuthorizations{}
	}
	provisionUser := s.ProvisionUser
	if provisionUser == nil {
		provisionUser = refuseProvisioning
	}

	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		module.RegisterRoutes(g, routes, s.SessionTokens, authorizations)
		module.RegisterFederationRoutes(g, routes, provisionUser)
	})
}

// CSRF は、default テナントのブラウザーの要求が提示する double-submit の CSRF トークンと
// Cookie の組を返す。照合は Cookie とヘッダーを比べるだけなので、発行の経路を通らずに組を作る。
func CSRF() (string, *http.Cookie) {
	const token = "authentication-csrf-token"
	return token, &http.Cookie{
		Name: support.CSRFCookie, Value: token, Path: "/realms/default",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

// SessionTokens は、ログインセッションの失効に伴う OAuth2 のトークンの失効の依頼を記録する。
// 依頼を受けたトークンを失効させる規則は OAuth2 のテストが、二つを結線した振る舞いは
// 組み立て地点のテストが確かめる。
type SessionTokens struct {
	mu      sync.Mutex
	revoked []string
}

// RevokeTokensBySid は、失効を依頼されたログインセッションの ID を記録する。
func (s *SessionTokens) RevokeTokensBySid(_ context.Context, sid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revoked = append(s.revoked, sid)
	return nil
}

// Revoked は、トークンの失効を依頼されたログインセッションの ID を依頼の順に返す。
func (s *SessionTokens) Revoked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.revoked)
}

// NoPendingAuthorizations は、どの要求にも続ける認可要求がないとする。ログインは return_to の
// 経路で終わる。
type NoPendingAuthorizations struct{}

// Find は signinports.PendingAuthorizations を満たす。
func (NoPendingAuthorizations) Find(*echo.Context) (signinports.Authorization, error) {
	return nil, &signinports.AuthorizationUnavailableError{Reason: "no authorization transaction is available"}
}

// PendingAuthorization は、どの要求にも同じ認可要求を返し、ログインがそれを続けた回数を記録する。
// Requirement はテナントのデフォルトのポリシーに委ねる条件を返す。認可を続けると 204 を書く。
// 認可要求の検証と応答の規則は OAuth2 のテストが、ログインと結線した振る舞いは組み立て地点の
// テストが確かめる。
type PendingAuthorization struct {
	Client string

	mu        sync.Mutex
	continued int
}

// Find は signinports.PendingAuthorizations を満たす。
func (a *PendingAuthorization) Find(*echo.Context) (signinports.Authorization, error) { return a, nil }

// ClientID は signinports.Authorization を満たす。
func (a *PendingAuthorization) ClientID() string { return a.Client }

// Requirement は signinports.Authorization を満たす。
func (*PendingAuthorization) Requirement(*echo.Context, *authdomain.AuthenticationContext) (signinports.SignInRequirement, error) {
	return signinports.SignInRequirement{TenantDefault: true}, nil
}

// EnrollmentPolicy は signinports.Authorization を満たす。登録の方針を持たない。
func (*PendingAuthorization) EnrollmentPolicy(*echo.Context, string) (*policydomain.MfaEnrollmentPolicy, error) {
	return nil, nil //nolint:nilnil // 方針を持たないことを nil で表す。
}

// DeniedRedirect は signinports.Authorization を満たす。
func (*PendingAuthorization) DeniedRedirect(*echo.Context, string, string) (string, error) {
	return "/denied", nil
}

// ContinueAfterPassword は signinports.Authorization を満たす。
func (a *PendingAuthorization) ContinueAfterPassword(c *echo.Context, _ *authdomain.AuthenticationContext) error {
	return a.markContinued(c)
}

// ContinueAfterSecondFactor は signinports.Authorization を満たす。
func (a *PendingAuthorization) ContinueAfterSecondFactor(c *echo.Context, _ *authdomain.AuthenticationContext) error {
	return a.markContinued(c)
}

// Continued は、ログインが認可を続けた回数を返す。
func (a *PendingAuthorization) Continued() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.continued
}

func (a *PendingAuthorization) markContinued(c *echo.Context) error {
	a.mu.Lock()
	a.continued++
	a.mu.Unlock()
	return c.NoContent(http.StatusNoContent)
}

var errProvisioningUnavailable = errors.New("testing_server: federated user provisioning is not configured")

func refuseProvisioning(context.Context, authentication.FederatedClaims, time.Time) (*userdomain.User, error) {
	return nil, errProvisioningUnavailable
}
