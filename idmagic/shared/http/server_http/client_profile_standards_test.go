package server_http_test

// docs/modules/oauth2/standards.md のうち、成立した認証方法の記録（RFC8176-AMR）を観測する。
//
// 入口は組み立て地点の `/authorize` から Authentication のログインを経て `/token` へ至る認可コードフローである。
// ログインで成立した方法が ID トークンに届くのは二つのモジュールの結線なので、ここに置く。クライアントの
// 登録（RFC7591-REGISTER）は OAuth2 の HTTP のテストが確かめる。このフィクスチャーは、SigningKeys が公開する
// JWKS で ID トークンを検証するほかのファイルの具体例も使う。
//
// 応答を読むだけでは足りない。`amr` は成立していない方法を並べても「値がある」ことは満たしてしまうので、
// 成立した方法が載ることと、成立していない方法が載らないことを対にして読む。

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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	testingpasswords "github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	cpIssuer       = "http://test"
	cpRealmPath    = "/realms/default"
	cpClientID     = "client-profile-standards-client"
	cpClientSecret = "client-profile-standards-client-secret"
	cpRedirectURI  = "https://app.example/cb"
	cpScope        = "openid profile email"
	cpUsername     = "alice"
	cpUserID       = "5c5c2c16-4ead-4e3f-8aa2-e8db34327753"
	cpPassword     = "client-profile-standards-password-1234"
	cpVerifier     = "client-profile-standards-verifier-0123456789"
)

type cpFixture struct {
	base string
}

func newClientProfileFixture(t *testing.T) *cpFixture {
	t.Helper()
	now := time.Now().UTC()

	clients := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	secretHash := oauthdomain.HashClientSecret(cpClientSecret)
	mustSave(t, testing_oauth2.PutClient(context.Background(), clients, &oauthdomain.OAuth2Client{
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
	}))

	hasher := testingpasswords.NewHasher()
	passwordHash, err := hasher.Hash(cpPassword)
	if err != nil {
		t.Fatal(err)
	}
	email := "alice@example.test"
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mustSave(t, testing_put.User(context.Background(), users, &userdomain.User{
		ID: cpUserID, PreferredUsername: cpUsername, PasswordHash: passwordHash,
		Email: &email, EmailVerified: true,
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	}))

	// 本番の起動と同じく、default テナントと、その鍵の集合を起動時の確認で作る。
	tenancyModule := tenancy.NewPostgresModule(rows.Isolated(t))
	tenants := tenancyModule.TenantRepo
	keyStore := testing_keys.NewPostgresKeyStore(rows.Isolated(t))
	if err := tenancyModule.EnsureDefault(t.Context(), signingkeys.Module{KeyStore: keyStore}, now); err != nil {
		t.Fatal(err)
	}
	signer := oauth2.NewJWTSigner(cpIssuer, keyStore)
	sessionManager := authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()

	startupComplete := &atomic.Bool{}
	startupComplete.Store(true)
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:          cpIssuer,
		TenantRepo:      tenants,
		StartupComplete: startupComplete,
		ShuttingDown:    &atomic.Bool{},
		Contract:        spec.CurrentRuntimeContract(),
		OAuth2: oauth2.Module{
			ClientRepo:                 clients,
			ConsentRepo:                oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo,
			RequestStore:               oauth2.NewPostgresModule(rows.Isolated(t)).RequestStore,
			CodeStore:                  oauth2.NewPostgresModule(rows.Isolated(t)).CodeStore,
			PARStore:                   oauth2.NewPostgresModule(rows.Isolated(t)).PARStore,
			RefreshStore:               oauth2.NewPostgresModule(rows.Isolated(t)).RefreshStore,
			McpResourceServerRepo:      oauth2.NewPostgresModule(rows.Isolated(t)).McpResourceServerRepo,
			ClientAssertionReplayStore: oauth2.NewPostgresModule(rows.Isolated(t)).ClientAssertionReplayStore,
			DpopReplayStore:            oauth2.NewPostgresModule(rows.Isolated(t)).DpopReplayStore,
			AccessTokenDenylist:        oauth2.NewPostgresModule(rows.Isolated(t)).AccessTokenDenylist,
			TokenIssuer:                signer,
			TokenIntrospector:          signer,
		},
		IdManagement: idmanagement.Module{UserRepo: users},
		Authentication: authentication.Module{
			PasswordHasher: hasher,
			SessionManager: sessionManager,
			AuthnResolver:  sessionManager,
		},
		SigningKeys: signingkeys.Module{KeyStore: keyStore},
	})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return &cpFixture{base: server.URL + cpRealmPath}
}

// signIn は正式な入口だけを通して 1 回分のトークンを取る。パスワードだけで通し、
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
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, f.base+"/api/auth/transaction")
	next := postJSON[map[string]string](t, client, f.base+"/api/auth/login", transaction.CSRFToken,
		map[string]string{"username": cpUsername, "password": cpPassword})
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

func cpStrings(t *testing.T, claims map[string]any, field string) []string {
	t.Helper()
	raw, ok := claims[field].([]any)
	if !ok {
		t.Fatalf("%s が配列ではない: %v", field, claims[field])
	}
	values := make([]string, 0, len(raw))
	for _, entry := range raw {
		value, ok := entry.(string)
		if !ok {
			t.Fatalf("%s に文字列でない要素がある: %v", field, entry)
		}
		values = append(values, value)
	}
	return values
}

// 固定する。
//
// **成立した方法が載ることと、成立していない方法が載らないことを対で読む。**
// 片方だけでは、宣言された語彙をそのまま並べる実装と区別できない。ここではパスワード
// だけで通すので、`pwd` が載り、提示していない第二要素の値は 1 つも載らない。
//
//spec:covers RFC8176-AMR (required): 実際に成立した認証方法を `amr` 値として記録することを
func TestIDTokenRecordsOnlyTheAuthenticationMethodsThatActuallyHappened(t *testing.T) {
	t.Parallel()
	fixture := newClientProfileFixture(t)
	tokens := fixture.signIn(t, cpClientID, cpClientSecret)

	idToken, _ := tokens["id_token"].(string)
	if idToken == "" {
		t.Fatalf("ID トークンが返らなかった: %v", tokens)
	}
	amr := cpStrings(t, cpClaims(t, idToken), "amr")

	if !slices.Contains(amr, authdomain.AMRPassword) {
		t.Fatalf("パスワードで通したのに amr に %q が無い: %v", authdomain.AMRPassword, amr)
	}

	// 提示していない方法は 1 つも載らない。語彙のうちパスワード以外を、成立して
	// いない方法として全件読む。1 つだけを選ぶと、残りを並べる実装が生き残る。
	for _, value := range authdomain.AMRVocabulary() {
		if value == authdomain.AMRPassword {
			continue
		}
		if slices.Contains(amr, value) {
			t.Fatalf("成立していない認証方法 %q が amr に載っている: %v", value, amr)
		}
	}

	// アクセストークンにも同じ記録が届く。ID トークンだけを見ると、リライング
	// パーティーが実際に読む経路の片方しか固定できない。
	accessToken, _ := tokens["access_token"].(string)
	if accessToken == "" {
		t.Fatalf("アクセストークンが返らなかった: %v", tokens)
	}
	if got := cpStrings(t, cpClaims(t, accessToken), "amr"); !slices.Equal(got, amr) {
		t.Fatalf("アクセストークンの amr が ID トークンと違う: got=%v want=%v", got, amr)
	}
}
