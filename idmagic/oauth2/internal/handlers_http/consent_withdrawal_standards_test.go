package handlers_http_test

// docs/requirements/standards.md の GDPR-CONSENT-WITHDRAWAL を観測する。
//
// この標準要件は 2 つのことを言っている。ResourceOwner が自分で撤回できること、そして撤回した同意が
// その後の新規発行に使われないことである。前者だけを見るテストは、撤回を記録したうえで
// 認可を出し続ける実装を通してしまう。後者だけを見るテストは、管理者が撤回した場合と
// 区別できない。どちらも本人の入口から撤回し、同じ /authorize を撤回の前後で 1 回ずつ
// 投げて見分ける。

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

const (
	withdrawalIssuer   = "http://idp.test"
	withdrawalClientID = "withdrawal-client"
	withdrawalRedirect = "https://app.example.com/cb"
)

var withdrawalUserID = pgstore.ID("user_alice")

// withdrawalFixture は本番と同じ組み立てで /authorize と本人向けの同意撤回 API を 1 つの
// echo に載せる。撤回だけを直接 use case へ呼ぶと、本人の入口を通ったことにならない。
type withdrawalFixture struct {
	e        *echo.Echo
	consents oauthports.ConsentRepository
	refresh  oauthports.RefreshTokenStore
	signer   *oauth2.JWTSigner
	emitted  *[]spec.DomainEvent
}

func newWithdrawalFixture(t *testing.T) *withdrawalFixture {
	t.Helper()
	// 本物の署名器を使う。撤回の入口はアクセストークンの検証を通るので、偽の
	// イントロスペクターに差し替えると入口ごと消える。
	deps := newServerDeps(t, withdrawalIssuer)
	emitted := deps.captureEvents()
	seedUsers(t, deps.UserRepo, activeUser(withdrawalUserID, "alice"))
	seedClients(t, deps.OAuth2.ClientRepo, testing_client.Confidential(
		withdrawalClientID, "withdrawal-client-secret",
		testing_client.RedirectURIs(withdrawalRedirect), testing_client.Scope("openid profile"),
	))
	deps.AuthnResolver = signedInAs(withdrawalUserID)
	return &withdrawalFixture{e: newOAuth2Echo(deps), consents: deps.OAuth2.ConsentRepo, refresh: deps.OAuth2.RefreshStore, signer: deps.signer(t), emitted: emitted}
}

