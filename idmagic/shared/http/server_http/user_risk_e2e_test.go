package server_http_test

// 利用者のリスクが、すでに確立したセッションから外部のアプリケーションへのサインインを変えることを確かめる。
// OAuth2 の認可とデバイスの承認、Application のポリシーの評価、Authentication の利用者のリスクを結線して
// 初めて観測できるので、組み立て地点に置く。

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

const userRiskNewPassword = "Fresh-Password-After-A-Leak-9"

// changePasswordOnUserRisk は、利用者のリスクが高なら第二要素の後にパスワードの変更を求める規則である。
func changePasswordOnUserRisk() policydomain.SignInRule {
	minimum := policydomain.SignInRiskHigh
	return policydomain.SignInRule{
		RuleID: "user-risk", Name: "Risky user", Enabled: true,
		Condition:             policydomain.AccessCondition{MinUserRisk: &minimum},
		RequiredAuthn:         policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		RequirePasswordChange: true,
	}
}

type userRiskTransaction struct {
	Kind      string `json:"kind"`
	CSRFToken string `json:"csrf_token"`
}

// signInBeforeTheLeak は、漏洩の前にログインを終えたセッションと、その後に別の端末で漏洩が見つかった
// 利用者を作り、元の端末を返す。
func signInBeforeTheLeak(t *testing.T, base string, leaked *leakedPasswords) *http.Client {
	t.Helper()
	login := func(client *http.Client) map[string]string {
		transaction := getJSON[userRiskTransaction](t, client, base+"/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo))
		return postJSON[map[string]string](t, client, base+"/api/auth/login", transaction.CSRFToken,
			map[string]string{"username": demoUsername, "password": demoPassword, "return_to": directLoginReturnTo})
	}
	established := browserClient(t)
	if got := login(established); got["redirect_to"] != directLoginReturnTo {
		t.Fatalf("sign-in before the leak = %v, want completion", got)
	}
	leaked.Store(true)
	login(browserClient(t))
	leaked.Store(false)
	return established
}

//spec:covers REQ-APPLICATION-009, REQ-AUTHENTICATION-053: 漏洩の前に確立したセッションからのフェデレーションも、第二要素とパスワードの変更へ進み、変更の後に中断した認可が続く。
//spec:covers REQ-APPLICATION-009: パスワードの変更が残る間の prompt=none は login_required で拒否し、認可コードを出さない。
func TestUserRiskInterruptsFederationFromAnEstablishedSession(t *testing.T) {
	t.Parallel()
	leaked := &leakedPasswords{}
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, leaked: leaked,
		defaultRules: []policydomain.SignInRule{}, appRules: []policydomain.SignInRule{changePasswordOnUserRisk()},
	})
	defer srv.Close()
	base := srv.URL + "/realms/default"
	client := signInBeforeTheLeak(t, base, leaked)

	authorize := func(extra url.Values) string {
		response := startAuthorizationWith(t, client, base, "verifier-for-user-risk-federation-1234567890", "state", extra)
		response.Body.Close()
		return response.Header.Get("Location")
	}
	// 割り当てとポリシーは、同意の後、認可コードを出す直前に評価する。
	if location := authorize(nil); location != "/realms/default/consent" {
		t.Fatalf("authorize = %q, want consent", location)
	}
	transaction := getJSON[userRiskTransaction](t, client, base+"/api/auth/transaction")
	if got := postJSON[map[string]string](t, client, base+"/api/auth/consent", transaction.CSRFToken,
		map[string]string{"action": "allow"}); got["next"] != "/realms/default/totp" {
		t.Fatalf("after consent = %v, want the second factor", got)
	}
	if got := postJSON[map[string]string](t, client, base+"/api/auth/totp", transaction.CSRFToken,
		map[string]string{"code": currentTOTP(t)}); got["next"] != "/realms/default/change_password" {
		t.Fatalf("after TOTP = %v, want the password change", got)
	}
	if location := authorize(url.Values{"prompt": {"none"}}); !strings.Contains(location, "error=login_required") {
		t.Fatalf("prompt=none = %q, want login_required", location)
	}
	// 静かな要求は利用者の認可要求を置き換えているので、対話の要求をやり直す。
	if location := authorize(nil); location != "/realms/default/change_password" {
		t.Fatalf("authorize again = %q, want the password change", location)
	}
	transaction = getJSON[userRiskTransaction](t, client, base+"/api/auth/transaction")
	if transaction.Kind != "password_change" {
		t.Fatalf("transaction = %+v, want password_change", transaction)
	}
	if got := postJSON[map[string]string](t, client, base+"/api/auth/required-password-change", transaction.CSRFToken,
		map[string]string{"current_password": demoPassword, "new_password": userRiskNewPassword}); !strings.Contains(got["redirect_to"], "code=") {
		t.Fatalf("after the change = %v, want the interrupted authorization to finish", got)
	}
	cleared := emittedOf[*authdomain.UserRiskCleared](events)
	if len(cleared) != 1 || cleared[0].Remediation != "password_change" {
		t.Fatalf("UserRiskCleared = %+v, want one by the password change", cleared)
	}
}

