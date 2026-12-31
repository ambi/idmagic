package server_http_test

// WS-Federation の入口が Authentication の規則と状態を使うことを観測する。試行の制限と失敗の監査、
// Kerberos の Negotiate、第二要素の照合の待ちは Authentication が持ち、WS-Federation はその結果を
// 受けて発行するか拒否するかを決める。二つのモジュールの結線なので組み立て地点に置く。

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	dsig "github.com/russellhaering/goxmldsig"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	kerberosfixture "github.com/ambi/idmagic/idmagic/authentication/testing_kerberos"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"

	"github.com/labstack/echo/v5"
)

// postWsTrustFrom は、信頼する転送ホップの外側の発信元を X-Forwarded-For で名乗って RST を送る。
func postWsTrustFrom(e *echo.Echo, body, clientIP string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/realms/default/trust/usernamemixed", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/soap+xml")
	req.Header.Set("X-Forwarded-For", clientIP+", 10.0.0.1")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// withWsTrustLoginThrottle は、ログインの API と同じ試行の制限を、IP 単位の閾値を小さくして組み立てる。
func withWsTrustLoginThrottle(t *testing.T, ipMaxFailures int) func(*httpadapter.Deps) {
	t.Helper()
	return func(deps *httpadapter.Deps) {
		deps.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32"), netip.MustParsePrefix("10.0.0.1/32")}
		deps.Authentication.LoginAttemptThrottle = pgAuthn(t).NewLoginAttemptThrottle(sessionports.LoginThrottleConfigs{
			Account: sessionports.LoginThrottleConfig{MaxFailures: 100, WindowSeconds: 900, LockoutSeconds: 900},
			IP:      sessionports.LoginThrottleConfig{MaxFailures: ipMaxFailures, WindowSeconds: 900, LockoutSeconds: 900},
		})
	}
}

