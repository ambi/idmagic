// Package testing_server は、Authentication の経路だけを、組み立て地点と同じ Echo の設定で
// 組み立てるテスト用の部品である。
//
// Authentication 以外のモジュールの経路は組み立てない。相手のモジュールのポートは、
// docs/development/testing-http.md の「組み立て地点のテスト」に従い、保存先なら所有するモジュールの
// PostgreSQL の実装を、判断や作用だけのポートなら決まった結果を返すダブルを渡す。
// セッションの失効が OAuth2 のトークンまで届くこと、ログインが認可要求を続けることのように、
// ほかのモジュールと結線した振る舞いは組み立て地点のテストが確かめる。
//
// このパッケージは `_test.go` ではないので、ほかのモジュールの非公開のパッケージを import すると、
// モジュール間の依存として数えられる。テナントの解決と主体の引き当てのように、ほかのモジュールの
// 部品が要るものは欄で受け取り、各テストパッケージの `_test.go` が渡す。
package testing_server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/notification/template"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// DefaultIssuer は、Server の Issuer が空のときの発行者である。
const DefaultIssuer = "http://idp.test"

// TenantMiddleware は、Tenancy の HTTPMiddleware と同じ形の、テナントの解決である。
type TenantMiddleware func(issuer, baseDomain string) (host, path echo.MiddlewareFunc)

// Server は、Authentication の経路だけを組み立てる入力である。
type Server struct {
	support.Deps

	// Tenants は TenantRepo のテナントを要求から解決する。必須である。
	Tenants TenantMiddleware
	// Principals は主体とロールの引き当てである。組み立て地点と同じく IdManagement の User から引く
	// 部品を渡す。nil なら、セッションとトークンの主体は解決されない。
	Principals support.PrincipalDirectory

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
		Principals: s.Principals,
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

	if s.Tenants == nil {
		panic("testing_server: Server.Tenants is required")
	}
	hostTenant, pathTenant := s.Tenants(deps.Issuer, deps.TenantBaseDomain)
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

var errProvisioningUnavailable = errors.New("testing_server: federated user provisioning is not configured")

func refuseProvisioning(context.Context, authentication.FederatedClaims, time.Time) (*userdomain.User, error) {
	return nil, errProvisioningUnavailable
}
