package handlers_http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/authentication/internal/testing_server"
	"github.com/ambi/idmagic/backend/idmanagement"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/shared/security/testing_passwords"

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

func TestDisabledUserCannotLogIn(t *testing.T) {
	repo := idmanagement.NewMemoryModule().UserRepo
	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash("current-password-1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_ = repo.Save(context.Background(), &userdomain.User{
		ID: "disabled", PreferredUsername: "disabled", PasswordHash: hash,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusDisabled, StatusChangedAt: &now},
		CreatedAt: now, UpdatedAt: now,
	})
	authorization := &testing_server.PendingAuthorization{Client: "client"}
	e := testing_server.New(&testing_server.Server{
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
	if got := authorization.Continued(); got != 0 {
		t.Fatalf("disabled login continued the authorization %d times", got)
	}
}
