package handlers_http_test

// SCL シナリオ "prompt=none で session 無し" / "prompt=login" / "prompt=consent" /
// "max_age を超えた前回認証では再認証を要求する" を handler 層で検証する。
// AuthnResolver の差し替えだけで再認証フローを観測する単純構成。

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"

	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/spec"

	"github.com/labstack/echo/v5"
)

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(_ context.Context, _ authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

const (
	authClientID           = "auth-client"
	authClientSec          = "auth-client-secret"
	authRedirectURI        = "https://app.example.com/cb"
	authFirstPartyClientID = "auth-client-fp"
)

func newAuthorizeTestServer(
	t *testing.T,
	authn *authdomain.AuthenticationContext,
	consent *oauthdomain.Consent,
	options ...func(*serverDeps),
) (*echo.Echo, *[]spec.DomainEvent) {
	t.Helper()
	clientRepo := oauth2memory.NewClientRepository()
	userRepo := idmanagement.NewMemoryModule().UserRepo
	consentRepo := oauth2memory.NewConsentRepository()
	secretHash := oauthdomain.HashClientSecret(authClientSec)
	now := time.Now().UTC()
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: authClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{authRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})
	// first-party クライアント : consent をスキップする検証用。
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID,
		ClientID: authFirstPartyClientID, ClientType: spec.ClientPublic,
		RedirectURIs:             []string{authRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodNone,
		Scope:                    "openid profile idmagic.admin",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		FirstParty:               true,
		CreatedAt:                now,
	})
	if authn != nil {
		_ = userRepo.Save(context.Background(), &userdomain.User{
			ID: authn.UserID, PreferredUsername: "alice",
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
		})
	}
	if consent != nil {
		_ = consentRepo.Save(context.Background(), tenancydomain.DefaultTenantID, consent)
	}
	e := echo.New()
	emitted := &[]spec.DomainEvent{}
	deps := serverDeps{
		Issuer: "http://test",
		Emit:   func(e spec.DomainEvent) { *emitted = append(*emitted, e) },
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, ConsentRepo: consentRepo,
			RequestStore: oauth2memory.NewAuthorizationRequestStore(), CodeStore: oauth2memory.NewAuthorizationCodeStore(), PARStore: oauth2memory.NewPARStore(),
		},
		UserRepo: userRepo,
	}
	if authn != nil {
		deps.AuthnResolver = &fakeAuthnResolver{ctx: authn}
	}
	for _, option := range options {
		option(&deps)
	}
	registerOAuth2Server(e, deps)
	return e, emitted
}

func authorizeQuery(extra url.Values) url.Values {
	q := url.Values{
		"client_id":             {authClientID},
		"redirect_uri":          {authRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"code_challenge":        {"abcdef0123456789abcdef0123456789abcdef0123ab"},
		"code_challenge_method": {"S256"},
	}
	maps.Copy(q, extra)
	return q
}

func runAuthorize(t *testing.T, e *echo.Echo, q url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestAuthorizePromptNoneWithoutSessionReturnsLoginRequired(t *testing.T) {
	e, _ := newAuthorizeTestServer(t, nil, nil)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"prompt": {"none"}}))
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "error=login_required") ||
		!strings.Contains(rec.Header().Get("Location"), "iss=") {
		t.Fatalf("status=%d location=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAuthorizePromptLoginForcesReauthentication(t *testing.T) {
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: time.Now().Unix(), AMR: []string{"pwd"},
	}
	e, _ := newAuthorizeTestServer(t, authn, nil)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"prompt": {"login"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, "/login") {
		t.Fatalf("redirect Location=%q, want /login", loc)
	}
}

//spec:covers REQ-OAUTH2-005, OIDC-CORE-PROMPT-LOGIN: prompt の login はほかのトークンと組み合わせても既存のセッションに再認証を求める。
func TestAuthorizePromptLoginWithConsentForcesReauthentication(t *testing.T) {
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: time.Now().Unix(), AMR: []string{"pwd"},
	}
	e, _ := newAuthorizeTestServer(t, authn, nil)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"prompt": {"login consent"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, "/login") {
		t.Fatalf("redirect Location=%q, want /login", loc)
	}
}

//spec:covers REQ-OAUTH2-005: prompt=none でも max_age を過ぎたセッションには認可コードを発行せず login_required を返す。
func TestAuthorizePromptNoneWithExpiredMaxAgeReturnsLoginRequired(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: now.Add(-time.Hour).Unix(), AMR: []string{"pwd"},
	}
	// 同意が済んでいるので、再認証の判定を誤れば認可コードまで進む。
	consent := &oauthdomain.Consent{
		UserID: "user_alice", ClientID: authClientID,
		Scopes:    []string{"openid", "profile"},
		State:     oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	e, _ := newAuthorizeTestServer(t, authn, consent)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"prompt": {"none"}, "max_age": {"60"}}))
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || !strings.Contains(loc, "error=login_required") || strings.Contains(loc, "code=") {
		t.Fatalf("status=%d location=%q, want login_required without a code", rec.Code, loc)
	}
}

