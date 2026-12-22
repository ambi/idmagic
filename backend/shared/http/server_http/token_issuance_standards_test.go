package server_http_test

// docs/modules/oauth2/standards.md のうち、トークンの発行と交換の入口に立つ 15 件の
// 標準要件を観測する。
//
// 入口は Register が組み立てたスタックの `/token` である。この 15 件の標準要件が言っているのは
// 「何を出すか」なので、出たトークンの payload を復号して直接読む。応答が 200 である
// ことや、そのトークンで保護リソースへ到達できることでは足りない。
// 標準要件が列挙して
// いる claim のうち認証が読まないものは、到達できるという観測では固定できない。

import (
	"context"
	stdcrypto "crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/accesscontrol"
	"github.com/ambi/idmagic/backend/authentication"
	authorizationlocal "github.com/ambi/idmagic/backend/shared/policy/authorization_local"

	"github.com/ambi/idmagic/backend/idmanagement"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"

	"github.com/labstack/echo/v5"

	testingpasswords "github.com/ambi/idmagic/backend/shared/security/testing_passwords"

	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"

	"github.com/ambi/idmagic/backend/shared/spec"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

const (
	tiIssuer           = "http://test"
	tiClientID         = "token-issuance-client"
	tiClientSecret     = "token-issuance-client-secret"
	tiPublicClientID   = "token-issuance-public-client"
	tiAssertionClient  = "token-issuance-assertion-client"
	tiM2MClientID      = "token-issuance-m2m-client"
	tiRedirectURI      = "https://app.example/cb"
	tiUsername         = "alice"
	tiUserID           = "user_alice"
	tiPassword         = "token-issuance-password-1234"
	tiResource         = "https://api.example/orders"
	tiOtherResource    = "https://api.example/invoices"
	tiMcpResource      = "https://mcp.example/mcp"
	tiUnsharedResource = "https://mcp.example/unshared"
	tiVerifier         = "token-issuance-standards-pkce-verifier-01234567890"
)

type tiFixture struct {
	base            string
	assertionKey    *rsa.PrivateKey
	tenants         tenantports.TenantRepository
	refreshTokens   oauthports.RefreshTokenStore
	resourceServers oauthports.McpResourceServerRepository
	codes           oauthports.AuthorizationCodeStore
	users           userports.UserRepository
	events          *eventRecorder
}

// newTokenIssuanceFixture は本番と同じ Register で `/authorize` と `/token` を 1 つの
// スタックへ載せる。テナント記録を持たせるのは、委譲深さの上限がテナントから
// 解決されるためである。解決器を差し替えると、その配線ごと観測できなくなる。
func newTokenIssuanceFixture(t *testing.T) *tiFixture {
	t.Helper()
	now := time.Now().UTC()

	assertionKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	clients := oauth2.NewMemoryModule().ClientRepo
	secretHash := oauthdomain.HashClientSecret(tiClientSecret)
	_ = clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: tiClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{tiRedirectURI},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken,
			spec.GrantClientCredentials, spec.GrantTokenExchange,
		},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile offline_access read write idmagic.account idmagic.admin",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})
	// public クライアントは client_credentials を宣言していても使えない。
	_ = clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: tiPublicClientID, ClientType: spec.ClientPublic,
		RedirectURIs:             []string{tiRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantClientCredentials},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodNone,
		Scope:                    "openid read",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})
	// client_credentials だけを使うクライアント。利用者の主体を要るスコープを登録しないので、
	// 登録したスコープ全体をそのまま要求として扱える。
	_ = clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: tiM2MClientID, ClientSecretHash: &secretHash,
		ClientType:               spec.ClientConfidential,
		GrantTypes:               []spec.GrantType{spec.GrantClientCredentials},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "read write",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})
	_ = clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: tiAssertionClient, ClientType: spec.ClientConfidential,
		RedirectURIs:            []string{tiRedirectURI},
		GrantTypes:              []spec.GrantType{spec.GrantClientCredentials},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodPrivateKeyJwt,
		Scope:                   "read",
		JWKS: map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "assertion-key",
			"n": base64.RawURLEncoding.EncodeToString(assertionKey.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(assertionKey.PublicKey.E)).Bytes()),
		}}},
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})

	hasher := testingpasswords.NewHasher()
	passwordHash, err := hasher.Hash(tiPassword)
	if err != nil {
		t.Fatal(err)
	}
	users := idmanagement.NewMemoryModule().UserRepo
	_ = users.Save(context.Background(), &userdomain.User{
		ID: tiUserID, PreferredUsername: tiUsername, PasswordHash: passwordHash,
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	})

	resourceServers := oauth2.NewMemoryModule().McpResourceServerRepo
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		DPoPRequired: new(false), ID: "rs-orders", Resource: tiResource, Name: "Orders API",
		Scopes: []string{"openid", "profile", "offline_access", "read", "write"},
		State:  oauthdomain.McpResourceServerActive,
	})
	// MCP のリソースサーバー。OpenID Connect のスコープも offline_access も登録しない。
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		DPoPRequired: new(false), ID: "rs-mcp", Resource: tiMcpResource, Name: "MCP",
		Scopes: []string{"read", "tools:call"}, State: oauthdomain.McpResourceServerActive,
	})
	// どのクライアントにも登録していないスコープだけを持つ MCP のリソースサーバー。
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		DPoPRequired: new(false), ID: "rs-mcp-unshared", Resource: tiUnsharedResource, Name: "MCP unshared",
		Scopes: []string{"tools:call"}, State: oauthdomain.McpResourceServerActive,
	})
	// 無効な資源サーバー。登録済みでも `Active` でなければ audience にできない。
	_ = resourceServers.Save(context.Background(), &oauthdomain.McpResourceServer{
		DPoPRequired: new(false), ID: "rs-invoices", Resource: tiOtherResource, Name: "Invoices API",
		Scopes: []string{"read"}, State: oauthdomain.McpResourceServerDisabled,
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
	signer := oauth2.NewJWTSigner(tiIssuer, keyStore)
	sessionManager := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()
	refreshTokens := oauth2.NewMemoryModule().RefreshStore
	codes := oauth2.NewMemoryModule().CodeStore

	startupComplete := &atomic.Bool{}
	startupComplete.Store(true)
	events := &eventRecorder{}
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:          tiIssuer,
		TenantRepo:      tenants,
		StartupComplete: startupComplete,
		ShuttingDown:    &atomic.Bool{},
		Emit:            events.record,
		OAuth2: oauth2.Module{
			ClientRepo: clients, ConsentRepo: oauth2.NewMemoryModule().ConsentRepo,
			RequestStore: oauth2.NewMemoryModule().RequestStore,
			CodeStore:    codes,
			PARStore:     oauth2.NewMemoryModule().PARStore, RefreshStore: refreshTokens,
			McpResourceServerRepo:      resourceServers,
			ClientAssertionReplayStore: oauth2.NewMemoryModule().ClientAssertionReplayStore,
			AccessTokenDenylist:        oauth2.NewMemoryModule().AccessTokenDenylist,
			Authorizer:                 authorizationlocal.Local{},
		},
		// 接続先を指す発行は段階のスコープを割当に絞る (REQ-OAUTH2-124)。本番と同じく割当を読めるようにする。
		AccessControl:     accesscontrol.NewMemoryModule(),
		UserRepo:          users,
		Authentication:    authentication.Module{TrustedDeviceRepo: authentication.NewMemoryModule(nil).TrustedDeviceRepo},
		KeyStore:          keyStore,
		TokenIssuer:       signer,
		TokenIntrospector: signer,
		PasswordHasher:    hasher,
		// アカウント API のステップアップを Bearer で確かめるテストが、パスワードの変更まで進む。
		PasswordHistoryRepo: authentication.NewMemoryModule(nil).PasswordHistoryRepo,
		SessionManager:      sessionManager,
		AuthnResolver:       sessionManager,
	})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return &tiFixture{
		base: server.URL + "/realms/default", assertionKey: assertionKey,
		tenants: tenants, refreshTokens: refreshTokens, resourceServers: resourceServers, codes: codes, events: events, users: users,
	}
}

