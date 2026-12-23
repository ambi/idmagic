package handlers_http_test

// 主要ユースケース追跡: REQ-SIGNINGKEYS-001。

// SCL scenario "管理者は自テナントの署名鍵を参照し、admin / system_admin が
// 自テナントの鍵をローテートできる (per-tenant)" を /api/admin/v1/keys 経由で検証する。
// - AdminKeysRead: admin / system_admin どちらでも自テナントの List/Get 可能
// - TenantKeysRotate: admin / system_admin が自テナントに対して実行できる

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"

	"github.com/ambi/idmagic/backend/signingkeys"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"

	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/labstack/echo/v5"
)

type signingKeyView struct {
	Kid       string         `json:"kid"`
	Active    bool           `json:"active"`
	PublicJWK map[string]any `json:"public_jwk"`
}

func newKeyAdminServer(t *testing.T, actor *userdomain.User) (*echo.Echo, signingkeys.KeyStore, *[]spec.DomainEvent) {
	t.Helper()
	userRepo := idmanagement.NewMemoryModule().UserRepo
	if actor != nil {
		_ = userRepo.Save(context.Background(), actor)
	}
	keyStore, err := testing_keys.NewDefaultTenantKeyStore("acme")
	if err != nil {
		t.Fatal(err)
	}
	resolver := &fakeAuthnResolver{}
	if actor != nil {
		resolver.ctx = &authdomain.AuthenticationContext{
			UserID: actor.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"},
		}
	}
	events := make([]spec.DomainEvent, 0)
	emit := func(e spec.DomainEvent) { events = append(events, e) }
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),

		TenantRepo: newSingleTenantRepo(),
		Emit:       emit, UserRepo: userRepo,
		KeyStore: keyStore, AuthnResolver: resolver,
	})
	return e, keyStore, &events
}

