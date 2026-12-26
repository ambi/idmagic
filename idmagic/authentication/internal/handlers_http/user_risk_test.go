package handlers_http_test

// 利用者のリスクの検出、解消、管理者の参照と解除を、Authentication の経路だけで確かめる。
// 道具はサインインのリスクのテストと共有する。

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/actiontoken"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const (
	userRiskPath        = "/realms/default/api/admin/v1/users/" + riskTestUserID + "/risk"
	userRiskNewPassword = "Fresh-Password-After-A-Leak-9"
)

type userRiskBody struct {
	Level     string   `json:"level"`
	Reasons   []string `json:"reasons"`
	UpdatedAt string   `json:"updated_at"`
}

// highUserRiskRule は、利用者のリスクが高なら第二要素の後にパスワードの変更を求める規則である。
func highUserRiskRule() policydomain.SignInRule {
	minimum := policydomain.SignInRiskHigh
	return policydomain.SignInRule{
		RuleID: "user-risk", Name: "Risky user", Enabled: true,
		Condition:             policydomain.AccessCondition{MinUserRisk: &minimum},
		RequiredAuthn:         policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		RequirePasswordChange: true,
	}
}

func (b *riskBrowser) userRisk(t *testing.T) userRiskBody {
	t.Helper()
	response, err := b.client.Get(b.server.url + userRiskPath)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body userRiskBody
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil || response.StatusCode != http.StatusOK || body.Reasons == nil {
		t.Fatalf("user risk = %d %+v err=%v", response.StatusCode, body, err)
	}
	return body
}

func (b *riskBrowser) wantUserRisk(t *testing.T, level string, reasons ...string) {
	t.Helper()
	got := b.userRisk(t)
	if got.Level != level || !slices.Equal(got.Reasons, reasons) || (got.UpdatedAt == "") != (level == "none") {
		t.Fatalf("user risk = %+v, want %s %v", got, level, reasons)
	}
}

func (b *riskBrowser) submitTOTP(t *testing.T) map[string]string {
	t.Helper()
	code, err := authentication.GenerateTOTP(riskTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	_, _, got := b.post(t, "/realms/default/api/auth/totp", map[string]string{"code": code, "return_to": riskTestReturnTo})
	return got
}

//spec:covers REQ-AUTHENTICATION-052: 漏洩したパスワードでの認証の成功は利用者のリスクを高にして UserRiskRaised を一度だけ発行し、失敗した認証と漏洩していないパスワードでは変えない。
//spec:covers REQ-APPLICATION-016: 利用者のリスクの規則は、漏洩を見つけたそのサインインから、第二要素の後にパスワードの変更を求める。
//spec:covers REQ-AUTHENTICATION-053: 第二要素を伴う変更で利用者のリスクを解消し、次のサインインは変更を求めない。
//verify:operation GetUserRisk: 水準、理由、更新時刻の JSON 応答
func TestLeakedPasswordIsRemediatedByAChangeAfterTheSecondFactor(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{
		totpSecret: riskTestSecret, leaked: riskTestPassword, rules: []policydomain.SignInRule{highUserRiskRule()},
	})
	admin := server.adminBrowser(t)
	browser := server.browserAt(t, "203.0.113.10")
	browser.login(t, "wrong-password")
	admin.wantUserRisk(t, "none")

	for range 2 {
		if _, _, got := browser.login(t, riskTestPassword); !strings.HasPrefix(got["next"], "/realms/default/totp") {
			t.Fatalf("sign-in with a leaked password = %v, want the second factor", got)
		}
	}
	admin.wantUserRisk(t, "high", "leaked_credentials")
	raised := riskEvents[*authdomain.UserRiskRaised](server)
	if len(raised) != 1 || raised[0].UserID != riskTestUserID || raised[0].RiskLevel != "high" ||
		!slices.Equal(raised[0].RiskReasons, []string{"leaked_credentials"}) {
		t.Fatalf("UserRiskRaised = %+v, want one", raised)
	}

	if got := browser.submitTOTP(t); !strings.HasPrefix(got["next"], "/realms/default/change_password") {
		t.Fatalf("after TOTP = %v, want the password change", got)
	}
	if _, _, got := browser.post(t, "/realms/default/api/auth/required-password-change", map[string]string{
		"current_password": riskTestPassword, "new_password": userRiskNewPassword, "return_to": riskTestReturnTo,
	}); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("after the change = %v, want completion", got)
	}
	admin.wantUserRisk(t, "none")
	cleared := riskEvents[*authdomain.UserRiskCleared](server)
	if len(cleared) != 1 || cleared[0].Remediation != "password_change" || cleared[0].PreviousRiskLevel != "high" || cleared[0].ActorUserID != riskTestUserID {
		t.Fatalf("UserRiskCleared = %+v, want one by the password change", cleared)
	}
	if _, _, got := browser.login(t, userRiskNewPassword); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("next sign-in = %v, want completion", got)
	}
}

