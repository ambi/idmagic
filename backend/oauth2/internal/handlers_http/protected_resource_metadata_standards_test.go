package handlers_http_test

// docs/modules/oauth2/standards.md のうち、リソースサーバーが製品の設定を読む経路に立つ標準要件を観測する。
//
// 入口は OAuth2 の経路を組み立てたスタックの `/.well-known/oauth-protected-resource` と、保護リソースが
// 返す `WWW-Authenticate` である。認可サーバーと OpenID Provider のメタデータ、および JWKS の標準要件は、
// SigningKeys が公開する鍵で発行済みトークンを検証するので、組み立て地点のテストが担う。
//
// **配信された宣言を読むだけでは足りない。** 広告された `resource_metadata` URL が実際に文書を返すことまで
// 読む。発行済みトークンは `/authorize` からログインを経て `/token` へ至る経路で取る。ログインは
// Authentication が持つので、ログインセッションを置いて認可を続ける。

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	testingpasswords "github.com/ambi/idmagic/backend/shared/security/testing_passwords"

	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	mdIssuer       = "http://test"
	mdRealmPath    = "/realms/default"
	mdClientID     = "metadata-standards-client"
	mdClientSecret = "metadata-standards-client-secret"
	mdRedirectURI  = "https://app.example/cb"
	mdUsername     = "alice"
	mdUserID       = "user_alice"
	mdPassword     = "metadata-standards-password-1234"
	mdVerifier     = "metadata-standards-pkce-verifier-01234567890123"
	mdScope        = "openid profile email"

	// 登録済み McpResourceServer を 2 件置く。1 件だけでは、resource ごとに導出する
	// 実装と、resource を無視して固定の 1 文書を返す実装を区別できない。
	mdResourceA        = "https://tools.example/mcp"
	mdResourceB        = "https://reports.example/mcp"
	mdDisabledResource = "https://retired.example/mcp"
)

var (
	mdScopesA = []string{"tools:read", "tools:write"}
	mdScopesB = []string{"reports:read"}
)

type mdFixture struct {
	base string
	// sessions はログインの代わりにログインセッションを置く先である。
	sessions *authentication.SessionManager
}

// newMetadataFixture は cmd/internal/bootstrap と同じモジュール構成で、メタデータを
// 配る経路 (`/.well-known/*`、`/jwks`) と、その宣言どおりに動くことを読むための経路
// (`/authorize`、`/token`、`/userinfo`、保護された管理 API) を 1 つのスタックへ載せる。
//
// McpResourceServerRepo を空のまま渡さないのは、RFC9728-METADATA が「登録済みの
// McpResourceServer ごとに」と言っているためである。登録が 0 件のスタックでは、
// その「ごとに」が観測対象として存在しない。
func newMetadataFixture(t *testing.T) *mdFixture {
	t.Helper()
	now := time.Now().UTC()

	clients := oauth2.NewMemoryModule().ClientRepo
	secretHash := oauthdomain.HashClientSecret(mdClientSecret)
	_ = clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: mdClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{mdRedirectURI},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken,
		},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    mdScope,
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})

	resourceServers := oauth2.NewMemoryModule().McpResourceServerRepo
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "mcp-tools",
		Resource: mdResourceA, Name: "Tools", Scopes: mdScopesA,
		State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now,
	})
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "mcp-reports",
		Resource: mdResourceB, Name: "Reports", Scopes: mdScopesB,
		State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now,
	})
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "mcp-retired",
		Resource: mdDisabledResource, Name: "Retired", Scopes: []string{"retired:read"},
		State: oauthdomain.McpResourceServerDisabled, CreatedAt: now, UpdatedAt: now,
	})

	hasher := testingpasswords.NewHasher()
	passwordHash, err := hasher.Hash(mdPassword)
	if err != nil {
		t.Fatal(err)
	}
	email := "alice@example.test"
	users := idmanagement.NewMemoryModule().UserRepo
	_ = users.Save(context.Background(), &userdomain.User{
		ID: mdUserID, PreferredUsername: mdUsername, PasswordHash: passwordHash,
		Email: &email, EmailVerified: true,
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	})

	tenants := tenancy.NewMemoryModule().TenantRepo
	if err := tenants.Save(t.Context(), &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}

	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	signer := oauth2.NewJWTSigner(mdIssuer, keyStore)
	sessionManager := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()

	e := echo.New()
	registerOAuth2Server(e, serverDeps{
		Issuer:     mdIssuer,
		TenantRepo: tenants,
		// メタデータ文書のエンドポイントは TypeSpec 由来の実行時契約から導出される。
		// 契約を渡さないスタックは文書そのものを組み立てられないので、本項目の 7 件の標準要件が
		// 1 つも観測できない。
		Contract: spec.CurrentRuntimeContract(),
		OAuth2: oauth2.Module{
			ClientRepo:                 clients,
			ConsentRepo:                oauth2.NewMemoryModule().ConsentRepo,
			RequestStore:               oauth2.NewMemoryModule().RequestStore,
			CodeStore:                  oauth2.NewMemoryModule().CodeStore,
			PARStore:                   oauth2.NewMemoryModule().PARStore,
			RefreshStore:               oauth2.NewMemoryModule().RefreshStore,
			McpResourceServerRepo:      resourceServers,
			ClientAssertionReplayStore: oauth2.NewMemoryModule().ClientAssertionReplayStore,
			DpopReplayStore:            oauth2.NewMemoryModule().DpopReplayStore,
			AccessTokenDenylist:        oauth2.NewMemoryModule().AccessTokenDenylist,
			TokenIssuer:                signer,
			TokenIntrospector:          signer,
		},
		IdManagement:  idmanagement.Module{UserRepo: users},
		AuthnResolver: sessionManager,
		KeyStore:      keyStore,
	})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return &mdFixture{base: server.URL + mdRealmPath, sessions: sessionManager}
}