func keyAdminUser(sub, tenantID string, roles []string) *userdomain.User {
	now := time.Now().UTC()
	return &userdomain.User{
		ID: sub, PreferredUsername: sub, TenantID: tenantID, Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

func getAdminKeys(e *echo.Echo, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, defaultRealmPath(path), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func postRotate(t *testing.T, e *echo.Echo, path string) *httptest.ResponseRecorder {
	t.Helper()
	// CSRF token / cookie は password_reset_context 経由で発行する。
	csrf, cookie := passwordResetContextCSRF(t, e, "/realms/default/api/auth/password-reset-context")
	req := httptest.NewRequest(http.MethodPost, defaultRealmPath(path), bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set("X-Csrf-Token", csrf)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func passwordResetContextCSRF(t *testing.T, e *echo.Echo, path string) (string, *http.Cookie) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, defaultRealmPath(path), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("csrf bootstrap status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	result := rec.Result()
	defer result.Body.Close()
	cookies := result.Cookies()
	if len(cookies) == 0 || body.CSRFToken == "" {
		t.Fatalf("csrf=%q cookies=%v", body.CSRFToken, cookies)
	}
	return body.CSRFToken, cookies[0]
}

func TestAdminKeysListRequiresAdminRole(t *testing.T) {
	plain := keyAdminUser("user_alice", "acme", []string{})
	e, _, _ := newKeyAdminServer(t, plain)
	rec := getAdminKeys(e, "/realms/acme/api/admin/v1/keys")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAdminKeysListReturnsAllKeys(t *testing.T) {
	user := keyAdminUser("user_admin", "acme", []string{"admin"})
	e, keyStore, _ := newKeyAdminServer(t, user)
	// acme テナントの鍵を 2 本作り JWKS 上に active+verifying を作る。
	// KeyStore は tenant-aware なので acme の ctx で回転する。
	acmeCtx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: "acme"}, "", "")
	// テナントの作成で作った鍵を 1 回回し、active と verifying の 2 本にする。
	if _, err := keyStore.Rotate(acmeCtx, time.Now().UTC(), 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	rec := getAdminKeys(e, "/realms/acme/api/admin/v1/keys")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Keys []signingKeyView `json:"keys"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Keys) != 2 {
		t.Fatalf("keys=%d want 2", len(body.Keys))
	}
	active := 0
	for _, k := range body.Keys {
		if k.Active {
			active++
		}
		if _, ok := k.PublicJWK["n"]; !ok {
			t.Fatalf("public JWK must include RSA modulus n: %+v", k.PublicJWK)
		}
	}
	if active != 1 {
		t.Fatalf("exactly one active key expected, got %d", active)
	}
}

func TestAdminKeysGetUnknownKidReturns404(t *testing.T) {
	user := keyAdminUser("user_admin", "acme", []string{"admin"})
	e, _, _ := newKeyAdminServer(t, user)
	rec := getAdminKeys(e, "/realms/acme/api/admin/v1/keys/unknown-kid")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != support.ProblemContentType {
		t.Fatalf("Content-Type=%q, want %q", contentType, support.ProblemContentType)
	}
	if !strings.Contains(rec.Body.String(), "urn:idmagic:error:key_not_found") {
		t.Fatalf("unexpected body=%s", rec.Body.String())
	}
}

func TestAdminKeysRotateAllowsTenantAdmin(t *testing.T) {
	// per-tenant 鍵のため、admin は自テナントの鍵を回転できる。
	admin := keyAdminUser("user_admin", tenancydomain.DefaultTenantID, []string{"admin"})
	e, _, _ := newKeyAdminServer(t, admin)
	rec := postRotate(t, e, "/realms/default/api/admin/v1/keys/rotate")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// 拒否されたことは 403 だけでは分からないので、現在の署名鍵が変わって
// いないことと、ローテーションのイベントが 1 件も出ていないことまで確かめる。
//
//spec:covers REQ-SIGNINGKEYS-011: admin / system_admin いずれのロールも持たないユーザーはローテーションを要求できない。
//spec:covers EX-SIGNINGKEYS-011-01: admin も system_admin も持たない利用者のローテーション要求は 403 access_denied で拒否され、現在の署名鍵はローテーション前の kid のまま変わらず、SigningKeyRotated も発行されない。
func TestAdminKeysRotateRejectsNonAdmin(t *testing.T) {
	plain := keyAdminUser("user_alice", tenancydomain.DefaultTenantID, []string{})
	e, keyStore, events := newKeyAdminServer(t, plain)
	before, err := keyStore.GetActiveKey(testing_tenant.Default(context.Background()), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	rec := postRotate(t, e, "/realms/default/api/admin/v1/keys/rotate")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"type":"urn:idmagic:error:access_denied"`) {
		t.Fatalf("status=%d body=%s, want 403 access_denied", rec.Code, rec.Body.String())
	}
	after, err := keyStore.GetActiveKey(testing_tenant.Default(context.Background()), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if after.Kid != before.Kid {
		t.Fatalf("active kid = %q, want the refusal to leave %q in place", after.Kid, before.Kid)
	}
	if len(*events) != 0 {
		t.Fatalf("events = %+v, want no rotation to be emitted", *events)
	}
}

func TestAdminKeysRotateRejectsSystemAdminOutsideDefaultPath(t *testing.T) {
	// system_admin (TenantID=default) が /realms/acme/.../rotate に到達した場合、
	// 二段の防御で reject される:
	//   1. resolveAuthentication が user.TenantID != support.RequestTenantID(=acme) で
	//      セッションを未認証扱いし 401 を返す (defense-in-depth)
	//   2. もし 1 を抜けても requireTenantKeyManager が actor.TenantID != request tenant で 403
	// 期待される挙動は (1) が先に発火するため 401。
	sysAdmin := keyAdminUser("user_sys", tenancydomain.DefaultTenantID, []string{"system_admin"})
	e, _, _ := newKeyAdminServer(t, sysAdmin)
	rec := postRotate(t, e, "/realms/acme/api/admin/v1/keys/rotate")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAdminKeysRotateSucceedsAndEmitsEvent(t *testing.T) {
	sysAdmin := keyAdminUser("user_sys", tenancydomain.DefaultTenantID, []string{"system_admin"})
	e, keyStore, events := newKeyAdminServer(t, sysAdmin)
	prevActive, err := keyStore.GetActiveKey(testing_tenant.Default(context.Background()), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	rec := postRotate(t, e, "/realms/default/api/admin/v1/keys/rotate")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Next     signingKeyView  `json:"next"`
		Previous *signingKeyView `json:"previous"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Next.Active {
		t.Fatalf("next key must be active: %+v", body.Next)
	}
	if body.Previous == nil || body.Previous.Kid != prevActive.Kid {
		t.Fatalf("previous kid mismatch: prev=%+v want=%s", body.Previous, prevActive.Kid)
	}
	if body.Previous.Active {
		t.Fatalf("previous key must be non-active after rotation: %+v", body.Previous)
	}
	if len(*events) != 1 {
		t.Fatalf("expected 1 emitted event, got %d", len(*events))
	}
	rotated, ok := (*events)[0].(*signingdomain.SigningKeyRotated)
	if !ok {
		t.Fatalf("event type=%T, want *signingdomain.SigningKeyRotated", (*events)[0])
	}
	// 回転イベントは帰属テナントを持つ。
	if rotated.TenantID != tenancydomain.DefaultTenantID {
		t.Fatalf("SigningKeyRotated.TenantID=%q want %q", rotated.TenantID, tenancydomain.DefaultTenantID)
	}
}

func TestAdminKeysHealthListsPerTenantHealth(t *testing.T) {
	sysAdmin := keyAdminUser("user_sys", tenancydomain.DefaultTenantID, []string{"system_admin"})
	e, _, _ := newKeyAdminServer(t, sysAdmin)
	rec := getAdminKeys(e, "/realms/default/api/admin/v1/keys/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tenants []struct {
			Provider string `json:"provider"`
			Usage    string `json:"usage"`
		} `json:"tenants"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Tenants) == 0 {
		t.Fatal("health must list at least the default tenant")
	}
	for _, h := range body.Tenants {
		if h.Provider == "" || h.Usage != string(signingdomain.KeyUsageSigning) {
			t.Fatalf("unexpected health entry: %+v", h)
		}
	}
}

// アクセスできない。
//
//spec:covers REQ-SIGNINGKEYS-009: 通常のテナント管理者はシステムコンソールの署名鍵ヘルスに
func TestAdminKeysHealthRejectsPlainAdmin(t *testing.T) {
	admin := keyAdminUser("user_admin", tenancydomain.DefaultTenantID, []string{"admin"})
	e, _, _ := newKeyAdminServer(t, admin)
	rec := getAdminKeys(e, "/realms/default/api/admin/v1/keys/health")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func defaultRealmPath(path string) string {
	if strings.HasPrefix(path, "/realms/") {
		return path
	}
	return "/realms/default" + path
}
