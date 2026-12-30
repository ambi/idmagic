package handlers_http_test

// /authorize、/par、/device_authorization、/bc-authorize が宣言する拒否について、
// 応答と「拒否が作らなかったレコード」の両方を確かめる。
//
// これらの入口はいずれも、拒否の応答を書く分岐とレコードを作る分岐が別なので、
// ステータスだけを読むテストは「拒否を書き、そのうえで作る」実装を通してしまう。
// そこで保存ポートを数える殻で包み、Save が一度も呼ばれていないことを読み直す。
//
// 「作られていない」が意味を持つのは、同じ要求が防護なしでは実際にレコードを作ると
// 分かっているときだけである。各テストは対照として、拒否を外した構成で同じ要求が
// レコードを 1 件作ることを確かめる。

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	approvalports "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/ports"
	authorizationdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/domain"
	authorizationports "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/ports"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	devicedomain "github.com/ambi/idmagic/idmagic/oauth2/internal/device/domain"
	deviceports "github.com/ambi/idmagic/idmagic/oauth2/internal/device/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

const (
	endpointClientID     = "front-app"
	endpointClientSecret = "front-app-secret"
	endpointFapiClientID = "fapi-app"
	endpointRedirectURI  = "https://front.example/cb"
	endpointChallenge    = "abcdef0123456789abcdef0123456789abcdef0123ab"
)

var endpointUserID = pgstore.ID("user-front")

// countingCodeStore などは、拒否がレコードを作らなかったことを保存ポートで数える。
// レコードの中身ではなく「書き込みが試みられたか」を読むので、識別子を知らなくても
// 素通りした実装を捕まえられる。
type countingCodeStore struct {
	authorizationports.AuthorizationCodeStore
	saved           int
	lastSavedScopes []string
}

func (s *countingCodeStore) Create(ctx context.Context, code *authorizationdomain.AuthorizationCodeRecord) error {
	s.saved++
	s.lastSavedScopes = code.Scopes
	return s.AuthorizationCodeStore.Create(ctx, code)
}

type countingPARStore struct {
	authorizationports.PARStore
	saved int
}

func (s *countingPARStore) Create(ctx context.Context, rec *authorizationdomain.PARRecord) error {
	s.saved++
	return s.PARStore.Create(ctx, rec)
}

type countingDeviceCodeStore struct {
	deviceports.DeviceCodeStore
	saved int
}

func (s *countingDeviceCodeStore) Create(ctx context.Context, rec *devicedomain.DeviceAuthorization) error {
	s.saved++
	return s.DeviceCodeStore.Create(ctx, rec)
}

type countingApprovalStore struct {
	approvalports.ApprovalRequestStore
	saved int
}

func (s *countingApprovalStore) Create(ctx context.Context, rec *approvaldomain.ApprovalRequest) error {
	s.saved++
	return s.ApprovalRequestStore.Create(ctx, rec)
}

type endpointFixture struct {
	e        *echo.Echo
	codes    *countingCodeStore
	pars     *countingPARStore
	devices  *countingDeviceCodeStore
	approval *countingApprovalStore
}

func newEndpointServer(t *testing.T, options ...func(*serverDeps)) *endpointFixture {
	t.Helper()
	deps := newServerDeps(t, "http://test")
	seedUsers(t, deps.UserRepo, activeUser(endpointUserID, "alice"))
	seedClients(
		t, deps.OAuth2.ClientRepo,
		// first-party にしておくと同意画面を挟まず認可コードまで届くので、
		// 「防護を外せばレコードが 1 件できる」対照が 1 リクエストで書ける。
		testing_client.Confidential(
			endpointClientID, endpointClientSecret, testing_client.AuthMethod(oauthdomain.AuthMethodClientSecretPost), testing_client.RedirectURIs(endpointRedirectURI),
			testing_client.Grants(spec.GrantAuthorizationCode, spec.GrantDeviceCode, spec.GrantCiba),
			testing_client.Scope("openid profile"), testing_client.FirstParty,
		),
		testing_client.Confidential(
			endpointFapiClientID, endpointClientSecret, testing_client.AuthMethod(oauthdomain.AuthMethodClientSecretPost), testing_client.RedirectURIs(endpointRedirectURI),
			testing_client.Scope("openid profile"), testing_client.FirstParty,
			func(c *oauthdomain.OAuth2Client) { c.RequirePushedAuthorizationRequests = true },
		),
	)
	fixture := &endpointFixture{
		codes:    &countingCodeStore{AuthorizationCodeStore: deps.OAuth2.CodeStore},
		pars:     &countingPARStore{PARStore: deps.OAuth2.PARStore},
		devices:  &countingDeviceCodeStore{DeviceCodeStore: deps.OAuth2.DeviceCodeStore},
		approval: &countingApprovalStore{ApprovalRequestStore: deps.OAuth2.ApprovalRequestStore},
	}
	deps.OAuth2.CodeStore, deps.OAuth2.PARStore = fixture.codes, fixture.pars
	deps.OAuth2.DeviceCodeStore, deps.OAuth2.ApprovalRequestStore = fixture.devices, fixture.approval
	deps.AuthnResolver = signedInAs(endpointUserID)
	for _, option := range options {
		option(&deps)
	}
	fixture.e = newOAuth2Echo(deps)
	return fixture
}