// protectedResourceMetadata は保護リソースのメタデータ文書を取得する。
func (f *mdFixture) protectedResourceMetadata(t *testing.T, query url.Values) map[string]any {
	t.Helper()
	target := f.base + "/.well-known/oauth-protected-resource"
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	return getJSON[map[string]any](t, http.DefaultClient, target)
}

// reach は広告された絶対 URL をそのまま 1 回叩き、状態コードを返す。文書が名乗った
// エンドポイントが実在するかは、名前の形ではなくこの応答でしか読めない。
//
// 広告される URL は本番の issuer (`http://test`) を前もつ。httptest のポートはそれと
// 違うので、issuer の前置きだけをテストサーバーの実アドレスへ読み替える。読み替えの
// 対象はホストだけで、製品が組み立てたパスとクエリには触れない。
//
// リダイレクトは追わない。追うと、経路が実在して 3xx を返したことと、その転送先が
// 存在しないことが 1 つの状態コードに潰れる。`/end_session` は引数なしのリクエストを
// 転送するので、実際にここで潰れた。
func (f *mdFixture) reach(t *testing.T, method, advertised string) int {
	t.Helper()
	local := strings.Replace(advertised, mdIssuer+mdRealmPath, f.base, 1)
	if local == advertised {
		t.Fatalf("広告された URL %q が issuer %q で始まっていない", advertised, mdIssuer+mdRealmPath)
	}
	request, err := http.NewRequest(method, local, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, local, err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode
}

// bearerJSON は広告された絶対 URL へ Authorization ヘッダーでトークンを提示し、
// 応答の JSON を返す。広告された提示方法が実際に通ることは、この形でしか読めない。
func (f *mdFixture) bearerJSON(t *testing.T, method, advertised, accessToken string) map[string]any {
	t.Helper()
	local := strings.Replace(advertised, mdRealmIssuer, f.base, 1)
	request, err := http.NewRequest(method, local, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, local, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s %s status=%d body=%s", method, local, response.StatusCode, raw)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("%s %s の応答が JSON ではない: %v body=%s", method, local, err, raw)
	}
	return body
}

// challenge は保護リソースを 1 回叩き、状態コードと `WWW-Authenticate` を返す。
func (f *mdFixture) challenge(t *testing.T, path, accessToken string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, f.base+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode, response.Header.Get("WWW-Authenticate")
}

// challengeParameter は `WWW-Authenticate` から 1 つの認証パラメーターの値を取り出す。
func challengeParameter(t *testing.T, header, name string) string {
	t.Helper()
	for part := range strings.SplitSeq(header, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found {
			continue
		}
		// 先頭の要素は `Bearer error="..."` の形で scheme を伴う。
		key = strings.TrimSpace(strings.TrimPrefix(key, "Bearer "))
		if key != name {
			continue
		}
		unquoted, err := strconv.Unquote(strings.TrimSpace(value))
		if err != nil {
			t.Fatalf("認証パラメーター %s の値が引用符付き文字列ではない: %q", name, value)
		}
		return unquoted
	}
	return ""
}

type mdTokenResponse struct {
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
	TokenType   string `json:"token_type"`
}

// tokens は正式な入口だけを通して、この利用者を主体とするトークンを 1 組取る。
func (f *mdFixture) tokens(t *testing.T) mdTokenResponse {
	t.Helper()
	sum := sha256.Sum256([]byte(mdVerifier))
	query := url.Values{
		"client_id": {mdClientID}, "redirect_uri": {mdRedirectURI},
		"response_type": {"code"}, "scope": {mdScope}, "state": {"state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	client := browserClient(t)
	response, err := client.Get(f.base + "/authorize?" + query.Encode())
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	_ = response.Body.Close()
	next := resumeWithLoginSession(t, client, f.base, tenancydomain.DefaultTenantID, f.sessions, mdUserID)
	redirect := next["redirect_to"]
	if redirect == "" {
		consent := getJSON[struct {
			CSRFToken string `json:"csrf_token"`
		}](t, client, f.base+"/api/auth/transaction")
		result := postJSON[map[string]string](t, client, f.base+"/api/auth/consent", consent.CSRFToken,
			map[string]string{"action": "allow"})
		redirect = result["redirect_to"]
	}
	parsed, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	code := parsed.Query().Get("code")
	if code == "" {
		t.Fatalf("認可コードが返らなかった: %s", redirect)
	}

	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code},
		"code_verifier": {mdVerifier}, "redirect_uri": {mdRedirectURI},
		"client_id": {mdClientID},
	}
	request, err := http.NewRequest(http.MethodPost, f.base+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(url.QueryEscape(mdClientID), url.QueryEscape(mdClientSecret))
	tokenResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = tokenResponse.Body.Close() }()
	raw, _ := io.ReadAll(tokenResponse.Body)
	if tokenResponse.StatusCode != http.StatusOK {
		t.Fatalf("/token status=%d body=%s", tokenResponse.StatusCode, raw)
	}
	var parsedTokens mdTokenResponse
	if err := json.Unmarshal(raw, &parsedTokens); err != nil {
		t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, raw)
	}
	return parsedTokens
}