// grantConsent は撤回の対象になる同意を Granted で置く。
func (f *withdrawalFixture) grantConsent(t *testing.T) {
	t.Helper()
	now := clock.Now()
	if err := saveConsent(t, f.consents, tenancydomain.DefaultTenantID, &oauthdomain.Consent{
		UserID: withdrawalUserID, ClientID: withdrawalClientID,
		Scopes: []string{"openid", "profile"}, State: oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *withdrawalFixture) accessToken(t *testing.T, scope string) string {
	t.Helper()
	ctx := tenantports.WithTenant(
		context.Background(),
		&tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm},
		withdrawalIssuer+"/realms/"+tenancydomain.DefaultRealm,
		"/realms/"+tenancydomain.DefaultRealm,
	)
	token, _, err := f.signer.SignAccessToken(ctx, oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "api"}, Sub: withdrawalUserID,
		Scopes: strings.Fields(scope), AuthTime: clock.Now().Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// withdraw は ResourceOwner 自身の入口から同意を撤回する。
func (f *withdrawalFixture) withdraw(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost,
		"/realms/"+tenancydomain.DefaultRealm+"/api/account/v1/consents/"+withdrawalClientID+"/revoke",
		http.NoBody)
	request.Header.Set("Authorization", "Bearer "+f.accessToken(t, "account:consents:write"))
	request.Header.Set("Origin", withdrawalIssuer)
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func (f *withdrawalFixture) authorize(t *testing.T, extra url.Values) *httptest.ResponseRecorder {
	t.Helper()
	query := url.Values{
		"client_id":             {withdrawalClientID},
		"redirect_uri":          {withdrawalRedirect},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"code_challenge":        {"abcdef0123456789abcdef0123456789abcdef0123ab"},
		"code_challenge_method": {"S256"},
	}
	maps.Copy(query, extra)
	request := httptest.NewRequest(http.MethodGet,
		"/realms/"+tenancydomain.DefaultRealm+"/authorize?"+query.Encode(), http.NoBody)
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func (f *withdrawalFixture) issuedCodes() int {
	count := 0
	for _, event := range *f.emitted {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			count++
		}
	}
	return count
}

// 撤回前と撤回後で同じ認可要求が別の結末になる。
//
//spec:covers GDPR-CONSENT-WITHDRAWAL: ResourceOwner は自分の同意を自分の入口から撤回でき、撤回した同意は以後の新規発行に使われない。
func TestConsentWithdrawalStopsFurtherIssuance(t *testing.T) {
	fixture := newWithdrawalFixture(t)
	fixture.grantConsent(t)

	// 撤回前: 付与済みの同意で認可コードが出る。ここが出ないと、あとの「出ない」が
	// 撤回のためなのか元から出ないのか区別できない。
	before := fixture.authorize(t, nil)
	if before.Code < 300 || before.Code >= 400 {
		t.Fatalf("撤回前の /authorize status=%d body=%s, want リダイレクト", before.Code, before.Body.String())
	}
	if location := before.Header().Get("Location"); !strings.Contains(location, "code=") {
		t.Fatalf("撤回前の /authorize が認可コードを返していない: Location=%q", location)
	}
	if issued := fixture.issuedCodes(); issued != 1 {
		t.Fatalf("撤回前に発行された認可コード=%d, want 1", issued)
	}

	if revoked := fixture.withdraw(t); revoked.Code != http.StatusNoContent {
		t.Fatalf("本人による撤回 status=%d body=%s, want 204", revoked.Code, revoked.Body.String())
	}

	// 撤回そのものが記録に残る。204 だけでは、応答を返して何もしない実装と区別できない。
	stored, err := fixture.consents.Find(
		context.Background(), tenancydomain.DefaultTenantID, withdrawalUserID, withdrawalClientID)
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || stored.State != oauthdomain.ConsentRevoked || stored.RevokedAt == nil {
		t.Fatalf("撤回後の同意=%+v, want state=revoked かつ revoked_at あり", stored)
	}

	// 撤回後: 同じ要求が同意画面へ回る。認可コードは 1 つも増えない。
	after := fixture.authorize(t, nil)
	if location := after.Header().Get("Location"); !strings.HasSuffix(location, "/consent") {
		t.Fatalf("撤回後の /authorize Location=%q, want /consent", location)
	}
	if issued := fixture.issuedCodes(); issued != 1 {
		t.Fatalf("撤回後に認可コードが増えた: 発行数=%d, want 1", issued)
	}

	// prompt=none は同意画面へ回れないので、撤回済みの同意を使うか拒否するかがそのまま出る。
	silent := fixture.authorize(t, url.Values{"prompt": {"none"}})
	location := silent.Header().Get("Location")
	if !strings.Contains(location, "error=consent_required") {
		t.Fatalf("撤回後の prompt=none Location=%q, want error=consent_required", location)
	}
	if strings.Contains(location, "code=") {
		t.Fatalf("撤回済みの同意で認可コードが発行された: Location=%q", location)
	}
	if issued := fixture.issuedCodes(); issued != 1 {
		t.Fatalf("prompt=none で認可コードが増えた: 発行数=%d, want 1", issued)
	}
}

// connectedApps は利用者自身の入口から接続済みアプリ一覧を取り、client_id を返す。
func (f *withdrawalFixture) connectedApps(t *testing.T) []string {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet,
		"/realms/"+tenancydomain.DefaultRealm+"/api/account/v1/consents", http.NoBody)
	request.Header.Set("Authorization", "Bearer "+f.accessToken(t, "account:read"))
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("接続済みアプリ一覧 status=%d body=%s", response.Code, response.Body.String())
	}
	var listed struct {
		Consents []struct {
			ClientID string `json:"client_id"`
		} `json:"consents"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil {
		t.Fatalf("一覧が JSON ではない body=%s: %v", response.Body.String(), err)
	}
	clientIDs := make([]string, len(listed.Consents))
	for i, consent := range listed.Consents {
		clientIDs[i] = consent.ClientID
	}
	return clientIDs
}

// 撤回の前後で同じ一覧を読む。撤回後だけを読むと、そもそも一覧に出ていなかった場合と
// 区別できない。
//
//spec:covers EX-OAUTH2-032-01: 利用者は接続済みアプリ一覧から自分の同意を撤回でき、撤回した同意は Revoked になって一覧から消える。
func TestConnectedAppDisappearsFromTheOwnersListAfterWithdrawal(t *testing.T) {
	fixture := newWithdrawalFixture(t)
	fixture.grantConsent(t)

	if apps := fixture.connectedApps(t); !slices.Contains(apps, withdrawalClientID) {
		t.Fatalf("同意済みのクライアントが接続済みアプリ一覧に無い: %v", apps)
	}

	if revoked := fixture.withdraw(t); revoked.Code != http.StatusNoContent {
		t.Fatalf("本人による撤回 status=%d body=%s", revoked.Code, revoked.Body.String())
	}

	stored, err := fixture.consents.Find(
		context.Background(), tenancydomain.DefaultTenantID, withdrawalUserID, withdrawalClientID)
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || stored.State != oauthdomain.ConsentRevoked {
		t.Fatalf("撤回後の同意=%+v, want state=revoked", stored)
	}
	if apps := fixture.connectedApps(t); slices.Contains(apps, withdrawalClientID) {
		t.Fatalf("撤回したクライアントが接続済みアプリ一覧に残っている: %v", apps)
	}
}

// 撤回の後もクライアントがリフレッシュトークンで接続し続けないことを、本人の入口から固定する。
//
//spec:covers REQ-OAUTH2-032: 本人が同意を撤回すると、そのクライアントに与えたリフレッシュトークンを失効させ、consent_revoked の TokenRevoked を発行すること
func TestWithdrawingConsentRevokesRefreshTokens(t *testing.T) {
	fixture := newWithdrawalFixture(t)
	fixture.grantConsent(t)
	issued, err := oauthdomain.GenerateInitialRefreshToken(
		withdrawalClientID, withdrawalUserID, []string{"openid"}, nil, nil, nil, clock.Now(), entropy.Crypto(),
	)
	if err != nil {
		t.Fatal(err)
	}
	issued.Record.TenantID = tenancydomain.DefaultTenantID
	if err := fixture.refresh.Create(t.Context(), issued.Record); err != nil {
		t.Fatal(err)
	}
	if revoked := fixture.withdraw(t); revoked.Code != http.StatusNoContent {
		t.Fatalf("本人による撤回 status=%d body=%s", revoked.Code, revoked.Body.String())
	}
	stored, err := fixture.refresh.FindByHash(t.Context(), issued.Record.Hash)
	if err != nil || stored == nil || !stored.Revoked {
		t.Fatalf("撤回の後のリフレッシュトークン=%+v err=%v, want 失効", stored, err)
	}
	var events []*oauthdomain.TokenRevoked
	for _, event := range *fixture.emitted {
		if e, ok := event.(*oauthdomain.TokenRevoked); ok {
			events = append(events, e)
		}
	}
	if len(events) != 1 || events[0].TokenID != issued.Record.ID || events[0].Reason != "consent_revoked" {
		t.Fatalf("TokenRevoked=%+v, want consent_revoked の一件", events)
	}
}
