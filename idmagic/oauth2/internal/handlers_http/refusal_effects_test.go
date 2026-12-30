package handlers_http_test

// トークンエンドポイントが宣言する拒否について、応答と「拒否が変えなかった状態」の
// 両方を確かめる。
//
// 拒否の応答は防護とは別の分岐で書き出されるため、ステータスとエラー種別だけを読む
// テストは「拒否を書き、そのうえで発行もする」実装をそのまま通してしまう。実際に
// それが出荷され、レビューと行カバレッジを素通りした欠陥があった。
//
// 入口は production と同じ /realms/<realm>/token に統一する。use case を直接呼んで
// 拒否の分岐だけを踏むテストは、配線の外れた実装を検出できない。

import (
	"bytes"
	"context"
	cryptostd "crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	authorizationdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	devicedomain "github.com/ambi/idmagic/idmagic/oauth2/internal/device/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	tokendomain "github.com/ambi/idmagic/idmagic/oauth2/internal/token/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

const (
	// refusalClientID は、二つのテナントに同じ client_id のクライアントを置けるように、メタデータ文書の URL にする。
	// 登録したクライアントの client_id は、テナントをまたいで一意である。
	refusalClientID     = "https://web-app.example/client"
	refusalClientSecret = "web-app-secret"
	refusalRedirectURI  = "https://app.example/cb"
	refusalVerifier     = "verifier-verifier-verifier-verifier-0123456789"
	refusalOtherRealm   = "acme"
	// refusalOtherOnlyClientID は acme にだけ登録するクライアント。
	refusalOtherOnlyClientID = "acme-only-app"
)

var (
	refusalUserID      = pgstore.ID("user-alice")
	refusalOtherTenant = pgstore.ID(refusalOtherRealm)
)

// refusalFixture は拒否の効果を読み直すための保存層を、組み立てたサーバと一緒に保持する。
//
// テナントは 2 つ持つ。テナント境界の拒否は、越境した要求が拒否されるだけでなく、
// 越境された側の資格情報が無傷であることまで確かめて初めて意味を持つ。
type refusalFixture struct {
	e         *echo.Echo
	clients   oauthports.OAuth2ClientRepository
	codes     oauthports.AuthorizationCodeStore
	refreshes oauthports.RefreshTokenStore
	devices   oauthports.DeviceCodeStore
	users     userports.UserRepository
	events    *[]spec.DomainEvent
}

func newRefusalServer(t *testing.T, options ...func(*serverDeps)) *refusalFixture {
	t.Helper()
	deps := newServerDeps(t, "http://test", refusalOtherRealm)
	events := deps.captureEvents()
	for _, tenantID := range []string{tenancydomain.DefaultTenantID, refusalOtherTenant} {
		seedClients(t, deps.OAuth2.ClientRepo, refusalClient(
			refusalClientID, "openid profile offline_access", testing_client.Tenant(tenantID),
			testing_client.Grants(spec.GrantAuthorizationCode, spec.GrantRefreshToken, spec.GrantClientCredentials, spec.GrantDeviceCode),
			func(c *oauthdomain.OAuth2Client) { c.MetadataDocument = true },
		))
		seedUsers(t, deps.UserRepo, activeUser(refusalUserFor(tenantID), "alice", func(u *userdomain.User) { u.TenantID = tenantID }))
	}
	for _, option := range options {
		option(&deps)
	}
	return &refusalFixture{
		e: newOAuth2Echo(deps), clients: deps.OAuth2.ClientRepo, codes: deps.OAuth2.CodeStore,
		refreshes: deps.OAuth2.RefreshStore, devices: deps.OAuth2.DeviceCodeStore, users: deps.UserRepo, events: events,
	}
}

// refusalClient は、refusalClientSecret をフォームで提示するクライアントを返す。グラントは呼び出し元が書く。
func refusalClient(clientID, scope string, options ...testing_client.Option) *oauthdomain.OAuth2Client {
	return testing_client.Confidential(clientID, refusalClientSecret, append([]testing_client.Option{
		testing_client.AuthMethod(oauthdomain.AuthMethodClientSecretPost), testing_client.Scope(scope),
	}, options...)...)
}

// refusalUserFor は、同じ姓名のユーザーをテナントごとに別 ID で持つ。
// user_id が全体で一意なので、テナント境界の越境はユーザーの取り違えではなく
// テナント判定そのもので拒否されなければならない。
func refusalUserFor(tenantID string) string {
	if tenantID == tenancydomain.DefaultTenantID {
		return refusalUserID
	}
	return pgstore.ID("user-alice of " + tenantID)
}

// seedAuthorizationCode は交換可能な認可コードを 1 本置く。
// /authorize を通す代わりに保存層へ直接置くのは、確かめたい拒否が /token 側にあり、
// 認可コードの出所はその前提でしかないためである。
func seedAuthorizationCode(t *testing.T, fixture *refusalFixture, tenantID, code string, scopes []string, changes ...func(*authorizationdomain.AuthorizationCodeRecord)) {
	t.Helper()
	seedAuthorizationCodeFor(t, fixture, tenantID, code, refusalClientID, scopes, changes...)
}

func seedAuthorizationCodeFor(
	t *testing.T,
	fixture *refusalFixture,
	tenantID, code, clientID string,
	scopes []string,
	changes ...func(*authorizationdomain.AuthorizationCodeRecord),
) {
	t.Helper()
	challenge := sha256.Sum256([]byte(refusalVerifier))
	now := clock.Now()
	record := &authorizationdomain.AuthorizationCodeRecord{
		Code: code, TenantID: tenantID, AuthorizationRequestID: pgstore.ID("req-" + code),
		ClientID: clientID, UserID: refusalUserFor(tenantID), Scopes: scopes,
		RedirectURI:         refusalRedirectURI,
		CodeChallenge:       base64.RawURLEncoding.EncodeToString(challenge[:]),
		CodeChallengeMethod: spec.CodeChallengeMethodS256,
		AuthTime:            now.Unix(),
		State:               spec.AuthCodeRecordIssued,
		IssuedAt:            now, ExpiresAt: now.Add(time.Minute),
	}
	for _, change := range changes {
		change(record)
	}
	if err := fixture.codes.Create(tenantports.WithTenantID(context.Background(), tenantID), record); err != nil {
		t.Fatalf("認可コードの保存: %v", err)
	}
}

// seedRefreshToken は交換可能なリフレッシュトークンを 1 本置き、その平文を返す。
func seedRefreshToken(
	t *testing.T,
	fixture *refusalFixture,
	tenantID, token string,
	absoluteExpiresAt time.Time,
) *tokendomain.RefreshTokenRecord {
	t.Helper()
	now := clock.Now()
	record := &tokendomain.RefreshTokenRecord{
		ID: uuid.NewV4().String(), TenantID: tenantID, Hash: oauthdomain.HashRefreshToken(token),
		FamilyID: uuid.NewV4().String(), ClientID: refusalClientID, UserID: refusalUserFor(tenantID),
		Scopes:   []string{"openid", "offline_access"},
		IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: absoluteExpiresAt,
	}
	if err := fixture.refreshes.Create(testing_tenant.Default(context.Background()), record); err != nil {
		t.Fatalf("リフレッシュトークンの保存: %v", err)
	}
	return record
}

func postTokenForm(
	t *testing.T,
	fixture *refusalFixture,
	realm string,
	form url.Values,
	decorate ...func(*http.Request),
) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/realms/"+realm+"/token", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, apply := range decorate {
		apply(request)
	}
	response := httptest.NewRecorder()
	fixture.e.ServeHTTP(response, request)
	return response
}

