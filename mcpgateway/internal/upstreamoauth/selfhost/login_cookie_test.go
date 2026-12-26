package selfhost

import (
	"net/http/httptest"
	"strings"
	"testing"
)

//spec:covers REQ-MCPGATEWAY-028: ログインの後に開く経路は、同じ画面の下だけを受け付け、別のオリジンと別のテナントの経路は最初の画面にする
func TestLoginReturnsOnlyBelowItsScreen(t *testing.T) {
	t.Parallel()
	login := &Login{BasePath: "/t/acme/admin"}
	for target, want := range map[string]string{
		"/t/acme/admin/upstreams/docs/edit": "/t/acme/admin/upstreams/docs/edit",
		"":                                  "/t/acme/admin",
		"/t/acme/administrator":             "/t/acme/admin",
		"/t/beta/admin/upstreams":           "/t/acme/admin",
		"/t/acme/admin/../../beta/admin":    "/t/acme/admin",
		"/t/acme/admin/..%2f..%2fbeta":      "/t/acme/admin",
		"https://evil.example/":             "/t/acme/admin",
		"//evil.example/t/acme/admin/":      "/t/acme/admin",
		`/t/acme/admin/\evil.example`:       "/t/acme/admin",
	} {
		if got := login.returnTo(target); got != want {
			t.Errorf("%q: %q, want %q", target, got, want)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-027: ゲートウェイの画面の cookie は、HTTPS では __Host- と Secure を持ち、ループバックの HTTP の公開のオリジンだけで両方を外す
func TestLoginCookieFollowsPublicScheme(t *testing.T) {
	t.Parallel()
	for public, secure := range map[string]bool{"https://gateway.example": true, "http://localhost:8090": false} {
		recorder := httptest.NewRecorder()
		login := &Login{PublicURL: public, SessionCookie: "__Host-gateway-admin-acme"}
		login.End(recorder)
		cookies := recorder.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Secure != secure || strings.HasPrefix(cookies[0].Name, "__Host-") != secure || !cookies[0].HttpOnly {
			t.Errorf("%s: cookies = %+v", public, cookies)
		}
	}
}
