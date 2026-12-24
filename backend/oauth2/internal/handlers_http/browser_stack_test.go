package handlers_http_test

// oauthStack は、ブラウザー経由の認可を OAuth2 の経路だけの上で通すための部品である。
//
// 組み立て地点の testing_stack と同じ入口と保存先を持つが、組み立てるのは OAuth2 の経路だけで
// ある。対話のログインは Authentication が持つので、SignIn はログインセッションを置いて
// `/authorize/resume` から認可を続ける。ログインの照合と、その後の認可の継続の結線は
// 組み立て地点のテストが確かめる。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/signingkeys"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// 基盤が用意する主体とレルム。テストが自分で seed しなくても、テナント境界を
// またぐ観測が 1 行で書けるようにしてある。
const (
	stackIssuer      = "https://idp.example"
	stackAdminUserID = "admin-1"
	stackUserID      = "user-1"
	// stackOtherRealm はレルム越えの提示を観測するための 2 つ目のテナント。id と realm は
	// 同じ文字列にしてある。
	stackOtherRealm = "acme"

	// resourceServerClientID と resourceServerSecret は、withOAuth2Clients が両テナントへ
	// seed する confidential クライアント。`/introspect` と `/revoke` はクライアント認証を
	// 要求するので、これが無いとトークンの状態を製品の入口から読めない。
	resourceServerClientID = "resource-server"
	resourceServerSecret   = "resource-server-secret"

	// browserClientID から stackUserPassword までは withBrowserFlow が置く、ブラウザー経由の
	// 認可を 1 本通すために必要な最小の組である。
	browserClientID     = "web-app"
	browserClientSecret = "web-app-secret"
	browserRedirectURI  = "https://app.example.com/callback"
	stackUserPassword   = "testing-stack-password-1234"
)

// eventLog は `support.Deps.Emit` が受けたイベントを発行順に覚える。
//
// 宣言済みの具体例の `Then` は「どのイベントが発行されるか」で書かれていることが多く、
// 応答だけを読むテストは、状態は変えたが通知を出さない実装を通してしまう。記録は
// 常時行う。option にすると「イベントを読まないテストでは配線しない」が既定になり、
// 読みたくなったときに配線から書き直すことになる。
//
// 排他するのは、`httptest.Server` 越しに動かすテストが同じ log へ並行に書くためである。
type eventLog struct {
	mu     sync.Mutex
	events []spec.DomainEvent
}

func (l *eventLog) record(event spec.DomainEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

// Types は発行されたイベント型を発行順に返す。
func (l *eventLog) Types() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	types := make([]string, len(l.events))
	for i, event := range l.events {
		types[i] = event.EventType()
	}
	return types
}

// All は発行されたイベントを発行順に複製して返す。型だけでは「どの主体について
// 発行されたか」を読めない具体例のためにある。
func (l *eventLog) All() []spec.DomainEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events)
}

// AssertEmitted は、名指したイベント型がすべて発行されたことを確かめる。
func (l *eventLog) AssertEmitted(t *testing.T, eventTypes ...string) {
	t.Helper()
	emitted := l.Types()
	for _, want := range eventTypes {
		if !slices.Contains(emitted, want) {
			t.Fatalf("%s が発行されていない: %v", want, emitted)
		}
	}
}

// AssertNotEmitted は、拒否がそのイベントを 1 件も残していないことを確かめる。
func (l *eventLog) AssertNotEmitted(t *testing.T, eventTypes ...string) {
	t.Helper()
	emitted := l.Types()
	for _, unwanted := range eventTypes {
		if slices.Contains(emitted, unwanted) {
			t.Fatalf("%s が発行されている: %v", unwanted, emitted)
		}
	}
}

