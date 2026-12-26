package handlers_http_test

// ブラウザーのログイン、第二要素、パスワード変更とアカウント文脈を、Authentication の経路だけで
// 観測する。ログインは return_to を指定した直接のログインで行う。認可要求を続けるログインと、
// ログインの状態が OAuth2 の transaction 応答へ現れることは、組み立て地点のテストが確かめる。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// requireProblem は、応答が code の Problem Details であることを確かめ、本文を返す。
func requireProblem(t *testing.T, response tdResponse, status int, code string) map[string]any {
	t.Helper()
	var body map[string]any
	if response.status != status || response.header.Get("Content-Type") != "application/problem+json" ||
		json.Unmarshal(response.body, &body) != nil || body["type"] != "urn:idmagic:error:"+code {
		t.Fatalf("status=%d headers=%v body=%s, want %d %s", response.status, response.header, response.body, status, code)
	}
	return body
}

// requireNotAuthenticated は、client のセッションでアカウント文脈を読めないことを確かめる。
func (s *tdServer) requireNotAuthenticated(t *testing.T, client *http.Client) {
	t.Helper()
	requireProblem(t, s.send(t, client, http.MethodGet, "/api/auth/account", nil, nil),
		http.StatusUnauthorized, "authentication_required")
}

// requirePasswordStillSignsIn は、拒否された変更の後も password でログインできることを確かめる。
// 拒否を書いたうえで保存も続ける実装は、応答だけを読むテストを素通りする。
func (s *tdServer) requirePasswordStillSignsIn(t *testing.T, password string) {
	t.Helper()
	requireDone(t, s.login(t, s.browser(t), password))
}

func TestBrowserAPIPostRejectsMissingCSRF(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	client := server.browser(t)
	server.csrf(t, client)

	requireProblem(t, server.send(t, client, http.MethodPost, "/api/auth/login",
		map[string]string{"Origin": tdIssuer},
		map[string]string{"username": tdUsername, "password": tdPassword, "return_to": tdReturnTo},
	), http.StatusForbidden, "csrf_failed")
	server.requireNotAuthenticated(t, client)
}

func TestBrowserAPIPostRejectsForeignOrigin(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	client := server.browser(t)

	refused := server.send(t, client, http.MethodPost, "/api/auth/login",
		map[string]string{"Origin": "https://attacker.example", "X-Csrf-Token": server.csrf(t, client)},
		map[string]string{"username": tdUsername, "password": tdPassword, "return_to": tdReturnTo},
	)
	if refused.status != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", refused.status, refused.body)
	}
	server.requireNotAuthenticated(t, client)
}

//verify:operation SubmitBrowserLogin: CSRF 拒否の 403 Problem Details
//verify:operation SubmitBrowserTotp: CSRF 拒否の 403 Problem Details
//verify:operation StartBrowserMfaEnrollment: CSRF 拒否の 403 Problem Details
//verify:operation ConfirmBrowserMfaEnrollment: CSRF 拒否の 403 Problem Details
func TestBrowserWriteHTTPContractsRefuseCSRF(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{totpSecret: tdSecret})
	client := server.browser(t)
	for _, path := range []string{
		"/api/auth/login", "/api/auth/totp",
		"/api/auth/mfa/enrollment/totp/start", "/api/auth/mfa/enrollment/totp/confirm",
	} {
		t.Run(path, func(t *testing.T) {
			refused := server.send(t, client, http.MethodPost, path, map[string]string{"Origin": tdIssuer}, map[string]string{})
			problem := requireProblem(t, refused, http.StatusForbidden, "csrf_failed")
			if problem["status"] != float64(http.StatusForbidden) || problem["detail"] == nil || problem["detail"] == "" {
				t.Fatalf("problem=%v, want the status and a detail", problem)
			}
			if tdFindCookie(refused.cookies, authentication.SessionCookie) != nil {
				t.Fatal("refused browser write issued a session cookie")
			}
		})
	}
}

func TestLoginWithUpdatePasswordActionRedirectsToChangePassword(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	user, err := server.users.FindBySub(t.Context(), "user_alice")
	if err != nil || user == nil {
		t.Fatalf("seed user lookup: user=%v err=%v", user, err)
	}
	user.Lifecycle.RequiredActions = []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword}
	if err := server.users.Save(t.Context(), user); err != nil {
		t.Fatal(err)
	}

	// return_to へは完了させず、change-password 画面へ進ませる。
	flow := server.login(t, server.browser(t), tdPassword)
	if flow.RedirectTo != "" || !strings.Contains(flow.Next, "/change_password?return_to=") {
		t.Fatalf("flow=%+v, want the change-password step without completion", flow)
	}

	updated, err := server.users.FindBySub(t.Context(), "user_alice")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Lifecycle.LastLoginAt == nil {
		t.Fatal("last_login_at was not recorded on login")
	}
}