func codeExchangeForm(code, clientID, clientSecret string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {refusalVerifier},
		"redirect_uri":  {refusalRedirectURI},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
	}
}

// assertNoTokenIssued は、拒否された /token 応答がトークンを 1 つも運んでいないことを
// 生の本文に対して確かめる。JSON として読み直さないのは、拒否を書いたうえで発行も
// 続けた実装が 2 つの JSON を連結した本文を返し、その形を取りこぼさないためである。
func assertNoTokenIssued(t *testing.T, body []byte) {
	t.Helper()
	for _, field := range []string{"access_token", "refresh_token", "id_token"} {
		if bytes.Contains(body, []byte(`"`+field+`"`)) {
			t.Fatalf("拒否された応答が %s を運んでいる: body=%s", field, body)
		}
	}
}

func decodeTokenResponse(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("/token 応答が JSON ではない: %v body=%s", err, response.Body.String())
	}
	return body
}

func assertOAuthError(t *testing.T, response *httptest.ResponseRecorder, want string) {
	t.Helper()
	if response.Code == http.StatusOK {
		t.Fatalf("拒否されるべき要求が 200 を返した: body=%s", response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`"error":"`+want+`"`)) {
		t.Fatalf("error=%q を期待した: status=%d body=%s", want, response.Code, response.Body.String())
	}
}

