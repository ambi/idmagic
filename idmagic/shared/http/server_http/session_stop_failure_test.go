package server_http_test

// セッションを終える操作が途中で失敗しても、失効したセッションのリフレッシュトークンが使える状態を
// 残さないことを、製品と同じ組み立てで確かめる。セッションとトークンの保存先は別のモジュールが持つので、
// 二つを一緒に確定する配線は、下位の境界では観測できない。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	"github.com/ambi/idmagic/idmagic/authentication"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// refuseWrites は、table への operation を DB の側で失敗させ、元に戻す関数を返す。
func refuseWrites(t *testing.T, s *stack.Stack, operation, table string) (restore func()) {
	t.Helper()
	exec := func(statement string) {
		t.Helper()
		if _, err := s.DB.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	name := "refuse_" + table
	drop := "DROP TRIGGER IF EXISTS " + name + " ON " + table
	exec("CREATE OR REPLACE FUNCTION " + name + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$")
	exec("CREATE TRIGGER " + name + " BEFORE " + operation + " ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + name + "()")
	t.Cleanup(func() { exec(drop) })
	return func() { exec(drop) }
}

type sessionStop struct {
	name string
	// logout は、終える本人のブラウザーの Cookie を扱う操作である。
	logout bool
	// stop は target のセッションを終える要求を送る。current は同じ User の別のブラウザーである。
	stop func(t *testing.T, s *stack.Stack, current, target *stack.Browser) *http.Response
}

func sessionStops(t *testing.T) []sessionStop {
	t.Helper()
	get := func(path string) func(*testing.T, *stack.Stack, *stack.Browser, *stack.Browser) *http.Response {
		return func(t *testing.T, s *stack.Stack, _, target *stack.Browser) *http.Response {
			t.Helper()
			request := httptest.NewRequest(http.MethodGet, stack.Issuer+"/realms/default"+path, http.NoBody)
			request.Header.Set("Cookie", "__Secure-"+authentication.SessionCookie+"="+target.SessionCookie(t))
			recorder := httptest.NewRecorder()
			s.Echo.ServeHTTP(recorder, request)
			return recorder.Result()
		}
	}
	self := func(path func(target string) string) func(*testing.T, *stack.Stack, *stack.Browser, *stack.Browser) *http.Response {
		return func(t *testing.T, _ *stack.Stack, current, target *stack.Browser) *http.Response {
			t.Helper()
			_, account := current.Get(t, "/api/auth/account")
			status, _ := current.PostRawJSON(t, path(target.SessionCookie(t)), account["csrf_token"].(string), "{}")
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: http.NoBody}
		}
	}
	admin := func(path func(target string) string) func(*testing.T, *stack.Stack, *stack.Browser, *stack.Browser) *http.Response {
		return func(t *testing.T, s *stack.Stack, _, target *stack.Browser) *http.Response {
			t.Helper()
			token, _ := s.IssueApiToken(t, "default", apitokendomain.ScopeSessionsWrite)
			return adminUserRequest(t, s, token, http.MethodPost, "/api/admin/v1/users/"+stack.UserID+"/sessions/"+path(target.SessionCookie(t))).Result()
		}
	}
	return []sessionStop{
		{"RP-Initiated Logout", true, get("/end_session")},
		{"SAML シングルログアウト", true, get("/saml/slo?SAMLRequest=" + url.QueryEscape(samlLogoutRequest(t)))},
		{"SAML の簡易なログアウト", true, get("/saml/slo")},
		{"WS-Federation のサインアウト", true, get("/wsfed?wa=wsignout1.0&wtrealm=" + url.QueryEscape(stack.WsFedRealm))},
		{"本人の個別の失効", false, self(func(target string) string { return "/api/account/v1/sessions/" + target + "/revoke" })},
		{"本人のほかのセッションの一括失効", false, self(func(string) string { return "/api/account/v1/sessions/revoke-others" })},
		{"管理者の個別の失効", false, admin(func(target string) string { return target + "/revoke" })},
		{"管理者の全セッションの失効", false, admin(func(string) string { return "revoke-all" })},
	}
}

// seedSessionRefreshToken は、sid のセッションで発行したリフレッシュトークンを置く。
func seedSessionRefreshToken(t *testing.T, s *stack.Stack, sid string) {
	t.Helper()
	now := time.Now().UTC().Add(-time.Minute)
	if err := s.Refresh.Create(s.RealmContext(t, "default"), &oauthdomain.RefreshTokenRecord{
		ID: sid, TenantID: tenancydomain.DefaultTenantID, Hash: oauthdomain.HashRefreshToken(sid), FamilyID: sid,
		ClientID: stack.BrowserClientID, UserID: stack.UserID, Scopes: []string{"openid"},
		IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(time.Hour), Sid: &sid,
	}); err != nil {
		t.Fatal(err)
	}
}

func sessionAndTokenState(t *testing.T, s *stack.Stack, sid string) (sessionActive, tokenUsable bool) {
	t.Helper()
	ctx := s.RealmContext(t, "default")
	session, err := s.SessionStore.Find(ctx, sid, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	record, err := s.Refresh.FindByHash(ctx, oauthdomain.HashRefreshToken(sid))
	if err != nil || record == nil {
		t.Fatalf("refresh token of %s: %+v, %v", sid, record, err)
	}
	return session != nil, !record.Revoked
}

func clearsSessionCookie(response *http.Response) bool {
	for _, cookie := range response.Cookies() {
		if strings.HasSuffix(cookie.Name, authentication.SessionCookie) && cookie.MaxAge < 0 {
			return true
		}
	}
	return false
}

//spec:covers REQ-OAUTH2-024: ログアウトはセッションと同じ sid のリフレッシュトークンを一緒に失効させ、失敗すれば 5xx を返して Cookie を残し、やり直しで終わること。
//spec:covers REQ-AUTHENTICATION-035: SAML と WS-Federation のサインアウトでも、同じ sid のリフレッシュトークンを失効させること。
//spec:covers REQ-AUTHENTICATION-013, REQ-AUTHENTICATION-021: 本人と管理者の失効も、途中で失敗するとどちらも変えず、やり直しで両方を失効させること。
func TestEndingASessionNeverLeavesItsRefreshTokensUsable(t *testing.T) {
	t.Parallel()
	for _, stop := range sessionStops(t) {
		t.Run(stop.name, func(t *testing.T) {
			s := stack.New(t, stack.WithBrowserFlow(), stack.WithApiTokens(), stack.WithAgentRevocation(), stack.WithSaml(), stack.WithWsFederation())
			seedSamlLogoutServiceProvider(t, s)
			current, target := signedInBrowser(t, s), signedInBrowser(t, s)
			sid := target.SessionCookie(t)
			seedSessionRefreshToken(t, s, sid)

			restore := refuseWrites(t, s, "UPDATE", "refresh_tokens")
			failed := stop.stop(t, s, current, target)
			if failed.StatusCode < http.StatusInternalServerError {
				t.Errorf("途中で失敗した応答 = %d, want 5xx", failed.StatusCode)
			}
			if stop.logout && clearsSessionCookie(failed) {
				t.Error("失敗したログアウトがセッションの Cookie を消した")
			}
			if active, usable := sessionAndTokenState(t, s, sid); active != usable {
				t.Errorf("途中の失敗の後 session=%v token=%v, want 同じ", active, usable)
			}

			restore()
			done := stop.stop(t, s, current, target)
			if done.StatusCode >= http.StatusBadRequest {
				t.Fatalf("やり直しの応答 = %d", done.StatusCode)
			}
			if stop.logout && !clearsSessionCookie(done) {
				t.Error("ログアウトがセッションの Cookie を残した")
			}
			if active, usable := sessionAndTokenState(t, s, sid); active || usable {
				t.Fatalf("やり直しの後 session=%v token=%v, want どちらも失効", active, usable)
			}
		})
	}
}
