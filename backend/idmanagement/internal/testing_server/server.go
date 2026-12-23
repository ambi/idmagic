// Package testing_server は、IdManagement の経路だけを、組み立て地点と同じ Echo の設定で
// 組み立てるテスト用の部品である。
//
// IdManagement 以外のモジュールの経路は組み立てない。相手のモジュールのポートは、
// docs/development/testing.md の「組み立て地点のテスト」に従い、保存先なら所有するモジュールの
// メモリ実装を、判断や作用だけのポートなら決まった結果を返すダブルを渡す。
// User を止めたときの失効、完全削除が Authentication の資格情報へ届くことのように、ほかの
// モジュールと結線した振る舞いは組み立て地点のテストが確かめる。
package testing_server

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/backend/authentication"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	"github.com/ambi/idmagic/backend/idmanagement"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	"github.com/ambi/idmagic/backend/shared/notification/template"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/tenancy"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// DefaultIssuer は、Server の Issuer が空のときの発行者である。
const DefaultIssuer = "http://idp.test"

// Server は、IdManagement の経路だけを組み立てる入力である。
type Server struct {
	support.Deps

	Module     idmanagement.Module
	TenantRepo tenantports.TenantRepository
	// Routes は、経路が共通基盤とほかのモジュールから受け取る依存である。Deps、Authenticator、
	// TenantRepo は New が埋める。Reactor と UserCredentials が nil なら何もしないダブルを、
	// ValidateInitialPassword と AccountIdentity が nil なら組み立て地点と同じ Authentication の
	// 部品を使う。Consents が nil なら同意を持たないとする。AttrSchemaRepo と GroupAttrSchemaRepo が nil なら Module の保存先を使う。
	Routes idmanagement.RouteDeps
	// AuthnResolver は、管理 API とアカウント API の要求を認証するログインセッションである。
	AuthnResolver authdomain.AuthenticationContextResolver
	// SessionManager は、ログインセッションを保存して終わらせる Authentication の部品である。
	// nil でなければ、Routes.SessionStore が nil のとき、完全削除がその保存先のセッションを消す。
	SessionManager *authentication.SessionManager
	// Identities は、管理 API に提示するアクセストークンと API アクセストークンである。
	// nil ならトークンは認証されない。
	Identities *testing_http.Identities
}

// New は、IdManagement の経路だけを載せたサーバーを返す。
func New(s Server) *echo.Echo {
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
	// セッションの解決と制御面の保証は、組み立て地点と同じ Authentication の部品で行う。
	sessions := authentication.Module{AuthnResolver: s.AuthnResolver, SessionManager: s.SessionManager}
	authenticator := &support.Authenticator{
		Sessions:   sessions.SessionAuthentications(),
		Privileged: sessions.PrivilegedAuthentications(),
	}
	if s.Module.UserRepo != nil {
		authenticator.Principals = s.Module.Principals()
	}
	if s.Identities != nil {
		authenticator.AccessTokens = s.Identities
		authenticator.ApiTokens = s.Identities
	}

	routes := s.Routes
	routes.Deps = deps
	routes.Authenticator = authenticator
	routes.TenantRepo = s.TenantRepo
	if routes.AttrSchemaRepo == nil {
		routes.AttrSchemaRepo = s.Module.AttrSchemaRepo
	}
	if routes.GroupAttrSchemaRepo == nil {
		routes.GroupAttrSchemaRepo = s.Module.GroupAttrSchemaRepo
	}
	if routes.SessionStore == nil && s.SessionManager != nil {
		routes.SessionStore = s.SessionManager.Store
	}
	if routes.Reactor == nil {
		routes.Reactor = NoRevocation{}
	}
	if routes.UserCredentials == nil {
		routes.UserCredentials = NoCredentials{}
	}
	if routes.ValidateInitialPassword == nil {
		routes.ValidateInitialPassword = authentication.ValidateInitialPassword
	}
	if routes.AccountIdentity == nil {
		routes.AccountIdentity = authentication.AccountIdentity(authenticator)
	}
	if routes.Consents == nil {
		routes.Consents = NoConsents
	}
	if routes.Notifier == nil && routes.EmailSender != nil {
		// 組み立て地点と同じく、送信は通知テンプレートのカタログを通す。
		routes.Notifier = &template.Notifier{Sender: routes.EmailSender}
	}

	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterRoutes(g, routes)
	})
}

// CSRF は、default テナントのブラウザーの要求が提示する double-submit の CSRF トークンと
// Cookie の組を返す。照合は Cookie とヘッダーを比べるだけなので、Authentication の経路から
// 発行を受けずに組を作る。
func CSRF() (string, *http.Cookie) {
	const token = "idmanagement-csrf-token"
	return token, &http.Cookie{
		Name: support.CSRFCookie, Value: token, Path: "/realms/default",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

// NoRevocation は、User と Agent を止めたイベントに反応しない失効の反応器である。
// 失効エポックを進める規則は SharedSignals のテストが、止める操作と結線した振る舞いは
// 組み立て地点のテストが確かめる。
type NoRevocation struct{}

// React は userports.AccessRevocationReactor を満たす。
func (NoRevocation) React(context.Context, spec.DomainEvent) error { return nil }

// NoConsents は、本人の同意を持たない構成の、データエクスポートが読む同意である。
// OAuth2 の同意がエクスポートに載ることは組み立て地点のテストが確かめる。
func NoConsents(context.Context, string) ([]userports.AccountConsent, error) { return nil, nil }

// NoCredentials は、Authentication の資格情報を持たない構成の消去である。
// 完全削除が資格情報まで届くことは組み立て地点のテストが確かめる。
type NoCredentials struct{}

// PurgeUserCredentials は userports.UserCredentialPurger を満たす。
func (NoCredentials) PurgeUserCredentials(context.Context, string) error { return nil }
