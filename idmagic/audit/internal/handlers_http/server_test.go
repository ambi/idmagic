package handlers_http_test

import (
	"context"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/audit"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/jobs"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// auditServer は、Audit の経路だけを組み立てる入力である。
//
// Audit 以外のモジュールの経路は組み立てない。相手のモジュールのポートは、保存先なら所有する
// モジュールの PostgreSQL の実装を渡す。Tenancy の発行したイベントを Audit で検索できることのように、
// ほかのモジュールと結線した振る舞いは組み立て地点のテストが確かめる。
type auditServer struct {
	support.Deps

	Module     audit.Module
	TenantRepo tenantports.TenantRepository
	// UserRepo は主体と有効ロールの引き当てと、username の絞り込みの解決に使う。
	UserRepo userports.UserRepository
	// AuthnResolver は、管理 API の要求を認証するログインセッションである。
	AuthnResolver authdomain.AuthenticationContextResolver
	// Jobs はエクスポートのジョブの保存、投入、取り消しである。
	Jobs jobs.Module
}

// newAuditServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、Audit の経路だけを
// 載せたサーバーを返す。
func newAuditServer(s auditServer) *echo.Echo {
	deps := s.Deps
	if deps.Issuer == "" {
		deps.Issuer = "http://test"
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
	routes := audit.RouteDeps{
		Deps: deps, Authenticator: authenticator, LookupUsername: usernameLookup(s.UserRepo),
		Jobs: s.Jobs.Repo, Enqueuer: s.Jobs.Enqueuer, Canceler: s.Jobs.Canceler,
	}
	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterRoutes(g, routes)
	})
}

// usernameLookup は、username の絞り込みを User の ID へ解決する。組み立て地点が結ぶ変換と
// 同じ規則をここに置く。
func usernameLookup(users userports.UserRepository) auditports.UsernameLookup {
	if users == nil {
		return nil
	}
	return func(ctx context.Context, tenantID, username string) (string, bool, error) {
		user, err := users.FindByUsername(ctx, tenantID, username)
		if err != nil || user == nil {
			return "", false, err
		}
		return user.ID, true, nil
	}
}