func endpointAuthorizeQuery(clientID string) url.Values {
	return url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {endpointRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"code_challenge":        {endpointChallenge},
		"code_challenge_method": {"S256"},
	}
}

// authorize は /authorize を GET する。認可リクエストはこのパッケージで唯一の
// GET 入口なので、パスは引数にしない。
func (f *endpointFixture) authorize(query url.Values) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/realms/default/authorize?"+query.Encode(), http.NoBody)
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func (f *endpointFixture) post(path string, form url.Values) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/realms/default"+path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func endpointClientForm(extra url.Values) url.Values {
	form := url.Values{"client_id": {endpointClientID}, "client_secret": {endpointClientSecret}}
	maps.Copy(form, extra)
	return form
}

func assertRateLimited(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s、期待は 429", response.Code, response.Body.String())
	}
	if response.Header().Get("Retry-After") == "" {
		t.Fatalf("429 に Retry-After が無い: headers=%v", response.Header())
	}
}

// invalid_request で拒否され、認可コードは作られない。
//
//spec:covers EX-OAUTH2-009-02: PAR 必須のクライアントが直接送信した認可リクエストは
func TestAuthorizeWithoutRequiredPARCreatesNoAuthorizationCode(t *testing.T) {
	fixture := newEndpointServer(t)
	response := fixture.authorize(endpointAuthorizeQuery(endpointFapiClientID))
	if response.Code == http.StatusFound {
		t.Fatalf("PAR 必須クライアントの直接送信が認可コードへ進んだ: Location=%q",
			response.Header().Get("Location"))
	}
	assertRedirectedRefusal(t, response, "invalid_request")
	if fixture.codes.saved != 0 {
		t.Fatalf("拒否された認可リクエストが認可コードを %d 件作った", fixture.codes.saved)
	}

	// 対照: PAR を要求しないクライアントでは同じ要求が認可コードを 1 件作る。
	control := newEndpointServer(t)
	if response := control.authorize(endpointAuthorizeQuery(endpointClientID)); response.Code != http.StatusFound {
		t.Fatalf("前提が壊れている: PAR 不要のクライアントで status=%d body=%s",
			response.Code, response.Body.String())
	}
	if control.codes.saved != 1 {
		t.Fatalf("前提が壊れている: 対照で認可コードが %d 件", control.codes.saved)
	}
}