//spec:covers REQ-APPLICATION-009: 第二要素を終えたセッションの利用者のリスクが高いとき、prompt=none はセッションを保留にせず login_required で拒否する。
func TestSilentAuthorizationIsRefusedByUserRisk(t *testing.T) {
	t.Parallel()
	leaked := &leakedPasswords{}
	srv := newTOTPServer(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, leaked: leaked, appRules: []policydomain.SignInRule{changePasswordOnUserRisk()},
	})
	defer srv.Close()
	base := srv.URL + "/realms/default"
	client := browserClient(t)
	silent := func() string {
		response := startAuthorizationWith(t, client, base, "verifier-for-user-risk-silent-12345678901234", "state", url.Values{"prompt": {"none"}})
		response.Body.Close()
		return response.Header.Get("Location")
	}
	// テナントのデフォルトが MFA を求めるので、セッションは第二要素まで終えている。同意も済ませておく。
	startAuthorizationWith(t, client, base, "verifier-for-user-risk-silent-12345678901234", "state", nil).Body.Close()
	csrf := getJSON[userRiskTransaction](t, client, base+"/api/auth/transaction").CSRFToken
	credentials := map[string]string{"username": demoUsername, "password": demoPassword}
	postJSON[map[string]string](t, client, base+"/api/auth/login", csrf, credentials)
	postJSON[map[string]string](t, client, base+"/api/auth/totp", csrf, map[string]string{"code": currentTOTP(t)})
	if got := postJSON[map[string]string](t, client, base+"/api/auth/consent", csrf, map[string]string{"action": "allow"}); !strings.Contains(got["redirect_to"], "code=") {
		t.Fatalf("sign-in before the leak = %v, want an authorization code", got)
	}
	if location := silent(); !strings.Contains(location, "code=") {
		t.Fatalf("prompt=none before the leak = %q, want an authorization code", location)
	}

	leaked.Store(true)
	elsewhere := browserClient(t)
	csrf = getJSON[userRiskTransaction](t, elsewhere, base+"/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo)).CSRFToken
	credentials["return_to"] = directLoginReturnTo
	postJSON[map[string]string](t, elsewhere, base+"/api/auth/login", csrf, credentials)
	if location := silent(); !strings.Contains(location, "error=login_required") {
		t.Fatalf("prompt=none = %q, want login_required", location)
	}
	direct := getJSON[userRiskTransaction](t, client, base+"/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo))
	if direct.Kind == "password_change" {
		t.Fatalf("transaction = %+v, want the session left usable", direct)
	}
}

//spec:covers REQ-APPLICATION-009: デバイスの承認も第二要素とパスワードの変更へ進み、変更の後に同じユーザーコードの承認へ戻って完了する。
func TestUserRiskInterruptsDeviceApproval(t *testing.T) {
	t.Parallel()
	leaked := &leakedPasswords{}
	srv := newTOTPServer(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, leaked: leaked,
		defaultRules: []policydomain.SignInRule{}, appRules: []policydomain.SignInRule{changePasswordOnUserRisk()},
	})
	defer srv.Close()
	base := srv.URL + "/realms/default"
	client := signInBeforeTheLeak(t, base, leaked)

	request, err := http.NewRequest(http.MethodPost, base+"/device_authorization", strings.NewReader(url.Values{"scope": {"openid"}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(demoClientID, demoClientSecret)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var issued struct {
		UserCode string `json:"user_code"`
	}
	if err := json.NewDecoder(response.Body).Decode(&issued); err != nil || issued.UserCode == "" {
		t.Fatalf("device authorization = %d, %v", response.StatusCode, err)
	}
	csrf := getJSON[userRiskTransaction](t, client, base+"/api/auth/device?user_code="+url.QueryEscape(issued.UserCode)).CSRFToken
	approve := func() string {
		return postJSON[map[string]string](t, client, base+"/api/auth/device", csrf,
			map[string]string{"user_code": issued.UserCode, "action": "allow"})["next"]
	}
	step := func(next, page, path string, payload map[string]string) {
		t.Helper()
		target, err := url.Parse(next)
		if err != nil || target.Path != "/realms/default/"+page {
			t.Fatalf("next = %q, want %s", next, page)
		}
		payload["return_to"] = target.Query().Get("return_to")
		if got := postJSON[map[string]string](t, client, base+path, csrf, payload); payload["return_to"] == "" || got["redirect_to"] != payload["return_to"] {
			t.Fatalf("%s = %v, want to return to %q", path, got, payload["return_to"])
		}
	}
	step(approve(), "totp", "/api/auth/totp", map[string]string{"code": currentTOTP(t)})
	step(approve(), "change_password", "/api/auth/required-password-change",
		map[string]string{"current_password": demoPassword, "new_password": userRiskNewPassword})
	if next := approve(); next != "/status?state=approved" {
		t.Fatalf("approval = %q, want approved", next)
	}
}
