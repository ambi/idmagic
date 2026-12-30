package handlers_http_test

// 第二要素を待つログインセッションに対する、ブラウザーの WebAuthn と復旧コードの API を、
// Authentication の経路だけで観測する。復旧コードで成立した第二要素が、次の認可要求の MFA の要求を
// 満たすことは、OAuth2 と結線した組み立て地点のテストが確かめる。

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/fxamacker/cbor/v2"
	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const secondFactorReturnTo = "/realms/default/admin"

// secondFactorServer は、パスワードの照合を終えて第二要素を待つログインセッションを 1 つ持つ、
// Authentication の経路だけのサーバーである。
type secondFactorServer struct {
	e         *echo.Echo
	ctx       context.Context
	module    authentication.Module
	sessionID string
	cookie    *http.Cookie
}

func newSecondFactorServer(t *testing.T) *secondFactorServer {
	t.Helper()
	ctx := testing_tenant.Default(t.Context())
	now := time.Now().UTC()
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(ctx, users, &userdomain.User{
		ID: pgstore.ID("user_alice"), PreferredUsername: "alice",
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	rp, err := authentication.NewWebAuthn("localhost", "Contract", []string{"http://localhost"})
	if err != nil {
		t.Fatal(err)
	}
	postgres := newPostgresAuthentication(t)
	module := authentication.Module{
		SessionStore:           postgres.SessionStore,
		MfaFactorRepo:          postgres.MfaFactorRepo,
		RecoveryCodeRepo:       postgres.RecoveryCodeRepo,
		PasswordHasher:         testing_passwords.NewHasher(),
		WebAuthnRP:             rp,
		WebAuthnCredentialRepo: postgres.WebAuthnCredentialRepo,
		WebAuthnSessionStore:   postgres.WebAuthnSessionStore,
	}
	module.SessionManager = module.NewSessionManager()
	pending, err := module.SessionManager.CreateWithPending(ctx, pgstore.ID("user_alice"), []string{authdomain.AMRPassword}, now, true)
	if err != nil {
		t.Fatal(err)
	}
	return &secondFactorServer{
		e: newModuleServer(&testing_server.Server{
			Module: module, Routes: authentication.RouteDeps{UserRepo: users},
		}),
		ctx: ctx, module: module, sessionID: pending.SessionID,
		cookie: &http.Cookie{Name: authentication.SessionCookie, Value: pending.SessionID},
	}
}

func (s *secondFactorServer) post(t *testing.T, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return postBrowserAuth(s.e, path, string(raw), s.cookie)
}

// session は、保存されているログインセッションを返す。
func (s *secondFactorServer) session(t *testing.T) *sessiondomain.LoginSession {
	t.Helper()
	stored, err := s.module.SessionStore.Find(s.ctx, s.sessionID, time.Now().UTC())
	if err != nil || stored == nil {
		t.Fatalf("session=%v err=%v", stored, err)
	}
	return stored
}

//verify:operation StartBrowserWebAuthn: challenge と署名済み assertion の 200 JSON 応答、session の MFA と sign count、および CSRF の拒否
//verify:operation SubmitBrowserWebAuthn: challenge と署名済み assertion の 200 JSON 応答、session の MFA と sign count、および CSRF の拒否
func TestBrowserWebAuthnHTTPContractsVerifyAssertionAndCompletePendingSession(t *testing.T) {
	server := newSecondFactorServer(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:65]})
	if err != nil {
		t.Fatal(err)
	}
	id := base64.RawURLEncoding.EncodeToString([]byte("browser-contract-credential"))
	if err := server.module.WebAuthnCredentialRepo.Create(server.ctx, &webauthndomain.WebAuthnCredential{
		CredentialID: id, UserID: pgstore.ID("user_alice"), PublicKey: base64.RawURLEncoding.EncodeToString(publicKey),
		SignCount: 7, CreatedAt: time.Now().UTC(), Transports: []string{"internal"},
	}); err != nil {
		t.Fatal(err)
	}

	_, csrfCookie := testing_server.CSRF()
	for _, path := range []string{"/api/auth/webauthn/challenge", "/api/auth/webauthn"} {
		request := httptest.NewRequest(http.MethodPost, "/realms/default"+path, strings.NewReader("{}"))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", testing_server.DefaultIssuer)
		request.AddCookie(server.cookie)
		request.AddCookie(csrfCookie)
		refused := httptest.NewRecorder()
		server.e.ServeHTTP(refused, request)
		authContractProblem(t, refused, http.StatusForbidden, "csrf_failed")
	}

	challengeResponse := authContractJSON(t, server.post(t, "/api/auth/webauthn/challenge", map[string]any{}), http.StatusOK)
	options := challengeResponse["publicKey"].(map[string]any)
	challenge := options["challenge"].(string)
	decoded, err := base64.RawURLEncoding.DecodeString(challenge)
	if err != nil || len(decoded) != 32 || options["rpId"] != "localhost" || options["userVerification"] != "preferred" {
		t.Fatalf("assertion options=%v err=%v", options, err)
	}
	allowed := options["allowCredentials"].([]any)
	if len(allowed) != 1 || allowed[0].(map[string]any)["id"] != id || allowed[0].(map[string]any)["type"] != "public-key" {
		t.Fatalf("allowCredentials=%v", allowed)
	}
	clientData, err := json.Marshal(map[string]any{"type": "webauthn.get", "challenge": challenge, "origin": "http://localhost", "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	rpHash := sha256.Sum256([]byte("localhost"))
	authData := append([]byte{}, rpHash[:]...)
	authData = append(authData, 0x05) // UP と UV。
	authData = binary.BigEndian.AppendUint32(authData, 8)
	clientHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(append([]byte{}, authData...), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	assertion := map[string]any{
		"id": id, "rawId": id, "type": "public-key",
		"response": map[string]string{
			"clientDataJSON": base64.RawURLEncoding.EncodeToString(clientData), "authenticatorData": base64.RawURLEncoding.EncodeToString(authData),
			"signature": base64.RawURLEncoding.EncodeToString(signature), "userHandle": base64.RawURLEncoding.EncodeToString([]byte(pgstore.ID("user_alice"))),
		},
	}
	completed := authContractJSON(t, server.post(t, "/api/auth/webauthn",
		map[string]any{"assertion": assertion, "return_to": secondFactorReturnTo}), http.StatusOK)
	if completed["redirect_to"] != secondFactorReturnTo {
		t.Fatalf("completed=%v", completed)
	}
	if stored := server.session(t); stored.AuthenticationPending || stored.ACR != "urn:idmagic:acr:mfa" || !slices.Contains(stored.AMR, "webauthn") {
		t.Fatalf("completed session=%+v", stored)
	}
	saved, err := server.module.WebAuthnCredentialRepo.ListBySub(server.ctx, pgstore.ID("user_alice"))
	if err != nil || len(saved) != 1 || saved[0].SignCount != 8 || saved[0].LastUsedAt == nil {
		t.Fatalf("saved credentials=%v err=%v", saved, err)
	}
}

// 拒否が何も動かしていない。戻り値の 401 だけを観測すると、amr を先に書いてから拒否を
// 返す実装と区別が付かない。
//
//spec:covers REQ-AUTHENTICATION-036 / EX-AUTHENTICATION-036-02: 誤った復旧コードは拒否され、そのセッションの amr と acr は変わらず、第二要素を待つ状態のままになる。
//verify:operation SubmitBrowserRecoveryCode: 401 invalid_recovery_code と session の pending の維持
func TestWrongRecoveryCodeLeavesTheSessionPending_REQ_AUTHENTICATION_036(t *testing.T) {
	server := newSecondFactorServer(t)
	codeHash, err := server.module.PasswordHasher.Hash("abcdefghij")
	if err != nil {
		t.Fatal(err)
	}
	if err := server.module.RecoveryCodeRepo.ReplaceAll(server.ctx, pgstore.ID("user_alice"), []*recoverydomain.RecoveryCode{{
		UserID: pgstore.ID("user_alice"), CodeHash: codeHash, GeneratedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatal(err)
	}

	refused := server.post(t, "/api/auth/recovery-code",
		map[string]string{"code": "zzzz-zzzz-zz", "return_to": secondFactorReturnTo})
	authContractProblem(t, refused, http.StatusUnauthorized, "invalid_recovery_code")
	stored := server.session(t)
	if slices.Contains(stored.AMR, authdomain.AMRRecoveryCode) || stored.ACR == "urn:idmagic:acr:mfa" || !stored.AuthenticationPending {
		t.Fatalf("the refused code changed the session: %+v", stored)
	}

	// 対照: 同じセッションで正しいコードなら通る。拒否の理由がコードだと示す。
	accepted := server.post(t, "/api/auth/recovery-code",
		map[string]string{"code": "abcd-efgh-ij", "return_to": secondFactorReturnTo})
	if accepted.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 正しい復旧コードの status=%d body=%s", accepted.Code, accepted.Body.String())
	}
}
