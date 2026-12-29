package handlers_http_test

import (
	"context"

	"github.com/labstack/echo/v5"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/saml"
	samlhttp "github.com/ambi/idmagic/idmagic/saml/internal/handlers_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const testIssuer = "https://idp.example"

// samlServer は、SAML の経路だけを組み立てる入力である。
//
// SAML 以外のモジュールは組み立てない。相手のモジュールのポートは、保存先なら所有する
// モジュールの PostgreSQL の実装を、判断なら固定の判断を返すダブルを渡す。ほかのモジュールと結線した
// 振る舞いは、組み立て地点のテストが確かめる。
type samlServer struct {
	Saml             saml.Module
	UserRepo         userports.UserRepository
	FederationSigner samltoken.SignerProvider
	// AuthnResolver は SSO と SLO が読むログインセッションである。
	AuthnResolver authdomain.AuthenticationContextResolver
	Emit          func(spec.DomainEvent)
	// ApplicationGate が nil なら、どの SP もカタログ外として許可する。Application の保存先を
	// 持たない組み立てと同じ判断である。
	ApplicationGate samlhttp.ApplicationGate
	// Identities は管理 API の主体と API アクセストークンである。nil なら管理 API は認証されない。
	Identities *testing_http.Identities
	// TenantRepo が nil なら、path style の default テナントだけを解決する。
	TenantRepo tenantports.TenantRepository
}

func newSamlServer(s samlServer) *echo.Echo {
	emit := s.Emit
	if emit == nil {
		emit = func(spec.DomainEvent) {}
	}
	gate := s.ApplicationGate
	if gate == nil {
		gate = fixedApplicationGate{decision: appdomain.ApplicationAccessDecision{Allowed: true}}
	}
	authenticator := &support.Authenticator{}
	if s.Identities != nil {
		authenticator = s.Identities.Authenticator()
	}
	deps := support.Deps{Issuer: testIssuer, Contract: spec.CurrentRuntimeContract(), Emit: emit}
	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(testIssuer, "")
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Saml.Register(g, deps, authenticator, gate,
			saml.Sessions{AuthnResolver: s.AuthnResolver},
			s.UserRepo, s.FederationSigner, nil)
	})
}

// fixedApplicationGate は、Application のアクセスの判定として決まった判断を返す。
// 割り当てとサインインポリシーから判断を導く規則は Application のテストが確かめる。
type fixedApplicationGate struct {
	decision appdomain.ApplicationAccessDecision
}

func (g fixedApplicationGate) EvaluateApplicationAccess(
	context.Context, string, appdomain.ApplicationProtocolType, string, string, policydomain.SignInAuthentication, string,
) (appdomain.ApplicationAccessDecision, error) {
	return g.decision, nil
}
