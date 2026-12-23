package handlers_http_test

// docs/modules/oauth2/standards.md のうち、クライアントの登録を定める標準要件（RFC7591-REGISTER）を観測する。
//
// 入口は OAuth2 の経路を組み立てたスタックの `/register` と、`/authorize` からログインを経て `/token` へ至る
// 認可コードフローである。ログインは Authentication が持つので、ログインセッションを置いて認可を続ける。
// 成立した認証方法の記録（RFC8176-AMR）は、ログインの結果が ID トークンに届く結線を確かめるので、組み立て
// 地点のテストが担う。
//
// 応答を読むだけでは足りない。`/register` は `client_id` を返すだけなら採番して捨てる実装でも通ってしまう。
// 返ったものが実際に効くことを対にして読む。

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	testingpasswords "github.com/ambi/idmagic/backend/shared/security/testing_passwords"

	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/signingkeys"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	cpIssuer       = "http://test"
	cpRealmPath    = "/realms/default"
	cpClientID     = "client-profile-standards-client"
	cpClientSecret = "client-profile-standards-client-secret"
	cpRedirectURI  = "https://app.example/cb"
	cpScope        = "openid profile email"
	cpUsername     = "alice"
	cpUserID       = "user_alice"
	cpPassword     = "client-profile-standards-password-1234"
	cpVerifier     = "client-profile-standards-verifier-0123456789"
)

type cpFixture struct {
	base string
	// sessions はログインの代わりにログインセッションを置く先である。
	sessions *authentication.SessionManager
}

