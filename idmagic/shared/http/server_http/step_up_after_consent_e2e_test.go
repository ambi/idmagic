package server_http_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

const directLoginReturnTo = "/realms/default/admin/keys"

func currentTOTP(t *testing.T) string {
	t.Helper()
	code, err := authentication.GenerateTOTP(totpTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// 直接のログインで確立した単要素のセッションは、認可の画面では同意まで進み、認可コードを出す直前の
// 評価で初めて第二要素を求められる。
//
//spec:covers REQ-APPLICATION-009: 同意の後に第二要素を求めても認可の要求を失わず、第二要素の後に認可コードを返す。
//spec:covers REQ-APPLICATION-016: 外部のアプリの prompt=none がステップアップ認証を必要とするとき、画面へ送らず login_required を返す。
func TestStepUpAfterConsentKeepsTheAuthorization(t *testing.T) {
	t.Parallel()
	srv := newTOTPServer(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, defaultRules: []policydomain.SignInRule{},
		appRules: []policydomain.SignInRule{{
			RuleID: "mfa", Name: "mfa", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		}},
	})
	defer srv.Close()
	base := srv.URL + "/realms/default"
	client := browserClient(t)
	csrf := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, base+"/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo)).CSRFToken
	postJSON[browserFlow](t, client, base+"/api/auth/login", csrf,
		map[string]string{"username": demoUsername, "password": demoPassword, "return_to": directLoginReturnTo})

	authorize := func(extra url.Values) *http.Response {
		response := startAuthorizationWith(t, client, base, "verifier-for-step-up-after-consent-123456789", "state", extra)
		response.Body.Close()
		return response
	}
	if location := authorize(nil).Header.Get("Location"); location != "/realms/default/consent" {
		t.Fatalf("authorize = %q, want consent", location)
	}
	if got := postJSON[browserFlow](t, client, base+"/api/auth/consent", csrf, map[string]string{"action": "allow"}); got.Next != "/realms/default/totp" {
		t.Fatalf("after consent = %+v, want the second factor", got)
	}
	// 静かな要求は同意済みなので、第二要素の不足だけが拒否の理由になる。
	elsewhere := browserClient(t)
	csrfElsewhere := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, elsewhere, base+"/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo)).CSRFToken
	postJSON[browserFlow](t, elsewhere, base+"/api/auth/login", csrfElsewhere,
		map[string]string{"username": demoUsername, "password": demoPassword, "return_to": directLoginReturnTo})
	silent := startAuthorizationWith(t, elsewhere, base, "verifier-for-step-up-after-consent-123456789", "state", url.Values{"prompt": {"none"}})
	silent.Body.Close()
	if location := silent.Header.Get("Location"); !strings.Contains(location, "error=login_required") {
		t.Fatalf("prompt=none = %q, want login_required", location)
	}

	if got := postJSON[browserFlow](t, client, base+"/api/auth/totp", csrf, map[string]string{"code": currentTOTP(t)}); !strings.Contains(got.RedirectTo, "code=") {
		t.Fatalf("after TOTP = %+v, want the authorization code", got)
	}
}