func TestAuthorizeMaxAgeBeyondLastAuthForcesReauthentication(t *testing.T) {
	// auth_time が 1 時間前、max_age=60 → NeedsReauthentication=true。
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: time.Now().Add(-time.Hour).Unix(), AMR: []string{"pwd"},
	}
	e, _ := newAuthorizeTestServer(t, authn, nil)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"max_age": {"60"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, "/login") {
		t.Fatalf("redirect Location=%q, want /login", loc)
	}
}

//spec:covers OIDC-CORE-PROMPT-CONSENT: 同意済みのクライアントでも、prompt=consent の要求は同意画面へ進む。
func TestAuthorizePromptConsentBypassesExistingConsent(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	// 既存 Consent。prompt=consent が無ければ即 issueCode に進む。
	consent := &oauthdomain.Consent{
		UserID: "user_alice", ClientID: authClientID,
		Scopes:    []string{"openid", "profile"},
		State:     oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	e, _ := newAuthorizeTestServer(t, authn, consent)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"prompt": {"consent"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); !strings.HasSuffix(loc, "/consent") {
		t.Fatalf("redirect Location=%q, want /consent", loc)
	}
}

// first-party クライアントは consent 画面をスキップし、同意レコードが
// 無くても即 authorization code を発行する (redirect_uri へ code 付きで 303)。
func TestAuthorizeFirstPartyClientSkipsConsent(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	e, emitted := newAuthorizeTestServer(t, authn, nil)
	q := authorizeQuery(url.Values{})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")
	rec := runAuthorize(t, e, q)
	// 認可コード発行は redirect_uri へ 302 (Found)。/consent への 303 ではない。
	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d body=%s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if strings.Contains(loc, "/consent") {
		t.Fatalf("first-party client must skip consent, got Location=%q", loc)
	}
	if !strings.HasPrefix(loc, authRedirectURI) || !strings.Contains(loc, "code=") {
		t.Fatalf("expected redirect to %s with code, got Location=%q", authRedirectURI, loc)
	}
	found := false
	for _, e := range *emitted {
		if _, ok := e.(*oauthdomain.AuthorizationCodeIssued); ok {
			found = true
		}
	}
	if !found {
		t.Fatal("expected AuthorizationCodeIssued to be emitted")
	}
}

//spec:covers REQ-OAUTH2-005: 画面での操作なしにコードか login_required を返す要求は、別のタブのトランザクションの Cookie を書き換えも消しもせず、操作を求める要求だけが設定する。
func TestAuthorizeWithoutInteractionKeepsTheTransactionOfAnotherTab(t *testing.T) {
	signedIn := &authdomain.AuthenticationContext{UserID: "user_alice", AuthTime: time.Now().Unix(), AMR: []string{"pwd"}}
	firstParty := url.Values{"client_id": {authFirstPartyClientID}, "scope": {"openid profile idmagic.admin"}}
	for name, tc := range map[string]struct {
		authn    *authdomain.AuthenticationContext
		query    url.Values
		location string
		cookie   bool
	}{
		"code":           {signedIn, firstParty, "code=", false},
		"login_required": {nil, url.Values{"prompt": {"none"}}, "error=login_required", false},
		"login":          {nil, url.Values{}, "/login", true},
		"consent":        {signedIn, url.Values{}, "/consent", true},
	} {
		t.Run(name, func(t *testing.T) {
			e, _ := newAuthorizeTestServer(t, tc.authn, nil)
			rec := runAuthorize(t, e, authorizeQuery(tc.query))
			if location := rec.Header().Get("Location"); !strings.Contains(location, tc.location) {
				t.Fatalf("Location=%q, want %q", location, tc.location)
			}
			touched := false
			for _, cookie := range rec.Result().Cookies() {
				touched = touched || strings.HasSuffix(cookie.Name, "idmagic_transaction")
			}
			if touched != tc.cookie {
				t.Fatalf("transaction cookie written=%v, want %v", touched, tc.cookie)
			}
		})
	}
}

// Federated authentication completes outside the password handler. The resume
// endpoint must continue the authorization transaction using the newly created
// session and issue a code for a first-party client.
func TestAuthorizeResumeCompletesFederatedSession(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", SessionID: "session_federated",
		AuthTime: now.Unix(), AMR: []string{"federated"},
	}
	e, _ := newAuthorizeTestServer(t, authn, nil)
	q := authorizeQuery(url.Values{"prompt": {"login"}})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")

	start := runAuthorize(t, e, q)
	if start.Code != http.StatusSeeOther {
		t.Fatalf("start status=%d body=%s", start.Code, start.Body.String())
	}
	var transactionCookie *http.Cookie
	for _, cookie := range start.Result().Cookies() {
		if strings.Contains(cookie.Name, "idmagic_transaction") {
			transactionCookie = cookie
			break
		}
	}
	if transactionCookie == nil {
		t.Fatal("authorization transaction cookie was not set")
	}

	req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize/resume", http.NoBody)
	req.AddCookie(transactionCookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("resume status=%d body=%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); !strings.HasPrefix(location, authRedirectURI) ||
		!strings.Contains(location, "code=") {
		t.Fatalf("resume Location=%q, want redirect URI with authorization code", location)
	}
}
