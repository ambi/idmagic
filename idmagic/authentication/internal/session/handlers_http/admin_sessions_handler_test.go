package handlers_http_test

// SCL interfaces "ListSessions"/"RevokeSession"/"RevokeUserSessions" (admin) を
// /api/admin/v1/users/{sub}/sessions 経由で検証する。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/ambi/idmagic/idmagic/authentication"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

type adminSessionsFixture struct {
	e            *echo.Echo
	sessionStore *pgstore.SessionRepository
	// sessionTokens は、セッションの失効に伴う OAuth2 のトークンの失効の依頼を記録する。
	// 依頼を受けた OAuth2 がリフレッシュトークンを失効させることは組み立て地点のテストが確かめる。
	sessionTokens *testing_server.SessionTokens
}

func newAdminSessionsFixture(t *testing.T) adminSessionsFixture {
	t.Helper()
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	now := pgtest.Now()
	for name, roles := range map[string][]string{"admin": {"admin"}, "alice": nil, "bob": nil} {
		if err := testing_put.User(t.Context(), users, &userdomain.User{
			ID: pgstore.ID(name), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: name,
			PasswordHash: "unused", Roles: roles, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	sessionStore := pgstore.NewSessionRepository(t)
	sessionTokens := &testing_server.SessionTokens{}
	sessionStore.RevokeTokensInTx = sessionTokens.RevokeInTx

	e := newModuleServer(&testing_server.Server{
		Module: authentication.Module{
			AuthnResolver:     authusecases.DemoHeaderResolver{},
			TrustedDeviceRepo: pgstore.NewTrustedDeviceRepository(t),
			SessionManager:    sessionusecases.NewSessionManager(sessionStore),
		},
		Routes: authentication.RouteDeps{UserRepo: users},
	})
	return adminSessionsFixture{e: e, sessionStore: sessionStore, sessionTokens: sessionTokens}
}

func (f adminSessionsFixture) seedSession(t *testing.T, sid, userID string, authTime time.Time) {
	t.Helper()
	if err := f.sessionStore.Create(testing_tenant.Default(context.Background()), &sessiondomain.LoginSession{
		ID: pgstore.ID(sid), TenantID: tenancydomain.DefaultTenantID, UserID: pgstore.ID(userID), AuthTime: authTime.Unix(),
		AMR: []string{"pwd"}, ACR: "urn:mace:incommon:iap:silver", ExpiresAt: authTime.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
}

// sessionTestCSRF は /api/auth/password-reset-context (CSRF cookie 発行専用の GET) を叩いて
// CSRF token/cookie を得る。password feature の password_reset_handler_test.go の
// passwordResetCSRF と同じ実装だが、_test.go はパッケージを跨げないため複製する
// (Phase 2 と同方針)。
func sessionTestCSRF(t *testing.T, e *echo.Echo) (string, *http.Cookie) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/auth/password-reset-context", http.NoBody)
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("context status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	result := response.Result()
	defer result.Body.Close()
	cookies := result.Cookies()
	if len(cookies) != 1 || body.CSRFToken == "" {
		t.Fatalf("csrf=%q cookies=%v", body.CSRFToken, cookies)
	}
	return body.CSRFToken, cookies[0]
}

func adminRequest(method, path string) *http.Request {
	req := httptest.NewRequest(method, defaultRealmPath(path), http.NoBody)
	req.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
	return req
}

// adminMutationRequest builds a POST request satisfying VerifyBrowserRequest
// (matching Origin + double-submit CSRF cookie/header), mirroring the
// existing passwordResetCSRF helper used elsewhere in this package.
// 管理 API の変更操作はすべて POST なので、メソッドはここに畳む。
func adminMutationRequest(t *testing.T, e *echo.Echo, path string) *http.Request {
	t.Helper()
	method := http.MethodPost
	csrf, cookie := sessionTestCSRF(t, e)
	req := httptest.NewRequest(method, defaultRealmPath(path), http.NoBody)
	req.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set("X-Csrf-Token", csrf)
	req.AddCookie(cookie)
	return req
}

func TestAdminListSessionsReturnsTargetUserSessions(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "s1", "alice", base)
	f.seedSession(t, "s2", "bob", base)

	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, adminRequest(http.MethodGet, "/api/admin/v1/users/"+pgstore.ID("alice")+"/sessions"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if want := `"id":"` + pgstore.ID("s1") + `"`; !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("expected %s in body=%s", want, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"id":"`+pgstore.ID("s2")+`"`) {
		t.Fatalf("bob's session leaked into alice's list: %s", rec.Body.String())
	}
}

func TestAdminRevokeSessionCascadesToRefreshTokens(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "s1", "alice", base)

	req := adminMutationRequest(t, f.e, "/api/admin/v1/users/"+pgstore.ID("alice")+"/sessions/"+pgstore.ID("s1")+"/revoke")
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if sess, _ := f.sessionStore.Find(testing_tenant.Default(context.Background()), pgstore.ID("s1"), time.Now().UTC()); sess != nil {
		t.Fatal("session was not revoked")
	}
	if got := f.sessionTokens.Revoked(); !slices.Equal(got, []string{pgstore.ID("s1")}) {
		t.Fatalf("token revocation requested for sids %v, want [s1]", got)
	}
}

func TestAdminRevokeSessionRejectsMismatchedUser(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "s1", "alice", base)

	// bob という URL に対して alice のセッション id を指定しても 404 になる。
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, adminMutationRequest(t, f.e, "/api/admin/v1/users/"+pgstore.ID("bob")+"/sessions/"+pgstore.ID("s1")+"/revoke"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if sess, _ := f.sessionStore.Find(testing_tenant.Default(context.Background()), pgstore.ID("s1"), time.Now().UTC()); sess == nil {
		t.Fatal("alice's session must not be revoked via mismatched user_id")
	}
}

func TestAdminRevokeAllSessionsRevokesEveryTargetSession(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "s1", "alice", base)
	f.seedSession(t, "s2", "alice", base.Add(time.Minute))
	f.seedSession(t, "s3", "bob", base)

	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, adminMutationRequest(t, f.e, "/api/admin/v1/users/"+pgstore.ID("alice")+"/sessions/revoke-all"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if sess, _ := f.sessionStore.Find(testing_tenant.Default(context.Background()), pgstore.ID("s1"), time.Now().UTC()); sess != nil {
		t.Fatal("s1 was not revoked")
	}
	if sess, _ := f.sessionStore.Find(testing_tenant.Default(context.Background()), pgstore.ID("s2"), time.Now().UTC()); sess != nil {
		t.Fatal("s2 was not revoked")
	}
	if sess, _ := f.sessionStore.Find(testing_tenant.Default(context.Background()), pgstore.ID("s3"), time.Now().UTC()); sess == nil {
		t.Fatal("bob's session must not be revoked")
	}
}

func TestAdminSessionEndpointsRequireAdminRole(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "s1", "alice", base)

	req := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/users/"+pgstore.ID("alice")+"/sessions", http.NoBody)
	req.Header.Set("X-Demo-Sub", pgstore.ID("alice"))
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", rec.Code, rec.Body.String())
	}
}

// defaultRealmPath は bare path を default テナントの正規ロケーション配下へ移す。
// bare path はどのテナントの正規ロケーションでもなくなったため、
// テストのリクエスト先も /realms/default 配下でなければ 404 になる。
func defaultRealmPath(path string) string {
	if strings.HasPrefix(path, "/realms/") {
		return path
	}
	return "/realms/default" + path
}

// 失効済みのセッションへの再失効は、成功として扱われ、最初の失効時刻を保持する。
//
// 「204 が返る」だけを読むと、2 度目に時刻を上書きする実装を通してしまう。上書きされると、
// そのセッションがいつ切れたかという監査上の事実が失われる。
//
//spec:covers REQ-AUTHENTICATION-021, EX-AUTHENTICATION-021-03: 失効済みのセッションへ再度 RevokeSession を呼んでも 204 が返り、revoked_at が初回の値を保持することを固定する。
func TestAdminRevokeSessionIsIdempotentAndKeepsTheFirstRevokedAt(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "s1", "alice", base)

	first := httptest.NewRecorder()
	f.e.ServeHTTP(first, adminMutationRequest(t, f.e, "/api/admin/v1/users/"+pgstore.ID("alice")+"/sessions/"+pgstore.ID("s1")+"/revoke"))
	if first.Code != http.StatusNoContent {
		t.Fatalf("初回 status=%d body=%s", first.Code, first.Body.String())
	}
	revoked, err := f.sessionStore.FindOwned(testing_tenant.Default(context.Background()), pgstore.ID("s1"), pgstore.ID("alice"))
	if err != nil || revoked == nil || revoked.RevokedAt == nil {
		t.Fatalf("session=%#v err=%v", revoked, err)
	}
	firstRevokedAt := *revoked.RevokedAt

	second := httptest.NewRecorder()
	f.e.ServeHTTP(second, adminMutationRequest(t, f.e, "/api/admin/v1/users/"+pgstore.ID("alice")+"/sessions/"+pgstore.ID("s1")+"/revoke"))
	if second.Code != http.StatusNoContent {
		t.Fatalf("再送 status=%d body=%s、期待は 204", second.Code, second.Body.String())
	}
	again, err := f.sessionStore.FindOwned(testing_tenant.Default(context.Background()), pgstore.ID("s1"), pgstore.ID("alice"))
	if err != nil || again == nil || again.RevokedAt == nil {
		t.Fatalf("session=%#v err=%v", again, err)
	}
	if !again.RevokedAt.Equal(firstRevokedAt) {
		t.Fatalf("revoked_at=%s, want %s (初回の値)", again.RevokedAt, firstRevokedAt)
	}
}
