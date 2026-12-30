package handlers_http_test

// SCL シナリオ "RP-Initiated Logout はid_token_hintからsessionとclientを解決する" を
// /end_session 経由で検証する。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	cryptoadapter "github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

const hintClientID = "hint-web-app"

type hintTestServer struct {
	e            *echo.Echo
	signer       *oauth2.JWTSigner
	keyStore     signingkeys.KeyStore
	sessionStore sessionports.SessionStore
	refreshStore oauthports.RefreshTokenStore
}

func newHintTestServer(t *testing.T) hintTestServer {
	t.Helper()
	deps := newServerDeps(t, "http://test"+defaultRealmBase)
	deps.Issuer = "http://test"
	seedClients(t, deps.OAuth2.ClientRepo, testing_client.Public(hintClientID, testing_client.Scope("openid")))
	sessionStore := newSessionStore(t)
	deps.LoginSessions = authentication.Module{SessionManager: authentication.Module{SessionStore: sessionStore}.NewSessionManager()}.LogoutSessions(nil)
	return hintTestServer{
		e: newOAuth2Echo(deps), signer: deps.signer(t), keyStore: deps.KeyStore,
		sessionStore: sessionStore, refreshStore: deps.OAuth2.RefreshStore,
	}
}

func (s hintTestServer) seedSession(t *testing.T, sid string) {
	t.Helper()
	now := clock.Now()
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("alice"))
	if err := s.sessionStore.Create(testing_tenant.Default(context.Background()), &sessiondomain.LoginSession{
		ID: sid, TenantID: tenancydomain.DefaultTenantID, UserID: pgstore.ID("alice"), AuthTime: now.Unix(),
		AMR: []string{"pwd"}, ACR: "urn:mace:incommon:iap:silver", ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
}

// seedRefreshToken は sid を共有するリフレッシュトークンを 1 本置く。
// 主体はこのファイルの唯一のユーザー "alice" に固定する。
func (s hintTestServer) seedRefreshToken(t *testing.T, clientID, sid string) {
	t.Helper()
	rec := &oauthdomain.RefreshTokenRecord{
		TenantID: tenancydomain.DefaultTenantID, ID: pgstore.ID(clientID + "-rt"), Hash: "hash-" + clientID, FamilyID: pgstore.ID(clientID + "-fam"),
		ClientID: clientID, UserID: pgstore.ID("alice"), Scopes: []string{"openid", "offline_access"},
		IssuedAt: clock.Now(), ExpiresAt: clock.Now().Add(time.Hour), AbsoluteExpiresAt: clock.Now().Add(24 * time.Hour),
		Sid: &sid,
	}
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, clientID)
	if err := s.refreshStore.Create(testing_tenant.Default(context.Background()), rec); err != nil {
		t.Fatal(err)
	}
}