// IP 単位の制限は、一つのアカウントへの失敗では観測できない。アカウント単位の制限でも同じ拒否に
// なるからである。別々のユーザー名で同じ発信元から失敗を重ね、まだ失敗していない alice の正しい
// 資格情報が拒否されることを読む。対照として、別の発信元の alice は発行される。
//
//spec:covers REQ-WSFEDERATION-004: UsernameToken の照合がログインの API と同じ IP 単位の試行の制限と失敗の監査を使い、同じ発信元の失敗が閾値に達すると、別のアカウントの正しい資格情報も 401 で拒否されてトークンが出ず、失敗ごとに AuthenticationFailed が残ること。
func TestWsTrustIssue_SharesTheLoginThrottleAndFailureAudit(t *testing.T) {
	const attacker = "203.0.113.9"
	e, events, _ := newWsFedStack(t, withWsTrustLoginThrottle(t, 3))
	for i, username := range []string{"mallory", "eve", "trudy"} {
		rec := postWsTrustFrom(e, wsTrustUsernameTokenRST("urn:uuid:spray-"+username, username, "guess"), attacker)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("spray #%d status=%d body=%s, want 401", i, rec.Code, rec.Body.String())
		}
	}
	if got := wsfedCountEvents(*events, "AuthenticationFailed"); got != 3 {
		t.Fatalf("AuthenticationFailed count = %d, want 3 (one per refused UsernameToken)", got)
	}

	rec := postWsTrustFrom(e, wsTrustUsernameTokenRST("urn:uuid:alice-throttled", "alice", wsfedPassword), attacker)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s, want 401 for a throttled source", rec.Code, rec.Body.String())
	}
	for _, marker := range []string{"RequestSecurityTokenResponse", "RequestedSecurityToken", "Assertion"} {
		if strings.Contains(rec.Body.String(), marker) {
			t.Fatalf("refused RST still carries %q in its response: %s", marker, rec.Body.String())
		}
	}
	if got := wsfedCountEvents(*events, "WsTrustTokenIssued"); got != 0 {
		t.Fatalf("WsTrustTokenIssued count = %d, want 0: a refused RST issued a token", got)
	}

	t.Run("control: another source is issued", func(t *testing.T) {
		rec := postWsTrustFrom(e, wsTrustUsernameTokenRST("urn:uuid:alice-elsewhere", "alice", wsfedPassword), "198.51.100.7")
		issued := false
		for _, event := range *events {
			if _, ok := event.(*wsfeddomain.WsTrustTokenIssued); ok {
				issued = true
			}
		}
		if rec.Code != http.StatusOK || !issued {
			t.Fatalf("control status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

//spec:covers REQ-WSFEDERATION-002, REQ-AUTHENTICATION-042, REQ-AUTHENTICATION-043: 正式なルーターの WIA チャレンジから、実物チケット、Cookie と署名済みフォームまでを接続する。
//verify:operation WsFederationSignIn: WIA の 401 と WWW-Authenticate、認証後の 303 Location と Cookie、発行時の 200 のフォームを観測する。
func TestPassiveWIAAuthenticatesThroughConfiguredRouter(t *testing.T) {
	for _, name := range []string{"no-session", "password-session"} {
		t.Run(name, func(t *testing.T) { assertPassiveKerberosAuthentication(t, name == "password-session") })
	}
}

func assertPassiveKerberosAuthentication(t *testing.T, passwordSession bool) {
	t.Helper()
	f := kerberosfixture.New(t)
	f.Config.Bindings[0].UserID = rows.ID("kerberos-user")
	path := f.WriteConfiguration(t, tenancydomain.DefaultTenantID, false)
	var initialCookies []*http.Cookie
	e, events, certificate := newWsFedStack(t, func(deps *httpadapter.Deps) {
		deps.Issuer = "https://sso.example.com"
		user := &userdomain.User{
			ID: rows.ID("kerberos-user"), TenantID: tenancydomain.DefaultTenantID,
			PreferredUsername: "kerberos-user", Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		if err := testing_put.User(context.Background(), deps.UserRepo, user); err != nil {
			t.Fatal(err)
		}
		module := pgAuthn(t)
		module.PasswordHasher, module.SentinelPasswordHash = deps.Authentication.PasswordHasher, deps.Authentication.SentinelPasswordHash
		deps.Authentication = module
		deps.Authentication.SessionManager = deps.Authentication.NewSessionManager()
		deps.Authentication.AuthnResolver = deps.Authentication.SessionManager
		if _, err := deps.Authentication.ConfigureNegotiate(path, deps.UserRepo); err != nil {
			t.Fatal(err)
		}
		if passwordSession {
			session, err := deps.Authentication.SessionManager.Create(testing_tenant.Default(context.Background()), user.ID, []string{"pwd"}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			initialCookies = []*http.Cookie{{Name: "__Secure-idmagic_session", Value: session.SessionID}}
		}
	})
	if passwordSession {
		probe := httptest.NewRequest(http.MethodGet, wsfedDefaultRealmPath("/wsfed?wa=wsignin1.0&wtrealm="+wsfedRealm), http.NoBody)
		probe.AddCookie(initialCookies[0])
		response := httptest.NewRecorder()
		e.ServeHTTP(response, probe)
		if response.Code != 200 {
			t.Fatalf("initial password session was not recognized: %d %s", response.Code, response.Body.String())
		}
	}
	target := wsfedDefaultRealmPath("/wsfed?wa=wsignin1.0&wtrealm=" + wsfedRealm + "&wauth=urn:federation:authentication:windows")
	request := func(cookies []*http.Cookie, token []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, http.NoBody)
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		if token != nil {
			r.Header.Set("Authorization", "Negotiate "+base64.StdEncoding.EncodeToString(token))
		}
		response := httptest.NewRecorder()
		e.ServeHTTP(response, r)
		return response
	}
	challenge := request(initialCookies, nil)
	if challenge.Code != 401 || challenge.Header().Get("WWW-Authenticate") != "Negotiate" {
		t.Fatalf("challenge=%d %s", challenge.Code, challenge.Body.String())
	}
	token := f.Token(t, "alice", f.Config.Realm, time.Now().Add(time.Hour), f.Certificate)
	completed := request(challenge.Result().Cookies(), token)
	if completed.Code != 303 || completed.Header().Get("Location") != target {
		t.Fatalf("completed=%d %s location=%s", completed.Code, completed.Body.String(), completed.Header().Get("Location"))
	}
	issued := request(completed.Result().Cookies(), nil)
	if issued.Code != 200 {
		t.Fatalf("issued=%d %s", issued.Code, issued.Body.String())
	}
	assertion := wsfedAssertion(t, issued.Body.String(), true)
	if statement := assertion.FindElement("./AuthenticationStatement"); statement == nil || statement.SelectAttrValue("AuthenticationMethod", "") != "urn:ietf:rfc:1510" {
		t.Fatal("the issued assertion did not report Kerberos")
	}
	validation := dsig.NewDefaultValidationContext(&dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{certificate}})
	validation.IdAttribute = wsfedAssertionIDAttribute(assertion)
	if _, err := validation.Validate(assertion); err != nil {
		t.Fatalf("invalid assertion signature: %v", err)
	}
	if !wsfedHasEvent(*events, "NegotiateAuthSucceeded") || !wsfedHasEvent(*events, "WsFedSignInIssued") {
		t.Fatalf("events=%v", *events)
	}
}

//spec:covers REQ-AUTHENTICATION-043, REQ-WSFEDERATION-002: 手動の Kerberos だけを設定したテナントでも、通常の WS-Fed 要求はフォームへ進める。
func TestConfiguredKerberosPreservesNormalPassiveLogin(t *testing.T) {
	f := kerberosfixture.New(t)
	path := f.WriteConfiguration(t, tenancydomain.DefaultTenantID, false)
	e, _, _ := newWsFedStack(t, func(deps *httpadapter.Deps) {
		deps.Issuer = "https://sso.example.com"
		module := pgAuthn(t)
		module.PasswordHasher, module.SentinelPasswordHash = deps.Authentication.PasswordHasher, deps.Authentication.SentinelPasswordHash
		deps.Authentication = module
		deps.Authentication.SessionManager = deps.Authentication.NewSessionManager()
		deps.Authentication.AuthnResolver = deps.Authentication.SessionManager
		if _, err := deps.Authentication.ConfigureNegotiate(path, deps.UserRepo); err != nil {
			t.Fatal(err)
		}
	})
	response := wsfedGet(e, "/wsfed?wa=wsignin1.0&wtrealm="+wsfedRealm)
	if response.Code != 303 || !strings.Contains(response.Header().Get("Location"), "/login?return_to=") || response.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("response=%d location=%s", response.Code, response.Header().Get("Location"))
	}
}

const (
	wsfedMultipleAuthn = "http://schemas.microsoft.com/claims/multipleauthn"
	wsfedRecoveryCode  = "abcd-efgh-ij"
)

// wsfedSessionOrActor は、Cookie が指すログインセッションがあればそれを、なければテストが差し替える
// 行為者を返す。Entra の構成は管理者の行為者で行い、サインインは実物のセッションを通す。
type wsfedSessionOrActor struct {
	sessions *authentication.SessionManager
	current  **authdomain.AuthenticationContext
}

func (r wsfedSessionOrActor) Resolve(ctx context.Context, headers authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	if authn, err := r.sessions.Resolve(ctx, headers); err != nil || authn != nil {
		return authn, err
	}
	return *r.current, nil
}

type wsfedEntraMFAStack struct {
	e        *echo.Echo
	events   *[]spec.DomainEvent
	sessions *authentication.SessionManager
}

// newWsFedEntraMFAStack は、contoso.com をフェデレーションし、alice に未使用の復旧コードを持たせ、
// carol には第二要素を持たせない組み立てを返す。
func newWsFedEntraMFAStack(t *testing.T) wsfedEntraMFAStack {
	t.Helper()
	sessions := authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()
	codes := pgAuthn(t).RecoveryCodeRepo
	seedUserRow(t, wsfedEntraAlice.id, wsfedEntraAlice.upn)
	hasher := testing_passwords.NewHasher()
	codeHash, err := hasher.Hash(strings.ReplaceAll(wsfedRecoveryCode, "-", ""))
	if err != nil {
		t.Fatal(err)
	}
	if err := codes.ReplaceAll(context.Background(), wsfedEntraAlice.id, []*recoverydomain.RecoveryCode{{
		UserID: wsfedEntraAlice.id, CodeHash: codeHash, GeneratedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatal(err)
	}
	var current *authdomain.AuthenticationContext
	s := newWsFedEntraStack(t, func(d *httpadapter.Deps) {
		current = &authdomain.AuthenticationContext{UserID: wsfedEntraAdmin.id, AuthTime: time.Now().Unix()}
		d.Authentication.AuthnResolver = wsfedSessionOrActor{sessions: sessions, current: &current}
		d.Authentication.SessionManager = sessions
		d.Authentication.RecoveryCodeRepo = codes
		d.Authentication.PasswordHasher = hasher
	}, wsfedEntraAlice, wsfedEntraCarol)
	if rec := wsfedConfigureEntra(s.e, wsfedEntraContoso); rec.Code != http.StatusCreated {
		t.Fatalf("configure: status=%d body=%s", rec.Code, rec.Body.String())
	}
	current = nil
	*s.events = nil
	return wsfedEntraMFAStack{e: s.e, events: s.events, sessions: sessions}
}

// signIn は amr で認証したログインセッションを作り、その ID と Cookie を返す。
func (s wsfedEntraMFAStack) signIn(t *testing.T, userID string, amr ...string) (string, string) {
	t.Helper()
	authn, err := s.sessions.Create(wsfedTenantContext(), userID, amr, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return authn.SessionID, "__Secure-" + authentication.SessionCookie + "=" + authn.SessionID
}

func (s wsfedEntraMFAStack) storedSession(t *testing.T, sessionID string) *authdomain.AuthenticationContext {
	t.Helper()
	authn, err := s.sessions.Resolve(wsfedTenantContext(), authdomain.HTTPHeadersAdapter{H: http.Header{
		"Cookie": []string{"__Secure-" + authentication.SessionCookie + "=" + sessionID},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return authn
}

func (s wsfedEntraMFAStack) get(target, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

func (s wsfedEntraMFAStack) postJSON(target, cookie, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", wsfedIssuer)
	req.Header.Set("X-Csrf-Token", "csrf-val")
	req.Header.Set("Cookie", cookie+"; __Secure-idmagic_csrf=csrf-val")
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

// wsfedEntraMFASignInPath は、Entra が MFA を求めて送る形の受動的な要求のパスである。
func wsfedEntraMFASignInPath() string {
	query := url.Values{"wa": {"wsignin1.0"}, "wtrealm": {wsfedEntraRealm}, "wctx": {"entra-ctx"}, "wauth": {wsfedMultipleAuthn}}
	return wsfedDefaultRealmPath(wsfedEntraPassive + "?" + query.Encode())
}

//spec:covers REQ-WSFEDERATION-002: MFA の wauth を受けたパスワードだけのセッションを、トークンを返さずに第二要素の照合の待ちにして第二要素の画面へ 303 で送り、照合の後に戻った要求へ multipleauthn の Assertion を返すこと。
//spec:covers ADFS-MFA-WAUTH: wauth の multipleauthn に、第二要素を済ませたセッションでだけ発行すること。
func TestEntraMFA_RequiresASecondFactorWhenEntraAsksForMFA(t *testing.T) {
	s := newWsFedEntraMFAStack(t)
	sessionID, cookie := s.signIn(t, wsfedEntraAlice.id, authdomain.AMRPassword)
	signIn := wsfedEntraMFASignInPath()

	rec := s.get(signIn, cookie)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%s, want 303 to the second factor", rec.Code, rec.Body.String())
	}
	if want := "/realms/default/totp?return_to=" + url.QueryEscape(signIn); rec.Header().Get("Location") != want {
		t.Fatalf("Location = %q, want %q", rec.Header().Get("Location"), want)
	}
	if wsfedHasEvent(*s.events, "WsFedSignInIssued") || strings.Contains(rec.Body.String(), "RequestSecurityTokenResponse") {
		t.Fatalf("token issued before the second factor: events=%v body=%s", *s.events, rec.Body.String())
	}
	if stored := s.storedSession(t, sessionID); stored == nil || !stored.AuthenticationPending {
		t.Fatalf("session = %+v, want pending a second factor", stored)
	}

	code := s.postJSON("/realms/default/api/auth/recovery-code", cookie,
		`{"code":"`+wsfedRecoveryCode+`","return_to":"`+signIn+`"}`)
	if code.Code != http.StatusOK {
		t.Fatalf("recovery code: status=%d body=%s", code.Code, code.Body.String())
	}
	var next struct {
		RedirectTo string `json:"redirect_to"`
	}
	if err := json.Unmarshal(code.Body.Bytes(), &next); err != nil || next.RedirectTo != signIn {
		t.Fatalf("recovery code redirect_to = %q (%v), want %q", next.RedirectTo, err, signIn)
	}

	back := s.get(next.RedirectTo, cookie)
	if back.Code != http.StatusOK {
		t.Fatalf("after the second factor: status=%d body=%s", back.Code, back.Body.String())
	}
	statement := wsfedAssertion(t, back.Body.String(), true).FindElement("./AuthenticationStatement")
	if statement == nil || statement.SelectAttrValue("AuthenticationMethod", "") != wsfedMultipleAuthn {
		t.Fatalf("AuthenticationStatement = %v, want the %q method", statement, wsfedMultipleAuthn)
	}
}

//spec:covers REQ-WSFEDERATION-002: 第二要素を持たない利用者への MFA の wauth を、400 と WsFedSignInRejected で拒否し、トークンを発行せず、セッションを待ちにしないこと。
func TestEntraMFA_RefusesMFAForAUserWithoutASecondFactor(t *testing.T) {
	s := newWsFedEntraMFAStack(t)
	sessionID, cookie := s.signIn(t, wsfedEntraCarol.id, authdomain.AMRPassword)

	rec := s.get(wsfedEntraMFASignInPath(), cookie)
	if rec.Code != http.StatusBadRequest || !wsfedHasEvent(*s.events, "WsFedSignInRejected") {
		t.Fatalf("status=%d body=%s events=%v, want 400 and WsFedSignInRejected", rec.Code, rec.Body.String(), *s.events)
	}
	if wsfedHasEvent(*s.events, "WsFedSignInIssued") || strings.Contains(rec.Body.String(), "RequestSecurityTokenResponse") {
		t.Fatalf("token issued: events=%v body=%s", *s.events, rec.Body.String())
	}
	if stored := s.storedSession(t, sessionID); stored == nil || stored.AuthenticationPending {
		t.Fatalf("session = %+v, want the unchanged authenticated session", stored)
	}
}