// postToken は `/token` へフォームを 1 通送る。decorate が無ければ confidential
// クライアントの Basic 認証を付ける。
func (f *tiFixture) postToken(
	t *testing.T, form url.Values, decorate ...func(*http.Request),
) (int, string) {
	t.Helper()
	status, _, body := f.postTokenWithHeaders(t, form, decorate...)
	return status, body
}

// postTokenWithHeaders は postToken と同じ要求を送り、応答のヘッダーも返す。
func (f *tiFixture) postTokenWithHeaders(
	t *testing.T, form url.Values, decorate ...func(*http.Request),
) (int, http.Header, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, f.base+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if len(decorate) == 0 {
		request.SetBasicAuth(tiClientID, tiClientSecret)
	}
	for _, apply := range decorate {
		apply(request)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, response.Header, string(body)
}

// tokenResponse は成功した `/token` 応答を読む。
type tiTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
}

func (f *tiFixture) mustToken(t *testing.T, form url.Values) tiTokenResponse {
	t.Helper()
	status, body := f.postToken(t, form)
	if status != http.StatusOK {
		t.Fatalf("/token status=%d body=%s", status, body)
	}
	var parsed tiTokenResponse
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, body)
	}
	return parsed
}

// jwtParts は JWT の header と payload を復号して返す。
func jwtParts(t *testing.T, token string) (header, payload map[string]any) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("JWT ではない: %q", token)
	}
	decode := func(segment string) map[string]any {
		raw, err := base64.RawURLEncoding.DecodeString(segment)
		if err != nil {
			t.Fatalf("復号: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("JSON ではない: %v", err)
		}
		return out
	}
	return decode(parts[0]), decode(parts[1])
}

// authorizationCode は正式な入口だけを通して認可コードを 1 本取る。
func (f *tiFixture) authorizationCode(t *testing.T, extra url.Values) string {
	t.Helper()
	sum := sha256.Sum256([]byte(tiVerifier))
	query := url.Values{
		"client_id": {tiClientID}, "redirect_uri": {tiRedirectURI},
		"response_type": {"code"}, "scope": {"openid profile offline_access"},
		"state":                 {"state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	maps.Copy(query, extra)
	redirect := f.authorizationRedirect(t, query)
	code := redirect.Query().Get("code")
	if code == "" {
		t.Fatalf("認可コードが返らなかった: %s", redirect)
	}
	return code
}

// authorizationRedirect は query のとおりに `/authorize` を要求し、ログインと同意を経て
// クライアントへ返る宛先を返す。query に既定値を補わないので、省いたパラメーターを観測できる。
func (f *tiFixture) authorizationRedirect(t *testing.T, query url.Values) *url.URL {
	t.Helper()
	client := browserClient(t)
	response, err := client.Get(f.base + "/authorize?" + query.Encode())
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("/authorize status=%d", response.StatusCode)
	}
	if location := response.Header.Get("Location"); strings.HasPrefix(location, tiRedirectURI) {
		t.Fatalf("/authorize がログインの前にクライアントへ返した: %s", location)
	}
	transaction := getJSON[struct {
		Kind      string `json:"kind"`
		CSRFToken string `json:"csrf_token"`
	}](t, client, f.base+"/api/auth/transaction")
	next := postJSON[map[string]string](t, client, f.base+"/api/auth/login", transaction.CSRFToken,
		map[string]string{"username": tiUsername, "password": tiPassword})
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
	return parsed
}

// expire は発行済みの認可コードを、発行から 60 秒を超えて期限切れの状態にする。
// SCL の AuthorizationCodeTtl (60s) を実時間で待つ代わりに、保存層の ExpiresAt を
// 書き換える。
func (f *tiFixture) expireCode(t *testing.T, code string) {
	t.Helper()
	ctx := context.Background()
	rec, err := f.codes.Find(ctx, code)
	if err != nil || rec == nil {
		t.Fatalf("認可コードが見つからない: %v %+v", err, rec)
	}
	rec.IssuedAt = time.Now().Add(-90 * time.Second).UTC()
	rec.ExpiresAt = time.Now().Add(-30 * time.Second).UTC()
	if err := f.codes.Save(ctx, rec); err != nil {
		t.Fatalf("認可コードの期限を書き換えられない: %v", err)
	}
}

func (f *tiFixture) codeExchangeForm(code string, extra url.Values) url.Values {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code},
		"code_verifier": {tiVerifier}, "redirect_uri": {tiRedirectURI},
	}
	maps.Copy(form, extra)
	return form
}

func assertNoTokenInBody(t *testing.T, what, body string) {
	t.Helper()
	for _, field := range []string{`"access_token"`, `"refresh_token"`, `"id_token"`} {
		if strings.Contains(body, field) {
			t.Fatalf("%s: 拒否された応答が %s を運んでいる body=%s", what, field, body)
		}
	}
}

// assertOAuthErrorCode は拒否された `/token` 応答の `error` を読む。状態行だけでは、
// 具体例が名指すエラー種別と違う理由で落ちた実装を見分けられない。
func assertOAuthErrorCode(t *testing.T, what, body, want string) {
	t.Helper()
	var decoded struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("%s: 応答を JSON として読めない body=%s: %v", what, body, err)
	}
	if decoded.Error != want {
		t.Fatalf("%s: error=%q, want %q body=%s", what, decoded.Error, want, body)
	}
}