//spec:covers REQ-APPLICATION-016: 第二要素のない利用者を 403 で拒否し、漏洩したパスワードでの変更へ進ませない。
//spec:covers REQ-AUTHENTICATION-053: メールによる再設定は利用者のリスクを解消し、拒否していたサインインが完了する。
func TestLeakedPasswordWithoutASecondFactorIsRemediatedByAReset(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{leaked: riskTestPassword, rules: []policydomain.SignInRule{highUserRiskRule()}})
	browser := server.browserAt(t, "203.0.113.10")
	if status, code, got := browser.login(t, riskTestPassword); status != http.StatusForbidden || code != "access_denied" {
		t.Fatalf("sign-in = %d %q %v, want 403 access_denied", status, code, got)
	}
	if status, code, _ := browser.post(t, "/realms/default/api/auth/required-password-change", map[string]string{
		"current_password": riskTestPassword, "new_password": userRiskNewPassword,
	}); status != http.StatusUnauthorized {
		t.Fatalf("change without a second factor = %d %q, want 401", status, code)
	}

	issued, err := actiontoken.Issue(actiontoken.IssueInput{
		Purpose: actiontoken.PurposePasswordReset, Subject: riskTestUserID, Now: time.Now().UTC(), TTL: time.Minute, Random: rand.Reader,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.module.PasswordResetTokenStore.Save(testing_tenant.Default(t.Context()), issued.Envelope); err != nil {
		t.Fatal(err)
	}
	if status, code, _ := browser.post(t, "/realms/default/api/auth/reset-password", map[string]string{
		"token": issued.RawToken, "new_password": userRiskNewPassword,
	}); status >= 300 {
		t.Fatalf("reset = %d %q", status, code)
	}
	if cleared := riskEvents[*authdomain.UserRiskCleared](server); len(cleared) != 1 || cleared[0].Remediation != "password_reset" {
		t.Fatalf("UserRiskCleared = %+v, want one by the reset", cleared)
	}
	if _, _, got := browser.login(t, userRiskNewPassword); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("sign-in after the reset = %v, want completion", got)
	}
}

// 漏洩したパスワードだけでログインした攻撃者も、同じ変更を行える。
//
//spec:covers REQ-AUTHENTICATION-053: 第二要素のないセッションでの変更は、利用者のリスクを解消しない。
func TestPasswordChangeWithoutASecondFactorKeepsTheUserRisk(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{leaked: riskTestPassword})
	browser := server.browserAt(t, "203.0.113.10")
	browser.mustComplete(t)
	if status, code, _ := browser.post(t, "/realms/default/api/auth/change-password", map[string]string{
		"current_password": riskTestPassword, "new_password": userRiskNewPassword,
	}); status >= 300 {
		t.Fatalf("change = %d %q", status, code)
	}
	server.adminBrowser(t).wantUserRisk(t, "high", "leaked_credentials")
}

