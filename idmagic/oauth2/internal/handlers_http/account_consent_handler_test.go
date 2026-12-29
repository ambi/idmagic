package handlers_http_test

// 本人の同意の一覧と撤回（/api/account/v1/consents）の正常系と拒否を、OAuth2 の経路だけで確かめる。
// 撤回の要求は、ブラウザーの double-submit の CSRF の組と同一オリジンの Origin を提示する。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type accountConsentFixture struct {
	e        *echo.Echo
	users    userports.UserRepository
	consents oauthports.ConsentRepository
	quotas   tenantports.QuotaRepository
}

func newAccountConsentFixture(t *testing.T) *accountConsentFixture {
	t.Helper()
	deps := newServerDeps(t, "http://idp.test")
	deps.AuthnResolver = authentication.DemoHeaderResolver{}
	deps.Tenancy = tenancy.Module{QuotaRepo: tenancy.NewQuotaRepository(pgstore.DB(t))}
	return &accountConsentFixture{e: newOAuth2Echo(deps), users: deps.UserRepo, consents: deps.OAuth2.ConsentRepo, quotas: deps.Tenancy.QuotaRepo}
}

func (f *accountConsentFixture) seedUser(t *testing.T, sub string) {
	t.Helper()
	seedUsers(t, f.users, activeUser(sub, sub))
}

