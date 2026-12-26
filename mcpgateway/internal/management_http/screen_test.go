package management_http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var built = fstest.MapFS{
	"dist/index.html":        {Data: []byte(`<div data-base="{{base}}"></div><script src="{{base}}/assets/index-1.js"></script>`)},
	"dist/assets/index-1.js": {Data: []byte("export {}")},
	"dist/assets/map.json":   {Data: []byte("{}")},
}

func TestPagePointsAtTheAssetsOfTheTenant(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	servePage(w, built, "/t/corp/admin")
	const want = `<div data-base="/t/corp/admin"></div><script src="/t/corp/admin/assets/index-1.js"></script>`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("page = %d %s", w.Code, w.Body.String())
	}
}

func TestPageExplainsAMissingBuild(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	servePage(w, fstest.MapFS{"dist/.gitkeep": {}}, "/t/corp/admin")
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "mise run build-mcp-gateway") {
		t.Fatalf("page = %d %s", w.Code, w.Body.String())
	}
}

func TestAssetsServeOnlyScriptsAndStyles(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /assets/{name}", assets(built))
	for name, status := range map[string]int{
		"index-1.js":      http.StatusOK,
		"index-2.js":      http.StatusNotFound,
		"map.json":        http.StatusNotFound,
		"..%2Findex.html": http.StatusNotFound,
		"..%2F..%2Fa.js":  http.StatusNotFound,
		"index.html":      http.StatusNotFound,
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/"+name, http.NoBody))
		if w.Code != status {
			t.Errorf("%s = %d, want %d", name, w.Code, status)
		}
	}
}
