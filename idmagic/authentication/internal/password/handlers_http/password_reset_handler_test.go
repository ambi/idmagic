package handlers_http_test

// 主要ユースケース追跡: REQ-AUTHENTICATION-016。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	"github.com/ambi/idmagic/idmagic/authentication"
	passwordpg "github.com/ambi/idmagic/idmagic/authentication/internal/password/db_postgres"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	"github.com/ambi/idmagic/idmagic/shared/notification/email_memory"
	"github.com/ambi/idmagic/idmagic/shared/policy/breaches_noop"
	"github.com/ambi/idmagic/idmagic/shared/security/passwords_argon2id"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"

	"github.com/labstack/echo/v5"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var aliceID = pgstore.ID("user-alice")

//spec:covers EX-AUTHENTICATION-016-01: 通常経路、EX-AUTHENTICATION-016-04 確定済みのトークンは再利用できない。
func TestPasswordResetHTTPFlow(t *testing.T) {
	e, userRepo, sender, hasher := newPasswordResetHandler(t)
	csrf, cookie := passwordResetCSRF(t, e)

	forgot := serveJSON(t, e, "/api/auth/forgot-password", csrf, cookie, map[string]string{
		"email": "alice@example.com",
	})
	if forgot.Code != http.StatusNoContent {
		t.Fatalf("forgot status=%d body=%s", forgot.Code, forgot.Body.String())
	}
	if len(sender.Sent) != 1 {
		t.Fatalf("sent emails=%d, want 1", len(sender.Sent))
	}
	token := resetTokenFromEmail(t, sender.Sent[0].Text)

	reset := serveJSON(t, e, "/api/auth/reset-password", csrf, cookie, map[string]string{
		"token": token, "new_password": "fresh-password-9182",
	})
	if reset.Code != http.StatusOK {
		t.Fatalf("reset status=%d body=%s", reset.Code, reset.Body.String())
	}
	user, err := userRepo.FindBySub(context.Background(), aliceID)
	if err != nil {
		t.Fatal(err)
	}
	matched, err := hasher.Verify("fresh-password-9182", user.PasswordHash)
	if err != nil || !matched {
		t.Fatalf("new password matched=%v err=%v", matched, err)
	}

	replay := serveJSON(t, e, "/api/auth/reset-password", csrf, cookie, map[string]string{
		"token": token, "new_password": "another-password-9182",
	})
	if replay.Code != http.StatusGone {
		t.Fatalf("replay status=%d body=%s", replay.Code, replay.Body.String())
	}
	// 拒否したのだから、二度目のパスワードは設定されていない。応答だけを読む検査は、
	// 拒否を書いた後で作用を行う実装にも同じように通ってしまう。
	after, err := userRepo.FindBySub(context.Background(), aliceID)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := hasher.Verify("another-password-9182", after.PasswordHash)
	if err != nil {
		t.Fatal(err)
	}
	if replayed {
		t.Fatal("the refused replay changed the password")
	}
}

// ブラウザーとメールスキャナーが行うのはリンクの GET と HEAD である。作用を起こすのは
// POST だけなので、先読みの後も同じトークンで更新できなければならない。
//
//spec:covers EX-AUTHENTICATION-016-03: リンクを開くだけではトークンを消費しない。
func TestPasswordResetPrefetchDoesNotConsumeTheToken(t *testing.T) {
	e, userRepo, sender, hasher := newPasswordResetHandler(t)
	csrf, cookie := passwordResetCSRF(t, e)

	forgot := serveJSON(t, e, "/api/auth/forgot-password", csrf, cookie, map[string]string{
		"email": "alice@example.com",
	})
	if forgot.Code != http.StatusNoContent {
		t.Fatalf("forgot status=%d body=%s", forgot.Code, forgot.Body.String())
	}
	token := resetTokenFromEmail(t, sender.Sent[0].Text)

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		request := httptest.NewRequest(
			method, defaultRealmPath("/api/auth/reset-password")+"?token="+url.QueryEscape(token), http.NoBody,
		)
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, request)
		if response.Code == http.StatusOK {
			t.Fatalf("%s on the reset endpoint answered 200; it must not be a consuming route", method)
		}
	}

	before, err := userRepo.FindBySub(context.Background(), aliceID)
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := hasher.Verify("current-password-1", before.PasswordHash)
	if err != nil || !unchanged {
		t.Fatalf("prefetching changed the password: matched=%v err=%v", unchanged, err)
	}

	// 先読みの後でも同じトークンで更新できる。トークンが読み取りで消えていないことの証拠。
	reset := serveJSON(t, e, "/api/auth/reset-password", csrf, cookie, map[string]string{
		"token": token, "new_password": "fresh-password-9182",
	})
	if reset.Code != http.StatusOK {
		t.Fatalf("reset after prefetch status=%d body=%s", reset.Code, reset.Body.String())
	}
}