// refreshRecord は平文のリフレッシュトークンに対応する保存層の記録を返す。
func (f *tiFixture) refreshRecord(ctx context.Context, t *testing.T, token string) *oauthdomain.RefreshTokenRecord {
	t.Helper()
	record, err := f.refreshTokens.FindByHash(ctx, oauthdomain.HashRefreshToken(token))
	if err != nil || record == nil {
		t.Fatalf("リフレッシュトークンの記録が見つからない: record=%v err=%v", record, err)
	}
	return record
}

// Client Credentials Grant は confidential クライアントに限って許可し、
// Resource Owner Password Credentials Grant は提供しない。
//
// `RFC6749-PASSWORD-GRANT` の Statement は製品の制約ではなく標準側の機能を書いて
// いるので、観測は「そのグラントを要求するリクエストが通らないこと」と「通らなかった
// 結果としてトークンが 1 つも出ていないこと」の対になる。利用者の正しい資格情報を
// 載せて送るのが要点である。誤った資格情報で送ると、グラントを提供している実装でも
// 同じ拒否になり、提供の有無を区別できない。
//
// public クライアントの制限は登録ではなくグラントの利用に置く。RFC 6749 §4.4 が制限するのは
// このグラントを使うことであり、登録を受理した public クライアントも /token で
// unauthorized_client を受ける。
//
//spec:covers RFC6749-CLIENT-CREDENTIALS (optional), RFC6749-PASSWORD-GRANT (excluded), EX-OAUTH2-026-01: confidential クライアントの client_credentials は sub=client_id の access_token だけを返して AccessTokenIssued を発行し、client_credentials を宣言した public クライアントは 400 unauthorized_client でトークンを受け取らず、password グラントは正しい資格情報でも通らない。
func TestClientCredentialsIsConfidentialOnlyAndPasswordGrantIsNotOffered(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)

	// 対照: confidential クライアントの client_credentials は通る。
	issued := fixture.mustToken(t, url.Values{
		"grant_type": {"client_credentials"}, "scope": {"read"},
	})
	if issued.AccessToken == "" {
		t.Fatal("confidential クライアントの client_credentials でトークンが出ない")
	}
	// M2M の発行なので、利用者のいないトークンに refresh を付けない。付けてしまうと
	// クライアント認証を持たない経路から無期限に再発行できる。
	if issued.RefreshToken != "" {
		t.Fatalf("client_credentials がリフレッシュトークンを返した: %q", issued.RefreshToken)
	}
	if sub := accessTokenClaims(t, issued.AccessToken)["sub"]; sub != tiClientID {
		t.Fatalf("sub = %#v, want %q (client_credentials の主体はクライアント自身)", sub, tiClientID)
	}
	fixture.events.assertEmitted(t, "AccessTokenIssued")

	// public クライアントは、同じグラントを宣言していても使えない。
	status, body := fixture.postToken(t, url.Values{
		"grant_type": {"client_credentials"}, "scope": {"read"},
		"client_id": {tiPublicClientID},
	}, func(request *http.Request) {})
	if status != http.StatusBadRequest {
		t.Fatalf("public クライアントの client_credentials: status=%d, want 400 body=%s", status, body)
	}
	assertOAuthErrorCode(t, "public クライアント", body, "unauthorized_client")
	assertNoTokenInBody(t, "public クライアント", body)

	// password グラントは、利用者の正しい資格情報を載せても提供されない。
	status, body = fixture.postToken(t, url.Values{
		"grant_type": {"password"},
		"username":   {tiUsername}, "password": {tiPassword},
		"scope": {"openid"},
	})
	if status == http.StatusOK {
		t.Fatalf("password グラントが受理された: %s", body)
	}
	assertNoTokenInBody(t, "password グラント", body)
}

// RFC 6749 §4.4.2 は `client_credentials` の `scope` を OPTIONAL とし、§3.3 は省略時に既定値で
// 処理するか拒否するかを認可サーバーに委ねる。製品の既定値はクライアントに登録したスコープである。
//
// 既定値は応答の `scope` だけでなく、発行したアクセストークンの `scope` クレームでも読む。
// 応答だけを登録値で埋め、トークンを空のスコープで発行する実装を区別するためである。
// 対照として、`scope` を一つに絞った要求ではそのスコープだけが載ることを先に確かめる。
// 登録値を常に載せる実装は、省略の試験だけでは見分けられない。
//
//spec:covers RFC6749-CLIENT-CREDENTIALS-SCOPE (optional): scope を省いた client_credentials は、登録したスコープを応答とアクセストークンの両方に載せる。
func TestClientCredentialsWithoutScopeUsesTheRegisteredScope(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	issue := func(t *testing.T, form url.Values) tiTokenResponse {
		t.Helper()
		form.Set("grant_type", "client_credentials")
		status, body := fixture.postToken(t, form, func(request *http.Request) {
			request.SetBasicAuth(tiM2MClientID, tiClientSecret)
		})
		if status != http.StatusOK {
			t.Fatalf("client_credentials status=%d body=%s", status, body)
		}
		var parsed tiTokenResponse
		if err := json.Unmarshal([]byte(body), &parsed); err != nil {
			t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, body)
		}
		return parsed
	}
	scopes := func(issued tiTokenResponse) (response, token []string) {
		claim, _ := accessTokenClaims(t, issued.AccessToken)["scope"].(string)
		response, token = strings.Fields(issued.Scope), strings.Fields(claim)
		slices.Sort(response)
		slices.Sort(token)
		return response, token
	}

	narrowed := issue(t, url.Values{"scope": {"read"}})
	if response, token := scopes(narrowed); !slices.Equal(response, []string{"read"}) || !slices.Equal(token, []string{"read"}) {
		t.Fatalf("前提が壊れている: scope=read の要求の応答=%v トークン=%v", response, token)
	}

	omitted := issue(t, url.Values{})
	want := []string{"read", "write"}
	if response, token := scopes(omitted); !slices.Equal(response, want) || !slices.Equal(token, want) {
		t.Fatalf("scope を省いた要求の応答=%v トークン=%v, want 登録した %v", response, token, want)
	}
}