// stringsOf は文書の配列値を文字列のスライスにする。要素が文字列でなければ落とす。
func stringsOf(t *testing.T, doc map[string]any, field string) []string {
	t.Helper()
	raw, ok := doc[field]
	if !ok {
		t.Fatalf("%s が文書に無い", field)
	}
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("%s が配列ではない: %#v", field, raw)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok {
			t.Fatalf("%s の要素が文字列ではない: %#v", field, item)
		}
		values = append(values, value)
	}
	return values
}

// resourceOf は文書の resource を返す。
func resourceOf(t *testing.T, doc map[string]any) string {
	t.Helper()
	value, ok := doc["resource"].(string)
	if !ok || value == "" {
		t.Fatalf("resource が文字列として入っていない: %#v", doc["resource"])
	}
	return value
}

// mdMissingScopes は want のうち got に無いものを返す。
func mdMissingScopes(got, want []string) []string {
	missing := make([]string, 0, len(want))
	for _, scope := range want {
		if !slices.Contains(got, scope) {
			missing = append(missing, scope)
		}
	}
	return missing
}

// apiTokenScopeSample は `account`、`management`、SCIM のそれぞれから 1 つずつ選ぶ。
// AllScopes() をそのまま期待値にすると、製品と同じ式を書き写すだけになり、3 系統の
// どれかが欠けても気づかない。
var apiTokenScopeSample = []string{
	string(apitokendomain.ScopeAccountRead),
	string(apitokendomain.ScopeAccountWrite),
	string(apitokendomain.ScopeUsersRead),
	string(apitokendomain.ScopeTenantsRead),
	string(apitokendomain.ScopeScimUsersRead),
	string(apitokendomain.ScopeScimGroupsWrite),
}

// mdRealmIssuer は realm の正式な発行者識別子である。製品が広告する URL はこれを前に
// 置くので、期待値の側でも 1 か所に置く。
const mdRealmIssuer = mdIssuer + mdRealmPath

// 指定して Protected Resource Metadata を取得できるようにする。
//
// この標準要件が固定しているのは配信の場所と指定の方法である。中身が正しくても、
// 場所とパラメーター名が違えば適合クライアントは辿り着けない。
//
// パラメーター名を実際に読んでいることは、別名で同じ値を送った要求が当のリソースの
// 文書を返さないことで読む。名前を無視して「URL らしい値」を拾う実装は、指定した
// つもりのないリソースの文書を返してしまう。
//
//spec:covers RFC9728-WELL-KNOWN (required): `/.well-known/oauth-protected-resource` で `resource` を
func TestProtectedResourceMetadataIsFetchedFromTheWellKnownPathByResource(t *testing.T) {
	t.Parallel()
	fixture := newMetadataFixture(t)

	metadata := fixture.protectedResourceMetadata(t, url.Values{"resource": {mdResourceA}})
	if got := resourceOf(t, metadata); got != mdResourceA {
		t.Errorf("resource = %q, want %q", got, mdResourceA)
	}

	// 指定は `resource` という名前でしか効かない。別名で送った同じ値は、指定なしと
	// 同じ realm の文書へ落ちる。
	byOtherName := fixture.protectedResourceMetadata(t, url.Values{"aud": {mdResourceA}})
	if got := resourceOf(t, byOtherName); got == mdResourceA {
		t.Errorf("`aud` で送った値が resource として効いている: %q", got)
	}
}