// 流量制限の拒否は 429 と Retry-After を返し、要求が作るはずだったレコードを残さない。
// 共有カウンタへ到達できないときも、同じ形で拒否する (EX-OAUTH2-040-06 の /par 側)。
//
//spec:covers EX-OAUTH2-040-03, EX-OAUTH2-040-04, EX-OAUTH2-040-05: /authorize、/par、/device_authorization、/bc-authorize の閾値超過は 429 で拒否され、認可コード、PAR レコード、device_code、承認要求は作られない
func TestEndpointRateLimitRefusalsCreateNoRecords(t *testing.T) {
	authorize := func(f *endpointFixture) *httptest.ResponseRecorder {
		return f.authorize(endpointAuthorizeQuery(endpointClientID))
	}
	post := func(path string, form url.Values) func(*endpointFixture) *httptest.ResponseRecorder {
		return func(f *endpointFixture) *httptest.ResponseRecorder { return f.post(path, endpointClientForm(form)) }
	}
	exceeded := func(policy string) *stubRateLimiter {
		return &stubRateLimiter{blockedPolicies: map[string]bool{policy: true}}
	}
	par := post("/par", endpointAuthorizeQuery(endpointClientID))
	codes := func(f *endpointFixture) int { return f.codes.saved }
	pars := func(f *endpointFixture) int { return f.pars.saved }
	devices := func(f *endpointFixture) int { return f.devices.saved }
	approvals := func(f *endpointFixture) int { return f.approval.saved }

	for name, tc := range map[string]struct {
		limiter *stubRateLimiter
		request func(*endpointFixture) *httptest.ResponseRecorder
		// accepted は、制限がないときに同じ要求が返す状態である。
		accepted int
		// saved は、受理が 1 件増やし、拒否が増やしてはならない保存の回数である。
		saved func(*endpointFixture) int
	}{
		"/authorize の閾値超過": {exceeded("authorize"), authorize, http.StatusFound, codes},
		"/par の閾値超過":       {exceeded("par"), par, http.StatusCreated, pars},
		"/par の共有カウンタ不達":   {&stubRateLimiter{err: errors.New("shared counter is unreachable")}, par, http.StatusCreated, pars},
		"/device_authorization の閾値超過": {
			exceeded("device_authorization"),
			post("/device_authorization", url.Values{"scope": {"openid"}}), http.StatusOK, devices,
		},
		"/bc-authorize の閾値超過": {
			exceeded("backchannel_authentication"),
			post("/bc-authorize", url.Values{"login_hint": {"alice"}, "scope": {"openid profile"}}), http.StatusOK, approvals,
		},
	} {
		t.Run(name, func(t *testing.T) {
			limited := newEndpointServer(t, withRateLimiter(tc.limiter))
			assertRateLimited(t, tc.request(limited))
			if saved := tc.saved(limited); saved != 0 {
				t.Fatalf("拒否がレコードを %d 件作った", saved)
			}

			control := newEndpointServer(t)
			if response := tc.request(control); response.Code != tc.accepted {
				t.Fatalf("前提が壊れている: 制限なしで status=%d body=%s", response.Code, response.Body.String())
			}
			if saved := tc.saved(control); saved != 1 {
				t.Fatalf("前提が壊れている: 対照でレコードが %d 件", saved)
			}
		})
	}
}

// 拒否され、認可コードは作られない。許可された要求で作られる認可コードにも
// account スコープは入らない。
//
//spec:covers EX-OAUTH2-001-03: 許可スコープに account を含まないクライアントの account 要求は
func TestAuthorizeWithUndeclaredAccountScopeIssuesNoAccountScope(t *testing.T) {
	fixture := newEndpointServer(t)
	query := endpointAuthorizeQuery(endpointClientID)
	query.Set("scope", "openid account:read")

	response := fixture.authorize(query)
	if response.Code == http.StatusFound {
		t.Fatalf("未宣言の account スコープが認可コードへ進んだ: Location=%q",
			response.Header().Get("Location"))
	}
	assertRedirectedRefusal(t, response, "invalid_scope")
	if fixture.codes.saved != 0 {
		t.Fatalf("拒否された認可リクエストが認可コードを %d 件作った", fixture.codes.saved)
	}

	// 許可された要求は通り、その認可コードの scope にも account は入らない。
	control := newEndpointServer(t)
	if response := control.authorize(endpointAuthorizeQuery(endpointClientID)); response.Code != http.StatusFound {
		t.Fatalf("前提が壊れている: 宣言済みスコープで status=%d body=%s",
			response.Code, response.Body.String())
	}
	for _, scope := range control.codes.lastSavedScopes {
		if strings.HasPrefix(scope, "account:") {
			t.Fatalf("発行された認可コードが account スコープを持つ: %v", control.codes.lastSavedScopes)
		}
	}
}

// assertRedirectedRefusal は、redirect_uri を確定した後の拒否が、認可コードではなく error を redirect_uri へ
// 返したことを確かめる（REQ-OAUTH2-005）。
func assertRedirectedRefusal(t *testing.T, response *httptest.ResponseRecorder, want string) {
	t.Helper()
	location, err := url.Parse(response.Header().Get("Location"))
	if response.Code != http.StatusSeeOther || err != nil {
		t.Fatalf("status=%d Location=%q body=%s、期待は %s のリダイレクト",
			response.Code, response.Header().Get("Location"), response.Body.String(), want)
	}
	if got := location.Query().Get("error"); got != want || location.Query().Has("code") {
		t.Fatalf("Location=%q、期待は error=%s で code なし", location, want)
	}
}
