package server_http_test

//spec:covers REQ-OAUTH2-024: のうち、`id_token_hint` が不完全なとき、あるいは `sid` が示す
// LoginSession の主体と食い違うときの拒否を、本番と同じ配線の HTTP サーバー越しに
// 確かめる (EX-OAUTH2-024-05、EX-OAUTH2-024-06)。
//
// 拒否の応答だけを読むテストは「拒否を返し、そのうえでログアウトも実行する」実装を
// 通してしまうため、応答と一緒に LoginSession と RefreshTokenRecord が残っていることも読む。

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	sessionports "github.com/ambi/idmagic/backend/authentication/session/ports"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"

	"github.com/ambi/idmagic/backend/authentication"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"

	"github.com/ambi/idmagic/backend/shared/spec"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"
	"github.com/labstack/echo/v5"
)

const (
	hintE2EIssuer   = "https://idp.example"
	hintE2EClientID = "00000000-0000-4000-8000-0000000000e5"
	hintE2ERefresh  = "hash-hint-e2e"
)

// hintE2EResponse は /end_session の応答を、失敗時にそのまま読める形で運ぶ。
type hintE2EResponse struct {
	status   int
	body     string
	location string
}

type hintE2EFixture struct {
	server    *httptest.Server
	sessions  sessionports.SessionStore
	refresh   oauthports.RefreshTokenStore
	signer    *oauth2.JWTSigner
	manager   *authentication.SessionManager
	sessionID string
}

func newHintE2EFixture(t *testing.T) hintE2EFixture {
	t.Helper()
	clientRepo := oauth2.NewMemoryModule().ClientRepo
	_ = clientRepo.Save(context.Background(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: hintE2EClientID, ClientType: spec.ClientPublic,
		RedirectURIs:             []string{"https://rp.example/callback"},
		PostLogoutRedirectURIs:   []string{"https://rp.example/logged-out"},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodNone,
		Scope:                    "openid",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                time.Now().UTC(),
	})

	sessionStore := authentication.NewMemoryModule(nil).SessionStore
	sessionManager := authentication.Module{SessionStore: sessionStore}.NewSessionManager()
	authenticated, err := sessionManager.Create(testing_tenant.Default(context.Background()), "alice", []string{"pwd"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	refreshStore := oauth2.NewMemoryModule().RefreshStore
	sid := authenticated.SessionID
	record := &oauthdomain.RefreshTokenRecord{
		ID: "hint-e2e-rt", Hash: hintE2ERefresh, FamilyID: "hint-e2e-fam", TenantID: tenancydomain.DefaultTenantID,
		ClientID: hintE2EClientID, UserID: "alice", Scopes: []string{"openid", "offline_access"},
		IssuedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Hour), AbsoluteExpiresAt: time.Now().Add(24 * time.Hour),
		Sid: &sid,
	}
	if err := refreshStore.Save(testing_tenant.Default(context.Background()), record); err != nil {
		t.Fatal(err)
	}

	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	// ヒントの署名はリクエスト文脈の外で行うため、signer にはテナント解決後の
	// issuer をそのまま渡す。こうしないと iss 不一致だけで拒否され、claim の
	// 検査が働いたのかどうかをテストが区別できなくなる。
	signer := oauth2.NewJWTSigner(hintE2EIssuer+"/realms/"+tenancydomain.DefaultRealm, keyStore)

	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:         hintE2EIssuer,
		Authentication: authentication.Module{SessionManager: sessionManager},
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, RefreshStore: refreshStore,
			TokenIssuer: signer, TokenIntrospector: signer, IDTokenHintVerifier: signer,
		},
	})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return hintE2EFixture{server: server, sessions: sessionStore, refresh: refreshStore, signer: signer, manager: sessionManager, sessionID: sid}
}

// signHint は sub と sid を指定した ID Token を発行する。sid が空なら `sid` claim は付かない。
func (f hintE2EFixture) signHint(t *testing.T, subject, sid string) string {
	t.Helper()
	return f.signHintFor(t, hintE2EClientID, subject, sid)
}

