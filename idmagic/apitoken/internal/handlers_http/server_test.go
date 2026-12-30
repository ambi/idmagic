package handlers_http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/apitoken"
	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	apitokenports "github.com/ambi/idmagic/idmagic/apitoken/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	exampleIssuer  = "https://idp.example"
	exampleAdminID = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a11"
	exampleUserID  = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a12"
	// exampleOtherRealm はテナント境界を観測するための 2 つ目のテナントの realm である。
	exampleOtherRealm    = "acme"
	exampleOtherTenantID = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a13"
)

// exampleStack は、ApiTokens の経路だけを載せたサーバーと、テストが読み直す保存先を持つ。
//
// 署名は OAuth2 の実署名器、ログインセッションは Authentication、主体は IdManagement の部品を
// 使う。発行したトークンがほかのモジュールの管理 API と `/introspect` に届くことは、組み立て
// 地点のテストが確かめる。
type exampleStack struct {
	Echo      *echo.Echo
	Tenants   tenantports.TenantRepository
	Users     userports.UserRepository
	Sessions  *authentication.SessionManager
	Signer    *oauth2.JWTSigner
	ApiTokens apitokenports.Repository
	service   *apitoken.Service
}

func newExampleStack(t *testing.T) *exampleStack {
	t.Helper()
	ctx, now := context.Background(), time.Now().UTC()
	db := rows.EmptyDB(t)
	keyStore := testing_keys.NewPostgresKeyStore(db)
	tenants := tenancy.NewPostgresModule(db)
	for id, realm := range map[string]string{
		tenancydomain.DefaultTenantID: tenancydomain.DefaultRealm, exampleOtherTenantID: exampleOtherRealm,
	} {
		if err := testing_tenant.Put(ctx, tenants.TenantRepo, &tenancydomain.Tenant{ID: id, Realm: realm, DisplayName: realm, Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatalf("seed tenant %s: %v", realm, err)
		}
		if err := (signingkeys.Module{KeyStore: keyStore}).ProvisionTenantKeys(ctx, id, now); err != nil {
			t.Fatalf("seed tenant %s keys: %v", realm, err)
		}
	}
	idm := idmanagement.NewPostgresModule(db)
	signer := oauth2.NewJWTSigner(exampleIssuer, keyStore)
	module := apitoken.NewPostgresModule(db)
	module.TokenIssuer, module.TokenIntrospector = signer, signer
	sessions := authentication.NewPostgresModule(db, nil, nil).NewSessionManager()
	s := &exampleStack{
		Tenants: tenants.TenantRepo, Users: idm.UserRepo, Sessions: sessions, Signer: signer,
		ApiTokens: module.Repo, service: module.Service(),
	}
	s.addUser(t, exampleAdminID, tenancydomain.DefaultTenantID, "admin")
	s.addUser(t, exampleUserID, tenancydomain.DefaultTenantID, "user")

	deps := support.Deps{Issuer: exampleIssuer, Contract: spec.CurrentRuntimeContract(), Emit: func(spec.DomainEvent) {}}
	authn := authentication.Module{AuthnResolver: sessions, SessionManager: sessions}
	authenticator := &support.Authenticator{
		Sessions:   authn.SessionAuthentications(),
		Privileged: authn.PrivilegedAuthentications(),
		// 組み立て地点と同じく、管理発行のトークンの記録を重ねた検証器を渡す。
		AccessTokens: oauth2.Module{TokenIntrospector: apitoken.New(module.Repo, apitoken.WithTokenIntrospector(signer))}.
			ResourceAccessTokens(nil, nil, idm.UserRepo, nil, nil),
		ApiTokens:  apitoken.ResourceAuthenticator(s.service),
		Principals: idm.Principals(),
	}
	hostTenant, pathTenant := tenants.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	s.Echo = testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		module.Register(g, deps, authenticator, authentication.AccountIdentity(authenticator))
	})
	return s
}

func (s *exampleStack) addUser(t *testing.T, id, tenantID, role string) {
	t.Helper()
	now := time.Now().UTC()
	if err := testing_put.User(context.Background(), s.Users, &userdomain.User{
		ID: id, TenantID: tenantID, PreferredUsername: role, PasswordHash: "unused", Roles: []string{role},
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed user %s: %v", id, err)
	}
}

func (s *exampleStack) tenant(t *testing.T, realm string) *tenancydomain.Tenant {
	t.Helper()
	tenant, err := s.Tenants.FindByRealm(context.Background(), realm)
	if err != nil || tenant == nil {
		t.Fatalf("realm %q: tenant=%v err=%v", realm, tenant, err)
	}
	return tenant
}

// RealmContext は、テナントのミドルウェアが組み立てるのと同じテナントの文脈を返す。
func (s *exampleStack) RealmContext(t *testing.T, realm string) context.Context {
	t.Helper()
	prefix := "/realms/" + realm
	return tenantports.WithTenant(context.Background(), s.tenant(t, realm), exampleIssuer+prefix, prefix)
}

func (s *exampleStack) TenantID(t *testing.T, realm string) string {
	t.Helper()
	return s.tenant(t, realm).ID
}

// IssueApiToken は、管理 API と同じ Service で管理者のトークンを 1 本発行する。
func (s *exampleStack) IssueApiToken(
	t *testing.T, realm string, scopes ...apitokendomain.Scope,
) (string, apitokendomain.Metadata) {
	t.Helper()
	literal, metadata, err := s.service.Issue(
		s.RealmContext(t, realm), s.TenantID(t, realm), exampleAdminID, "example",
		apitokendomain.Scopes(scopes).Strings(), 1, "",
	)
	if err != nil {
		t.Fatalf("issue api token: %v", err)
	}
	return literal, metadata
}

// AdminSessionCookie は、default 以外の realm に管理者を置き、そのログインセッションの Cookie を返す。
func (s *exampleStack) AdminSessionCookie(t *testing.T, realm string) *http.Cookie {
	t.Helper()
	userID := rows.ID(exampleAdminID + "@" + realm)
	s.addUser(t, userID, s.TenantID(t, realm), "admin")
	authn, err := s.Sessions.Create(s.RealmContext(t, realm), userID, []string{"pwd", "otp"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("admin session for realm %q: %v", realm, err)
	}
	return &http.Cookie{Name: "__Secure-" + authentication.SessionCookie, Value: authn.SessionID}
}