func TestDirectAdminLoginWithEnrolledTOTPReturnsToRequestedPage(t *testing.T) {
	t.Parallel()
	// 第二要素を登録していても、ポリシーが MFA を要求しなければパスワードだけで完了する。
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, passwordOnly: true})
	requireDone(t, server.login(t, server.browser(t), tdPassword))
}

//spec:covers REQ-AUTHENTICATION-017: 誤った TOTP のコードが AuthenticationFailed ではなく factorType=totp の MfaChallengeFailed を残し、続く正しいコードが MfaChallengeSucceeded と UserAuthenticated を残すことを固定する。
func TestTOTPSecondFactorRecordsChallengeOutcome(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{totpSecret: tdSecret})
	client := server.browser(t)
	requireTOTP(t, server.login(t, client, tdPassword))
	csrf := server.csrf(t, client)

	status, _, _ := server.post(t, client, "/api/auth/totp", csrf, map[string]string{"code": "000000", "return_to": tdReturnTo})
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong TOTP status=%d, want 401", status)
	}
	if failed := emittedOf[*authdomain.AuthenticationFailed](server); len(failed) != 0 {
		t.Fatalf("AuthenticationFailed = %+v, want none for a second-factor failure", failed)
	}
	failed := emittedOf[*authdomain.MfaChallengeFailed](server)
	if len(failed) != 1 || failed[0].UserID != "user_alice" || failed[0].FactorType != spec.MfaFactorTOTP || failed[0].SessionID == "" {
		t.Fatalf("MfaChallengeFailed = %+v, want one totp failure for user_alice", failed)
	}

	code, err := authentication.GenerateTOTP(tdSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	status, flow, _ := server.post(t, client, "/api/auth/totp", csrf, map[string]string{"code": code, "return_to": tdReturnTo})
	if status != http.StatusOK {
		t.Fatalf("TOTP status=%d, want 200", status)
	}
	requireDone(t, flow)
	succeeded := emittedOf[*authdomain.MfaChallengeSucceeded](server)
	if len(succeeded) != 1 || succeeded[0].UserID != "user_alice" || succeeded[0].FactorType != spec.MfaFactorTOTP {
		t.Fatalf("MfaChallengeSucceeded = %+v, want one totp success for user_alice", succeeded)
	}
	if !server.emitted("UserAuthenticated") {
		t.Fatal("UserAuthenticated was not emitted after the second factor")
	}
}

//spec:covers REQ-AUTHENTICATION-040: 検証できない WebAuthn のアサーションが 401 で拒否され、AuthenticationFailed ではなく factorType=webauthn の MfaChallengeFailed を残すことを固定する。
func TestWebAuthnSecondFactorFailureRecordsChallengeFailed(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{totpSecret: tdSecret, webAuthn: true})
	client := server.browser(t)
	requireTOTP(t, server.login(t, client, tdPassword))

	status, _, _ := server.post(t, client, "/api/auth/webauthn", server.csrf(t, client),
		map[string]any{"assertion": map[string]string{"id": "forged"}, "return_to": tdReturnTo})
	if status != http.StatusUnauthorized {
		t.Fatalf("forged assertion status=%d, want 401", status)
	}
	if failed := emittedOf[*authdomain.AuthenticationFailed](server); len(failed) != 0 {
		t.Fatalf("AuthenticationFailed = %+v, want none for a second-factor failure", failed)
	}
	failed := emittedOf[*authdomain.MfaChallengeFailed](server)
	if len(failed) != 1 || failed[0].UserID != "user_alice" || failed[0].FactorType != spec.MfaFactorWebAuthn {
		t.Fatalf("MfaChallengeFailed = %+v, want one webauthn failure for user_alice", failed)
	}
}

//spec:covers REQ-AUTHENTICATION-010, EX-AUTHENTICATION-010-03: 直近の履歴に一致する新しいパスワードが password_reuse で拒否されることを HTTP の境界で固定する。変更そのものが成立することは対照として先に置く。
func TestChangePasswordUpdatesCredentialsAndRejectsReuse(t *testing.T) {
	t.Parallel()
	const replacement = "fresh-pass-9182"
	server := newTdServer(t, tdOptions{passwordOnly: true})
	client := server.browser(t)
	requireDone(t, server.login(t, client, tdPassword))
	server.postNoContent(t, client, "/api/auth/change-password", server.csrf(t, client),
		map[string]string{"current_password": tdPassword, "new_password": replacement})

	requireDone(t, server.login(t, client, replacement))
	reused := server.send(t, client, http.MethodPost, "/api/auth/change-password",
		map[string]string{"Origin": tdIssuer, "X-Csrf-Token": server.csrf(t, client)},
		map[string]string{"current_password": replacement, "new_password": tdPassword})
	requireProblem(t, reused, http.StatusUnprocessableEntity, "password_reuse")
	server.requirePasswordStillSignsIn(t, replacement)
}