// 「消費されていない」は保存層を覗かず、正しい資格情報での再交換が成功することで示す。
// 経路が変わっても壊れず、素通りした実装を捕まえる力は落ちないためである。
//
//spec:covers EX-OAUTH2-007-01, EX-OAUTH2-007-02: 誤った client_secret と未知の client_id での認可コード交換は invalid_client で拒否され、認可コードは消費されない
func TestTokenCodeExchangeWithInvalidClientLeavesCodeUnredeemed(t *testing.T) {
	for name, refusedForm := range map[string]url.Values{
		"誤った client_secret": codeExchangeForm("AC1", refusalClientID, "wrong-secret"),
		"未知の client_id":     codeExchangeForm("AC1", "unknown-client", refusalClientSecret),
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRefusalServer(t)
			seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

			refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm, refusedForm)
			assertOAuthError(t, refused, "invalid_client")
			assertNoTokenIssued(t, refused.Body.Bytes())

			retried := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
				codeExchangeForm("AC1", refusalClientID, refusalClientSecret))
			if retried.Code != http.StatusOK {
				t.Fatalf("拒否が認可コードを消費した: status=%d body=%s", retried.Code, retried.Body.String())
			}
			if decodeTokenResponse(t, retried)["access_token"] == nil {
				t.Fatalf("再交換がトークンを返さない: body=%s", retried.Body.String())
			}
		})
	}
}

// 発行されるアクセストークンは 1 本だけである。
//
//spec:covers EX-OAUTH2-015-01: 認可コードの並行交換はちょうど一方だけ成功し、
func TestTokenConcurrentCodeExchangeIssuesExactlyOneToken(t *testing.T) {
	fixture := newRefusalServer(t)
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

	const attempts = 2
	responses := make([]*httptest.ResponseRecorder, attempts)
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := range attempts {
		group.Go(func() {
			<-start
			responses[index] = postTokenForm(t, fixture, tenancydomain.DefaultRealm,
				codeExchangeForm("AC1", refusalClientID, refusalClientSecret))
		})
	}
	close(start)
	group.Wait()

	issued := 0
	for _, response := range responses {
		if response.Code == http.StatusOK {
			issued++
			if decodeTokenResponse(t, response)["access_token"] == nil {
				t.Fatalf("200 の応答がアクセストークンを持たない: body=%s", response.Body.String())
			}
			continue
		}
		assertOAuthError(t, response, "invalid_grant")
		assertNoTokenIssued(t, response.Body.Bytes())
	}
	if issued != 1 {
		t.Fatalf("並行交換で成功した回数=%d、期待は 1", issued)
	}
}