// oauthStack は建てた OAuth2 の経路と、そこへ配線した保存先をまとめて持つ。
//
// 保存先を公開するのは、拒否が防いだ効果を読み直すためである。nil のままの field は
// その option を渡していないことを意味する。
type oauthStack struct {
	Echo               *echo.Echo
	Events             *eventLog
	Tenants            tenantports.TenantRepository
	Users              userports.UserRepository
	KeyStore           signingkeys.KeyStore
	Signer             *oauth2.JWTSigner
	Clients            oauthports.OAuth2ClientRepository
	Consents           oauthports.ConsentRepository
	McpResourceServers oauthports.McpResourceServerRepository
	Codes              oauthports.AuthorizationCodeStore
	PAR                oauthports.PARStore
	Refresh            oauthports.RefreshTokenStore
	// Sessions は、ログインセッションの保存と解決である。SignIn がここにセッションを置く。
	Sessions *authentication.SessionManager

	// apiTokens は withApiTokens が置く API アクセストークンのダブルである。
	apiTokens *testing_http.Identities

	deps serverDeps
	// passwords は、SignIn が受け入れる利用者名とパスワードの組である。パスワードの照合は
	// Authentication が持つので、ここでは組の一致だけを見る。
	passwords map[string]string
	// owner は newOAuthStack を呼んだテストである。HTTP サーバーの後始末はここへ登録する。
	owner  *testing.T
	server *httptest.Server
}

// stackOption は 1 つの入口を配線へ足す。
type stackOption func(*oauthStack)

// withOAuth2ClientRepository は、外部 CIMD を含む実物の解決器を正式な HTTP 入口へ接続する。
func withOAuth2ClientRepository(repository oauthports.OAuth2ClientRepository) stackOption {
	return func(s *oauthStack) {
		s.Clients = repository
		s.deps.OAuth2.ClientRepo = repository
	}
}

// withOAuth2Clients は OAuth2 クライアントと、その管理 API が読み書きする保存先を配線する。
func withOAuth2Clients() stackOption {
	return func(s *oauthStack) {
		memory := oauth2.NewMemoryModule()
		s.Clients = memory.ClientRepo
		s.McpResourceServers = memory.McpResourceServerRepo
		secretHash := oauthdomain.HashClientSecret(resourceServerSecret)
		for _, tenantID := range []string{tenancydomain.DefaultTenantID, stackOtherRealm} {
			_ = s.Clients.Save(context.Background(), &oauthdomain.OAuth2Client{
				TenantID: tenantID, ClientID: resourceServerClientID, ClientSecretHash: &secretHash,
				ClientType:              spec.ClientConfidential,
				TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
				GrantTypes:              []spec.GrantType{spec.GrantClientCredentials},
				CreatedAt:               time.Now().UTC(),
			})
		}
		s.deps.OAuth2.ClientRepo = s.Clients
		s.deps.OAuth2.AuthzDetailTypeRepo = memory.AuthzDetailTypeRepo
		s.deps.OAuth2.McpResourceServerRepo = s.McpResourceServers
		s.deps.OAuth2.McpGatewayRepo = memory.McpGatewayRepo
	}
}

// withAuthorizationCodeFlow は `/authorize` から `/token` までを通す配線を足す。
func withAuthorizationCodeFlow() stackOption {
	return func(s *oauthStack) {
		if s.Clients == nil {
			withOAuth2Clients()(s)
		}
		memory := oauth2.NewMemoryModule()
		if s.Consents == nil {
			s.Consents = memory.ConsentRepo
			s.deps.OAuth2.ConsentRepo = s.Consents
		}
		s.Codes = memory.CodeStore
		s.PAR = memory.PARStore
		s.deps.OAuth2.RequestStore = memory.RequestStore
		s.deps.OAuth2.CodeStore = s.Codes
		s.deps.OAuth2.PARStore = s.PAR
		s.Sessions = authentication.NewMemoryModule(s.Users).NewSessionManager()
		s.deps.AuthnResolver = s.Sessions
		s.deps.LoginSessions = authentication.Module{SessionManager: s.Sessions}.LogoutSessions(s.Events.record)
	}
}

// withTokenIssuance はトークンを発行して提示できるようにする。
func withTokenIssuance() stackOption {
	return func(s *oauthStack) {
		memory := oauth2.NewMemoryModule()
		s.Refresh = memory.RefreshStore
		s.deps.OAuth2.RefreshStore = s.Refresh
		s.deps.OAuth2.AccessTokenDenylist = memory.AccessTokenDenylist
		s.deps.OAuth2.DpopReplayStore = memory.DpopReplayStore
		s.deps.OAuth2.TokenExchangeGrantStore = memory.TokenExchangeGrantStore
		s.deps.OAuth2.ClientAssertionReplayStore = memory.ClientAssertionReplayStore
	}
}

