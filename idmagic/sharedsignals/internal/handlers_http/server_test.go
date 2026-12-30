package handlers_http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	tokensjose "github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// sharedSignalsServer は、SharedSignals の経路だけを組み立てる入力である。
//
// 主体、SET の主体を引く User と Agent は IdManagement のPostgreSQL の保存先を渡す。Agent の停止が
// 失効エポックを進め、OAuth2 の判定へ届く結線は、組み立て地点のテストが確かめる。
type sharedSignalsServer struct {
	Module       sharedsignals.Module
	IdManagement idmanagement.Module
	QuotaRepo    tenantports.QuotaRepository
	// AccessTokens と ClientScopes は、受信側のクライアントのトークンと現在の許可を与える。
	AccessTokens support.AccessTokenVerifier
	ClientScopes sharedsignals.ClientScopes
	Emit         func(spec.DomainEvent)
}

// newSharedSignalsServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、SharedSignals の
// 経路だけを載せたサーバーを返す。要求の主体は X-Demo-Sub ヘッダーが与える。
func newSharedSignalsServer(t *testing.T, s sharedSignalsServer) *echo.Echo {
	t.Helper()
	emit := s.Emit
	if emit == nil {
		emit = func(spec.DomainEvent) {}
	}
	tenants := tenancy.NewPostgresModule(rows.Isolated(t))
	for id, realm := range map[string]string{
		tenancydomain.DefaultTenantID: tenancydomain.DefaultRealm, exampleOtherTenant: exampleOtherRealm,
	} {
		if err := testing_tenant.Put(context.Background(), tenants.TenantRepo, &tenancydomain.Tenant{ID: id, Realm: realm, DisplayName: realm, Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil {
			t.Fatalf("seed tenant: %v", err)
		}
	}
	deps := support.Deps{Issuer: exampleIssuer, Contract: spec.CurrentRuntimeContract(), Emit: emit}
	sessions := authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}
	routes := sharedsignals.RouteDeps{
		Deps: deps,
		Authenticator: &support.Authenticator{
			Sessions:   sessions.SessionAuthentications(),
			Privileged: sessions.PrivilegedAuthentications(),
			Principals: s.IdManagement.Principals(), AccessTokens: s.AccessTokens,
		},
		AgentRepo: s.IdManagement.AgentRepo, Users: s.IdManagement.UserRepo,
		QuotaRepo: s.QuotaRepo, ClientScopes: s.ClientScopes, JWKResolver: tokensjose.NewJWKResolver(),
		Emit: func(event spec.DomainEvent) error {
			emit(event)
			return nil
		},
	}
	hostTenant, pathTenant := tenants.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	e := testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		s.Module.RegisterRoutes(g, routes)
	})
	s.Module.RegisterPathMetadata(e.Group("/.well-known/ssf-configuration", pathTenant), deps)
	return e
}

// browserCSRF は、Cookie とヘッダーの両方で送る double submit のトークンを返す。
func browserCSRF() (string, *http.Cookie) {
	const token = "sharedsignals-csrf-token"
	return token, &http.Cookie{Name: support.CSRFCookie, Value: token}
}

// eventLog は `Deps.Emit` が受けたイベントを、具体例が問う形で数える。
type eventLog struct{ testing_http.EventLog }

func (l *eventLog) count(eventType string) int {
	n := 0
	for _, emitted := range l.Types() {
		if emitted == eventType {
			n++
		}
	}
	return n
}

// rejections は発行された SecurityEventRejected の検証結果を発行順に返す。
func (l *eventLog) rejections() []ssdomain.SecurityEventVerificationResult {
	var results []ssdomain.SecurityEventVerificationResult
	for _, event := range l.All() {
		if rejected, ok := event.(*ssdomain.SecurityEventRejected); ok {
			results = append(results, rejected.VerificationResult)
		}
	}
	return results
}