// トークンエンドポイントは許可していない refresh_token のグラントを拒否するので、
// そのクライアントへ渡すリフレッシュトークンは使えない。スコープに offline_access を
// 登録し要求していても発行しない。
//
//spec:covers REQ-OAUTH2-021, EX-OAUTH2-021-03: refresh_token のグラントのないクライアントの交換は refresh_token を返さず、応答とアクセストークンのスコープから offline_access を除き、RefreshTokenIssued もファミリーの記録も残さない
func TestTokenForClientWithoutRefreshGrantIssuesNoRefreshToken(t *testing.T) {
	const clientID = "no-refresh-app"
	fixture := newRefusalServer(t)
	seedClients(t, fixture.clients, refusalClient(
		clientID, "openid offline_access", testing_client.Grants(spec.GrantAuthorizationCode),
	))
	seedAuthorizationCodeFor(t, fixture, tenancydomain.DefaultTenantID, "AC1", clientID, []string{"openid", "offline_access"})

	response := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", clientID, refusalClientSecret))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	body := decodeTokenResponse(t, response)
	if body["access_token"] == nil {
		t.Fatalf("アクセストークンが返っていない: body=%s", response.Body.String())
	}
	if _, present := body["refresh_token"]; present {
		t.Fatalf("refresh_token のグラントのないクライアントへ refresh_token が返った: body=%s", response.Body.String())
	}
	if body["scope"] != "openid" {
		t.Fatalf("scope=%v、期待は offline_access を除いた openid", body["scope"])
	}
	for _, event := range *fixture.events {
		switch event := event.(type) {
		case *oauthdomain.RefreshTokenIssued:
			t.Fatalf("refresh_token のグラントのないクライアントへ RefreshTokenIssued が発行された: %#v", event)
		case *oauthdomain.AccessTokenIssued:
			if strings.Join(event.Scopes, " ") != "openid" {
				t.Fatalf("アクセストークンのスコープ=%v、期待は openid", event.Scopes)
			}
		}
	}
	code, err := fixture.codes.Find(testing_tenant.Default(context.Background()), "AC1")
	if err != nil {
		t.Fatal(err)
	}
	if code.IssuedFamilyID != nil {
		t.Fatalf("認可コードがリフレッシュトークンのファミリーへ結び付いた: %s", *code.IssuedFamilyID)
	}
}

// 保存もしない。
//
//spec:covers EX-OAUTH2-021-02: offline_access を要求しない交換ではリフレッシュトークンを発行せず、
func TestTokenWithoutOfflineAccessIssuesAndStoresNoRefreshToken(t *testing.T) {
	fixture := newRefusalServer(t)
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

	response := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	body := decodeTokenResponse(t, response)
	if body["access_token"] == nil {
		t.Fatalf("アクセストークンが返っていない: body=%s", response.Body.String())
	}
	if _, present := body["refresh_token"]; present {
		t.Fatalf("offline_access なしで refresh_token が返った: body=%s", response.Body.String())
	}
	for _, event := range *fixture.events {
		if event.EventType() == "RefreshTokenIssued" {
			t.Fatalf("offline_access なしで RefreshTokenIssued が発行された: %#v", event)
		}
	}
}

// 新しいトークンは発行も保存もされない。
//
//spec:covers EX-OAUTH2-018-01: 絶対有効期限を過ぎたリフレッシュトークンはローテーションできず、
func TestTokenRefreshBeyondAbsoluteLifetimeIssuesNothing(t *testing.T) {
	fixture := newRefusalServer(t)
	record := seedRefreshToken(t, fixture, tenancydomain.DefaultTenantID, "RT1",
		clock.Now().Add(-time.Hour))

	response := postTokenForm(t, fixture, tenancydomain.DefaultRealm, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {"RT1"},
		"client_id":     {refusalClientID},
		"client_secret": {refusalClientSecret},
	})
	assertOAuthError(t, response, "invalid_grant")
	assertNoTokenIssued(t, response.Body.Bytes())

	stored, err := fixture.refreshes.FindByHash(testing_tenant.Default(context.Background()), oauthdomain.HashRefreshToken("RT1"))
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || stored.Rotated {
		t.Fatalf("拒否が保存済みリフレッシュトークンを rotated にした: %#v", stored)
	}
	if stored.ID != record.ID {
		t.Fatalf("保存済みレコードが入れ替わった: id=%s", stored.ID)
	}
}

