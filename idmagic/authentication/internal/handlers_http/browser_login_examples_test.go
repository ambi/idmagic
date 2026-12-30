package handlers_http_test

// docs/modules/authentication/features/sign-in.md の REQ-AUTHENTICATION-007 が宣言する拒否の具体例を、
// ブラウザーのログイン API から Authentication の経路だけで観測する。ログインは return_to を指定した
// 直接のログインで行う。認可要求を続けて認可コードを返す通常経路 (EX-AUTHENTICATION-007-01) は、
// OAuth2 と結線した組み立て地点のテストが確かめる。
//
// 拒否の応答だけを読むテストは、拒否を書いたうえでセッションを作る実装を通してしまうので、
// セッション Cookie の有無と認証の記録も併せて読む。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	browserLoginUsername = "browser-user"
	browserLoginPassword = "browser-login-password-1234"
	browserLoginReturnTo = "/realms/default/admin"
)

// browserLoginServer は、ログインできる利用者を 1 人置いた Authentication の経路である。
type browserLoginServer struct {
	e      *echo.Echo
	events *[]spec.DomainEvent
}

type browserLoginOptions struct {
	// accountFailures は、アカウント単位の失敗の上限である。0 なら試行を制限しない。
	accountFailures int
	// rateLimitedIP は、エンドポイントの流量制限の上限に達している送信元 IP である。
	rateLimitedIP string
	// metrics は、ログイン API が記録する計数の送り先である。nil なら記録しない。
	metrics support.Metrics
}