// 対応する `authorization_servers` と対応スコープを含む Protected Resource Metadata を
// 配信する。
//
// 「ごとに」は 2 件以上の登録でしか読めない。1 件だけを見ると、登録から導出する実装と、
// 登録を無視して固定の 1 文書を返す実装が同じ観測になる。
//
// 「登録済みの」は、登録されていないリソースと Disabled なリソースが拒否されることで
// 読む。要求された値をそのまま書き戻す実装は、この 2 つを通してしまう。
//
// `authorization_servers` は、広告された URL が実際に Authorization Server Metadata を
// 返すことまで読む。到達できない発行者を指す文書は、クライアントの経路を組み立てない。
//
//spec:covers RFC9728-METADATA (required): 登録済みの `McpResourceServer` ごとに、対象リソースに
//spec:covers REQ-OAUTH2-126: 接続先の scopes_supported は段階のスコープと登録のスコープを返す
func TestProtectedResourceMetadataIsDerivedFromEachRegisteredResourceServer(t *testing.T) {
	t.Parallel()
	fixture := newMetadataFixture(t)

	for _, testCase := range []struct {
		resource string
		scopes   []string
	}{
		{mdResourceA, mdScopesA},
		{mdResourceB, mdScopesB},
	} {
		metadata := fixture.protectedResourceMetadata(t, url.Values{"resource": {testCase.resource}})

		if got := resourceOf(t, metadata); got != testCase.resource {
			t.Errorf("resource = %q, want %q", got, testCase.resource)
		}
		// 段階のスコープはすべての接続先が持ち、登録のスコープの前に並ぶ (REQ-OAUTH2-126)。
		want := append(slices.Clone(spec.McpTierScopes), testCase.scopes...)
		if got := stringsOf(t, metadata, "scopes_supported"); !slices.Equal(got, want) {
			t.Errorf("%s の scopes_supported = %v, want %v", testCase.resource, got, want)
		}
		servers := stringsOf(t, metadata, "authorization_servers")
		if !slices.Equal(servers, []string{mdRealmIssuer}) {
			t.Errorf("%s の authorization_servers = %v, want [%q]", testCase.resource, servers, mdRealmIssuer)
		}
		// 広告された認可サーバーが実際にメタデータを配っていること。
		advertised := servers[0] + "/.well-known/oauth-authorization-server"
		if status := fixture.reach(t, http.MethodGet, advertised); status != http.StatusOK {
			t.Errorf("広告された authorization_servers の %q が status=%d を返した", advertised, status)
		}
	}

	// 登録されていないリソースと Disabled なリソースは配信の対象ではない。
	for _, resource := range []string{"https://unregistered.example/mcp", mdDisabledResource} {
		status := fixture.reach(t, http.MethodGet,
			mdRealmIssuer+"/.well-known/oauth-protected-resource?resource="+url.QueryEscape(resource))
		if status != http.StatusBadRequest {
			t.Errorf("登録されていない、または Disabled な %q に status=%d を返した; want 400", resource, status)
		}
	}
}