// どの資格情報も acme に置き、default テナントへの要求が拒否されることと、同じ要求が acme では
// 引き続き通ることを確かめる。
//
//spec:covers EX-OAUTH2-034-01, EX-OAUTH2-034-02, EX-OAUTH2-034-03, EX-OAUTH2-034-04: 他テナントの認可コード、クライアント、リフレッシュトークン、device_code での要求は invalid_grant か invalid_client で拒否され、元のテナントでは引き続き使える
func TestTokenCrossTenantCredentialIsRejectedAndLeftUsable(t *testing.T) {
	withClient := func(clientID string, form url.Values) url.Values {
		form.Set("client_id", clientID)
		form.Set("client_secret", refusalClientSecret)
		return form
	}
	for name, tc := range map[string]struct {
		seed      func(*testing.T, *refusalFixture)
		form      url.Values
		wantError string
	}{
		"認可コード": {
			func(t *testing.T, f *refusalFixture) {
				t.Helper()
				seedAuthorizationCode(t, f, refusalOtherTenant, "AC1", []string{"openid", "profile"})
			},
			codeExchangeForm("AC1", refusalClientID, refusalClientSecret), "invalid_grant",
		},
		"リフレッシュトークン": {
			func(t *testing.T, f *refusalFixture) {
				t.Helper()
				seedRefreshToken(t, f, refusalOtherTenant, "RT1", clock.Now().Add(time.Hour))
			},
			withClient(refusalClientID, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"RT1"}}), "invalid_grant",
		},
		"device_code": {
			func(t *testing.T, f *refusalFixture) {
				t.Helper()
				seedApprovedDeviceCode(t, f, refusalOtherTenant, "DC1", "USER-CODE")
			},
			withClient(refusalClientID, url.Values{
				"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {"DC1"},
			}), "invalid_grant",
		},
		// default 側から見れば未知のクライアントである。
		"acme にだけ登録したクライアント": {
			func(t *testing.T, f *refusalFixture) {
				t.Helper()
				seedClients(t, f.clients, refusalClient(
					refusalOtherOnlyClientID, "openid", testing_client.Tenant(refusalOtherTenant), testing_client.Grants(spec.GrantClientCredentials),
				))
			},
			withClient(refusalOtherOnlyClientID, url.Values{"grant_type": {"client_credentials"}, "scope": {"openid"}}), "invalid_client",
		},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRefusalServer(t)
			tc.seed(t, fixture)

			refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm, tc.form)
			assertOAuthError(t, refused, tc.wantError)
			assertNoTokenIssued(t, refused.Body.Bytes())

			accepted := postTokenForm(t, fixture, refusalOtherRealm, tc.form)
			if accepted.Code != http.StatusOK {
				t.Fatalf("越境の拒否が元テナントの資格情報まで使えなくした: status=%d body=%s",
					accepted.Code, accepted.Body.String())
			}
		})
	}
}

// seedApprovedDeviceCode は承認済みの device_code を 1 本置く。
func seedApprovedDeviceCode(t *testing.T, fixture *refusalFixture, tenantID, deviceCode, userCode string) {
	t.Helper()
	now := clock.Now()
	userID := refusalUserFor(tenantID)
	authTime := now.Unix()
	record := &devicedomain.DeviceAuthorization{
		DeviceCodeHash: devicedomain.HashDeviceCode(deviceCode), TenantID: tenantID,
		UserCode: userCode, ClientID: refusalClientID, Scopes: []string{"openid"},
		State: spec.DeviceFlowApproved, UserID: &userID, AuthTime: &authTime,
		IntervalSeconds: 5, IssuedAt: now, ExpiresAt: now.Add(10 * time.Minute),
	}
	if err := fixture.devices.Create(tenantports.WithTenantID(context.Background(), tenantID), record); err != nil {
		t.Fatalf("device_code の保存: %v", err)
	}
}

// failingKeyStore は KeyProvider が到達不能な状態を再現する。
// 署名が試みられたかどうかを記録するので、拒否が「署名してから捨てる」形になっていない
// ことまで読み直せる。
type failingKeyStore struct {
	signingports.KeyStore
	attempts int
}

func (s *failingKeyStore) GetActiveKey(context.Context, time.Time) (*signingdomain.SigningKey, error) {
	s.attempts++
	return nil, errors.New("key provider is unreachable")
}

// トークンも AccessTokenIssued も出ない。
//
//spec:covers EX-OAUTH2-039-01: KeyProvider が到達不能なときトークン発行は拒否され、
func TestTokenIssuanceFailsClosedWhenKeyProviderIsUnreachable(t *testing.T) {
	keys := &failingKeyStore{}
	fixture := newRefusalServer(t, func(deps *serverDeps) {
		keys.KeyStore = deps.KeyStore
		deps.KeyStore = keys
		deps.TokenIssuer = oauth2.NewJWTSigner("http://test", keys)
	})
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

	response := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s、期待は 500", response.Code, response.Body.String())
	}
	assertOAuthError(t, response, "server_error")
	assertNoTokenIssued(t, response.Body.Bytes())
	if keys.attempts == 0 {
		t.Fatal("署名鍵が一度も要求されておらず、KeyProvider 障害の経路を通っていない")
	}
	for _, event := range *fixture.events {
		if event.EventType() == "AccessTokenIssued" {
			t.Fatalf("KeyProvider 障害下で AccessTokenIssued が発行された: %#v", event)
		}
	}
}