func newBrowserLoginServer(t *testing.T, opts browserLoginOptions) *browserLoginServer {
	t.Helper()
	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash(browserLoginPassword)
	if err != nil {
		t.Fatal(err)
	}
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	now := time.Now().UTC()
	if err := testing_put.User(context.Background(), users, &userdomain.User{
		ID: pgstore.ID("user-browser"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: browserLoginUsername,
		PasswordHash: hash, Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	postgres := newPostgresAuthentication(t)
	module := authentication.Module{SessionStore: postgres.SessionStore, PasswordHasher: hasher}
	if opts.accountFailures > 0 {
		module.LoginAttemptThrottle = postgres.NewLoginAttemptThrottle(sessionports.LoginThrottleConfigs{
			Account: sessionports.LoginThrottleConfig{MaxFailures: opts.accountFailures, WindowSeconds: 900, LockoutSeconds: 900},
			IP:      sessionports.LoginThrottleConfig{MaxFailures: 100, WindowSeconds: 900, LockoutSeconds: 900},
		})
	}
	events := &[]spec.DomainEvent{}
	server := &testing_server.Server{
		Emit:   func(event spec.DomainEvent) { *events = append(*events, event) },
		Module: module,
		Routes: authentication.RouteDeps{UserRepo: users},
	}
	if opts.metrics != nil {
		server.Metrics = opts.metrics
	}
	if opts.rateLimitedIP != "" {
		server.RateLimiter = loginLimitReachedFor{ip: opts.rateLimitedIP}
	}
	return &browserLoginServer{e: newModuleServer(server), events: events}
}

// loginLimitReachedFor は、ip からのログインだけをエンドポイントの流量制限の上限に達しているとする。
type loginLimitReachedFor struct{ ip string }

func (l loginLimitReachedFor) Allow(_ context.Context, policyID, key string, _ time.Time) (rlports.RateLimitResult, error) {
	if policyID == "login" && key == l.ip {
		return rlports.RateLimitResult{Allowed: false, RetryAfterSeconds: 30}, nil
	}
	return rlports.RateLimitResult{Allowed: true}, nil
}

func (l loginLimitReachedFor) AllowWithin(
	ctx context.Context, policyID, key string, _ rlports.RateLimitPolicyConfig, now time.Time,
) (rlports.RateLimitResult, error) {
	return l.Allow(ctx, policyID, key, now)
}

// signIn は ip から password でログインを送り、応答を返す。tamperCSRF なら、ヘッダーのトークンを
// CSRF の Cookie と食い違わせ、二重送信の照合が成立しない要求にする。
func (s *browserLoginServer) signIn(t *testing.T, password, ip string, tamperCSRF bool) *httptest.ResponseRecorder {
	t.Helper()
	csrf, cookie := rootTestCSRF(t, s.e)
	if tamperCSRF {
		csrf += "-tampered"
	}
	body, err := json.Marshal(map[string]string{
		"username": browserLoginUsername, "password": password, "return_to": browserLoginReturnTo,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/login", bytes.NewReader(body))
	request.RemoteAddr = ip + ":40000"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	s.e.ServeHTTP(response, request)
	return response
}

func sessionCookieIssued(response *httptest.ResponseRecorder) bool {
	return slices.ContainsFunc(response.Result().Cookies(), func(cookie *http.Cookie) bool {
		return cookie.Name == authentication.SessionCookie && cookie.Value != ""
	})
}

func (s *browserLoginServer) emitted(eventType string) bool {
	return slices.ContainsFunc(*s.events, func(event spec.DomainEvent) bool { return event.EventType() == eventType })
}

//spec:covers EX-AUTHENTICATION-007-02: SameSite の Cookie とリクエストのトークンが一致しないログイン要求は InvalidRequestError で拒否され、セッション Cookie も認証の記録も残らないことを固定する。
func TestBrowserLoginWithATamperedCSRFTokenLeavesNoSession(t *testing.T) {
	server := newBrowserLoginServer(t, browserLoginOptions{})

	refused := server.signIn(t, browserLoginPassword, "198.51.100.9", true)
	if refused.Code != http.StatusForbidden && refused.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s、期待は CSRF の拒否", refused.Code, refused.Body.String())
	}
	if sessionCookieIssued(refused) {
		t.Fatal("CSRF の拒否後にセッション Cookie が発行された")
	}
	if server.emitted("UserAuthenticated") {
		t.Fatal("CSRF の拒否後に UserAuthenticated が残った")
	}

	// 対照: 二重送信が成立すればログインは通る。拒否の理由が CSRF だと示す。
	accepted := server.signIn(t, browserLoginPassword, "198.51.100.9", false)
	if accepted.Code != http.StatusOK || !sessionCookieIssued(accepted) {
		t.Fatalf("前提が壊れている: CSRF が成立しても status=%d body=%s", accepted.Code, accepted.Body.String())
	}
}

//spec:covers EX-AUTHENTICATION-007-03: アカウント単位の失敗回数が上限に達すると、正しいパスワードでも RateLimitedError で拒否され、LoginThrottled が残り、セッションが成立しないことを固定する。
func TestBrowserLoginRefusesTheCorrectPasswordOnceTheAccountIsThrottled(t *testing.T) {
	// 閾値は 2 にする。具体例が言う 10 回と時間枠 900 秒のうち、観測したいのは
	// 「上限に達したあとは正しいパスワードでも通らない」ことであって回数ではない。
	server := newBrowserLoginServer(t, browserLoginOptions{accountFailures: 2})

	for attempt := range 2 {
		if refused := server.signIn(t, "not-the-password", "198.51.100.9", false); refused.Code != http.StatusUnauthorized {
			t.Fatalf("%d 回目の誤ったパスワード status=%d body=%s、期待は 401", attempt+1, refused.Code, refused.Body.String())
		}
	}

	throttled := server.signIn(t, browserLoginPassword, "198.51.100.9", false)
	if throttled.Code != http.StatusTooManyRequests {
		t.Fatalf("上限到達後の正しいパスワード status=%d body=%s、期待は 429", throttled.Code, throttled.Body.String())
	}
	if sessionCookieIssued(throttled) {
		t.Fatal("流量制限の拒否後にセッション Cookie が発行された")
	}
	if !server.emitted("LoginThrottled") {
		t.Fatal("LoginThrottled が発行されていない")
	}
	if server.emitted("UserAuthenticated") {
		t.Fatal("流量制限の拒否後に UserAuthenticated が残った")
	}
}

//spec:covers EX-AUTHENTICATION-007-04: 失敗回数によらず、同一 IP からのログイン要求が EndpointRateLimitPolicy の上限に達していると、正しいパスワードでも RateLimitedError で拒否され、セッションが成立しないことを固定する。
func TestBrowserLoginRefusesTheCorrectPasswordOnceTheEndpointLimitIsReached(t *testing.T) {
	// 失敗の計数は上限に達していない (10 回まで許す) 構成にする。それでも拒否される
	// ことが「失敗回数によらず」の観測点である。
	const clientIP = "203.0.113.5"
	server := newBrowserLoginServer(t, browserLoginOptions{accountFailures: 10, rateLimitedIP: clientIP})

	refused := server.signIn(t, browserLoginPassword, clientIP, false)
	if refused.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s、期待は 429", refused.Code, refused.Body.String())
	}
	if sessionCookieIssued(refused) {
		t.Fatal("流量制限の拒否後にセッション Cookie が発行された")
	}
	if server.emitted("UserAuthenticated") {
		t.Fatal("流量制限の拒否後に UserAuthenticated が残った")
	}

	// 対照: 上限に達しているのはこの送信元 IP だけである。別の IP から送れば同じ資格情報で通る。
	// 拒否が「要求から読んだ送信元 IP」によることを示す。
	if accepted := server.signIn(t, browserLoginPassword, "198.51.100.22", false); accepted.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 別の送信元 IP で status=%d body=%s", accepted.Code, accepted.Body.String())
	}
}