func (s hintTestServer) signIDTokenHint(t *testing.T, clientID, sub, sid string) string {
	t.Helper()
	token, err := s.signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: clientID}, User: &userdomain.User{ID: sub},
		Scopes: []string{"openid"}, Sid: sid,
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// signExpiredIDTokenHint は、正規に発行した ID Token の iat と exp だけを過去へ動かし、
// 同じ署名鍵で署名し直す。iss、aud、sub、sid は変えないので、拒否されたなら理由は exp に
// 限られる。
func (s hintTestServer) signExpiredIDTokenHint(t *testing.T, clientID, sub, sid string) string {
	t.Helper()
	valid := s.signIDTokenHint(t, clientID, sub, sid)
	parts := strings.Split(valid, ".")
	if len(parts) != 3 {
		t.Fatalf("ID Token の形式が JWT ではない: %q", valid)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	expired := clock.Now().Add(-2 * time.Hour).Unix()
	claims["iat"] = expired
	claims["exp"] = expired + 60
	key, err := s.keyStore.GetActiveKey(testing_tenant.Default(context.Background()), clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	token, err := cryptoadapter.SignPS256(key.PrivateKey, key.Kid, nil, claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

//spec:covers EX-OAUTH2-024-01: id_token_hint の sid が示す LoginSession が失効し、同じ sid を持つ全クライアントの RefreshTokenRecord が Revoked へ遷移する。
func TestEndSessionWithValidIDTokenHintRevokesSessionAndAllClientTokens(t *testing.T) {
	s := newHintTestServer(t)
	sid := pgstore.ID("session-hint-1")
	s.seedSession(t, sid)
	s.seedRefreshToken(t, hintClientID, sid)
	s.seedRefreshToken(t, "other-app", sid)
	hint := s.signIDTokenHint(t, hintClientID, pgstore.ID("alice"), sid)

	q := url.Values{"id_token_hint": {hint}}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/end_session?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	if sess, _ := s.sessionStore.Find(testing_tenant.Default(context.Background()), sid, clock.Now()); sess != nil {
		t.Fatal("LoginSession was not revoked")
	}
	rec1, _ := s.refreshStore.FindByHash(testing_tenant.Default(context.Background()), "hash-"+hintClientID)
	if rec1 == nil || !rec1.Revoked {
		t.Fatal("hint client's refresh token was not revoked")
	}
	rec2, _ := s.refreshStore.FindByHash(testing_tenant.Default(context.Background()), "hash-other-app")
	if rec2 == nil || !rec2.Revoked {
		t.Fatal("other client's refresh token sharing the sid was not revoked")
	}
}

// assertSessionAndTokensSurvived は、拒否されたログアウト要求がセッションも
// リフレッシュトークンも失効させていないことを確かめる。
//
// /end_session は拒否の応答とセッション失効を別の分岐で書くため、応答だけを読む
// テストは「拒否を返し、そのうえでログアウトも実行する」実装を通してしまう。
func assertSessionAndTokensSurvived(t *testing.T, s hintTestServer, sid string) {
	t.Helper()
	if session, _ := s.sessionStore.Find(testing_tenant.Default(context.Background()), sid, clock.Now()); session == nil {
		t.Fatal("拒否されたヒントでセッションが失効した")
	}
	record, _ := s.refreshStore.FindByHash(testing_tenant.Default(context.Background()), "hash-"+hintClientID)
	if record == nil || record.Revoked {
		t.Fatalf("拒否されたヒントでリフレッシュトークンが失効した: %#v", record)
	}
}

// 対象のセッションもそのリフレッシュトークンも生き残る。
//
// ログインセッションの照合を通って 400 の invalid_request で拒否され、セッションもリフレッシュトークンも残る。
//
//spec:covers EX-OAUTH2-024-06: sid が示す LoginSession の主体と sub が違う id_token_hint は、組み立てた
func TestEndSessionRejectsIDTokenHintForAnotherSubject(t *testing.T) {
	s := newHintTestServer(t)
	sid := pgstore.ID("session-hint-other-subject")
	s.seedSession(t, sid)
	s.seedRefreshToken(t, hintClientID, sid)
	hint := s.signIDTokenHint(t, hintClientID, pgstore.ID("mallory"), sid)

	q := url.Values{"client_id": {hintClientID}, "id_token_hint": {hint}}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/end_session?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
		t.Fatalf("status=%d body=%s, want 400 invalid_request", rec.Code, rec.Body.String())
	}
	assertSessionAndTokensSurvived(t, s, sid)
}

//spec:covers EX-OAUTH2-024-02: aud が client_id と一致しない id_token_hint は拒否され、
//spec:covers OIDC-LOGOUT-ID-TOKEN-HINT: client_id パラメーターと矛盾するヒントを拒否することを固定する。
func TestEndSessionRejectsIDTokenHintAudienceMismatch(t *testing.T) {
	s := newHintTestServer(t)
	sid := pgstore.ID("session-hint-2")
	s.seedSession(t, sid)
	s.seedRefreshToken(t, hintClientID, sid)
	hint := s.signIDTokenHint(t, hintClientID, pgstore.ID("alice"), sid)

	q := url.Values{"client_id": {"other-app"}, "id_token_hint": {hint}}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/end_session?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code == http.StatusSeeOther || rec.Code == http.StatusFound {
		t.Fatalf("expected rejection, got status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertSessionAndTokensSurvived(t, s, sid)
}

// 対象のセッションもそのリフレッシュトークンも生き残る。
//
//spec:covers EX-OAUTH2-024-03: IdMagic の署名鍵で検証できない id_token_hint は拒否され、
func TestEndSessionRejectsIDTokenHintFromOtherIssuer(t *testing.T) {
	s := newHintTestServer(t)
	sid := pgstore.ID("session-hint-3")
	s.seedSession(t, sid)
	s.seedRefreshToken(t, hintClientID, sid)

	otherKS, err := testing_keys.NewDefaultTenantKeyStore(t, rows.DB(t))
	if err != nil {
		t.Fatal(err)
	}
	otherSigner := oauth2.NewJWTSigner("http://not-this-idp", otherKS)
	forged, err := otherSigner.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: hintClientID}, User: &userdomain.User{ID: pgstore.ID("alice")},
		Scopes: []string{"openid"}, Sid: sid,
	})
	if err != nil {
		t.Fatal(err)
	}

	q := url.Values{"id_token_hint": {forged}}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/end_session?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code == http.StatusSeeOther || rec.Code == http.StatusFound {
		t.Fatalf("expected rejection, got status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertSessionAndTokensSurvived(t, s, sid)
}

// exp を過ぎたヒントを実際に署名して提示する。未来の exp を持つトークンで代用すると、
// exp を検証する実装を入れても通ってしまい、この具体例の要点を確かめられない。
//
//spec:covers EX-OAUTH2-024-04: exp を過ぎた id_token_hint は、exp 切れだけを理由に拒否されず、sid による LoginSession の解決と失効が成立する。
func TestEndSessionAcceptsExpiredIDTokenHint(t *testing.T) {
	s := newHintTestServer(t)
	sid := pgstore.ID("session-hint-4")
	s.seedSession(t, sid)
	hint := s.signExpiredIDTokenHint(t, hintClientID, pgstore.ID("alice"), sid)

	q := url.Values{"id_token_hint": {hint}}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/end_session?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if sess, _ := s.sessionStore.Find(testing_tenant.Default(context.Background()), sid, clock.Now()); sess != nil {
		t.Fatal("session should be resolved and revoked via sid despite hint being old")
	}
}