// RFC 6749 §5.1 は、トークンを含む応答を中継や利用者の端末に保存させないよう求める。
//
// ヘッダーは各グラントの分岐とエラーの経路が別々に書く応答に現れるので、成功は
// グラントごとに、エラーは認証の前と後の両方で読む。値が一つだけであることも読み、
// 別の指示と重ねて送る実装を区別する。
//
//spec:covers RFC6749-TOKEN-NO-STORE: 認可コード、リフレッシュ、client_credentials、トークン交換の成功と、400 と 401 のエラーが、no-store と no-cache を一つずつ持つ。
func TestEveryTokenResponseForbidsCaching(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	assertNoStore := func(t *testing.T, what string, wantStatus int, form url.Values, decorate ...func(*http.Request)) string {
		t.Helper()
		status, header, body := fixture.postTokenWithHeaders(t, form, decorate...)
		if status != wantStatus {
			t.Fatalf("%s status=%d, want %d body=%s", what, status, wantStatus, body)
		}
		if got := header.Values("Cache-Control"); !slices.Equal(got, []string{"no-store"}) {
			t.Errorf("%s Cache-Control=%q, want [no-store]", what, got)
		}
		if got := header.Values("Pragma"); !slices.Equal(got, []string{"no-cache"}) {
			t.Errorf("%s Pragma=%q, want [no-cache]", what, got)
		}
		return body
	}
	decodeToken := func(t *testing.T, body string) tiTokenResponse {
		t.Helper()
		var parsed tiTokenResponse
		if err := json.Unmarshal([]byte(body), &parsed); err != nil {
			t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, body)
		}
		return parsed
	}

	code := fixture.authorizationCode(t, nil)
	issued := decodeToken(t, assertNoStore(t, "authorization_code", http.StatusOK, fixture.codeExchangeForm(code, nil)))
	if issued.RefreshToken == "" {
		t.Fatal("前提が壊れている: offline_access の交換がリフレッシュトークンを返さない")
	}
	assertNoStore(t, "refresh_token", http.StatusOK, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {issued.RefreshToken},
	})
	assertNoStore(t, "client_credentials", http.StatusOK, url.Values{"grant_type": {"client_credentials"}},
		func(request *http.Request) { request.SetBasicAuth(tiM2MClientID, tiClientSecret) })
	assertNoStore(t, "token-exchange", http.StatusOK, url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token":      {issued.AccessToken},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
		"resource":           {tiResource}, "scope": {"profile"},
	})

	assertNoStore(t, "使用済みの認可コード", http.StatusBadRequest, fixture.codeExchangeForm(code, nil))
	assertNoStore(t, "誤ったシークレット", http.StatusUnauthorized, url.Values{"grant_type": {"client_credentials"}},
		func(request *http.Request) { request.SetBasicAuth(tiM2MClientID, "wrong-secret") })
}

// RFC9068-CLAIMS / RFC9068-ASYMMETRIC-SIGNATURE / RFC7518-SIGNATURE-ALGORITHMS /
// 発行するトークンの中身と署名を、復号した payload から直接読む。
//
// 到達できることだけでは足りない。認証が読まない claim は、入口の観測では固定
// できないからである。署名は、テナントの公開鍵で実際に検証が通ることと、
// アルゴリズムが非対称であることの両方を読む。
//
//spec:covers RFC7519-REGISTERED-CLAIMS / OIDC-CORE-ID-TOKEN / RFC8707-AUDIENCE:
func TestIssuedTokensCarryTheRegisteredClaimsAndAnAsymmetricSignature(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	code := fixture.authorizationCode(t, nil)
	issued := fixture.mustToken(t, fixture.codeExchangeForm(code, nil))

	accessHeader, accessClaims := jwtParts(t, issued.AccessToken)

	//spec:covers RFC9068-CLAIMS: JWT アクセストークンが列挙された 7 つの claim を持つ。
	for _, claim := range []string{"iss", "sub", "aud", "exp", "iat", "jti", "client_id"} {
		if _, ok := accessClaims[claim]; !ok {
			t.Errorf("アクセストークンに %s が無い: %v", claim, accessClaims)
		}
	}
	if accessHeader["typ"] != "at+jwt" {
		t.Errorf("アクセストークンの typ=%v, want at+jwt", accessHeader["typ"])
	}

	//spec:covers RFC7519-REGISTERED-CLAIMS: 発行した値が用途に合っている。
	wantIssuer := tiIssuer + "/realms/default"
	if accessClaims["iss"] != wantIssuer {
		t.Errorf("iss=%v, want %q", accessClaims["iss"], wantIssuer)
	}
	if accessClaims["sub"] != tiUserID {
		t.Errorf("sub=%v, want %q", accessClaims["sub"], tiUserID)
	}
	if accessClaims["client_id"] != tiClientID {
		t.Errorf("client_id=%v, want %q", accessClaims["client_id"], tiClientID)
	}
	exp, expOK := accessClaims["exp"].(float64)
	iat, iatOK := accessClaims["iat"].(float64)
	if !expOK || !iatOK || exp <= iat {
		t.Errorf("exp=%v iat=%v: exp は iat より後でなければならない", accessClaims["exp"], accessClaims["iat"])
	}
	if jti, _ := accessClaims["jti"].(string); jti == "" {
		t.Error("jti が空である")
	}

	//spec:covers RFC8707-AUDIENCE: 空でない audience を持つ。resource 未指定なら client_id。
	switch audience := accessClaims["aud"].(type) {
	case string:
		if audience == "" {
			t.Error("aud が空である")
		}
		if audience != tiClientID {
			t.Errorf("resource 未指定の aud=%q, want %q", audience, tiClientID)
		}
	case []any:
		if len(audience) == 0 {
			t.Error("aud が空の配列である")
		}
	default:
		t.Errorf("aud=%v が空である", accessClaims["aud"])
	}

	//spec:covers RFC9068-ASYMMETRIC-SIGNATURE / RFC7518-SIGNATURE-ALGORITHMS / RFC7518-ID-TOKEN-ALGORITHMS:
	// 署名は PS256 または ES256 であり、対称鍵ではない。
	for name, header := range map[string]map[string]any{
		"access_token": accessHeader,
		"id_token":     mustHeader(t, issued.IDToken),
	} {
		alg, _ := header["alg"].(string)
		if alg != "PS256" && alg != "ES256" {
			t.Errorf("%s の alg=%q, want PS256 or ES256", name, alg)
		}
		if strings.HasPrefix(alg, "HS") || strings.HasPrefix(alg, "none") {
			t.Errorf("%s が対称鍵または無署名である: alg=%q", name, alg)
		}
		if kid, _ := header["kid"].(string); kid == "" {
			t.Errorf("%s に kid が無い。公開鍵での検証ができない", name)
		}
	}
	// 公開鍵で実際に検証できることを JWKS 経由で確かめる。alg の宣言だけでは、
	// 署名が対応する鍵で作られたことの証拠にならない。
	assertVerifiableWithPublishedKey(t, fixture.base, issued.AccessToken)

	//spec:covers OIDC-CORE-ID-TOKEN: ID トークンが 5 つの claim と認証コンテキストを持つ。
	_, idClaims := jwtParts(t, issued.IDToken)
	for _, claim := range []string{"iss", "sub", "aud", "exp", "iat"} {
		if _, ok := idClaims[claim]; !ok {
			t.Errorf("ID トークンに %s が無い: %v", claim, idClaims)
		}
	}
	if idClaims["aud"] != tiClientID {
		t.Errorf("ID トークンの aud=%v, want %q", idClaims["aud"], tiClientID)
	}
	for _, claim := range []string{"auth_time", "amr"} {
		if _, ok := idClaims[claim]; !ok {
			t.Errorf("ID トークンに認証コンテキスト %s が無い: %v", claim, idClaims)
		}
	}
}

