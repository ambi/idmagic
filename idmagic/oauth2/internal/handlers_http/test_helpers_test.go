package handlers_http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/labstack/echo/v5"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
)

type testingT interface {
	Helper()
	Fatal(args ...any)
	Fatalf(format string, args ...any)
}

// adminCSRF は、ブラウザーの要求が提示する double-submit の CSRF トークンと Cookie の組を返す。
// トークンを発行する入口は Authentication が持つので、OAuth2 の経路だけを組み立てたサーバーでは、
// 検査が照合する同じ値の組をここで作る。
func adminCSRF(t testingT, _ *echo.Echo) (string, *http.Cookie) {
	t.Helper()
	const token = "admin-csrf-token"
	return token, &http.Cookie{Name: support.CSRFCookie, Value: token, Path: "/realms/default"}
}

func adminJSONRequest(
	t testingT,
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
