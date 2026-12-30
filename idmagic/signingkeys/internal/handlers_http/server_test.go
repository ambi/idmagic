package handlers_http_test

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/audit"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// signingKeyServer は、SigningKeys の経路だけを組み立てる入力である。
//
// SigningKeys 以外のモジュールの経路は組み立てない。主体と Group 由来のロールは IdManagement の
// PostgreSQL の保存先から、ログインセッションは Authentication の部品から引く。回した鍵でほかのモジュールが
// 署名することは、組み立て地点のテストが確かめる。
type signingKeyServer struct {
	Issuer         string
	Emit           func(spec.DomainEvent)
	KeyStore       signingkeys.KeyStore
	TenantRepo     tenantports.TenantRepository
	IdManagement   idmanagement.Module
	Authentication authentication.Module
	// Identities は管理 API に提示する API アクセストークンである。nil ならトークンは認証されない。
	Identities *testing_http.Identities
}

// newSigningKeyServer は、組み立て地点と同じ Echo の設定とテナントの解決の上に、SigningKeys の
// 経路だけを載せたサーバーを返す。
func newSigningKeyServer(s signingKeyServer) *echo.Echo {
	deps := support.Deps{Issuer: s.Issuer, Contract: spec.CurrentRuntimeContract(), Emit: s.Emit}
	if deps.Emit == nil {
		deps.Emit = func(spec.DomainEvent) {}
	}
	authenticator := &support.Authenticator{
		Sessions:   s.Authentication.SessionAuthentications(),
		Privileged: s.Authentication.PrivilegedAuthentications(),
	}
	if s.IdManagement.UserRepo != nil {
		authenticator.Principals = s.IdManagement.Principals()
	}
	if s.Identities != nil {
		authenticator.AccessTokens = s.Identities
		authenticator.ApiTokens = s.Identities
	}
	module := signingkeys.Module{KeyStore: s.KeyStore}
	hostTenant, pathTenant := tenancy.Module{TenantRepo: s.TenantRepo}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		module.RegisterRoutes(g, signingkeys.RouteDeps{Deps: deps, Authenticator: authenticator, TenantRepo: s.TenantRepo})
	})
}

const (
	exampleIssuer = "https://idp.example"
	// otherRealm はテナント境界を観測するための 2 つ目のテナントの realm である。
	otherRealm = "acme"
)

var (
	exampleAdminID = rows.ID("admin-1")
	otherTenantID  = rows.ID("acme")
)

// newExampleTenants は、default と acme を持つテナントの保存先を返す。
func newExampleTenants(t *testing.T) tenantports.TenantRepository {
	t.Helper()
	tenants := tenantRepo(t)
	for id, realmName := range map[string]string{tenancydomain.DefaultTenantID: realm, otherTenantID: otherRealm} {
		if err := testing_tenant.Put(context.Background(), tenants, &tenancydomain.Tenant{ID: id, Realm: realmName, DisplayName: realmName, Status: tenancydomain.TenantStatusActive, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	return tenants
}

// exampleStack は、具体例のテストが使うサーバーと、効果を読み直す保存先を持つ。
type exampleStack struct {
	Echo        *echo.Echo
	Events      *testing_http.EventLog
	AuditEvents auditports.AuditEventRepository
	KeyStore    signingkeys.KeyStore
	Sessions    *authentication.SessionManager
	Identities  *testing_http.Identities
	tenants     tenantports.TenantRepository
}

// newExampleStack は、default と acme の両テナントが鍵を持ち、default に管理者がいるサーバーを返す。
// 発行したイベントは、製品と同じ変換 (audit.NewEventRecord) で監査の保存先にも追記する。
func newExampleStack(t *testing.T) *exampleStack {
	t.Helper()
	now := clock.Now()
	keyStore, err := newKeyStore(t)
	if err != nil {
		t.Fatal(err)
	}
	tenants := newExampleTenants(t)
	for _, id := range []string{tenancydomain.DefaultTenantID, otherTenantID} {
		// 本番のテナントの作成と同じ操作で、テナントの鍵の集合を始める。
		if err := (signingkeys.Module{KeyStore: keyStore}).ProvisionTenantKeys(context.Background(), id, now); err != nil {
			t.Fatal(err)
		}
	}
	users := identities(t).UserRepo
	if err := testing_put.User(context.Background(), users, keyAdminUser(exampleAdminID, tenancydomain.DefaultTenantID, []string{"admin"})); err != nil {
		t.Fatal(err)
	}
	sessions := authentication.NewPostgresModule(rows.Isolated(t), nil, nil).NewSessionManager()
	identities := testing_http.NewIdentities()
	identities.UseAudience(exampleIssuer + "/realms/" + realm)
	stack := &exampleStack{
		Events: &testing_http.EventLog{}, AuditEvents: audit.NewPostgresModule(rows.Isolated(t)).AuditEventRepo,
		KeyStore: keyStore, Sessions: sessions, Identities: identities, tenants: tenants,
	}
	stack.Echo = newSigningKeyServer(signingKeyServer{
		Issuer: exampleIssuer, KeyStore: keyStore, TenantRepo: tenants,
		IdManagement:   idmanagement.Module{UserRepo: users},
		Authentication: authentication.Module{AuthnResolver: sessions, SessionManager: sessions},
		Identities:     identities,
		Emit: func(event spec.DomainEvent) {
			stack.Events.Record(event)
			record, err := audit.NewEventRecord(event)
			if err != nil {
				t.Fatalf("audit record for %s: %v", event.EventType(), err)
			}
			if err := stack.AuditEvents.Append(tenantports.WithTenantID(context.Background(), record.TenantID), record); err != nil {
				t.Fatalf("append audit %s: %v", event.EventType(), err)
			}
		},
	})
	return stack
}

// RealmContext は middleware が組み立てるのと同じテナント文脈を返す。
func (s *exampleStack) RealmContext(t *testing.T, realmName string) context.Context {
	t.Helper()
	tenant, err := s.tenants.FindByRealm(context.Background(), realmName)
	if err != nil || tenant == nil {
		t.Fatalf("realm %q: tenant=%v err=%v", realmName, tenant, err)
	}
	prefix := "/realms/" + realmName
	return tenantports.WithTenant(context.Background(), tenant, exampleIssuer+prefix, prefix)
}