func mustHeader(t *testing.T, token string) map[string]any {
	t.Helper()
	if token == "" {
		t.Fatal("トークンが空である")
	}
	header, _ := jwtParts(t, token)
	return header
}

// assertVerifiableWithPublishedKey は、公開している JWKS の中に、当のトークンの
// kid を持つ非対称鍵があることを確かめる。
func assertVerifiableWithPublishedKey(t *testing.T, base, token string) {
	t.Helper()
	header, _ := jwtParts(t, token)
	kid, _ := header["kid"].(string)
	response, err := http.Get(base + "/jwks")
	if err != nil {
		t.Fatalf("GET jwks: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	var jwks struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(body, &jwks); err != nil {
		t.Fatalf("jwks が JSON ではない: %v body=%s", err, body)
	}
	for _, key := range jwks.Keys {
		if key["kid"] != kid {
			continue
		}
		kty, _ := key["kty"].(string)
		if kty != "RSA" && kty != "EC" {
			t.Fatalf("公開鍵の kty=%q が非対称ではない", kty)
		}
		if _, hasSecret := key["k"]; hasSecret {
			t.Fatal("公開している鍵が対称鍵の素材を含んでいる")
		}
		return
	}
	t.Fatalf("kid=%q の公開鍵が JWKS に無い。公開鍵での検証ができない: %s", kid, body)
}

// `resource` で指定された McpResourceServer に audience を厳格に限定し、未登録・無効・
// 複数指定は fail-closed で拒否する。`resource` が未指定なら client_id を audience とする。
//
// 標準要件は「全経路へ一様に適用する」と言っているので、認可コードの交換と
// client_credentials の 2 経路で同じ観測を繰り返す。1 経路だけを見るテストは、
// 別の経路で検査が抜けている実装を通してしまう。
//
//spec:covers RFC8707-MCP-RESOURCE-BINDING / RFC8707-ALL-PATHS:
func TestAccessTokenAudienceIsBoundToTheRequestedResource(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)

	audienceOf := func(t *testing.T, token string) []string {
		t.Helper()
		_, claims := jwtParts(t, token)
		switch value := claims["aud"].(type) {
		case string:
			return []string{value}
		case []any:
			out := make([]string, 0, len(value))
			for _, item := range value {
				text, _ := item.(string)
				out = append(out, text)
			}
			return out
		default:
			t.Fatalf("aud=%v", claims["aud"])
			return nil
		}
	}

	t.Run("認可コードの交換", func(t *testing.T) {
		// resource は認可リクエストと交換の双方で一致していなければならない。
		code := fixture.authorizationCode(t, url.Values{"resource": {tiResource}})
		issued := fixture.mustToken(t, fixture.codeExchangeForm(code, url.Values{"resource": {tiResource}}))
		if got := audienceOf(t, issued.AccessToken); len(got) != 1 || got[0] != tiResource {
			t.Fatalf("aud=%v, want [%q]", got, tiResource)
		}
	})

	t.Run("client_credentials", func(t *testing.T) {
		issued := fixture.mustToken(t, url.Values{
			"grant_type": {"client_credentials"}, "scope": {"read"}, "resource": {tiResource},
		})
		if got := audienceOf(t, issued.AccessToken); len(got) != 1 || got[0] != tiResource {
			t.Fatalf("aud=%v, want [%q]", got, tiResource)
		}
	})

	t.Run("resource 未指定なら client_id", func(t *testing.T) {
		issued := fixture.mustToken(t, url.Values{
			"grant_type": {"client_credentials"}, "scope": {"read"},
		})
		if got := audienceOf(t, issued.AccessToken); len(got) != 1 || got[0] != tiClientID {
			t.Fatalf("aud=%v, want [%q]", got, tiClientID)
		}
	})

	// fail-closed の 3 事例。どれも「拒否したうえでトークンが出ていない」ことを読む。
	for name, resource := range map[string][]string{
		"未登録の resource": {"https://api.example/unregistered"},
		"無効な resource":  {tiOtherResource},
		"複数指定":          {tiResource, tiOtherResource},
	} {
		t.Run(name, func(t *testing.T) {
			form := url.Values{"grant_type": {"client_credentials"}, "scope": {"read"}}
			form["resource"] = resource
			status, body := fixture.postToken(t, form)
			if status == http.StatusOK {
				t.Fatalf("%s が受理された: %s", name, body)
			}
			assertNoTokenInBody(t, name, body)
		})
	}
}

