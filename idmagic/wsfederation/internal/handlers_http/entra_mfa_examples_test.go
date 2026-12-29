package handlers_http_test

// Entra の条件付きアクセスが MFA を求めるとき、IdMagic が済ませた MFA を Entra に伝えることを、
// 実物のログインセッションの上で観測する。Entra が MFA を求めて戻した要求に第二要素を求める
// 振る舞いは、Authentication の第二要素の照合と通して組み立て地点のテストが確かめる。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

const (
	multipleAuthn        = "http://schemas.microsoft.com/claims/multipleauthn"
	saml11PasswordMethod = "urn:oasis:names:tc:SAML:1.0:am:password"
)

// sessionOrActor は、Cookie が指すログインセッションがあればそれを、なければテストが差し替える
// 行為者を返す。Entra の構成は管理者の行為者で行い、サインインは実物のセッションを通す。
type sessionOrActor struct {
	sessions *authentication.SessionManager
	current  **authdomain.AuthenticationContext
}

func (r sessionOrActor) Resolve(ctx context.Context, headers authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	if authn, err := r.sessions.Resolve(ctx, headers); err != nil || authn != nil {
		return authn, err
	}
	return *r.current, nil
}

type entraMFAServer struct {
	e        *echo.Echo
	events   *[]spec.DomainEvent
	sessions *authentication.SessionManager
}

// newEntraMFAServer は、contoso.com をフェデレーションし、ログインセッションを
// Authentication のPostgreSQL の保存先に持つサーバーを返す。
func newEntraMFAServer(t *testing.T) entraMFAServer {
	t.Helper()
	sessions := authentication.Module{SessionStore: authentication.NewPostgresModule(rows.Isolated(t), nil, nil).SessionStore}.NewSessionManager()
	var current *authdomain.AuthenticationContext
	s := newEntraServerConfigured(t, protectedSourceAnchor(), func(s *wsfedServer) {
		current = &authdomain.AuthenticationContext{UserID: entraAdmin.id, AuthTime: clock.Now().Unix()}
		s.AuthnResolver = sessionOrActor{sessions: sessions, current: &current}
	}, entraAlice)
	if rec := configureEntra(s.e, `{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`); rec.Code != http.StatusCreated {
		t.Fatalf("configure: status=%d body=%s", rec.Code, rec.Body.String())
	}
	current = nil
	*s.events = nil
	return entraMFAServer{e: s.e, events: s.events, sessions: sessions}
}

// signIn は amr で認証したログインセッションを作り、その Cookie を返す。
func (s entraMFAServer) signIn(t *testing.T, userID string, amr ...string) string {
	t.Helper()
	authn, err := s.sessions.Create(defaultTenantContext(), userID, amr, clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	return "__Secure-" + authentication.SessionCookie + "=" + authn.SessionID
}

func defaultTenantContext() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID}, "", "")
}

func getWithCookie(e *echo.Echo, target, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// entraSignInPath は、Entra が送る形の受動的な要求のパスである。wauth が空なら付けない。
func entraSignInPath(wauth string) string {
	query := url.Values{"wa": {"wsignin1.0"}, "wtrealm": {entraRealm}, "wctx": {"entra-ctx"}}
	if wauth != "" {
		query.Set("wauth", wauth)
	}
	return defaultRealmPath(entraPassivePath + "?" + query.Encode())
}

func authenticationMethod(t *testing.T, body string) string {
	t.Helper()
	statement := entraAssertion(t, body, true).FindElement("./AuthenticationStatement")
	if statement == nil {
		t.Fatalf("AuthenticationStatement missing: %s", body)
	}
	return statement.SelectAttrValue("AuthenticationMethod", "")
}

//spec:covers REQ-WSFEDERATION-002: 記憶済みの端末を除く第二要素で認証したログインセッションだけが、Entra への Assertion の認証方式を multipleauthn にすること。
//spec:covers ENTRA-MFA-AUTHENTICATION-METHOD: TOTP で認証したセッションの SAML 1.1 の AuthenticationStatement の AuthenticationMethod が multipleauthn で、パスワードだけと記憶済みの端末のセッションでは password であること。
func TestEntraMFA_ReportsTheSecondFactorAsMultipleAuthn(t *testing.T) {
	for _, tc := range []struct {
		name string
		amr  []string
		want string
	}{
		{"password and TOTP", []string{authdomain.AMRPassword, authdomain.AMROTP}, multipleAuthn},
		{"password only", []string{authdomain.AMRPassword}, saml11PasswordMethod},
		{"password and trusted device", []string{authdomain.AMRPassword, authdomain.AMRTrustedDevice}, saml11PasswordMethod},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newEntraMFAServer(t)
			cookie := s.signIn(t, entraAlice.id, tc.amr...)
			rec := getWithCookie(s.e, entraSignInPath(""), cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if got := authenticationMethod(t, rec.Body.String()); got != tc.want {
				t.Fatalf("AuthenticationMethod = %q, want %q", got, tc.want)
			}
		})
	}
}
