package handlers_http_test

// 有効なデフォルト値を持つサーバー、テナント、利用者、接続先を作る準備の部品である。クライアントは
// testing_client が作る。
//
// 各テストは newServerDeps の返す依存のうち、検査に関わる欄だけを書き換えてから newOAuth2Echo か
// startOAuth2Server へ渡す。テストの結論を左右する値はデフォルト値に任せず、テストに書く。
//
// `_test.go` に置くのは、テナント、利用者、セッションのメモリ実装が、ほかのモジュールの非公開の
// パッケージにあるためである（docs/design/application/backend.md の「パッケージの三種類」）。

import (
	"context"
	"crypto/rsa"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// defaultRealmBase は default テナントの経路の接頭辞である。
const defaultRealmBase = "/realms/default"

// newServerDeps は、OAuth2 のすべての保存先をメモリに持ち、default テナントと otherTenants を
// 有効にした、本物の署名器を使う依存を返す。クライアント、利用者、セッションは持たない。
//
// 保存先をすべて持たせるのは、DPoP の再利用の記録や失効の一覧のように、nil なら検査そのものを
// 飛ばすものがあるためである。欠けた構成を試すテストは、欄を nil に戻してそのことを書く。
func newServerDeps(t *testing.T, issuer string, otherTenants ...string) serverDeps {
	t.Helper()
	keyStore, err := testing_keys.NewDefaultTenantKeyStore(otherTenants...)
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	signer := oauth2.NewJWTSigner(issuer, keyStore)
	module := oauth2.NewMemoryModule()
	// 本番の組み立て (cmd/idmagic/server.go) と同じく、id_token_hint の検証器は署名器そのものである。
	module.IDTokenHintVerifier = signer
	identities := idmanagement.NewMemoryModule()
	return serverDeps{
		Issuer:       issuer,
		Contract:     spec.CurrentRuntimeContract(),
		TenantRepo:   activeTenants(t, otherTenants...),
		OAuth2:       module,
		UserRepo:     identities.UserRepo,
		IdManagement: idmanagement.Module{AgentRepo: identities.AgentRepo},
		KeyStore:     keyStore,
		TokenIssuer:  signer, TokenIntrospector: signer,
	}
}

// activeTenants は、有効な default テナントと、id をレルムにも使う otherTenants を持つ保存先を返す。
func activeTenants(t *testing.T, otherTenants ...string) tenantports.TenantRepository {
	t.Helper()
	tenants := tenancy.NewMemoryModule().TenantRepo
	saveActiveTenant(t, tenants, tenancydomain.DefaultTenantID, tenancydomain.DefaultRealm)
	for _, id := range otherTenants {
		saveActiveTenant(t, tenants, id, id)
	}
	return tenants
}

func saveActiveTenant(t *testing.T, tenants tenantports.TenantRepository, id, realm string) {
	t.Helper()
	if err := tenants.Save(context.Background(), &tenancydomain.Tenant{
		ID: id, Realm: realm, Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatalf("seed tenant %s: %v", id, err)
	}
}

// signer は newServerDeps が置いた署名器を返す。
func (d *serverDeps) signer(t *testing.T) *oauth2.JWTSigner {
	t.Helper()
	signer, ok := d.TokenIssuer.(*oauth2.JWTSigner)
	if !ok {
		t.Fatalf("TokenIssuer=%T、newServerDeps の署名器ではない", d.TokenIssuer)
	}
	return signer
}

// useSessions は、ログインセッションの保存と解決を配線する。テストはログインの代わりに、返した
// SessionManager へセッションを置く。
func (d *serverDeps) useSessions() *authentication.SessionManager {
	sessions := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()
	d.AuthnResolver = sessions
	return sessions
}

// captureEvents は、発行されたイベントを発行順に覚える配線を足す。要求を並行に送るテストは
// eventRecorder を使う。
func (d *serverDeps) captureEvents() *[]spec.DomainEvent {
	events := &[]spec.DomainEvent{}
	d.Emit = func(event spec.DomainEvent) { *events = append(*events, event) }
	return events
}

func newOAuth2Echo(deps serverDeps) *echo.Echo {
	e := echo.New()
	registerOAuth2Server(e, deps)
	return e
}

// startOAuth2Server は、テストの終わりに閉じる HTTP サーバーを起動する。
func startOAuth2Server(t *testing.T, deps serverDeps) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(newOAuth2Echo(deps))
	t.Cleanup(server.Close)
	return server
}

func seedClients(t *testing.T, clients oauthports.OAuth2ClientRepository, seeds ...*oauthdomain.OAuth2Client) {
	t.Helper()
	for _, client := range seeds {
		if err := clients.Save(context.Background(), client); err != nil {
			t.Fatalf("seed client %s: %v", client.ClientID, err)
		}
	}
}

func seedUsers(t *testing.T, users userports.UserRepository, seeds ...*userdomain.User) {
	t.Helper()
	for _, user := range seeds {
		if err := users.Save(context.Background(), user); err != nil {
			t.Fatalf("seed user %s: %v", user.ID, err)
		}
	}
}

// activeUser は default テナントの有効な利用者を返す。
func activeUser(id, username string, changes ...func(*userdomain.User)) *userdomain.User {
	now := time.Now().UTC().Truncate(time.Microsecond)
	user := &userdomain.User{
		ID: id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: username,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive, StatusChangedAt: &now},
		CreatedAt: now, UpdatedAt: now,
	}
	for _, change := range changes {
		change(user)
	}
	return user
}