// stubRateLimiter は閾値超過と共有カウンタ到達不能の 2 つの状態を再現する。
type stubRateLimiter struct {
	blockedPolicies map[string]bool
	err             error
}

func (s *stubRateLimiter) AllowWithin(ctx context.Context, policyID, key string, _ rlports.RateLimitPolicyConfig, now time.Time) (rlports.RateLimitResult, error) {
	return s.Allow(ctx, policyID, key, now)
}

func (s *stubRateLimiter) Allow(_ context.Context, policyID, _ string, _ time.Time) (rlports.RateLimitResult, error) {
	if s.err != nil {
		return rlports.RateLimitResult{}, s.err
	}
	if s.blockedPolicies[policyID] {
		return rlports.RateLimitResult{Allowed: false, RetryAfterSeconds: 30}, nil
	}
	return rlports.RateLimitResult{Allowed: true}, nil
}

func withRateLimiter(limiter rlports.RateLimiter) func(*serverDeps) {
	return func(deps *serverDeps) { deps.RateLimiter = limiter }
}

// 拒否され、認可コードは消費されず、トークンも発行されない。
//
//spec:covers EX-OAUTH2-040-01, EX-OAUTH2-040-02: /token の閾値超過は Retry-After 付きの 429 で
func TestTokenRateLimitRefusalIssuesNothingAndLeavesCodeUnredeemed(t *testing.T) {
	fixture := newRefusalServer(t, withRateLimiter(&stubRateLimiter{
		blockedPolicies: map[string]bool{"token": true},
	}))
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

	refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret))
	if refused.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s、期待は 429", refused.Code, refused.Body.String())
	}
	if refused.Header().Get("Retry-After") == "" {
		t.Fatalf("429 に Retry-After が無い: headers=%v", refused.Header())
	}
	assertNoTokenIssued(t, refused.Body.Bytes())

	redeemed, err := fixture.codes.Find(testing_tenant.Default(context.Background()), "AC1")
	if err != nil {
		t.Fatal(err)
	}
	if redeemed == nil || redeemed.State != spec.AuthCodeRecordIssued {
		t.Fatalf("レート制限の拒否が認可コードの状態を変えた: %#v", redeemed)
	}

	// 閾値を外せば同じ認可コードで交換できる。レート制限が副作用まで止めた証拠になる。
	allowed := newRefusalServer(t)
	if response := postTokenForm(t, allowed, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret)); response.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 閾値なしの交換が status=%d body=%s", response.Code, response.Body.String())
	}
}

// 認可コードもトークンも動かさない。
//
//spec:covers EX-OAUTH2-040-06: 共有カウンタストアへ到達できないときはフェイルクローズで拒否し、
func TestTokenRateLimitFailsClosedWhenSharedCounterIsUnreachable(t *testing.T) {
	fixture := newRefusalServer(t, withRateLimiter(&stubRateLimiter{
		err: errors.New("shared counter is unreachable"),
	}))
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

	refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret))
	if refused.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s、期待はフェイルクローズの 429", refused.Code, refused.Body.String())
	}
	assertNoTokenIssued(t, refused.Body.Bytes())
	stored, err := fixture.codes.Find(testing_tenant.Default(context.Background()), "AC1")
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || stored.State != spec.AuthCodeRecordIssued {
		t.Fatalf("フェイルクローズの拒否が認可コードの状態を変えた: %#v", stored)
	}
}

const refusalAccountClientID = "account-app"

// seedAccountScopedClient は account スコープを許可スコープとして宣言したクライアントを
// 置く。宣言していないと、account の防護を外しても未宣言スコープの検査が同じ
// invalid_scope を返してしまい、テストが防護の有無を区別できなくなる。
func seedAccountScopedClient(t *testing.T, fixture *refusalFixture) {
	t.Helper()
	seedClients(t, fixture.clients, refusalClient(
		refusalAccountClientID, "openid account:read", testing_client.Grants(spec.GrantClientCredentials),
	))
}