// リフレッシュトークンをローテーションし、再利用を検知したら関連トークンを失効させる
// (REQ-OAUTH2-006)。
//
// Statement が 2 つのことを言っているので、観測も 2 つ置く。1 つ目はローテーション
// （交換のたびに別の値が返り、古い値は使えない）、2 つ目は再利用の検知が「その 1 本」
// ではなく family を落とすことである。後者を読まないと、古い値を拒否するだけで
// 攻撃者が先に奪った新しい値を生かし続ける実装が通る。
//
//spec:covers RFC9700-REFRESH-REPLAY:
//spec:covers EX-OAUTH2-006-01: ローテーションは新しい access_token と refresh_token を返し、旧記録を Rotated にして RefreshTokenRotated・AccessTokenIssued・RefreshTokenIssued を発行する。
//spec:covers EX-OAUTH2-006-02: ローテーション済みの旧リフレッシュトークンを再使用すると invalid_grant で拒否され、記録が Revoked になり family も失効し、RefreshTokenReuseDetected と TokenRevoked が発行される。
func TestRefreshTokenRotatesAndReuseRevokesTheWholeFamily(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	code := fixture.authorizationCode(t, nil)
	first := fixture.mustToken(t, fixture.codeExchangeForm(code, nil))
	if first.RefreshToken == "" {
		t.Fatal("offline_access を要求したのにリフレッシュトークンが返らない")
	}

	refresh := func(token string) (int, string) {
		return fixture.postToken(t, url.Values{
			"grant_type": {"refresh_token"}, "refresh_token": {token},
		})
	}

	// ローテーション: 交換すると別の値が返る。
	status, body := refresh(first.RefreshToken)
	if status != http.StatusOK {
		t.Fatalf("1 回目のリフレッシュ status=%d body=%s", status, body)
	}
	var rotated tiTokenResponse
	if err := json.Unmarshal([]byte(body), &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.RefreshToken == "" || rotated.RefreshToken == first.RefreshToken {
		t.Fatalf("ローテーションしていない: %q", rotated.RefreshToken)
	}
	if rotated.AccessToken == "" {
		t.Fatalf("ローテーションが新しいアクセストークンを返さない: %s", body)
	}
	// 応答が別の値になっただけでは、古い記録を残したまま新しい記録を足した実装と
	// 区別できない。旧記録が Rotated へ遷移したことを保存層から読む。
	if record := fixture.refreshRecord(t.Context(), t, first.RefreshToken); !record.Rotated {
		t.Fatalf("旧リフレッシュトークンの記録が Rotated になっていない: %+v", record)
	}
	fixture.events.assertEmitted(t,
		"RefreshTokenRotated", "AccessTokenIssued", "RefreshTokenIssued")

	// 再利用の検知: 使い終えた値をもう一度出すと拒否される。
	status, body = refresh(first.RefreshToken)
	if status == http.StatusOK {
		t.Fatalf("使用済みのリフレッシュトークンが受理された: %s", body)
	}
	assertNoTokenInBody(t, "使用済みの再利用", body)
	assertOAuthErrorCode(t, "使用済みの再利用", body, "invalid_grant")
	if record := fixture.refreshRecord(t.Context(), t, first.RefreshToken); !record.Revoked {
		t.Fatalf("再使用された記録が Revoked になっていない: %+v", record)
	}
	fixture.events.assertEmitted(t, "RefreshTokenReuseDetected", "TokenRevoked")

	// 再利用が防いだもの: 検知の時点で family ごと落ちるので、攻撃者が先に
	// 奪っていた新しい値も、その後は使えない。
	status, body = refresh(rotated.RefreshToken)
	if status == http.StatusOK {
		t.Fatalf("再利用を検知した後もローテーション後の値が使えた: %s", body)
	}
	assertNoTokenInBody(t, "family の失効", body)
}

// REQ-OAUTH2-005。
//
//spec:covers EX-OAUTH2-005-08: 発行から 60 秒を超えた認可コードを正式な入口 (/token) から交換すると invalid_grant で拒否される。
func TestExpiredAuthorizationCodeExchangeIsRejectedAtTheRealEntryPoint(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	code := fixture.authorizationCode(t, nil)
	fixture.expireCode(t, code)

	status, body := fixture.postToken(t, fixture.codeExchangeForm(code, nil))
	if status == http.StatusOK {
		t.Fatalf("期限切れの認可コードが受理された: %s", body)
	}
	assertNoTokenInBody(t, "期限切れの認可コード", body)
	assertOAuthErrorCode(t, "期限切れの認可コード", body, "invalid_grant")
}

// REQ-OAUTH2-005。
//
//spec:covers REQ-OAUTH2-005, EX-OAUTH2-005-07, REQ-OAUTH2-020: 同じ認可コードを正式な入口 (/token) から照合の通る要求で 2 回交換すると、2 回目は InvalidGrantError で拒否され、1 回目のアクセストークンでの UserInfo が 401 と invalid_token になり、発行ファミリーの refresh token がすべて失効して RefreshTokenReuseDetected と TokenRevoked が発行される。
func TestAuthorizationCodeReplayAtTheRealEntryPointRevokesAndNotifies(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	code := fixture.authorizationCode(t, nil)
	form := fixture.codeExchangeForm(code, nil)
	first := fixture.mustToken(t, form)
	if first.RefreshToken == "" {
		t.Fatal("offline_access を要求したのにリフレッシュトークンが返らない")
	}
	// 再提示の前に使えることを確かめておかないと、別の理由で拒否される実装と区別できない。
	if status, challenge := fixture.userInfo(t, first.AccessToken); status != http.StatusOK {
		t.Fatalf("再提示の前の UserInfo が失敗した status=%d challenge=%s", status, challenge)
	}

	status, body := fixture.postToken(t, form)
	if status == http.StatusOK {
		t.Fatalf("認可コードの再提示が受理された: %s", body)
	}
	assertNoTokenInBody(t, "認可コードの再提示", body)
	assertOAuthErrorCode(t, "認可コードの再提示", body, "invalid_grant")

	if record := fixture.refreshRecord(t.Context(), t, first.RefreshToken); !record.Revoked {
		t.Fatalf("発行ファミリーの refresh token が失効していない: %+v", record)
	}
	status, challenge := fixture.userInfo(t, first.AccessToken)
	if status != http.StatusUnauthorized || !strings.Contains(challenge, `error="invalid_token"`) {
		t.Fatalf("再提示の後も 1 回目のアクセストークンが使える status=%d challenge=%s", status, challenge)
	}
	fixture.events.assertEmitted(t, "RefreshTokenReuseDetected", "TokenRevoked")
}

// userInfo は `/userinfo` を Bearer で 1 回叩き、状態コードと WWW-Authenticate を返す。
func (f *tiFixture) userInfo(t *testing.T, accessToken string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, f.base+"/userinfo", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("GET /userinfo: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode, response.Header.Get("WWW-Authenticate")
}

// RFC8693-DELEGATION-DEFAULT / RFC8693-IMPERSONATION (optional) /
// 交換の既定は委譲であり、`sub` は元の利用者のまま、現在の行為者が `act` に入り、
// 以前の行為者は §4.1 に従って内側へ入れ子になる。受け付ける `subject_token` は
// 自身が発行しイントロスペクションを通過したものに限る。`act` チェーンの長さは
// テナントの実効委譲深さで制限し、テナントは既定を下げられるが上げられない。
//
// なりすまし（`act` を落として `sub` を置き換える形）は、明示的に許可した場合だけ
// 受け付ける。製品はその許可を持たないので、観測は「どの交換でも `sub` が入れ替わらず
// `act` が必ず載る」ことになる。
//
//spec:covers RFC8693-SUBJECT-TOKEN / RFC8693-DELEGATION-DEPTH:
func TestTokenExchangeDelegatesByDefaultAndBoundsTheActorChain(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	code := fixture.authorizationCode(t, nil)
	subject := fixture.mustToken(t, fixture.codeExchangeForm(code, nil))

	exchange := func(subjectToken string) (int, string) {
		return fixture.postToken(t, url.Values{
			"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
			"subject_token":      {subjectToken},
			"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
			"resource":           {tiResource}, "scope": {"profile"},
		})
	}

	//spec:covers RFC8693-DELEGATION-DEFAULT / RFC8693-IMPERSONATION:
	// 既定の交換は sub を保ち、act に現在の行為者を入れる。
	status, body := exchange(subject.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("交換 status=%d body=%s", status, body)
	}
	var exchanged tiTokenResponse
	if err := json.Unmarshal([]byte(body), &exchanged); err != nil {
		t.Fatal(err)
	}
	_, claims := jwtParts(t, exchanged.AccessToken)
	if claims["sub"] != tiUserID {
		t.Fatalf("交換後の sub=%v, want %q (委譲は元の利用者を保つ)", claims["sub"], tiUserID)
	}
	act, ok := claims["act"].(map[string]any)
	if !ok {
		t.Fatalf("交換後のトークンに act が無い。なりすましの形になっている: %v", claims)
	}
	if act["sub"] != tiClientID {
		t.Fatalf("act.sub=%v, want %q", act["sub"], tiClientID)
	}
	if _, nested := act["act"]; nested {
		t.Fatalf("1 段目の交換で act が入れ子になっている: %v", act)
	}

	// 2 段目は以前の行為者を内側へ入れ子にする (§4.1)。
	status, body = exchange(exchanged.AccessToken)
	if status != http.StatusOK {
		t.Fatalf("2 段目の交換 status=%d body=%s", status, body)
	}
	var second tiTokenResponse
	if err := json.Unmarshal([]byte(body), &second); err != nil {
		t.Fatal(err)
	}
	_, secondClaims := jwtParts(t, second.AccessToken)
	if secondClaims["sub"] != tiUserID {
		t.Fatalf("2 段目の sub=%v, want %q", secondClaims["sub"], tiUserID)
	}
	secondAct, _ := secondClaims["act"].(map[string]any)
	inner, nested := secondAct["act"].(map[string]any)
	if !nested || inner["sub"] != tiClientID {
		t.Fatalf("以前の行為者が内側へ入れ子になっていない: %v", secondAct)
	}

	//spec:covers RFC8693-SUBJECT-TOKEN: 自身が発行していないトークンは受け付けない。
	for name, token := range map[string]string{
		"JWT ではない不透明な値":  "not-a-token",
		"claim を差し替えた偽物": tamperedSubject(t, subject.AccessToken),
	} {
		t.Run(name, func(t *testing.T) {
			status, body := exchange(token)
			if status == http.StatusOK {
				t.Fatalf("%s が subject_token として受理された: %s", name, body)
			}
			assertNoTokenInBody(t, name, body)
		})
	}

	//spec:covers RFC8693-DELEGATION-DEPTH: テナントが上限を下げると、その深さを超える
	// チェーンは拒否される。ここで観測しているのは、解決器が `/token` へ
	// 配線されていることである。上限そのものの規則は
	// backend/oauth2/internal/token/usecases/exchange_token_delegation_policy_test.go が持つ。
	t.Run("テナントが下げた上限を超える交換は拒否される", func(t *testing.T) {
		lowered := 1
		if err := fixture.tenants.Save(t.Context(), &tenancydomain.Tenant{
			ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
			Status: tenancydomain.TenantStatusActive, MaxDelegationDepth: &lowered,
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = fixture.tenants.Save(t.Context(), &tenancydomain.Tenant{
				ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
				Status: tenancydomain.TenantStatusActive,
			})
		})
		// 深さ 1 のチェーンを持つトークン (1 段目の交換結果) をもう一度交換すると
		// 深さ 2 になり、下げた上限を超える。
		status, body := exchange(exchanged.AccessToken)
		if status == http.StatusOK {
			t.Fatalf("テナントが下げた上限を超える交換が受理された: %s", body)
		}
		assertNoTokenInBody(t, "深さ超過", body)
	})
}

// アクセストークンへの交換は、RFC 8693 §2.1 が任意とする対象の指定のうち `resource`
// だけを受け付ける。`audience` を読まずに捨てる実装は、クライアントが指定したものと
// 異なる対象のトークンを返すので、`resource` と同じ値の `audience` を併せた要求でも
// 拒否されることを読む。
//
//spec:covers RFC8693-TARGET / RFC8693-TARGET-REQUIRED:
func TestTokenExchangeAcceptsOnlyResourceAsTheTarget(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	code := fixture.authorizationCode(t, nil)
	subject := fixture.mustToken(t, fixture.codeExchangeForm(code, nil))

	for _, tc := range []struct {
		name      string
		target    url.Values
		wantError string
	}{
		{"audience だけ", url.Values{"audience": {tiResource}}, "invalid_target"},
		{"resource と同じ値の audience", url.Values{"resource": {tiResource}, "audience": {tiResource}}, "invalid_target"},
		{"resource と異なる audience", url.Values{"resource": {tiResource}, "audience": {tiOtherResource}}, "invalid_target"},
		{"対象の指定なし", url.Values{}, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{
				"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
				"subject_token":      {subject.AccessToken},
				"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
				"scope":              {"profile"},
			}
			maps.Copy(form, tc.target)
			status, body := fixture.postToken(t, form)
			if status != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400 body=%s", status, body)
			}
			assertOAuthErrorCode(t, tc.name, body, tc.wantError)
			assertNoTokenInBody(t, tc.name, body)
		})
	}
	fixture.events.assertEmitted(t, "TokenExchangeRejected")
}

