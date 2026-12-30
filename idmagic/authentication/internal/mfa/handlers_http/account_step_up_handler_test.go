package handlers_http_test

// 高 sensitivity な self-service 操作は step-up 再認証を要求する。
// (1) 対象表 (パスワード変更 / MFA 解除 / email 変更 / 全セッション失効) の全ハンドラが、
//     recency 窓を外れたセッションに対し 403 step_up_required を返すことを表で照合する。
// (2) step_up/complete で再認証すると、同一セッションで gate を通過できる (flip) ことを
//     end-to-end で確認する。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/ambi/idmagic/idmagic/tenancy"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/ambi/idmagic/idmagic/authentication"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	totpusecases "github.com/ambi/idmagic/idmagic/authentication/internal/totp/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfahttp "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/handlers_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

const stepUpTestPassword = "demo-password-1234"

var stepUpUserID = pgstore.ID("user-1")

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func activeTenant(id, displayName string) *tenancydomain.Tenant {
	realm := id
	if id == tenancydomain.DefaultTenantID {
		realm = tenancydomain.DefaultRealm
	}
	return &tenancydomain.Tenant{
		ID: id, Realm: realm, DisplayName: displayName, Status: tenancydomain.TenantStatusActive,
		CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now(),
	}
}

func newStepUpServer(t *testing.T, configure ...func(*authentication.Module)) (*echo.Echo, *pgstore.SessionRepository, *[]spec.DomainEvent) {
	t.Helper()
	ctx := testing_tenant.Default(t.Context())
	now := pgtest.Now()

	db := pgstore.DB(t)
	userRepo := idmanagement.NewPostgresModule(db).UserRepo
	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash(stepUpTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: stepUpUserID, PreferredUsername: "alice", TenantID: tenancydomain.DefaultTenantID,
		PasswordHash: hash, MfaEnrolled: true,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	secret, err := totpusecases.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	mfaRepo := pgstore.NewMfaFactorRepository(t)
	if err := mfaRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: stepUpUserID, Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	tenantRepo := tenancy.NewPostgresModule(db).TenantRepo
	if err := testing_tenant.Put(ctx, tenantRepo, activeTenant(tenancydomain.DefaultTenantID, "Default")); err != nil {
		t.Fatal(err)
	}

	store := pgstore.NewSessionRepository(t)
	sm := sessionusecases.NewSessionManager(store)
	module := authentication.NewPostgresModule(db, nil, idmanagement.UserWriterInTx)
	module.SessionManager, module.AuthnResolver = sm, sm
	module.MfaFactorRepo = mfaRepo
	module.PasswordHasher = hasher
	for _, apply := range configure {
		apply(&module)
	}
	var events []spec.DomainEvent

	e := newModuleServer(&testing_server.Server{
		Emit:       func(ev spec.DomainEvent) { events = append(events, ev) },
		TenantRepo: tenantRepo,
		Module:     module,
		Routes:     authentication.RouteDeps{UserRepo: userRepo},
	})
	return e, store, &events
}

// seedSession は指定した auth_time を持つ有効なセッション (step_up 未実施) を直接書き込み、
// その cookie 値 (session id) を返す。
func seedSession(t *testing.T, store *pgstore.SessionRepository, id string, authTime time.Time) string {
	t.Helper()
	sess := &sessiondomain.LoginSession{
		ID: pgstore.ID(id), TenantID: tenancydomain.DefaultTenantID, UserID: stepUpUserID,
		AuthTime: authTime.Unix(), AMR: []string{"pwd"},
		ACR:       authdomain.DeriveACR([]string{"pwd"}),
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := store.Create(context.Background(), sess); err != nil {
		t.Fatal(err)
	}
	return sess.ID
}

func postAccount(t *testing.T, e *echo.Echo, path, sessionID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return accountRequest(t, e, http.MethodPost, path, sessionID, body)
}

func accountRequest(t *testing.T, e *echo.Echo, method, path, sessionID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set("X-Csrf-Token", "csrf-token-value")
	req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "csrf-token-value"})
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: sessionusecases.SessionCookie, Value: sessionID})
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// Problem Details の type URN (urn:idmagic:error:<code>) から code を取り出す。
func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		return ""
	}
	return strings.TrimPrefix(problem.Type, "urn:idmagic:error:")
}

// 対象表: Authentication の経路のうち step-up が必要な sensitive 操作の全エンドポイント。
// IdManagement が持つメールアドレスの変更は、IdManagement の契約テストが step-up の拒否を確かめる。
var stepUpGatedEndpoints = []struct {
	name   string
	method string
	path   string
}{
	{"change_password", http.MethodPost, "/realms/default/api/auth/change-password"},
	{"totp_enroll_confirm", http.MethodPost, "/realms/default/api/account/v1/mfa/totp/enroll/confirm"},
	{"totp_remove", http.MethodPost, "/realms/default/api/account/v1/mfa/totp/remove"},
	{"revoke_others", http.MethodPost, "/realms/default/api/account/v1/sessions/revoke-others"},
	{"webauthn_remove", http.MethodPost, "/realms/default/api/account/v1/mfa/webauthn/remove"},
	{"recovery_codes_generate", http.MethodPost, "/realms/default/api/account/v1/mfa/recovery-codes/generate"},
	{"recovery_codes_revoke", http.MethodPost, "/realms/default/api/account/v1/mfa/recovery-codes/revoke"},
	{"notification_preferences_update", http.MethodPut, "/realms/default/api/account/v1/notification-preferences"},
	{"link_external_identity", http.MethodPost, "/realms/default/api/account/v1/linked-identities/{provider_id}"},
	{"unlink_external_identity", http.MethodDelete, "/realms/default/api/account/v1/linked-identities/{provider_id}"},
}

