package support_http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func TestPathParamDecodesOnce(t *testing.T) {
	for path, want := range map[string]string{
		"/clients/client-1":                               "client-1",
		"/clients/https%3A%2F%2Fclient.example%2Fmeta":    "https://client.example/meta",
		"/clients/https%3A%2F%2Fclient.example%2Fa%2520b": "https://client.example/a%20b",
		"/clients/percent%2525":                           "percent%25",
	} {
		e := echo.New()
		var got string
		e.GET("/clients/:client_id", func(c *echo.Context) error {
			got = support.PathParam(c, "client_id")
			return c.NoContent(http.StatusNoContent)
		})
		e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, http.NoBody))
		if got != want {
			t.Errorf("%s: client_id=%q, want %q", path, got, want)
		}
	}
}