// tamperedSubject は claim だけを差し替えた、署名の合わないトークンを作る。
// 壊れた文字列では、そもそも JWT として読めずに落ちるので、「自身が発行した
// ものに限る」という判断を区別できない。
func tamperedSubject(t *testing.T, token string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("JWT ではない: %q", token)
	}
	_, payload := jwtParts(t, token)
	payload["sub"] = "attacker"
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return parts[0] + "." + base64.RawURLEncoding.EncodeToString(raw) + "." + parts[2]
}

// クライアントアサーションの署名、発行者、subject、audience、有効期限、`jti` を
// 検証する。6 つの要素それぞれについて、1 つだけを崩したアサーションが拒否される
// ことを読む。崩していないアサーションが通ることを対照に置くので、拒否の理由が
// 崩した 1 か所であることが分かる。
//
//spec:covers RFC7523-CLIENT-ASSERTION (optional):
func TestClientAssertionVerifiesEveryDeclaredElement(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)

	assert := func(t *testing.T, mutate func(map[string]any)) (int, string) {
		t.Helper()
		claims := fixture.assertionClaims(t)
		mutate(claims)
		signWith := fixture.assertionKey
		if replacement, ok := claims["__wrong_key"].(*rsa.PrivateKey); ok {
			signWith = replacement
			delete(claims, "__wrong_key")
		}
		assertion := signAssertion(t, signWith, claims)
		return fixture.postToken(t, url.Values{
			"grant_type": {"client_credentials"}, "scope": {"read"},
			"client_id":             {tiAssertionClient},
			"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
			"client_assertion":      {assertion},
		}, func(*http.Request) {})
	}

	// 対照: 6 要素がそろったアサーションは通る。
	if status, body := assert(t, func(map[string]any) {}); status != http.StatusOK {
		t.Fatalf("正しいアサーションが拒否された: status=%d body=%s", status, body)
	}

	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"署名が別の鍵":   func(c map[string]any) { c["__wrong_key"] = otherKey },
		"iss が別の値": func(c map[string]any) { c["iss"] = "someone-else" },
		// iss と sub をそろえたまま client_id から外す。iss == sub の検査と
		// iss == client_id の検査は別々に立っているので、片方だけを崩す事例が
		// 無いと、もう片方が肩代わりして変異が生き残る。
		"iss と sub がそろって別のクライアント": func(c map[string]any) {
			c["iss"] = "someone-else"
			c["sub"] = "someone-else"
		},
		"sub が別の値": func(c map[string]any) { c["sub"] = "someone-else" },
		"aud が別の値": func(c map[string]any) { c["aud"] = "https://other.example/token" },
		// 許容する時計のずれ (60 秒) より十分に過去へ置く。境界ぎりぎりでは、
		// 期限を見ていない実装と時計のずれの許容を区別できない。
		"exp が過去": func(c map[string]any) { c["exp"] = time.Now().Add(-10 * time.Minute).Unix() },
		"jti が無い": func(c map[string]any) { delete(c, "jti") },
	} {
		t.Run(name, func(t *testing.T) {
			status, body := assert(t, mutate)
			if status == http.StatusOK {
				t.Fatalf("%s のアサーションが受理された: %s", name, body)
			}
			assertNoTokenInBody(t, name, body)
		})
	}
}

