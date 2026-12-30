package handlers_http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"

	"github.com/labstack/echo/v5"
)

// rootTestCSRF は /api/auth/password-reset-context (CSRF cookie 発行専用の GET) を叩いて
// CSRF token/cookie を得る。password feature の password_reset_handler_test.go の
// passwordResetCSRF と同じ実装だが、_test.go はパッケージを跨げないため複製する
// (Phase 2 と同方針)。
func rootTestCSRF(t *testing.T, e *echo.Echo) (string, *http.Cookie) {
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

// recordingAuthorization は、どの要求にも同じ認可要求を返し、ログインがそれを続けた回数を記録する。
// 条件はテナントのデフォルトのポリシーに委ねる。認可要求の検証と応答の規則は OAuth2 のテストが、
// ログインと結線した振る舞いは組み立て地点のテストが確かめる。
type recordingAuthorization struct {
	continued atomic.Int32
}

func (a *recordingAuthorization) Find(*echo.Context) (signinports.Authorization, error) {
	return a, nil
}

func (*recordingAuthorization) ClientID() string { return "client" }

func (*recordingAuthorization) Requirement(*echo.Context, *authdomain.AuthenticationContext) (signinports.SignInRequirement, error) {
	return signinports.SignInRequirement{TenantDefault: true}, nil
}

func (*recordingAuthorization) EnrollmentPolicy(*echo.Context, string) (*policydomain.MfaEnrollmentPolicy, error) {
	return nil, nil //nolint:nilnil // 登録の方針を持たないことを nil で表す。
}

func (*recordingAuthorization) DeniedRedirect(*echo.Context, string, string) (string, error) {
	return "/denied", nil
}

func (a *recordingAuthorization) ContinueAfterPassword(c *echo.Context, _ *authdomain.AuthenticationContext) error {
	a.continued.Add(1)
	return c.NoContent(http.StatusNoContent)
}

func (a *recordingAuthorization) ContinueAfterSecondFactor(c *echo.Context, _ *authdomain.AuthenticationContext) error {
	a.continued.Add(1)
	return c.NoContent(http.StatusNoContent)
}

func TestDisabledUserCannotLogIn(t *testing.T) {
	repo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash("current-password-1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := repo.Create(t.Context(), &userdomain.User{
		ID: pgstore.ID("disabled"), TenantID: pgstore.DefaultTenant, PreferredUsername: "disabled", PasswordHash: hash,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusDisabled, StatusChangedAt: &now},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	authorization := &recordingAuthorization{}
	e := newModuleServer(&testing_server.Server{
		Module:         authentication.Module{PasswordHasher: hasher},
		Routes:         authentication.RouteDeps{UserRepo: repo},
		Authorizations: authorization,
	})
	csrf, csrfCookie := rootTestCSRF(t, e)
	requestBody, err := json.Marshal(map[string]string{
		"username": "disabled", "password": "current-password-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/login", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.AddCookie(csrfCookie)
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"urn:idmagic:error:invalid_credentials"`) {
		t.Fatalf("unexpected body=%s", response.Body.String())
	}
	if got := authorization.continued.Load(); got != 0 {
		t.Fatalf("disabled login continued the authorization %d times", got)
	}
}