//spec:covers REQ-AUTHENTICATION-050: 侵害の確認は利用者のリスクを高にする。
//spec:covers REQ-AUTHENTICATION-054: 管理者の解除は水準を none にし、remediation が admin の UserRiskCleared を一度だけ発行する。
//verify:operation ClearUserRisk: 解除した後の水準の JSON 応答と、解除済みの再送
func TestConfirmedCompromiseRaisesTheUserRiskUntilAnAdminClearsIt(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{})
	server.browserAt(t, "203.0.113.10").mustComplete(t)
	server.browserAt(t, "198.51.100.7").mustComplete(t)
	admin := server.adminBrowser(t)
	admin.wantUserRisk(t, "none")
	if status, code, _ := admin.post(t, riskySignInsPath+"/"+admin.onlyRiskySignIn(t).ID+"/confirm-compromised", nil); status != http.StatusOK {
		t.Fatalf("confirm-compromised = %d %q", status, code)
	}
	admin.wantUserRisk(t, "high", "admin_confirmed_compromised")

	for range 2 {
		if status, _, got := admin.post(t, userRiskPath+"/clear", nil); status != http.StatusOK || got["level"] != "none" {
			t.Fatalf("clear = %d %v, want none", status, got)
		}
	}
	admin.wantUserRisk(t, "none")
	cleared := riskEvents[*authdomain.UserRiskCleared](server)
	if len(cleared) != 1 || cleared[0].Remediation != "admin" || cleared[0].ActorUserID != riskTestAdminID || cleared[0].UserID != riskTestUserID {
		t.Fatalf("UserRiskCleared = %+v, want one by the admin", cleared)
	}
}

//spec:covers REQ-AUTHENTICATION-054: API アクセストークンの解除、管理者でない利用者、存在しない User を拒否し、水準を変えない。
//verify:operation GetUserRisk: スコープ、権限、不在の拒否
//verify:operation ClearUserRisk: トークン、権限、CSRF、不在の拒否
func TestUserRiskRefusals(t *testing.T) {
	t.Parallel()
	server := newRiskServer(t, riskServerOptions{leaked: riskTestPassword})
	user := server.browserAt(t, "203.0.113.10")
	user.mustComplete(t)
	admin := server.adminBrowser(t)

	token := server.identities.IssueApiToken(riskTestAdminID, "users:read", "users:write")
	if status, code := server.withToken(t, http.MethodGet, userRiskPath, token); status != http.StatusOK {
		t.Fatalf("read with users:read = %d %q", status, code)
	}
	if status, code := server.withToken(t, http.MethodPost, userRiskPath+"/clear", token); status != http.StatusForbidden || code != "insufficient_scope" {
		t.Errorf("clear with a token = %d %q, want 403 insufficient_scope", status, code)
	}
	unscoped := server.identities.IssueApiToken(riskTestAdminID, "sessions:read")
	if status, code := server.withToken(t, http.MethodGet, userRiskPath, unscoped); status != http.StatusForbidden || code != "insufficient_scope" {
		t.Errorf("read without users:read = %d %q, want 403 insufficient_scope", status, code)
	}
	if status, code, _ := user.post(t, userRiskPath+"/clear", nil); status != http.StatusForbidden || code != "access_denied" {
		t.Errorf("clear by a non-admin = %d %q, want 403 access_denied", status, code)
	}
	missing := strings.Replace(userRiskPath, riskTestUserID, "missing-user", 1)
	if status, code := server.withToken(t, http.MethodGet, missing, token); status != http.StatusNotFound || code != "user_not_found" {
		t.Errorf("read a missing user = %d %q, want 404 user_not_found", status, code)
	}
	if status, code, _ := admin.post(t, missing+"/clear", nil); status != http.StatusNotFound || code != "user_not_found" {
		t.Errorf("clear a missing user = %d %q, want 404 user_not_found", status, code)
	}
	response, err := admin.client.Post(server.url+userRiskPath+"/clear", "application/json", bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("clear without a CSRF token = %d, want 403", response.StatusCode)
	}
	admin.wantUserRisk(t, "high", "leaked_credentials")
}