func newClientProfileFixture(t *testing.T) *cpFixture {
	t.Helper()
	now := time.Now().UTC()

	clients := oauth2.NewMemoryModule().ClientRepo
	secretHash := oauthdomain.HashClientSecret(cpClientSecret)
	_ = clients.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: cpClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{cpRedirectURI},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken,
		},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    cpScope,
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
		UpdatedAt:                now,
	})

	hasher := testingpasswords.NewHasher()
	passwordHash, err := hasher.Hash(cpPassword)
	if err != nil {
		t.Fatal(err)
	}
	email := "alice@example.test"
	users := idmanagement.NewMemoryModule().UserRepo
	_ = users.Save(context.Background(), &userdomain.User{
		ID: cpUserID, PreferredUsername: cpUsername, PasswordHash: passwordHash,
		Email: &email, EmailVerified: true,
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	})

	// 本番の起動と同じく、default テナントと、その鍵の集合を起動時の確認で作る。
	tenancyModule := tenancy.NewMemoryModule()
	tenants := tenancyModule.TenantRepo
	keyStore, err := testing_keys.NewInMemoryKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := tenancyModule.EnsureDefault(t.Context(), signingkeys.Module{KeyStore: keyStore}, now); err != nil {
		t.Fatal(err)
	}
	signer := oauth2.NewJWTSigner(cpIssuer, keyStore)
	sessionManager := authentication.Module{SessionStore: authentication.NewMemoryModule(nil).SessionStore}.NewSessionManager()

	e := echo.New()
	registerOAuth2Server(e, serverDeps{
		Issuer:     cpIssuer,
		TenantRepo: tenants,
		Contract:   spec.CurrentRuntimeContract(),
		OAuth2: oauth2.Module{
			ClientRepo:                 clients,
			ConsentRepo:                oauth2.NewMemoryModule().ConsentRepo,
			RequestStore:               oauth2.NewMemoryModule().RequestStore,
			CodeStore:                  oauth2.NewMemoryModule().CodeStore,
			PARStore:                   oauth2.NewMemoryModule().PARStore,
			RefreshStore:               oauth2.NewMemoryModule().RefreshStore,
			McpResourceServerRepo:      oauth2.NewMemoryModule().McpResourceServerRepo,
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
	return &cpFixture{base: server.URL + cpRealmPath, sessions: sessionManager}
}

// signIn はログインセッションを置いて認可を続け、1 回分のトークンを取る。パスワードだけで通し、
// 第二要素は提示しない。
func (f *cpFixture) signIn(t *testing.T, clientID, clientSecret string) map[string]any {
	t.Helper()
	sum := sha256.Sum256([]byte(cpVerifier))
	query := url.Values{
		"client_id": {clientID}, "redirect_uri": {cpRedirectURI},
		"response_type": {"code"}, "scope": {cpScope}, "state": {"state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	client := browserClient(t)
	response, err := client.Get(f.base + "/authorize?" + query.Encode())
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	_ = response.Body.Close()
	next := resumeWithLoginSession(t, client, f.base, tenancydomain.DefaultTenantID, f.sessions, cpUserID)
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
		"code_verifier": {cpVerifier}, "redirect_uri": {cpRedirectURI},
		"client_id": {clientID},
	}
	request, err := http.NewRequest(http.MethodPost, f.base+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(clientSecret))
	tokenResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = tokenResponse.Body.Close() }()
	raw, _ := io.ReadAll(tokenResponse.Body)
	if tokenResponse.StatusCode != http.StatusOK {
		t.Fatalf("/token status=%d body=%s", tokenResponse.StatusCode, raw)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, raw)
	}
	return body
}

// cpClaims は JWS Compact Serialization のペイロードを返す。
func cpClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	segments := strings.Split(token, ".")
	if len(segments) != 3 {
		t.Fatalf("JWT ではない: %q", token)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(segments[1])
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(decoded, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

// 登録結果を返すことを固定する。
//
// **採番した `client_id` を返すだけでは足りない。** それでは値を作って捨てる実装が
// 通ってしまう。返った `client_id` と `client_secret` で実際に認可コードフローを
// 通し、発行されたトークンがその `client_id` を名乗ることを対にして読む。これに
// より、応答が「登録結果」であって採番の記録でないことが分かる。
//
//spec:covers RFC7591-REGISTER (optional): クライアントメタデータを受け取り、`client_id` と
func TestDynamicRegistrationReturnsAClientIdentityThatActuallyWorks(t *testing.T) {
	t.Parallel()
	fixture := newClientProfileFixture(t)

	metadata := map[string]any{
		"client_name":                "dynamically registered",
		"client_type":                "confidential",
		"redirect_uris":              []string{cpRedirectURI},
		"grant_types":                []string{"authorization_code"},
		"token_endpoint_auth_method": "client_secret_basic",
		"scope":                      cpScope,
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(fixture.base+"/register", "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("POST /register: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		t.Fatalf("/register status=%d body=%s", response.StatusCode, body)
	}

	registered := map[string]any{}
	if err := json.Unmarshal(body, &registered); err != nil {
		t.Fatalf("/register 応答が JSON ではない: %v body=%s", err, body)
	}
	clientID, _ := registered["client_id"].(string)
	if clientID == "" {
		t.Fatalf("client_id が返らなかった: %s", body)
	}
	clientSecret, _ := registered["client_secret"].(string)
	if clientSecret == "" {
		t.Fatalf("client_secret が返らなかった: %s", body)
	}
	// 登録結果は送ったメタデータを反映する。採番だけを返す実装はここで落ちる。
	if got, _ := registered["token_endpoint_auth_method"].(string); got != "client_secret_basic" {
		t.Fatalf("登録結果が送ったメタデータを反映していない: %s", body)
	}
	if got := registered["redirect_uris"]; got == nil {
		t.Fatalf("登録結果に redirect_uris が無い: %s", body)
	}

	// 返った識別情報で実際に認可コードフローが通り、トークンがその client_id を
	// 名乗る。ここが落ちるなら、応答は保存されていない値である。
	tokens := fixture.signIn(t, clientID, clientSecret)
	accessToken, _ := tokens["access_token"].(string)
	if accessToken == "" {
		t.Fatalf("登録したクライアントでトークンが取れなかった: %v", tokens)
	}
	claims := cpClaims(t, accessToken)
	if got, _ := claims["client_id"].(string); got != clientID {
		t.Fatalf("発行されたトークンが別のクライアントを名乗っている: got=%q want=%q", got, clientID)
	}
}