// withBrowserFlow は `/authorize` からログインと同意を経て `/token` まで通せる状態にする。
// confidential クライアントと、SignIn できる利用者も一緒に置く。
func withBrowserFlow() stackOption {
	return func(s *oauthStack) {
		withAuthorizationCodeFlow()(s)
		if s.Refresh == nil {
			withTokenIssuance()(s)
		}
		secretHash := oauthdomain.HashClientSecret(browserClientSecret)
		for _, tenantID := range []string{tenancydomain.DefaultTenantID, stackOtherRealm} {
			_ = s.Clients.Save(context.Background(), &oauthdomain.OAuth2Client{
				TenantID: tenantID, ClientID: browserClientID, ClientSecretHash: &secretHash,
				ClientType:   spec.ClientConfidential,
				RedirectURIs: []string{browserRedirectURI},
				GrantTypes: []spec.GrantType{
					spec.GrantAuthorizationCode, spec.GrantRefreshToken,
				},
				ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
				TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
				Scope:                    "openid profile email offline_access account:read account:write",
				IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
				FapiProfile:              oauthdomain.FapiNone,
				CreatedAt:                time.Now().UTC(),
			})
		}
		s.passwords["user"] = stackUserPassword
	}
}

// withAccountApi は利用者が自分の同意を参照し撤回する `/api/account/v1/` を配線する。
func withAccountApi() stackOption {
	return func(s *oauthStack) {
		if s.Consents == nil {
			s.Consents = oauth2.NewMemoryModule().ConsentRepo
			s.deps.OAuth2.ConsentRepo = s.Consents
		}
	}
}

// withApiTokens は管理 API が受ける API アクセストークンを配線する。発行と検証、トークンのテナントへの
// 束縛は ApiTokens が持つので、置いたトークンをそのまま受けるダブルを使う。束縛の結線は組み立て地点の
// テストが確かめる。
func withApiTokens() stackOption {
	return func(s *oauthStack) {
		s.apiTokens = testing_http.NewIdentities()
		s.apiTokens.AddPrincipal(stackAdminUserID, tenancydomain.DefaultTenantID, "admin")
		s.deps.ApiTokens = s.apiTokens
	}
}

// IssueApiToken は既定のレルムの管理者の API アクセストークンを 1 本置く。
func (s *oauthStack) IssueApiToken(t *testing.T, scopes ...apitokendomain.Scope) string {
	t.Helper()
	if s.apiTokens == nil {
		t.Fatal("IssueApiToken には withApiTokens が要る")
	}
	return s.apiTokens.IssueApiToken(stackAdminUserID, apitokendomain.Scopes(scopes).Strings()...)
}

// newOAuthStack は既定のテナントと利用者を持つ OAuth2 の経路を建て、渡された option の配線を足す。
func newOAuthStack(t *testing.T, options ...stackOption) *oauthStack {
	t.Helper()
	created := time.Now().UTC()

	keyStore, err := testing_keys.NewInMemoryKeyStore()
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	tenants := tenancy.NewMemoryModule().TenantRepo
	for _, tenant := range []*tenancydomain.Tenant{
		{
			ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
			DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: created,
		},
		{
			ID: stackOtherRealm, Realm: stackOtherRealm,
			DisplayName: "Acme", Status: tenancydomain.TenantStatusActive, CreatedAt: created,
		},
	} {
		if err := tenants.Save(context.Background(), tenant); err != nil {
			t.Fatalf("seed tenant %s: %v", tenant.Realm, err)
		}
		if err := (signingkeys.Module{KeyStore: keyStore}).ProvisionTenantKeys(context.Background(), tenant.ID, created); err != nil {
			t.Fatalf("seed tenant %s keys: %v", tenant.Realm, err)
		}
	}

	idmModule := idmanagement.NewMemoryModule()
	users := idmModule.UserRepo
	for _, user := range []*userdomain.User{
		{ID: stackAdminUserID, PreferredUsername: "admin", Roles: []string{"admin"}},
		{ID: stackUserID, PreferredUsername: "user", Roles: []string{"user"}},
	} {
		user.TenantID = tenancydomain.DefaultTenantID
		user.PasswordHash = "unused"
		user.Lifecycle = userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}
		user.CreatedAt, user.UpdatedAt = created, created
		_ = users.Save(context.Background(), user)
	}

	signer := oauth2.NewJWTSigner(stackIssuer, keyStore)
	stack := &oauthStack{
		Echo: echo.New(), Events: &eventLog{}, owner: t, passwords: map[string]string{},
		Tenants: tenants, Users: users, KeyStore: keyStore, Signer: signer,
	}
	stack.deps = serverDeps{
		Issuer: stackIssuer, Contract: spec.CurrentRuntimeContract(),
		Emit:         stack.Events.record,
		TenantRepo:   tenants,
		IdManagement: idmanagement.Module{UserRepo: users, GroupRepo: idmModule.GroupRepo, AttrSchemaRepo: idmModule.AttrSchemaRepo},
		KeyStore:     keyStore,
		OAuth2:       oauth2.Module{TokenIssuer: signer, TokenIntrospector: signer}.WithMcpToolDiscoveryHTTPClient(unreachableMcpServers()),
	}
	for _, option := range options {
		option(stack)
	}
	registerOAuth2Server(stack.Echo, stack.deps)
	return stack
}