//spec:covers REQ-AUTHENTICATION-016, EX-AUTHENTICATION-016-06: 規則に反するパスワードを 422 の Problem Details と違反コードで拒否し、トークンを消費しない。
func TestPasswordResetHTTPRejectsPolicyViolationAsProblemDetails(t *testing.T) {
	e, userRepo, sender, hasher := newPasswordResetHandler(t)
	csrf, cookie := passwordResetCSRF(t, e)

	forgot := serveJSON(t, e, "/api/auth/forgot-password", csrf, cookie, map[string]string{
		"email": "alice@example.com",
	})
	if forgot.Code != http.StatusNoContent {
		t.Fatalf("forgot status=%d body=%s", forgot.Code, forgot.Body.String())
	}
	token := resetTokenFromEmail(t, sender.Sent[0].Text)

	weak := serveJSON(t, e, "/api/auth/reset-password", csrf, cookie, map[string]string{
		"token": token, "new_password": "short",
	})
	var body struct {
		Type       string   `json:"type"`
		Status     int      `json:"status"`
		Violations []string `json:"violations"`
	}
	if err := json.Unmarshal(weak.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if weak.Code != http.StatusUnprocessableEntity || weak.Header().Get("Content-Type") != "application/problem+json" ||
		body.Type != "urn:idmagic:error:password_policy" || body.Status != http.StatusUnprocessableEntity ||
		!reflect.DeepEqual(body.Violations, []string{"too_short"}) {
		t.Fatalf("status=%d content-type=%q body=%s, want 422 problem password_policy with too_short",
			weak.Code, weak.Header().Get("Content-Type"), weak.Body.String())
	}
	user, err := userRepo.FindBySub(context.Background(), aliceID)
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := hasher.Verify("current-password-1", user.PasswordHash)
	if err != nil || !unchanged {
		t.Fatalf("the refused reset changed the password: matched=%v err=%v", unchanged, err)
	}

	// 拒否はトークンを消費しないので、同じトークンで規則を満たすパスワードへ再設定できる。
	reset := serveJSON(t, e, "/api/auth/reset-password", csrf, cookie, map[string]string{
		"token": token, "new_password": "fresh-password-9182",
	})
	if reset.Code != http.StatusOK {
		t.Fatalf("reset after refusal status=%d body=%s", reset.Code, reset.Body.String())
	}
}

func TestForgotPasswordHTTPDoesNotRevealUnknownEmail(t *testing.T) {
	e, _, sender, _ := newPasswordResetHandler(t)
	csrf, cookie := passwordResetCSRF(t, e)
	response := serveJSON(t, e, "/api/auth/forgot-password", csrf, cookie, map[string]string{
		"email": "unknown@example.com",
	})
	if response.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if len(sender.Sent) != 0 {
		t.Fatalf("sent emails=%d, want 0", len(sender.Sent))
	}
}

func newPasswordResetHandler(
	t *testing.T,
) (*echo.Echo, userports.UserRepository, *email_memory.NoopEmailSender, *passwords_argon2id.Argon2idPasswordHasher) {
	t.Helper()
	db := pgstore.DB(t)
	userRepo := idmanagement.NewPostgresModule(db).UserRepo
	historyRepo := &passwordpg.PasswordHistoryRepository{Pool: db}
	tokenStore := passwordpg.NewPasswordResetTokenStore(db, idmanagement.UserWriterInTx)
	sender := &email_memory.NoopEmailSender{}
	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash("current-password-1")
	if err != nil {
		t.Fatal(err)
	}
	email := "alice@example.com"
	now := pgtest.Now()
	if err := testing_put.User(context.Background(), userRepo, &userdomain.User{
		ID: aliceID, TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: hash,
		Email: &email, EmailVerified: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := historyRepo.Add(context.Background(), aliceID, hash, now); err != nil {
		t.Fatal(err)
	}
	e := newModuleServer(&testing_server.Server{
		Module: authentication.Module{
			PasswordHasher: hasher, PasswordHistoryRepo: historyRepo,
			PasswordResetTokenStore: tokenStore, TrustedDeviceRepo: pgstore.NewTrustedDeviceRepository(t),
			BreachedPasswordChecker: breaches_noop.NoopBreachedPasswordChecker{},
		},
		Routes: authentication.RouteDeps{UserRepo: userRepo, EmailSender: sender},
	})
	return e, userRepo, sender, hasher
}

func passwordResetCSRF(t *testing.T, e *echo.Echo) (string, *http.Cookie) {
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

func serveJSON(
	t *testing.T,
	e *echo.Echo,
	path, csrf string,
	cookie *http.Cookie,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, defaultRealmPath(path), bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	return response
}

func resetTokenFromEmail(t *testing.T, message string) string {
	t.Helper()
	start := strings.Index(message, "http://")
	if start < 0 {
		t.Fatalf("reset URL missing from email: %q", message)
	}
	end := strings.IndexByte(message[start:], '\n')
	rawURL := message[start:]
	if end >= 0 {
		rawURL = message[start : start+end]
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	token := parsed.Query().Get("token")
	if token == "" {
		t.Fatal("reset token missing")
	}
	return token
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
