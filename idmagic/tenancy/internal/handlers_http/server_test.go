package handlers_http_test

import (
	"context"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancyhttp "github.com/ambi/idmagic/idmagic/tenancy/internal/handlers_http"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// tenancyServer は、Tenancy の経路だけを組み立てる入力である。
//
// Tenancy 以外のモジュールは組み立てない。相手のモジュールのポートは、保存先なら所有する
// モジュールの PostgreSQL の実装を、判断なら決まった判断を返すダブルを渡す。ほかのモジュールと結線した
// 振る舞いは、組み立て地点のテストが確かめる。
type tenancyServer struct {
	support.Deps

	// Module は Tenancy が所有する保存先である。TenantRepo がテナントの解決にも使われる。
	Module tenancy.Module
	// UserRepo は主体と有効ロールの引き当てと、テスト送信の操作者の読み取りに使う。
	UserRepo userports.UserRepository
	// AuthnResolver は、管理 API の要求を認証するログインセッションである。
	AuthnResolver authdomain.AuthenticationContextResolver
	// Notifier はテンプレート編集画面からのテスト送信に使う。nil なら送信の経路は使えない。
	Notifier notificationports.Notifier
	// FederationSigner は統合エンドポイントが読む公開 XML 資格情報である。nil なら資格情報を持たない。
	FederationSigner tenancyhttp.FederationSigner
	// KeyProvisioner はテナントの作成で署名鍵の集合を始める。nil なら作成は失敗する。
	KeyProvisioner tenantports.TenantKeyProvisioner
	// Identities は管理 API に提示するアクセストークンと API アクセストークンである。
	// nil ならトークンは認証されない。
	Identities *testing_http.Identities
}

// newTenancyServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、Tenancy の
// 経路だけを載せたサーバーを返す。
func newTenancyServer(s tenancyServer) *echo.Echo {
	deps := s.Deps
	if deps.Issuer == "" {
		deps.Issuer = "http://idp.test"
	}
	if deps.Contract == nil {
		deps.Contract = spec.CurrentRuntimeContract()
	}
	if deps.Emit == nil {
		deps.Emit = func(spec.DomainEvent) {}
	}

	authenticator := &support.Authenticator{
		Sessions:   authentication.Module{AuthnResolver: s.AuthnResolver}.SessionAuthentications(),
		Privileged: authentication.Module{}.PrivilegedAuthentications(),
	}
	if s.UserRepo != nil {
		authenticator.Principals = idmanagement.Module{UserRepo: s.UserRepo}.Principals()
	}
	if s.Identities != nil {
		authenticator.AccessTokens = s.Identities
		authenticator.ApiTokens = s.Identities
		authenticator.Principals = s.Identities
	}

	routes := tenancy.RouteDeps{
		Deps:                  deps,
		Authenticator:         authenticator,
		TenantRepo:            s.Module.TenantRepo,
		Notifier:              s.Notifier,
		TestNotificationActor: testNotificationActors(s.UserRepo),
		FederationSigner:      s.FederationSigner,
		KeyProvisioner:        s.KeyProvisioner,
	}

	hostTenant, pathTenant := s.Module.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterControlPlaneRoutes(g, routes)
		s.Module.RegisterRoutes(g, routes)
	})
}

// testNotificationActors は、操作者の表示名と検証済みのメールを User から読む。
// 組み立て地点が結ぶ変換と同じ規則をここに置く。
func testNotificationActors(users userports.UserRepository) tenantports.TestNotificationActorReader {
	if users == nil {
		return nil
	}
	return func(ctx context.Context, sub string) (*tenantports.TestNotificationActor, error) {
		user, err := users.FindBySub(ctx, sub)
		if err != nil || user == nil {
			return nil, err
		}
		actor := &tenantports.TestNotificationActor{DisplayName: user.DisplayName()}
		if user.Email != nil && user.EmailVerified {
			actor.Email = *user.Email
		}
		return actor, nil
	}
}