// AddSignInUser は、SignIn できる利用者を置く。
func (s *oauthStack) AddSignInUser(t *testing.T, user *userdomain.User, password string) {
	t.Helper()
	if err := s.Users.Save(context.Background(), user); err != nil {
		t.Fatalf("seed user %s: %v", user.ID, err)
	}
	s.passwords[user.PreferredUsername] = password
}

// RealmContext は middleware が組み立てるのと同じテナント文脈を返す。
func (s *oauthStack) RealmContext(t *testing.T, realm string) context.Context {
	t.Helper()
	tenant, err := s.Tenants.FindByRealm(context.Background(), realm)
	if err != nil || tenant == nil {
		t.Fatalf("realm %q: tenant=%v err=%v", realm, tenant, err)
	}
	prefix := "/realms/" + realm
	return tenantports.WithTenant(context.Background(), tenant, stackIssuer+prefix, prefix)
}

// TenantID はレルムに対応するテナント id を返す。
func (s *oauthStack) TenantID(t *testing.T, realm string) string {
	t.Helper()
	tenant, err := s.Tenants.FindByRealm(context.Background(), realm)
	if err != nil || tenant == nil {
		t.Fatalf("realm %q: tenant=%v err=%v", realm, tenant, err)
	}
	return tenant.ID
}

// oauthBrowser はブラウザー経由の認可を 1 本通すための、cookie を持つクライアントである。
//
// `s.Echo.ServeHTTP` を直接呼ぶ形にしないのは、この経路が cookie に依存しているため
// である。認可トランザクション、CSRF、ログインセッションの 3 つが cookie で運ばれ、
// 手で付け替える fixture は「どの cookie を運ぶか」を毎回書き直すことになる。
type oauthBrowser struct {
	stack  *oauthStack
	realm  string
	base   string
	client *http.Client
}

