// Package testing_server は、IdManagement の経路だけを、組み立て地点と同じ Echo の設定で
// 組み立てるテスト用の部品である。
//
// IdManagement 以外のモジュールの経路は組み立てない。相手のモジュールのポートは、
// docs/development/testing-http.md の「組み立て地点のテスト」に従い、保存先なら所有するモジュールの
// PostgreSQL の実装を、判断や作用だけのポートなら決まった結果を返すダブルを渡す。
// User を止めたときの失効、完全削除が Authentication の資格情報へ届くことのように、ほかの
// モジュールと結線した振る舞いは組み立て地点のテストが確かめる。
//
// このパッケージは `_test.go` ではないので、ほかのモジュールの非公開のパッケージを import すると、
// モジュール間の依存として数えられる。テナントの解決とセッションの解決のように、ほかのモジュールの
// 部品が要るものは欄で受け取り、各テストパッケージの `_test.go` が渡す。
package testing_server

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmhttpdeps "github.com/ambi/idmagic/idmagic/idmanagement/internal/deps_http"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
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

// Server は、IdManagement の経路だけを組み立てる入力である。
type Server struct {
	support.Deps

	Module     idmanagement.Module
	TenantRepo tenantports.TenantRepository
	// Tenants は TenantRepo のテナントを要求から解決する。必須である。
	Tenants TenantMiddleware
	// Routes は、経路が共通基盤とほかのモジュールから受け取る依存である。Deps、Authenticator、
	// TenantRepo は New が埋める。Reactor と UserCredentials が nil なら何もしないダブルを使う。
	// Consents が nil なら同意を持たないとする。AttrSchemaRepo と GroupAttrSchemaRepo が nil なら
	// Module の保存先を使う。
	Routes idmanagement.RouteDeps
	// Sessions と Privileged は、管理 API とアカウント API の要求を認証するログインセッションと、
	// 制御面の操作が求める保証である。組み立て地点と同じ Authentication の部品を渡す。
	Sessions   support.SessionAuthenticator
	Privileged support.PrivilegedAuthentication
	// AccountIdentity は、New が組み立てる認証器から、本人の識別の操作を作る。Routes.AccountIdentity が
	// nil のときに使う。
	AccountIdentity func(*support.Authenticator) idmhttpdeps.AccountIdentity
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
	authenticator := &support.Authenticator{Sessions: s.Sessions, Privileged: s.Privileged}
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
	if routes.Reactor == nil {
		routes.Reactor = NoRevocation{}
	}
	if routes.UserCredentials == nil {
		routes.UserCredentials = NoCredentials{}
	}
	if routes.AccountIdentity == nil && s.AccountIdentity != nil {
		routes.AccountIdentity = s.AccountIdentity(authenticator)
	}
	if routes.Consents == nil {
		routes.Consents = NoConsents
	}
	if routes.Notifier == nil && routes.EmailSender != nil {
		// 組み立て地点と同じく、送信は通知テンプレートのカタログを通す。
		routes.Notifier = &template.Notifier{Sender: routes.EmailSender}
	}

	if s.Tenants == nil {
		panic("testing_server: Server.Tenants is required")
	}
	hostTenant, pathTenant := s.Tenants(deps.Issuer, deps.TenantBaseDomain)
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
