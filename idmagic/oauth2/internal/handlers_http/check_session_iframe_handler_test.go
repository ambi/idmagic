package handlers_http_test

// SCL interface CheckSessionIframe (OIDC Session Management 1.0, adoption: optional,
// 決定8)。session_state の salted hash 相関は実装せず、現在の browser cookie が
// 有効な LoginSession に解決できるかどうかだけを静的ページに埋め込んで返す。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

func newCheckSessionIframeServer(t *testing.T) (*echo.Echo, sessionports.SessionStore) {
	t.Helper()
	store := newSessionStore(t)
	sm := authentication.Module{SessionStore: store}.NewSessionManager()
	e := echo.New()
	registerOAuth2Server(e, serverDeps{
		Issuer:        "http://idp.test",
		AuthnResolver: sm,
	})
	return e, store
}

// OP セッションを解決できない状態を changed として送信元 origin へ返すことを固定する。
//
//spec:covers OIDC-SESSION-MGMT-CHECK-IFRAME: RP の postMessage を受ける iframe が、
func TestCheckSessionIframe_noSession_respondsChanged(t *testing.T) {
	e, _ := newCheckSessionIframeServer(t)
	req := httptest.NewRequest(http.MethodGet, "/realms/default/session/check", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct == "" || ct[:9] != "text/html" {
		t.Fatalf("expected text/html content-type, got %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"changed"`) {
		t.Fatalf("expected embedded status changed, got body=%s", body)
	}
	if strings.Contains(body, `"unchanged"`) {
		t.Fatalf("did not expect unchanged status without a session, got body=%s", body)
	}
	if !strings.Contains(body, `window.addEventListener("message"`) {
		t.Fatalf("message listener is missing: body=%s", body)
	}
	if !strings.Contains(body, `e.source.postMessage(STATUS, e.origin)`) {
		t.Fatalf("postMessage response to the sender origin is missing: body=%s", body)
	}
}

//spec:covers OIDC-SESSION-MGMT-CHECK-IFRAME: 有効な OP セッションを unchanged として返すことを固定する。
func TestCheckSessionIframe_validSession_respondsUnchanged(t *testing.T) {
	e, store := newCheckSessionIframeServer(t)
	sess := &sessiondomain.LoginSession{
		ID: pgstore.ID("sess-1"), TenantID: tenancydomain.DefaultTenantID, UserID: pgstore.ID("user-1"),
		AuthTime: clock.Now().Unix(), AMR: []string{"pwd"},
		ACR:       authdomain.DeriveACR([]string{"pwd"}),
		ExpiresAt: clock.Now().Add(time.Hour),
	}
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, sess.UserID)
	if err := store.Create(testing_tenant.Default(context.Background()), sess); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/session/check", http.NoBody)
	req.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: sess.ID})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"unchanged"`) {
		t.Fatalf("expected embedded status unchanged for a valid session, got body=%s", body)
	}
}