// withVerifiedEmail は、確認済みのメールアドレスを利用者へ足す。
func withVerifiedEmail(email string) func(*userdomain.User) {
	return func(user *userdomain.User) { user.Email, user.EmailVerified = &email, true }
}

func seedMcpServers(t *testing.T, servers oauthports.McpResourceServerRepository, seeds ...*oauthdomain.McpResourceServer) {
	t.Helper()
	for _, server := range seeds {
		if err := servers.Save(context.Background(), server); err != nil {
			t.Fatalf("seed MCP server %s: %v", server.ID, err)
		}
	}
}

// activeMcpServer は、DPoP を求めない有効な接続先を返す。
func activeMcpServer(id, resource string, scopes ...string) *oauthdomain.McpResourceServer {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: id, Resource: resource, Name: id, Scopes: scopes,
		DPoPRequired: new(false), State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now,
	}
}

// rsaJWKS は、kid を付けた公開鍵一つの JWK Set を返す。クライアントの jwks に登録する。
func rsaJWKS(kid string, key *rsa.PublicKey) map[string]any {
	jwk := rsaJWK(key)
	jwk["kid"] = kid
	return map[string]any{"keys": []any{jwk}}
}

// newAdminServerDeps は、X-Demo-Sub で名乗る管理者 admin と、管理者でない regular を持つ依存を返す。
func newAdminServerDeps(t *testing.T) serverDeps {
	t.Helper()
	deps := newServerDeps(t, "http://idp.test")
	deps.AuthnResolver = authentication.DemoHeaderResolver{}
	seedUsers(t, deps.UserRepo, activeUser("admin", "admin", withRoles("admin")), activeUser("regular", "regular"))
	return deps
}

// withStatus は、利用者のライフサイクルの状態を変える。
func withStatus(status idmdomain.UserStatus) func(*userdomain.User) {
	return func(user *userdomain.User) { user.Lifecycle.Status = status }
}

func withRoles(roles ...string) func(*userdomain.User) {
	return func(user *userdomain.User) { user.Roles = roles }
}

// signedInAs は、いまパスワードで認証した userID のセッションだけを返す解決器である。
func signedInAs(userID string) *fakeAuthnResolver {
	return &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{
		UserID: userID, AuthTime: time.Now().Unix(), AMR: []string{"pwd"},
	}}
}