//spec:covers REQ-AUTHENTICATION-010, EX-AUTHENTICATION-010-02: 12 文字未満の新しいパスワードが違反つきで拒否され、保存されたパスワードが変わらないことを HTTP の境界で固定する。
func TestChangePasswordReturnsViolationsForPolicyError(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	client := server.browser(t)
	requireDone(t, server.login(t, client, tdPassword))

	refused := server.send(t, client, http.MethodPost, "/api/auth/change-password",
		map[string]string{"Origin": tdIssuer, "X-Csrf-Token": server.csrf(t, client)},
		map[string]string{"current_password": tdPassword, "new_password": "short"})
	problem := requireProblem(t, refused, http.StatusUnprocessableEntity, "password_policy")
	if violations, _ := problem["violations"].([]any); !slices.Contains(violations, any("too_short")) {
		t.Fatalf("violations=%v, want to include too_short", problem["violations"])
	}
	server.requirePasswordStillSignsIn(t, tdPassword)
}

func TestAccountContextRequiresAuthenticatedSession(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	server.requireNotAuthenticated(t, server.browser(t))
}

func TestAccountContextReturnsCSRFTokenForAuthenticatedSession(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	client := server.browser(t)
	requireDone(t, server.login(t, client, tdPassword))

	var account struct {
		CSRFToken         string `json:"csrf_token"`
		ID                string `json:"id"`
		PreferredUsername string `json:"preferred_username"`
	}
	server.getJSON(t, client, "/api/auth/account", &account)
	if account.CSRFToken == "" || account.ID != "user_alice" || account.PreferredUsername != tdUsername {
		t.Fatalf("account=%+v, want a CSRF token and alice", account)
	}
}

// サーバー側の署名鍵やセッションが失われた後に、ブラウザーが古いアクセストークンを提示し続ける状況を
// 模す。SPA が保持したトークンを捨てて再認可へ切り替えられるよう、RFC 6750 の 401 invalid_token を返す。
// 検証できないトークンを OAuth2 が無効と判定することは OAuth2 のテストが確かめる。
func TestAccountContextRejectsStaleBearerToken(t *testing.T) {
	t.Parallel()
	e := newModuleServer(&testing_server.Server{Identities: testing_http.NewIdentities()})
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/auth/account", http.NoBody)
	request.Header.Set("Authorization", "Bearer stale.access.token")
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)

	authContractProblem(t, response, http.StatusUnauthorized, "invalid_token")
	want := `Bearer error="invalid_token", resource_metadata="` + tdIssuer + `/realms/default/.well-known/oauth-protected-resource"`
	if got := response.Header().Get("WWW-Authenticate"); got != want {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, want)
	}
}

// この拒否の効果は「セッションが使えないまま」なので、応答の種別だけでは足りない。
// 拒否のあとに保護リソースへもう一度入り、それでも通らないことまで読む。新規ログインの
// 側も同じで、401 を書いたうえでセッションを張る実装は応答だけでは見分けられない。
//
//spec:covers REQ-AUTHENTICATION-009, EX-AUTHENTICATION-009-01: 無効なユーザーは新規ログインも既存セッションも拒否される。
func TestDisabledUserLoginAndExistingSessionAreRejected(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{passwordOnly: true})
	client := server.browser(t)
	requireDone(t, server.login(t, client, tdPassword))
	var account map[string]any
	server.getJSON(t, client, "/api/auth/account", &account)

	user, err := server.users.FindBySub(t.Context(), "user_alice")
	if err != nil || user == nil {
		t.Fatalf("seed lookup: user=%v err=%v", user, err)
	}
	now := time.Now().UTC()
	user.Lifecycle.Status = idmdomain.UserStatusDisabled
	user.Lifecycle.StatusChangedAt = &now
	if err := server.users.Save(t.Context(), user); err != nil {
		t.Fatalf("disable: %v", err)
	}
	server.requireNotAuthenticated(t, client)

	refused := server.send(t, client, http.MethodPost, "/api/auth/login",
		map[string]string{"Origin": tdIssuer, "X-Csrf-Token": server.csrf(t, client)},
		map[string]string{"username": tdUsername, "password": tdPassword, "return_to": tdReturnTo})
	requireProblem(t, refused, http.StatusUnauthorized, "invalid_credentials")
	if session := tdFindCookie(refused.cookies, authentication.SessionCookie); session != nil {
		t.Fatalf("拒否されたログインがセッション Cookie を発行した: %+v", session)
	}
	// Cookie jar は無効化前のセッションを持ったままなので、既存のセッションも使えないままだと分かる。
	server.requireNotAuthenticated(t, client)
}