// 要求すると invalid_scope で拒否され、アクセストークンは発行されない。
//
//spec:covers EX-OAUTH2-001-02: User の subject を持たない client_credentials が account スコープを
func TestTokenClientCredentialsAccountScopeIssuesNoToken(t *testing.T) {
	fixture := newRefusalServer(t)
	seedAccountScopedClient(t, fixture)
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {refusalAccountClientID},
		"client_secret": {refusalClientSecret},
		"scope":         {"account:read"},
	}

	refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm, form)
	assertOAuthError(t, refused, "invalid_scope")
	assertNoTokenIssued(t, refused.Body.Bytes())
	for _, event := range *fixture.events {
		if event.EventType() == "AccessTokenIssued" {
			t.Fatalf("account スコープの拒否後に AccessTokenIssued が発行された: %#v", event)
		}
	}

	// 対照: 同じクライアントが account 以外を要求すればトークンは発行される。
	// 拒否したのが account スコープであって、クライアントや資格情報ではないと示す。
	form.Set("scope", "openid")
	if response := postTokenForm(t, fixture, tenancydomain.DefaultRealm, form); response.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: account 以外の要求が status=%d body=%s",
			response.Code, response.Body.String())
	}
}

// signTokenDPoPProof は /token 向けの DPoP 証明を署名する。
// /token では ath を付けない。束縛先のアクセストークンはこの時点でまだ存在しない
// (RFC 9449 §4.3)。
func signTokenDPoPProof(
	t *testing.T,
	key *rsa.PrivateKey,
	jwk map[string]any,
	htu, jti string,
	issuedAt time.Time,
) string {
	t.Helper()
	header, err := json.Marshal(map[string]any{"typ": "dpop+jwt", "alg": "PS256", "jwk": jwk})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"htm": http.MethodPost, "htu": htu, "jti": jti, "iat": issuedAt.Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPSS(
		rand.Reader, key, cryptostd.SHA256, digest[:],
		&rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash},
	)
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func withDPoPProof(proof string) func(*http.Request) {
	return func(request *http.Request) { request.Header.Set("DPoP", proof) }
}

const refusalTokenHTU = "http://test/realms/default/token"

// トークンは発行されず認可コードも消費されない。
//
//spec:covers EX-OAUTH2-010-02: iat が 60 秒以上古い DPoP 証明を付けた交換は拒否され、
func TestTokenStaleDPoPProofIssuesNothingAndLeavesCodeUnredeemed(t *testing.T) {
	key := testing_rsa.Key(t)
	jwk := rsaJWK(&key.PublicKey)
	fixture := newRefusalServer(t)
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})

	stale := signTokenDPoPProof(t, key, jwk, refusalTokenHTU, "jti-stale",
		clock.Now().Add(-90*time.Second))
	refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret), withDPoPProof(stale))
	assertOAuthError(t, refused, "invalid_dpop_proof")
	assertNoTokenIssued(t, refused.Body.Bytes())

	// 認可コードが消費されていないことは、新しい証明での再交換が通ることで示す。
	fresh := signTokenDPoPProof(t, key, jwk, refusalTokenHTU, "jti-fresh", clock.Now())
	retried := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret), withDPoPProof(fresh))
	if retried.Code != http.StatusOK {
		t.Fatalf("古い証明の拒否が認可コードを消費した: status=%d body=%s",
			retried.Code, retried.Body.String())
	}
}

