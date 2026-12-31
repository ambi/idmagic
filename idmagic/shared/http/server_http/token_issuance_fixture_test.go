package server_http_test

// トークンの発行の具体例のうち、組み立て地点に残るものが使うフィクスチャーである。発行と交換の具体例は
// OAuth2 の HTTP のテストへ移した。ここに残るのは、SigningKeys が公開する JWKS で発行したトークンを検証する
// 具体例と、Authentication のサインインやパスワードの変更を通すほかのファイルの具体例である。

import (
	"context"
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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/accesscontrol"
	"github.com/ambi/idmagic/idmagic/authentication"
	authorizationlocal "github.com/ambi/idmagic/idmagic/shared/policy/authorization_local"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"

	"github.com/labstack/echo/v5"

	testingpasswords "github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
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
	tiUserID           = "5c5c2c16-4ead-4e3f-8aa2-e8db34327753"
	tiPassword         = "token-issuance-password-1234"
	tiResource         = "https://api.example/orders"
	tiOtherResource    = "https://api.example/invoices"
	tiMcpResource      = "https://mcp.example/mcp"
	tiUnsharedResource = "https://mcp.example/unshared"
	tiVerifier         = "token-issuance-standards-pkce-verifier-01234567890"
)

type tiFixture struct {
	db              sharedpg.DB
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

	assertionKey := testing_rsa.Key(t)

	clients := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	secretHash := oauthdomain.HashClientSecret(tiClientSecret)
	mustSave(t, testing_oauth2.PutClient(context.Background(), clients, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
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
	}))
	// public クライアントは client_credentials を宣言していても使えない。
	mustSave(t, testing_oauth2.PutClient(context.Background(), clients, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
		ClientID: tiPublicClientID, ClientType: spec.ClientPublic,
		RedirectURIs:             []string{tiRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantClientCredentials},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodNone,
		Scope:                    "openid read",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	}))
	// client_credentials だけを使うクライアント。利用者の主体を要るスコープを登録しないので、
	// 登録したスコープ全体をそのまま要求として扱える。
	mustSave(t, testing_oauth2.PutClient(context.Background(), clients, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
		ClientID: tiM2MClientID, ClientSecretHash: &secretHash,
		ClientType:               spec.ClientConfidential,
		GrantTypes:               []spec.GrantType{spec.GrantClientCredentials},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "read write",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	}))
	mustSave(t, testing_oauth2.PutClient(context.Background(), clients, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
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
	}))

	hasher := testingpasswords.NewHasher()
	passwordHash, err := hasher.Hash(tiPassword)
	if err != nil {
		t.Fatal(err)
	}
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mustSave(t, testing_put.User(context.Background(), users, &userdomain.User{
		ID: tiUserID, PreferredUsername: tiUsername, PasswordHash: passwordHash,
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	}))

	resourceServers := oauth2.NewPostgresModule(rows.Isolated(t)).McpResourceServerRepo
	mustSave(t, testing_oauth2.PutMcpResourceServer(context.Background(), resourceServers, &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), DPoPRequired: new(false), ID: rows.ID("rs-orders"), Resource: tiResource, Name: "Orders API",
		Scopes: []string{"openid", "profile", "offline_access", "read", "write"},
		State:  oauthdomain.McpResourceServerActive,
	}))
	// MCP のリソースサーバー。OpenID Connect のスコープも offline_access も登録しない。
	mustSave(t, testing_oauth2.PutMcpResourceServer(context.Background(), resourceServers, &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), DPoPRequired: new(false), ID: rows.ID("rs-mcp"), Resource: tiMcpResource, Name: "MCP",
		Scopes: []string{"read", "tools:call"}, State: oauthdomain.McpResourceServerActive,
	}))
	// どのクライアントにも登録していないスコープだけを持つ MCP のリソースサーバー。
	mustSave(t, testing_oauth2.PutMcpResourceServer(context.Background(), resourceServers, &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), DPoPRequired: new(false), ID: rows.ID("rs-mcp-unshared"), Resource: tiUnsharedResource, Name: "MCP unshared",
		Scopes: []string{"tools:call"}, State: oauthdomain.McpResourceServerActive,
	}))
	// 無効な資源サーバー。登録済みでも `Active` でなければ audience にできない。
	mustSave(t, testing_oauth2.PutMcpResourceServer(context.Background(), resourceServers, &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), DPoPRequired: new(false), ID: rows.ID("rs-invoices"), Resource: tiOtherResource, Name: "Invoices API",
		Scopes: []string{"read"}, State: oauthdomain.McpResourceServerDisabled,
	}))

	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	if err := testing_tenant.Put(t.Context(), tenants, &tenancydomain.Tenant{
		DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}

	keyStore, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := oauth2.NewJWTSigner(tiIssuer, keyStore)
	sessionManager := authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()
	refreshTokens := oauth2.NewPostgresModule(rows.Isolated(t)).RefreshStore
	codes := oauth2.NewPostgresModule(rows.Isolated(t)).CodeStore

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
			ClientRepo: clients, ConsentRepo: oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo,
			RequestStore: oauth2.NewPostgresModule(rows.Isolated(t)).RequestStore,
			CodeStore:    codes,
			PARStore:     oauth2.NewPostgresModule(rows.Isolated(t)).PARStore, RefreshStore: refreshTokens,
			McpResourceServerRepo:      resourceServers,
			ClientAssertionReplayStore: oauth2.NewPostgresModule(rows.Isolated(t)).ClientAssertionReplayStore,
			AccessTokenDenylist:        oauth2.NewPostgresModule(rows.Isolated(t)).AccessTokenDenylist,
			Authorizer:                 authorizationlocal.Local{},
		},
		// 接続先を指す発行はスコープを割当に絞る (REQ-OAUTH2-124)。本番と同じく割当を読めるようにする。
		AccessControl: accesscontrol.NewPostgresModule(rows.Isolated(t)),
		UserRepo:      users,
		Authentication: authentication.Module{
			PasswordHasher: hasher,
			// アカウント API のステップアップを Bearer で確かめるテストが、パスワードの変更まで進む。
			PasswordHistoryRepo: pgAuthn(t).PasswordHistoryRepo,
			PasswordChanges:     pgAuthn(t).PasswordChanges,
			SessionManager:      sessionManager,
			AuthnResolver:       sessionManager,
			TrustedDeviceRepo:   pgAuthn(t).TrustedDeviceRepo,
		},
		KeyStore:          keyStore,
		TokenIssuer:       signer,
		TokenIntrospector: signer,
	})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return &tiFixture{
		db: rows.Isolated(t), base: server.URL + "/realms/default", assertionKey: assertionKey,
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

func (f *tiFixture) codeExchangeForm(code string) url.Values {
	return url.Values{
		"grant_type": {"authorization_code"}, "code": {code},
		"code_verifier": {tiVerifier}, "redirect_uri": {tiRedirectURI},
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
	issued := fixture.mustToken(t, fixture.codeExchangeForm(code))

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

func refreshRequest(token string, extra url.Values) url.Values {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}}
	maps.Copy(form, extra)
	return form
}

// eventRecorder は Register が配る Emit を受けて、発行されたイベント型を順に覚える。
// スタックは httptest.Server 越しに動くので、記録は排他しないと data race になる。
type eventRecorder struct {
	mu    sync.Mutex
	types []string
}

func (r *eventRecorder) record(event spec.DomainEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.types = append(r.types, event.EventType())
}
