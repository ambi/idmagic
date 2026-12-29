package handlers_http_test

// SCL シナリオ "有効なトークンの introspection は active=true を返す" / "失効済みトークンは active=false のみ"
// を /introspect 経由で検証する。confidential client の認証が前提。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

const (
	introClientID = "rs-client"
	introSecret   = "rs-client-secret"
)

func newIntrospectServer(t *testing.T, intro *fakeIntrospector, denylist *fakeDenylist) *echo.Echo {
	t.Helper()
	deps := newServerDeps(t, "http://test")
	seedClients(t, deps.OAuth2.ClientRepo, testing_client.Confidential(introClientID, introSecret, testing_client.Grants(spec.GrantClientCredentials)))
	// 内省は利用者の状態も確かめる。active=false の理由が、トークンの側だけにあるようにする。
	seedUsers(t, deps.UserRepo, activeUser(pgstore.ID("user_alice"), "alice"))
	deps.TokenIntrospector = intro
	if denylist != nil {
		deps.OAuth2.AccessTokenDenylist = denylist
	}
	return newOAuth2Echo(deps)
}

func postIntrospect(t *testing.T, e *echo.Echo, token string) (int, map[string]any) {
	t.Helper()
	form := url.Values{"token": {token}}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/introspect", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(introClientID, introSecret)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
	}
	return rec.Code, body
}

func TestIntrospectReturnsActiveTrueWithClaims(t *testing.T) {
	intro := &fakeIntrospector{result: &oauthports.IntrospectionResult{
		Active: true, JTI: "jti-active", ClientID: "demo-client", Sub: pgstore.ID("user_alice"),
		Scope: "openid profile",
		Exp:   clock.Now().Add(time.Hour).Unix(), Iat: clock.Now().Unix(),
	}}
	e := newIntrospectServer(t, intro, nil)
	status, body := postIntrospect(t, e, "atoken")
	if status != http.StatusOK {
		t.Fatalf("status=%d body=%v", status, body)
	}
	if body["active"] != true {
		t.Fatalf("active=%v, want true (body=%v)", body["active"], body)
	}
	for _, field := range []string{"sub", "scope", "client_id", "exp", "iat"} {
		if _, ok := body[field]; !ok {
			t.Fatalf("missing required claim %q in active=true response: %v", field, body)
		}
	}
}

func TestIntrospectReturnsActiveFalseAloneForRevokedToken(t *testing.T) {
	intro := &fakeIntrospector{result: &oauthports.IntrospectionResult{
		Active: true, JTI: "jti-revoked", ClientID: "demo-client", Sub: pgstore.ID("user_alice"),
		Scope: "openid",
	}}
	denylist := &fakeDenylist{revoked: map[string]bool{"jti-revoked": true}}
	e := newIntrospectServer(t, intro, denylist)
	status, body := postIntrospect(t, e, "atoken")
	if status != http.StatusOK {
		t.Fatalf("status=%d body=%v", status, body)
	}
	if body["active"] != false {
		t.Fatalf("active=%v, want false (body=%v)", body["active"], body)
	}
	// RFC 7662 §2.2: failed introspection は active のみを返す。
	for _, field := range []string{"sub", "scope", "client_id", "exp", "iat", "jti"} {
		if v, ok := body[field]; ok {
			t.Fatalf("active=false response must not include %q (got %v)", field, v)
		}
	}
}

func TestIntrospectInactiveTokenReturnsActiveFalseAlone(t *testing.T) {
	intro := &fakeIntrospector{result: &oauthports.IntrospectionResult{Active: false}}
	e := newIntrospectServer(t, intro, nil)
	status, body := postIntrospect(t, e, "expired-token")
	if status != http.StatusOK {
		t.Fatalf("status=%d body=%v", status, body)
	}
	if body["active"] != false || len(body) != 1 {
		t.Fatalf("expected active=false alone, got %v", body)
	}
}