// RFC 7521 §4.2 は `client_id` を OPTIONAL とし、クライアントをアサーションの subject で
// 識別する。公式の MCP TypeScript SDK のように `client_id` を送らないクライアントがある。
// 送られた `client_id` はアサーションのクライアントと同じでなければならない。
//
//spec:covers RFC7521-CLIENT-ID-OPTIONAL (optional), RFC7521-CLIENT-ID-MISMATCH (optional):
//spec:covers REQ-OAUTH2-028: client_id を省いた要求はアサーションの sub の登録で検証され、異なる client_id は拒否される
func TestClientAssertionIdentifiesTheClientWithoutClientID(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	post := func(t *testing.T, form url.Values, mutate func(map[string]any)) (int, string) {
		t.Helper()
		claims := fixture.assertionClaims(t)
		mutate(claims)
		form.Set("grant_type", "client_credentials")
		form.Set("scope", "read")
		form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
		form.Set("client_assertion", signAssertion(t, fixture.assertionKey, claims))
		return fixture.postToken(t, form, func(*http.Request) {})
	}
	unchanged := func(map[string]any) {}

	t.Run("client_id を省くと sub のクライアントとして発行する", func(t *testing.T) {
		status, body := post(t, url.Values{}, unchanged)
		if status != http.StatusOK || !strings.Contains(body, `"access_token"`) {
			t.Fatalf("status=%d body=%s, want 200 with an access token", status, body)
		}
	})
	rejected := map[string]struct {
		form   url.Values
		mutate func(map[string]any)
	}{
		"アサーションと異なる client_id": {url.Values{"client_id": {tiClientID}}, unchanged},
		// sub が指す登録が private_key_jwt でなければ、その鍵を探さずに拒否する。
		"client_id がなく sub がシークレット認証のクライアント": {url.Values{}, func(c map[string]any) {
			c["iss"], c["sub"] = tiClientID, tiClientID
		}},
		"client_id がなく sub もない": {url.Values{}, func(c map[string]any) { delete(c, "sub") }},
	}
	for name, tc := range rejected {
		t.Run(name+"は拒否する", func(t *testing.T) {
			status, body := post(t, tc.form, tc.mutate)
			if status != http.StatusUnauthorized || !strings.Contains(body, `"invalid_client"`) {
				t.Fatalf("status=%d body=%s, want 401 invalid_client", status, body)
			}
			assertNoTokenInBody(t, name, body)
		})
	}
}

// RFC 7523 §3 は、クライアントアサーションの `iat` と `nbf` を任意とし、`aud` に配列を許す。
// assertionClaims は `iat` を持ち `nbf` を持たないので、`iat` を省いた形と、`aud` を配列にした
// 形をそれぞれ一つだけ変えて送る。
//
// `nbf` を受け入れることは、未来の `nbf` の拒否と過去の `nbf` の受け入れを対にして読む。
// 拒否だけを見ると、`nbf` があれば常に拒否する実装と区別できない。未来の値は、許容する
// 時計のずれ（60 秒）より十分に先へ置く。
//
//spec:covers RFC7523-OPTIONAL-CLAIMS (optional), RFC7523-NBF (optional), RFC7523-AUD-ARRAY (optional): iat を省いたアサーションと aud が配列のアサーションでトークンを発行し、過去の nbf は受け入れ、未来の nbf は拒否する。
func TestClientAssertionAcceptsOmittedOptionalClaimsAndAnAudienceArray(t *testing.T) {
	t.Parallel()
	fixture := newTokenIssuanceFixture(t)
	post := func(t *testing.T, mutate func(map[string]any)) (int, string) {
		t.Helper()
		claims := fixture.assertionClaims(t)
		mutate(claims)
		return fixture.postToken(t, url.Values{
			"grant_type": {"client_credentials"}, "scope": {"read"},
			"client_id":             {tiAssertionClient},
			"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
			"client_assertion":      {signAssertion(t, fixture.assertionKey, claims)},
		}, func(*http.Request) {})
	}

	for name, mutate := range map[string]func(map[string]any){
		"iat を省く": func(c map[string]any) { delete(c, "iat") },
		"aud を受け入れる値を含む配列にする": func(c map[string]any) {
			c["aud"] = []any{"https://other.example/token", c["aud"]}
		},
		"過去の nbf を付ける": func(c map[string]any) { c["nbf"] = time.Now().Add(-time.Minute).Unix() },
	} {
		t.Run(name+"と受け入れる", func(t *testing.T) {
			if status, body := post(t, mutate); status != http.StatusOK || !strings.Contains(body, `"access_token"`) {
				t.Fatalf("status=%d body=%s, want 200 with an access token", status, body)
			}
		})
	}

	t.Run("未来の nbf は拒否する", func(t *testing.T) {
		status, body := post(t, func(c map[string]any) { c["nbf"] = time.Now().Add(10 * time.Minute).Unix() })
		if status == http.StatusOK {
			t.Fatalf("未来の nbf のアサーションが受理された: %s", body)
		}
		assertNoTokenInBody(t, "未来の nbf", body)
	})
}

// assertionClaims は、アサーションのクライアントの正しいクレームを返す。
// audience は httptest の URL ではなく、製品が発行者として名乗る値である。
func (f *tiFixture) assertionClaims(t *testing.T) map[string]any {
	t.Helper()
	now := time.Now()
	return map[string]any{
		"iss": tiAssertionClient, "sub": tiAssertionClient,
		"aud": tiIssuer + "/realms/default/token", "jti": "jti-" + t.Name(),
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
	}
}

func signAssertion(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]any{"alg": "PS256", "kid": "assertion-key"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPSS(rand.Reader, key, stdcrypto.SHA256, digest[:],
		&rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		t.Fatal(err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}
