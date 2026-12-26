package handlers_http_test

// 必須のパスワードの変更を終えるまでサインインが完了しないこと (REQ-AUTHENTICATION-051) を、
// return_to を指定した直接のログインで確かめる。認可要求を続ける経路は組み立て地点のテストが確かめる。

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
)

func newGatedServer(t *testing.T) *passwordExpiryServer {
	t.Helper()
	server := newPasswordExpiryServer(t, passwordExpiryOptions{maxAgeDays: 90, passwordChangedDaysAgo: 91})
	if result := server.login(t); result["next"] != expiryGatePath {
		t.Fatalf("login result=%+v, want the change_password gate", result)
	}
	return server
}

//spec:covers REQ-AUTHENTICATION-051: 必須の変更を待つセッションは本人の API に届かず、変更を終えた同じセッションで届くようになること。
//verify:operation ChangeRequiredPassword: 200 と中断した画面への戻り先、変更後のセッションの完了
func TestRequiredPasswordChangeHoldsTheSessionUntilItIsDone(t *testing.T) {
	t.Parallel()
	server := newGatedServer(t)

	if status := server.accountStatus(t); status != http.StatusUnauthorized {
		t.Fatalf("account status before the change=%d, want 401", status)
	}
	if status, body := server.requiredChange(t, expiryTestPassword, "fresh-required-password-1"); status != http.StatusOK || body["redirect_to"] != expiryTestReturnTo {
		t.Fatalf("required change status=%d body=%v", status, body)
	}
	if status := server.accountStatus(t); status != http.StatusOK {
		t.Fatalf("account status after the change=%d, want 200", status)
	}
}

//spec:covers REQ-AUTHENTICATION-051: 拒否した変更がパスワードも保留も変えず、続けて正しく変更できること。
//verify:operation ChangeRequiredPassword: 現在のパスワードの不一致の 403、ポリシー違反と再利用の 422、入力不足の 400
func TestRefusedRequiredPasswordChangeKeepsTheSessionPending(t *testing.T) {
	t.Parallel()
	server := newGatedServer(t)
	for name, tc := range map[string]struct {
		current, replacement, problem string
		status                        int
	}{
		"wrong current password": {"not-the-password-0000", "fresh-required-password-2", "access_denied", http.StatusForbidden},
		"policy violation":       {expiryTestPassword, "short", "password_policy", http.StatusUnprocessableEntity},
		"reused password":        {expiryTestPassword, expiryTestPassword, "password_reuse", http.StatusUnprocessableEntity},
		"missing password":       {expiryTestPassword, "", "invalid_request", http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			status, body := server.requiredChange(t, tc.current, tc.replacement)
			if status != tc.status || body["type"] != "urn:idmagic:error:"+tc.problem {
				t.Fatalf("status=%d body=%v, want %d %s", status, body, tc.status, tc.problem)
			}
			if got := server.accountStatus(t); got != http.StatusUnauthorized {
				t.Fatalf("account status=%d, want 401: a refused change completed the sign-in", got)
			}
			if ok, err := testing_passwords.NewHasher().Verify(expiryTestPassword, server.alice(t).PasswordHash); err != nil || !ok {
				t.Fatalf("a refused change replaced the password: ok=%v err=%v", ok, err)
			}
		})
	}
	if status, body := server.requiredChange(t, expiryTestPassword, "fresh-required-password-2"); status != http.StatusOK {
		t.Fatalf("status=%d body=%v, want 200 after the refusals", status, body)
	}
}

// ステップアップを求めない API なので、完了したセッションに使わせると REQ-AUTHENTICATION-010 の
// ステップアップの条件を避けられる。
//
//spec:covers REQ-AUTHENTICATION-051: 変更を待っていないセッションからの必須の変更を拒否し、パスワードを変えないこと。
//verify:operation ChangeRequiredPassword: 保留中でないセッションの 401
func TestRequiredPasswordChangeRefusesASessionThatIsNotWaiting(t *testing.T) {
	t.Parallel()
	server := newPasswordExpiryServer(t, passwordExpiryOptions{passwordChangedDaysAgo: 1})
	refuse := func(name string) {
		t.Helper()
		status, body := server.requiredChange(t, expiryTestPassword, "fresh-required-password-3")
		if status != http.StatusUnauthorized || body["type"] != "urn:idmagic:error:authentication_required" {
			t.Fatalf("%s: status=%d body=%v, want 401 authentication_required", name, status, body)
		}
	}
	refuse("no session")
	if result := server.login(t); result["redirect_to"] != expiryTestReturnTo {
		t.Fatalf("login result=%+v, want completion", result)
	}
	refuse("completed session")
	if ok, err := testing_passwords.NewHasher().Verify(expiryTestPassword, server.alice(t).PasswordHash); err != nil || !ok {
		t.Fatalf("the refused change replaced the password: ok=%v err=%v", ok, err)
	}
}

//verify:operation ChangeRequiredPassword: CSRF 拒否の 403 Problem Details
func TestRequiredPasswordChangeRefusesCSRF(t *testing.T) {
	t.Parallel()
	server := newGatedServer(t)
	response := server.post(t, "/realms/default/api/auth/required-password-change", "forged", map[string]string{
		"current_password": expiryTestPassword, "new_password": "fresh-required-password-4", "return_to": expiryTestReturnTo,
	})
	defer response.Body.Close()
	var problem map[string]any
	if err := json.NewDecoder(response.Body).Decode(&problem); err != nil || response.StatusCode != http.StatusForbidden || problem["type"] != "urn:idmagic:error:csrf_failed" {
		t.Fatalf("status=%d problem=%v err=%v, want 403 csrf_failed", response.StatusCode, problem, err)
	}
	if got := server.accountStatus(t); got != http.StatusUnauthorized {
		t.Fatalf("account status=%d, want 401", got)
	}
}

//spec:covers REQ-AUTHENTICATION-051: パスワードの資格情報を持たない User は、update_password を持っていてもサインインを完了すること。
func TestUpdatePasswordDoesNotHoldAUserWithoutAPassword(t *testing.T) {
	t.Parallel()
	server := newTdServer(t, tdOptions{totpSecret: tdSecret})
	client := server.browser(t)
	requireTOTP(t, server.login(t, client, tdPassword))

	// 照合の後に管理者がパスワードを消し、必須操作を付けた状態にする。
	user, err := server.users.FindBySub(t.Context(), "user_alice")
	if err != nil || user == nil {
		t.Fatalf("load user: %v %v", user, err)
	}
	user.PasswordHash = ""
	user.Lifecycle.RequiredActions = []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword}
	if err := server.users.Save(t.Context(), user); err != nil {
		t.Fatal(err)
	}
	code, err := authentication.GenerateTOTP(tdSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	status, flow, _ := server.post(t, client, "/api/auth/totp", server.csrf(t, client), map[string]string{"code": code, "return_to": tdReturnTo})
	if status != http.StatusOK {
		t.Fatalf("totp status=%d, want 200", status)
	}
	requireDone(t, flow)
}
