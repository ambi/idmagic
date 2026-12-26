package selfhost

import (
	"net/http/httptest"
	"strings"
	"testing"
)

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
