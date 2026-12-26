package support_http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestBuildPageLinksReturnsEmptyWithoutCursor(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/v1/users?limit=50", http.NoBody)
	c := e.NewContext(req, httptest.NewRecorder())
	if got := BuildPageLinks(c, "https://example.com", "", ""); got != "" {
		t.Fatalf("expected empty Link value when there is no next cursor, got %q", got)
	}
}

func TestBuildPageLinksIncludesAbsoluteURLAndRelNext(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/v1/users?limit=50", http.NoBody)
	c := e.NewContext(req, httptest.NewRecorder())
	got := BuildPageLinks(c, "https://example.com", "", "opaque-cursor-value")
	want := `<https://example.com/api/admin/v1/users?cursor=opaque-cursor-value&limit=50>; rel="next"`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildPageLinksOverridesExistingCursorParam(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/v1/users?cursor=stale&limit=50", http.NoBody)
	c := e.NewContext(req, httptest.NewRecorder())
	got := BuildPageLinks(c, "https://example.com", "", "fresh-cursor")
	want := `<https://example.com/api/admin/v1/users?cursor=fresh-cursor&limit=50>; rel="next"`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

//spec:covers REQ-SYSTEM-026: prev と next の URL が要求のクエリパラメーターを保ち、cursor だけを置き換える。
func TestBuildPageLinksIncludesPreviousAndNext(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/v1/users?cursor=current&limit=50&status=active", http.NoBody)
	c := e.NewContext(req, httptest.NewRecorder())
	got := BuildPageLinks(c, "https://example.com", "previous-cursor", "next-cursor")
	want := `<https://example.com/api/admin/v1/users?cursor=previous-cursor&limit=50&status=active>; rel="prev", ` +
		`<https://example.com/api/admin/v1/users?cursor=next-cursor&limit=50&status=active>; rel="next"`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