// 2 回目ではトークンが発行されない。1 回目のトークンはそのまま有効である。
//
//spec:covers EX-OAUTH2-010-03: 同一 jti の DPoP 証明を再使用した 2 回目の交換は拒否され、
func TestTokenReplayedDPoPJTIIssuesNoSecondToken(t *testing.T) {
	key := testing_rsa.Key(t)
	jwk := rsaJWK(&key.PublicKey)
	fixture := newRefusalServer(t)
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC1", []string{"openid", "profile"})
	seedAuthorizationCode(t, fixture, tenancydomain.DefaultTenantID, "AC2", []string{"openid", "profile"})

	proof := signTokenDPoPProof(t, key, jwk, refusalTokenHTU, "jti-reused", clock.Now())
	first := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC1", refusalClientID, refusalClientSecret), withDPoPProof(proof))
	if first.Code != http.StatusOK {
		t.Fatalf("1 回目の交換が失敗した: status=%d body=%s", first.Code, first.Body.String())
	}
	issued, _ := decodeTokenResponse(t, first)["access_token"].(string)
	if issued == "" {
		t.Fatalf("1 回目がアクセストークンを返さない: %s", first.Body.String())
	}

	second := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		codeExchangeForm("AC2", refusalClientID, refusalClientSecret), withDPoPProof(proof))
	assertOAuthError(t, second, "invalid_dpop_proof")
	assertNoTokenIssued(t, second.Body.Bytes())

	// 1 回目のトークンは再使用の拒否によって巻き添えで失効していない。
	form := url.Values{
		"token":         {issued},
		"client_id":     {refusalClientID},
		"client_secret": {refusalClientSecret},
	}
	request := httptest.NewRequest(http.MethodPost, "/realms/default/introspect", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	introspection := httptest.NewRecorder()
	fixture.e.ServeHTTP(introspection, request)
	if introspection.Code != http.StatusOK {
		t.Fatalf("イントロスペクションが失敗した: status=%d body=%s",
			introspection.Code, introspection.Body.String())
	}
	if !bytes.Contains(introspection.Body.Bytes(), []byte(`"active":true`)) {
		t.Fatalf("jti 再使用の拒否が 1 回目のトークンまで無効にした: %s", introspection.Body.String())
	}
}

const refusalAssertionClientID = "fapi-assertion-app"

// seedPrivateKeyJWTClient は private_key_jwt で認証するクライアントを置き、
// その署名鍵を返す。
func seedPrivateKeyJWTClient(t *testing.T, fixture *refusalFixture) *rsa.PrivateKey {
	t.Helper()
	key := testing_rsa.Key(t)
	seedClients(t, fixture.clients, testing_client.PrivateKeyJWT(refusalAssertionClientID, rsaJWKS("key-1", &key.PublicKey)))
	return key
}

func signClientAssertion(t *testing.T, key *rsa.PrivateKey, jti string) string {
	t.Helper()
	now := clock.Now()
	header, err := json.Marshal(map[string]any{"alg": "PS256", "kid": "key-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"iss": refusalAssertionClientID, "sub": refusalAssertionClientID,
		"aud": refusalTokenHTU, "jti": jti,
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPSS(
		rand.Reader, key, cryptostd.SHA256, digest[:],
		&rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash},
	)
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func assertionExchangeForm(code, assertion string) url.Values {
	form := codeExchangeForm(code, refusalAssertionClientID, "")
	form.Del("client_secret")
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", assertion)
	return form
}

// トークンは発行されず認可コードも消費されない。
//
//spec:covers EX-OAUTH2-028-01: 改ざんされた client_assertion での交換は invalid_client で拒否され、
func TestTokenTamperedClientAssertionIssuesNothingAndLeavesCodeUnredeemed(t *testing.T) {
	fixture := newRefusalServer(t)
	key := seedPrivateKeyJWTClient(t, fixture)
	seedAuthorizationCodeFor(t, fixture, tenancydomain.DefaultTenantID, "AC1",
		refusalAssertionClientID, []string{"openid", "profile"})

	// 署名部分だけを差し替える。ヘッダーとクレームは正しいままなので、
	// 拒否されるのは資格情報の検証であって、要求の形式ではない。
	valid := signClientAssertion(t, key, "jti-tampered")
	tampered := valid[:strings.LastIndex(valid, ".")+1] +
		base64.RawURLEncoding.EncodeToString([]byte("not-a-real-signature"))

	refused := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		assertionExchangeForm("AC1", tampered))
	assertOAuthError(t, refused, "invalid_client")
	assertNoTokenIssued(t, refused.Body.Bytes())

	retried := postTokenForm(t, fixture, tenancydomain.DefaultRealm,
		assertionExchangeForm("AC1", signClientAssertion(t, key, "jti-valid")))
	if retried.Code != http.StatusOK {
		t.Fatalf("改ざんの拒否が認可コードを消費した: status=%d body=%s",
			retried.Code, retried.Body.String())
	}
}
