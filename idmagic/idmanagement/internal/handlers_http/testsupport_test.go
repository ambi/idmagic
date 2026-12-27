package handlers_http_test

// mockEmailSender/adminCSRF/adminJSONRequest are small HTTP test helpers with
// no feature-specific logic. Go test files cannot be imported across
// packages, so this file duplicates them from
// user/handlers_http/admin_user_handler_test.go for this package's own
// integration tests.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_server"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"

	"github.com/labstack/echo/v5"
)

type mockEmailSender struct{}

func (m mockEmailSender) SendEmail(ctx context.Context, message notificationports.EmailMessage) bool {
	return true
}

func adminCSRF(*testing.T, *echo.Echo) (string, *http.Cookie) {
	return testing_server.CSRF()
}

func adminJSONRequest(
	t *testing.T,
	e *echo.Echo,
	method, path, csrf string,
	cookie *http.Cookie,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, defaultRealmPath(path), bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	return response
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