func TestStepUpGateBlocksStaleSessionOnAllSensitiveEndpoints(t *testing.T) {
	e, store, _ := newStepUpServer(t)
	stale := seedSession(t, store, "sess-stale", time.Now().Add(-10*time.Minute))
	for _, ep := range stepUpGatedEndpoints {
		rec := accountRequest(t, e, ep.method, ep.path, stale, map[string]any{})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: status=%d body=%s, want 403", ep.name, rec.Code, rec.Body.String())
		}
		if code := errorCode(t, rec); code != "step_up_required" {
			t.Fatalf("%s: error=%q, want step_up_required", ep.name, code)
		}
	}
}

func TestStepUpGateAllowsFreshSession(t *testing.T) {
	e, store, _ := newStepUpServer(t)
	fresh := seedSession(t, store, "sess-fresh", time.Now())
	for _, ep := range stepUpGatedEndpoints {
		rec := accountRequest(t, e, ep.method, ep.path, fresh, map[string]any{})
		// gate を通過するので step_up_required にはならない (以降の検証で別エラーや成功になる)。
		if code := errorCode(t, rec); code == "step_up_required" {
			t.Fatalf("%s: fresh session blocked by step-up (status=%d)", ep.name, rec.Code)
		}
	}
}

func TestStepUpStartReturnsAvailableMethods(t *testing.T) {
	e, store, _ := newStepUpServer(t)
	fresh := seedSession(t, store, "sess-fresh", time.Now())
	rec := postAccount(t, e, "/realms/default/api/account/v1/step-up/start", fresh, map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body mfahttp.StepUpStartResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Methods) != 2 || body.Methods[0] != "password" || body.Methods[1] != "totp" {
		t.Fatalf("methods=%v, want [password totp]", body.Methods)
	}
}

func TestStepUpCompleteFlipsGateForStaleSession(t *testing.T) {
	e, store, events := newStepUpServer(t)
	stale := seedSession(t, store, "sess-stale", time.Now().Add(-10*time.Minute))

	// 1. stale なので gate に弾かれる。
	rec := postAccount(t, e, "/realms/default/api/account/v1/mfa/totp/remove", stale, map[string]any{"code": "000000"})
	if code := errorCode(t, rec); code != "step_up_required" {
		t.Fatalf("precondition: error=%q, want step_up_required", code)
	}

	// 2. パスワードで step-up を成立させる。
	rec = postAccount(t, e, "/realms/default/api/account/v1/step-up/complete", stale,
		map[string]any{"method": "password", "password": stepUpTestPassword})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("complete: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. 同一セッションで gate を通過し、step-up 由来ではないエラー (不正コード) に進む。
	rec = postAccount(t, e, "/realms/default/api/account/v1/mfa/totp/remove", stale, map[string]any{"code": "000000"})
	if code := errorCode(t, rec); code == "step_up_required" {
		t.Fatalf("gate did not flip after step-up: status=%d", rec.Code)
	}

	// StepUpCompleted が記録されている。
	found := false
	for _, ev := range *events {
		if c, ok := ev.(*authdomain.StepUpCompleted); ok && c.Method == "password" {
			found = true
		}
	}
	if !found {
		t.Fatal("StepUpCompleted not emitted")
	}
}

//spec:covers EX-AUTHENTICATION-039-01: 誤ったパスワードは 403 step_up_failed で拒否され、同じセッションで機微操作は引き続き拒否される。
func TestStepUpCompleteWrongPasswordFails(t *testing.T) {
	e, store, _ := newStepUpServer(t)
	stale := seedSession(t, store, "sess-stale", time.Now().Add(-10*time.Minute))
	rec := postAccount(t, e, "/realms/default/api/account/v1/step-up/complete", stale,
		map[string]any{"method": "password", "password": "wrong"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "step_up_failed" {
		t.Fatalf("error=%q, want step_up_failed", code)
	}
	rec = postAccount(t, e, "/realms/default/api/account/v1/mfa/totp/remove", stale, map[string]any{"code": "000000"})
	if rec.Code != http.StatusForbidden || errorCode(t, rec) != "step_up_required" {
		t.Fatalf("after refused step-up: status=%d body=%s", rec.Code, rec.Body)
	}
}

// パスキーを登録していない利用者のチャレンジの要求は、ログインと同じ 404 の webauthn_not_enrolled で拒否する。
func TestStepUpWebAuthnChallengeRejectsUserWithoutPasskey(t *testing.T) {
	rp, err := authentication.NewWebAuthn("idp.test", "idmagic", []string{"http://idp.test"})
	if err != nil {
		t.Fatal(err)
	}
	e, store, _ := newStepUpServer(t, func(module *authentication.Module) { module.WebAuthnRP = rp })
	session := seedSession(t, store, "sess-no-passkey", time.Now())
	rec := postAccount(t, e, "/realms/default/api/account/v1/step-up/webauthn/challenge", session, map[string]any{})
	if rec.Code != http.StatusNotFound || errorCode(t, rec) != "webauthn_not_enrolled" {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