// Browser は realm の入口を指す browser を返す。スタックごとに 1 つの HTTP サーバーを
// 立て、テストの終了で閉じる。
func (s *oauthStack) Browser(t *testing.T, realm string) *oauthBrowser {
	t.Helper()
	if s.server == nil {
		s.server = httptest.NewServer(s.Echo)
		s.owner.Cleanup(s.server.Close)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &oauthBrowser{
		stack: s, realm: realm,
		base: s.server.URL + "/realms/" + realm,
		client: &http.Client{
			Jar: jar,
			// リダイレクトは追わない。Location そのものが観測対象だからである。
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// browserAuthorizationQuery は 1 本通る認可リクエストを返す。個々のテストはここから 1 か所だけを
// 崩す。崩していない事例が通ることを対照に置けるので、拒否の理由が崩した 1 か所であると
// 読める。
func browserAuthorizationQuery(verifier string, overrides map[string]string) url.Values {
	challenge := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"client_id":             {browserClientID},
		"redirect_uri":          {browserRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"state":                 {"opaque-state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	for key, value := range overrides {
		if value == "" {
			query.Del(key)
			continue
		}
		query.Set(key, value)
	}
	return query
}

// Authorize は `/authorize` を 1 回叩く。応答は閉じずに返すので、呼び出し側が
// Location も本文も読める。
func (b *oauthBrowser) Authorize(t *testing.T, query url.Values) *http.Response {
	t.Helper()
	return b.AuthorizeRawQuery(t, query.Encode())
}

// AuthorizeRawQuery は問い合わせの文字列をそのまま送る。url.Values.Encode はキーを並べ替えるので、
// パラメーターの順序に依存しないことを確かめる要求は、この入口でしか作れない。
func (b *oauthBrowser) AuthorizeRawQuery(t *testing.T, rawQuery string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, b.base+"/authorize?"+rawQuery, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// AuthorizePost は `/authorize` へ本文つきの POST を 1 回送る。rawQuery が空でなければ
// 問い合わせ文字列として添えるので、POST が本文だけを読むことを確かめられる。
func (b *oauthBrowser) AuthorizePost(t *testing.T, contentType, body, rawQuery string) *http.Response {
	t.Helper()
	target := b.base + "/authorize"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", contentType)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST /authorize: %v", err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// AuthorizeForm は認可要求をフォームの本文で `/authorize` へ POST する（OIDC Core §3.1.2.1）。
func (b *oauthBrowser) AuthorizeForm(t *testing.T, form url.Values) *http.Response {
	t.Helper()
	return b.AuthorizePost(t, "application/x-www-form-urlencoded", form.Encode(), "")
}

// Transaction は現在の認可トランザクションを返す。`kind` が login と consent のどちらで
// あるかが、同意画面を出し分ける規則の観測点になる。
func (b *oauthBrowser) Transaction(t *testing.T) map[string]any {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, b.base+"/api/auth/transaction", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("GET /api/auth/transaction: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auth/transaction status=%d body=%s", response.StatusCode, raw)
	}
	transaction := map[string]any{}
	if err := json.Unmarshal(raw, &transaction); err != nil {
		t.Fatalf("transaction が JSON ではない body=%s: %v", raw, err)
	}
	return transaction
}

// Get は browser の cookie を載せて realm 配下の path を GET し、状態行と復号した本文を
// 返す。既存セッションが認証必須 API を通るかどうかは、この経路でしか観測できない。
func (b *oauthBrowser) Get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, b.base+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

// Consent は同意画面の判断を送り、リダイレクト先を返す。
func (b *oauthBrowser) Consent(t *testing.T, action string) string {
	t.Helper()
	transaction := b.Transaction(t)
	csrf, _ := transaction["csrf_token"].(string)
	result := b.postJSON(t, "/api/auth/consent", csrf, map[string]string{"action": action})
	redirect, _ := result["redirect_to"].(string)
	if redirect == "" {
		t.Fatalf("同意の応答がリダイレクト先を運んでいない: %v", result)
	}
	return redirect
}

// AuthorizationCode は `/authorize` からログインと同意までを通し、発行された認可コードを
// 返す。2 つ目の戻り値はリダイレクト先そのもので、`state` や `iss` の観測に使う。
func (b *oauthBrowser) AuthorizationCode(t *testing.T, query url.Values) (string, *url.URL) {
	t.Helper()
	_ = b.Authorize(t, query).Body.Close()
	b.SignIn(t, "user", stackUserPassword)
	redirect, err := url.Parse(b.Consent(t, "allow"))
	if err != nil {
		t.Fatalf("リダイレクト先を URL として読めない: %v", err)
	}
	code := redirect.Query().Get("code")
	if code == "" {
		t.Fatalf("リダイレクト先が認可コードを運んでいない: %s", redirect)
	}
	return code, redirect
}

// ExchangeCode は認可コードを `/token` で交換し、状態行と復号した本文を返す。
func (b *oauthBrowser) ExchangeCode(t *testing.T, code, verifier string) (int, map[string]any) {
	t.Helper()
	return b.PostToken(t, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {browserRedirectURI},
	})
}

// UserInfo は `/userinfo` へ、アクセストークンを Authorization ヘッダーの Bearer で送る。
// method は GET か POST で、OIDC Core §5.3 はどちらも受け付けることを求める。
func (b *oauthBrowser) UserInfo(t *testing.T, method, accessToken string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, b.base+"/userinfo", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("%s /userinfo: %v", method, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

// PostToken は `/token` へフォームを 1 通送る。クライアント認証は withBrowserFlow が
// seed した confidential クライアントで行う。
func (b *oauthBrowser) PostToken(t *testing.T, form url.Values) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, b.base+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(browserClientID, browserClientSecret)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

func (b *oauthBrowser) postJSON(t *testing.T, path, csrf string, payload any) map[string]any {
	t.Helper()
	status, result := b.postJSONAttempt(t, path, csrf, "", payload)
	if status != http.StatusOK {
		t.Fatalf("POST %s status=%d body=%v", path, status, result)
	}
	return result
}

// postJSONAttempt は成立しない応答も返す。csrf を空にすると二重送信が成立しない要求になる。
func (b *oauthBrowser) postJSONAttempt(
	t *testing.T, path, csrf, forwardedFor string, payload any,
) (int, map[string]any) {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return b.postBody(t, path, csrf, forwardedFor, encoded)
}

// PostRawJSON は body をそのまま送る。不正な JSON のように、値として組み立てられない
// body を渡すための入口である。json.Marshal を通す postJSONAttempt では、復号が失敗する
// 要求そのものを作れない。
func (b *oauthBrowser) PostRawJSON(t *testing.T, path, csrf, body string) (int, map[string]any) {
	t.Helper()
	return b.postBody(t, path, csrf, "", []byte(body))
}

func (b *oauthBrowser) postBody(
	t *testing.T, path, csrf, forwardedFor string, encoded []byte,
) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, b.base+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		request.Header.Set("X-Csrf-Token", csrf)
	}
	request.Header.Set("Origin", stackIssuer)
	if forwardedFor != "" {
		request.Header.Set("X-Forwarded-For", forwardedFor)
	}
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	result := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &result)
	}
	return response.StatusCode, result
}

// PushAuthorizationRequest は `/par` へクライアント認証付きで 1 回送り、状態行と
// 復号した本文を返す。事前送信は認可の前段なので、browser の cookie は関係しない。
func (b *oauthBrowser) PushAuthorizationRequest(t *testing.T, query url.Values) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, b.base+"/par", strings.NewReader(query.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(browserClientID, browserClientSecret)
	response, err := b.client.Do(request)
	if err != nil {
		t.Fatalf("POST /par: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	body := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return response.StatusCode, body
}

// SignIn は、トランザクションの利用者のログインセッションを置き、`/authorize/resume` から認可を続ける。
// 返す値は、Authentication のログインの応答と同じく、続きの画面を next に、クライアントへの応答を
// redirect_to に持つ。
//
// パスワードの照合、試行の制限、監査と、ログインの成功が認可を続ける結線は Authentication と
// 組み立て地点のテストが確かめる。ここでは、利用者名とパスワードの組が置いたものと一致するかだけを見る。
func (b *oauthBrowser) SignIn(t *testing.T, username, password string) map[string]any {
	t.Helper()
	s := b.stack
	if s.Sessions == nil {
		t.Fatal("SignIn には withAuthorizationCodeFlow が要る")
	}
	if want, ok := s.passwords[username]; !ok || want != password {
		t.Fatalf("SignIn: %q のパスワードが置いたものと一致しない", username)
	}
	ctx := s.RealmContext(t, b.realm)
	user, err := s.Users.FindByUsername(ctx, s.TenantID(t, b.realm), username)
	if err != nil || user == nil {
		t.Fatalf("SignIn: user %q=%v err=%v", username, user, err)
	}
	next := resumeWithLoginSession(t, b.client, b.base, s.TenantID(t, b.realm), s.Sessions, user.ID)
	result := map[string]any{}
	for key, value := range next {
		result[key] = value
	}
	return result
}

// resumeWithLoginSession は、Authentication のログインの代わりに、sessions に sub のログインセッションを
// 置いてその Cookie を client へ載せ、`/authorize/resume` から認可を続ける。base はレルムの入口
// （…/realms/<realm>）、tenantID はセッションを置くテナントである。
//
// 返す値は、ログインの API と同じく、続きの画面を next に、クライアントへの応答を redirect_to に持つ。
// `/authorize/resume` は画面への遷移を 303、クライアントへの応答を 302 で返すので、それぞれを写す。
func resumeWithLoginSession(
	t *testing.T, client *http.Client, base, tenantID string,
	sessions *authentication.SessionManager, sub string,
) map[string]string {
	t.Helper()
	authn, err := sessions.Create(tenantports.WithTenantID(t.Context(), tenantID), sub, []string{"pwd"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("login session: %v", err)
	}
	target, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar.SetCookies(target, []*http.Cookie{{Name: authentication.SessionCookie, Value: authn.SessionID, Path: "/"}})

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/authorize/resume", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET /authorize/resume: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	location := response.Header.Get("Location")
	if response.StatusCode < 300 || response.StatusCode >= 400 || location == "" {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("GET /authorize/resume status=%d body=%s", response.StatusCode, raw)
	}
	if response.StatusCode == http.StatusSeeOther {
		return map[string]string{"next": location}
	}
	return map[string]string{"redirect_to": location}
}