// signHintFor は aud を clientID にした ID Token を発行する。
func (f hintE2EFixture) signHintFor(t *testing.T, clientID, subject, sid string) string {
	t.Helper()
	token, err := f.signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: clientID}, User: &userdomain.User{ID: subject},
		Scopes: []string{"openid"}, Sid: sid,
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// endSessionWithHint は本番と同じ経路で /end_session を呼ぶ。Cookie も一緒に送ることで、
// ヒントが拒否されたあとに Cookie のセッションへ降格していないことまで観測できる。
func (f hintE2EFixture) endSessionWithHint(t *testing.T, hint string) hintE2EResponse {
	t.Helper()
	return f.endSession(t, f.sessionID, url.Values{"id_token_hint": {hint}})
}

// endSession は cookie のセッションと問い合わせパラメーターを呼び出し側が決める形の
// /end_session である。cookie とヒントが別のセッションを指す要求を作れる。
func (f hintE2EFixture) endSession(t *testing.T, cookieSid string, query url.Values) hintE2EResponse {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequest(http.MethodGet, f.server.URL+"/realms/default/end_session?"+query.Encode(), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: cookieSid})
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return hintE2EResponse{status: response.StatusCode, body: string(body), location: response.Header.Get("Location")}
}

func (f hintE2EFixture) assertNothingRevoked(t *testing.T) {
	t.Helper()
	session, err := f.sessions.Find(testing_tenant.Default(context.Background()), f.sessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if session == nil {
		t.Fatal("拒否されたヒントで LoginSession が失効した")
	}
	record, err := f.refresh.FindByHash(testing_tenant.Default(context.Background()), hintE2ERefresh)
	if err != nil {
		t.Fatal(err)
	}
	if record == nil || record.Revoked {
		t.Fatalf("拒否されたヒントで RefreshTokenRecord が失効した: %#v", record)
	}
}

// 「この fixture では何を送っても 400 になる」ことを見ているのではないと示す対照である。
//
//spec:covers REQ-OAUTH2-024: 完全な id_token_hint はこの配線で通る。拒否のテストが
func TestEndSessionAcceptsCompleteIDTokenHint(t *testing.T) {
	t.Parallel()
	fixture := newHintE2EFixture(t)
	response := fixture.endSessionWithHint(t, fixture.signHint(t, "alice", fixture.sessionID))

	if response.status != http.StatusSeeOther {
		t.Fatalf("status=%d body=%s, want 303", response.status, response.body)
	}
	session, err := fixture.sessions.Find(testing_tenant.Default(context.Background()), fixture.sessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if session != nil {
		t.Fatal("LoginSession が失効していない")
	}
	record, err := fixture.refresh.FindByHash(testing_tenant.Default(context.Background()), hintE2ERefresh)
	if err != nil {
		t.Fatal(err)
	}
	if record == nil || !record.Revoked {
		t.Fatalf("同じ sid の RefreshTokenRecord が失効していない: %#v", record)
	}
}

// LoginSession とクライアントを決めることを固定する。Cookie は別の LoginSession を
// 指し、`client_id` パラメーターは付けない。ヒントを読まない実装なら Cookie 側が
// 失効するか、クライアントを解決できず post_logout_redirect_uri を拒否する。
//
//spec:covers OIDC-LOGOUT-ID-TOKEN-HINT: 検証済みヒントの `sid` と `aud` がログアウト対象の
func TestEndSessionResolvesTargetFromIDTokenHint_OIDC_LOGOUT_ID_TOKEN_HINT(t *testing.T) {
	t.Parallel()
	fixture := newHintE2EFixture(t)
	other, err := fixture.manager.Create(testing_tenant.Default(context.Background()), "alice", []string{"pwd"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{
		"id_token_hint":            {fixture.signHint(t, "alice", fixture.sessionID)},
		"post_logout_redirect_uri": {"https://rp.example/logged-out"},
	}
	response := fixture.endSession(t, other.SessionID, query)

	if response.status != http.StatusFound || response.location != "https://rp.example/logged-out" {
		t.Fatalf("status=%d location=%q body=%s", response.status, response.location, response.body)
	}
	hinted, err := fixture.sessions.Find(testing_tenant.Default(context.Background()), fixture.sessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if hinted != nil {
		t.Fatal("ヒントが指す LoginSession が失効していない")
	}
	cookieSession, err := fixture.sessions.Find(testing_tenant.Default(context.Background()), other.SessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if cookieSession == nil {
		t.Fatal("ヒントが指していない Cookie の LoginSession が失効した")
	}
}

// 付けた /end_session は invalid_request で拒否され、Cookie が示すセッションへ降格しない。
//
//spec:covers REQ-OAUTH2-024 / EX-OAUTH2-024-05: `sid` を持たない ID Token を id_token_hint に
func TestEndSessionRefusesIDTokenHintWithoutSid(t *testing.T) {
	t.Parallel()
	fixture := newHintE2EFixture(t)
	response := fixture.endSessionWithHint(t, fixture.signHint(t, "alice", ""))

	if response.status != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", response.status, response.body)
	}
	fixture.assertNothingRevoked(t)
}

// id_token_hint は invalid_request で拒否され、その LoginSession も同じ sid の
// RefreshTokenRecord も失効しない。
//
//spec:covers REQ-OAUTH2-024 / EX-OAUTH2-024-06: `sid` が示す LoginSession の主体と違う `sub` を持つ
func TestEndSessionRefusesIDTokenHintForAnotherSubject(t *testing.T) {
	t.Parallel()
	fixture := newHintE2EFixture(t)
	response := fixture.endSessionWithHint(t, fixture.signHint(t, "mallory", fixture.sessionID))

	if response.status != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", response.status, response.body)
	}
	fixture.assertNothingRevoked(t)
}

// 動的登録で送った post_logout_redirect_uris を、登録の応答とログアウトの照合の両方へ届ける。
// 認可用にだけ登録した URI は 400 で拒否し、そのときセッションを失効させない。
// 登録した戻り先では state を付けて戻り、ヒントが指すセッションを失効させる。
//
//spec:covers REQ-OAUTH2-016 REQ-OAUTH2-023 OIDC-LOGOUT-REDIRECT
func TestDynamicallyRegisteredLogoutRedirect(t *testing.T) {
	t.Parallel()
	const (
		authorizationRedirect = "https://registered-rp.example/callback"
		logoutRedirect        = "https://registered-rp.example/logged-out"
	)
	fixture := newHintE2EFixture(t)

	request, err := http.NewRequest(http.MethodPost, fixture.server.URL+"/realms/default/register", strings.NewReader(`{
		"client_type": "public",
		"redirect_uris": ["`+authorizationRedirect+`"],
		"post_logout_redirect_uris": ["`+logoutRedirect+`"],
		"scope": "openid"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var registered struct {
		ClientID               string   `json:"client_id"`
		PostLogoutRedirectURIs []string `json:"post_logout_redirect_uris"`
	}
	if err := json.NewDecoder(response.Body).Decode(&registered); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated || registered.ClientID == "" ||
		!slices.Equal(registered.PostLogoutRedirectURIs, []string{logoutRedirect}) {
		t.Fatalf("status=%d registered=%+v", response.StatusCode, registered)
	}
	hint := fixture.signHintFor(t, registered.ClientID, "alice", fixture.sessionID)

	rejected := fixture.endSession(t, fixture.sessionID, url.Values{
		"id_token_hint": {hint}, "post_logout_redirect_uri": {authorizationRedirect}, "state": {"s1"},
	})
	if rejected.status != http.StatusBadRequest || rejected.location != "" || !strings.Contains(rejected.body, "invalid_request") {
		t.Fatalf("authorization-only redirect: status=%d location=%q body=%s", rejected.status, rejected.location, rejected.body)
	}
	fixture.assertNothingRevoked(t)

	accepted := fixture.endSession(t, fixture.sessionID, url.Values{
		"id_token_hint": {hint}, "post_logout_redirect_uri": {logoutRedirect}, "state": {"s1"},
	})
	if accepted.status != http.StatusFound || accepted.location != logoutRedirect+"?state=s1" {
		t.Fatalf("registered logout redirect: status=%d location=%q body=%s", accepted.status, accepted.location, accepted.body)
	}
	session, err := fixture.sessions.Find(testing_tenant.Default(context.Background()), fixture.sessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if session != nil {
		t.Fatal("登録した戻り先へのログアウトで LoginSession が失効していない")
	}
}