func (f *accountConsentFixture) seedConsent(t *testing.T, sub, clientID string, state oauthdomain.ConsentState) {
	t.Helper()
	now := clock.Now()
	var revokedAt *time.Time
	if state == oauthdomain.ConsentRevoked {
		revokedAt = &now
	}
	if err := saveConsent(t, f.consents, tenancydomain.DefaultTenantID, &oauthdomain.Consent{
		UserID: sub, ClientID: clientID, Scopes: []string{"openid"},
		State: state, RevokedAt: revokedAt, GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *accountConsentFixture) list(sub string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, defaultRealmPath("/api/account/v1/consents"), http.NoBody)
	if sub != "" {
		request.Header.Set("X-Demo-Sub", sub)
	}
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

// revokeConsent は、CSRF の cookie とトークンを揃えて、alice 本人が client-1 への同意の撤回を要求する。
func (f *accountConsentFixture) revokeConsent(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	csrf, cookie := adminCSRF(t, f.e)
	request := httptest.NewRequest(http.MethodPost, defaultRealmPath("/api/account/v1/consents/client-1/revoke"), http.NoBody)
	request.Header.Set("X-Demo-Sub", pgstore.ID("alice"))
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

// seedGrantedConsents は、付与の経路と同じく同意ごとに consents の使用量を足す。
func (f *accountConsentFixture) seedGrantedConsents(t *testing.T, sub string, clientIDs ...string) {
	t.Helper()
	for _, clientID := range clientIDs {
		if err := f.quotas.CheckAndIncrement(context.Background(), tenancydomain.DefaultTenantID, tenancydomain.ResourceConsents, 1); err != nil {
			t.Fatal(err)
		}
		f.seedConsent(t, sub, clientID, oauthdomain.ConsentGranted)
	}
}

func (f *accountConsentFixture) consentUsage(t *testing.T) int {
	t.Helper()
	usage, err := f.quotas.GetUsage(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return usage.Consents
}

func accountConsentEmpty(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

//verify:operation ListMyConsents: 未認証時の 401 Problem Details
func TestHandleListAccountConsentsRequiresAuthentication(t *testing.T) {
	f := newAccountConsentFixture(t)
	oauthContractProblem(t, f.list(""), http.StatusUnauthorized, "authentication_required")
}

//verify:operation ListMyConsents: 200 の JSON 応答に許可済みの同意だけが含まれること
func TestHandleListAccountConsentsReturnsGrantedConsentsOnly(t *testing.T) {
	f := newAccountConsentFixture(t)
	f.seedUser(t, pgstore.ID("alice"))
	f.seedConsent(t, pgstore.ID("alice"), "client-granted", oauthdomain.ConsentGranted)
	f.seedConsent(t, pgstore.ID("alice"), "client-revoked", oauthdomain.ConsentRevoked)
	body := oauthContractJSON(t, f.list(pgstore.ID("alice")), http.StatusOK)
	consents, ok := body["consents"].([]any)
	if !ok || len(consents) != 1 {
		t.Fatalf("consents=%v", body)
	}
	consent := consents[0].(map[string]any)
	if consent["client_id"] != "client-granted" || consent["client_name"] != "client-granted" || consent["state"] != "granted" {
		t.Fatalf("consent=%v", consent)
	}
	scopes, ok := consent["scopes"].([]any)
	if !ok || len(scopes) != 1 || scopes[0] != "openid" {
		t.Fatalf("scopes=%v", consent)
	}
	oauthContractTime(t, consent, "granted_at")
	oauthContractTime(t, consent, "expires_at")
}

//verify:operation RevokeMyConsent: CSRF 拒否の 403 Problem Details
func TestHandleRevokeAccountConsentRequiresBrowserVerification(t *testing.T) {
	f := newAccountConsentFixture(t)
	f.seedUser(t, pgstore.ID("alice"))
	f.seedConsent(t, pgstore.ID("alice"), "some-client", oauthdomain.ConsentGranted)
	request := httptest.NewRequest(http.MethodPost, defaultRealmPath("/api/account/v1/consents/some-client/revoke"), http.NoBody)
	request.Header.Set("X-Demo-Sub", pgstore.ID("alice"))
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	oauthContractProblem(t, response, http.StatusForbidden, "invalid_origin")
	stored, err := f.consents.Find(context.Background(), tenancydomain.DefaultTenantID, pgstore.ID("alice"), "some-client")
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || stored.State != oauthdomain.ConsentGranted {
		t.Fatalf("refused revocation changed consent: %#v", stored)
	}
}

//verify:operation RevokeMyConsent: 204 の空本文と保存した同意の失効
func TestHandleRevokeAccountConsentSucceeds(t *testing.T) {
	f := newAccountConsentFixture(t)
	f.seedUser(t, pgstore.ID("alice"))
	f.seedConsent(t, pgstore.ID("alice"), "client-1", oauthdomain.ConsentGranted)
	accountConsentEmpty(t, f.revokeConsent(t))
	stored, err := f.consents.Find(context.Background(), tenancydomain.DefaultTenantID, pgstore.ID("alice"), "client-1")
	if err != nil || stored == nil || stored.State != oauthdomain.ConsentRevoked || stored.RevokedAt == nil {
		t.Fatalf("revoked consent=%+v err=%v", stored, err)
	}
}

//spec:covers REQ-OAUTH2-032: 本人が Granted の同意を撤回すると consents の使用量が 1 減り、ほかの同意の分は残る
func TestHandleRevokeAccountConsentReleasesConsentQuota(t *testing.T) {
	f := newAccountConsentFixture(t)
	f.seedUser(t, pgstore.ID("alice"))
	f.seedGrantedConsents(t, pgstore.ID("alice"), "client-1", "client-2")

	accountConsentEmpty(t, f.revokeConsent(t))

	if got := f.consentUsage(t); got != 1 {
		t.Fatalf("consents usage=%d, want 1", got)
	}
}

//spec:covers REQ-OAUTH2-032: 撤回済みの同意をもう一度撤回しても consents の使用量は変わらない
func TestHandleRevokeAccountConsentAgainKeepsConsentQuota(t *testing.T) {
	f := newAccountConsentFixture(t)
	f.seedUser(t, pgstore.ID("alice"))
	f.seedGrantedConsents(t, pgstore.ID("alice"), "client-1", "client-2")
	accountConsentEmpty(t, f.revokeConsent(t))
	usageAfterFirst := f.consentUsage(t)

	accountConsentEmpty(t, f.revokeConsent(t))

	if got := f.consentUsage(t); got != usageAfterFirst {
		t.Fatalf("consents usage=%d after the repeated revoke, want %d", got, usageAfterFirst)
	}
}

//spec:covers REQ-OAUTH2-032: 本人に同意のないクライアントの撤回は 404 と consent_not_found で拒否され、ほかの利用者の同意を変えない
//verify:operation RevokeMyConsent: 同意がないときの 404 Problem Details
func TestHandleRevokeAccountConsentWithoutConsentReturnsNotFound(t *testing.T) {
	f := newAccountConsentFixture(t)
	f.seedUser(t, pgstore.ID("alice"))
	f.seedUser(t, pgstore.ID("bob"))
	f.seedConsent(t, pgstore.ID("bob"), "client-1", oauthdomain.ConsentGranted)
	oauthContractProblem(t, f.revokeConsent(t), http.StatusNotFound, "consent_not_found")
	stored, err := f.consents.Find(context.Background(), tenancydomain.DefaultTenantID, pgstore.ID("bob"), "client-1")
	if err != nil || stored == nil || stored.State != oauthdomain.ConsentGranted {
		t.Fatalf("other user's consent=%+v err=%v", stored, err)
	}
}