// 対する Protected Resource Metadata と `account`、`management`、SCIM の各スコープ、
// 対応する `bearer_methods_supported` を公開する。
//
// この標準要件は 3 つのことを言っている。未指定のときの対象が realm の IdMagic API であること、
// 3 系統のスコープを載せること、対応する提示方法を載せることである。
//
// スコープは 3 系統からそれぞれ標本を取って読む。`AllScopes()` をそのまま期待値に
// 写すと、製品と同じ式を 2 度書くだけになり、どれか 1 系統が落ちても気づかない。
//
// `bearer_methods_supported` は、載っている名前だけでなく、その方法が実際に通ることを
// 対で読む。`header` と書いてあるのにヘッダー提示が通らない実装は、宣言だけを見ている
// 限り区別できない。
//
//spec:covers RFC9728-IDMAGIC-API (required): `resource` が未指定であれば、realm の IdMagic API に
func TestProtectedResourceMetadataWithoutAResourceDescribesTheRealmApi(t *testing.T) {
	t.Parallel()
	fixture := newMetadataFixture(t)

	metadata := fixture.protectedResourceMetadata(t, nil)

	if got := resourceOf(t, metadata); got != mdRealmIssuer {
		t.Errorf("resource = %q, want realm の IdMagic API %q", got, mdRealmIssuer)
	}
	if servers := stringsOf(t, metadata, "authorization_servers"); !slices.Equal(servers, []string{mdRealmIssuer}) {
		t.Errorf("authorization_servers = %v, want [%q]", servers, mdRealmIssuer)
	}

	scopes := stringsOf(t, metadata, "scopes_supported")
	if missing := mdMissingScopes(scopes, apiTokenScopeSample); len(missing) > 0 {
		t.Errorf("scopes_supported に %v が無い: %v", missing, scopes)
	}

	methods := stringsOf(t, metadata, "bearer_methods_supported")
	if !slices.Contains(methods, "header") {
		t.Fatalf("bearer_methods_supported に header が無い: %v", methods)
	}

	// 広告した提示方法が実際に通ること。
	tokens := fixture.tokens(t)
	userinfo := fixture.bearerJSON(t, http.MethodGet, mdRealmIssuer+"/userinfo", tokens.AccessToken)
	if userinfo["sub"] != mdUserID {
		t.Errorf("header 提示でリソースへ届かなかった: %#v", userinfo)
	}
}

// `403 insufficient_scope` レスポンスでは、当該 realm の Protected Resource Metadata URL を
// `resource_metadata` 認証パラメーターで提示する。
//
// この標準要件は 2 つの応答を名指ししているので、2 つとも読む。片方だけを観測すると、拒否の分岐が
// 2 本あるうち 1 本にしか付けていない実装を見逃す。
//
// 提示された URL は、それ自体が Protected Resource Metadata を返すところまで読む。
// この認証パラメーターの目的は、トークンを持たないクライアントに次の一手を教えることに
// あるので、辿れない URL では標準要件の言うことが果たされない。
//
//spec:covers RFC9728-CHALLENGE (required): ベアラー保護リソースの `401 invalid_token` と
//spec:covers EX-OAUTH2-044-01, EX-OAUTH2-044-02: 401 と 403 の WWW-Authenticate は、error と必要なスコープ、および辿れる resource_metadata URL を引用符付きの auth-param として運ぶ。
func TestBearerChallengesPointAtTheRealmProtectedResourceMetadata(t *testing.T) {
	t.Parallel()
	fixture := newMetadataFixture(t)
	tokens := fixture.tokens(t)

	for _, testCase := range []struct {
		name       string
		path       string
		token      string
		wantStatus int
		wantError  string
		// wantScope は insufficient_scope のときだけ立てる。不足したスコープを
		// 名乗らない challenge は、クライアントに次の一手を教えられない。
		wantScope string
	}{
		{
			// 検証できないトークンの提示。
			name: "invalid_token", path: "/api/account/v1/consents", token: "not.a.valid.token",
			wantStatus: http.StatusUnauthorized, wantError: "invalid_token",
		},
		{
			// 有効だが、この API が要求するスコープを持たないトークンの提示。
			name: "insufficient_scope", path: "/api/admin/v1/clients", token: tokens.AccessToken,
			wantStatus: http.StatusForbidden, wantError: "insufficient_scope",
			wantScope: "idmagic.admin",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			status, header := fixture.challenge(t, testCase.path, testCase.token)
			if status != testCase.wantStatus {
				t.Fatalf("status = %d, want %d (challenge=%q)", status, testCase.wantStatus, header)
			}
			if got := challengeParameter(t, header, "error"); got != testCase.wantError {
				t.Fatalf("error = %q, want %q (challenge=%q)", got, testCase.wantError, header)
			}
			if got := challengeParameter(t, header, "scope"); got != testCase.wantScope {
				t.Fatalf("scope = %q, want %q (challenge=%q)", got, testCase.wantScope, header)
			}

			advertised := challengeParameter(t, header, "resource_metadata")
			want := mdRealmIssuer + "/.well-known/oauth-protected-resource"
			if advertised != want {
				t.Fatalf("resource_metadata = %q, want %q", advertised, want)
			}

			// 提示された URL が実際に当の realm の文書を返すこと。
			metadata := getJSON[map[string]any](t, http.DefaultClient,
				strings.Replace(advertised, mdRealmIssuer, fixture.base, 1))
			if got := resourceOf(t, metadata); got != mdRealmIssuer {
				t.Errorf("提示された URL が返した resource = %q, want %q", got, mdRealmIssuer)
			}
		})
	}
}
