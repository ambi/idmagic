package server_http_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	"github.com/ambi/idmagic/backend/authentication"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
)

const directLoginReturnTo = "/realms/default/admin/keys"

// forwardedFor は要求に X-Forwarded-For を付け、信頼した代理の後ろの送信元を名指す。
type forwardedFor struct {
	ip   string
	next http.RoundTripper
}

func (f forwardedFor) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("X-Forwarded-For", f.ip)
	return f.next.RoundTrip(req)
}

// browserAt は新しい Cookie の入れ物を持つ (端末の識別子を持たない) ブラウザーを、送信元 ip から使う。
func browserAt(t *testing.T, ip string) *http.Client {
	t.Helper()
	client := browserClient(t)
	client.Transport = forwardedFor{ip: ip, next: http.DefaultTransport}
	return client
}

func riskRule(minimum policydomain.SignInRiskLevel, block bool) policydomain.SignInRule {
	rule := policydomain.SignInRule{
		RuleID: "risk", Name: "Risky sign-in", Enabled: true,
		Condition:   policydomain.AccessCondition{MinSignInRisk: &minimum},
		BlockAccess: block,
	}
	if !block {
		rule.RequiredAuthn = policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}
	}
	return rule
}

// directLogin は IdMagic 自身の画面へのパスワードのログインを送り、応答の JSON を返す。
func directLogin(t *testing.T, client *http.Client, base string) map[string]string {
	t.Helper()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, base+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo))
	return postJSON[map[string]string](t, client, base+"/realms/default/api/auth/login", transaction.CSRFToken,
		map[string]string{"username": demoUsername, "password": demoPassword, "return_to": directLoginReturnTo})
}

// postJSONStatus は postJSON と同じ要求を送り、状態コードと problem の code と、文字列の欄を返す。
func postJSONStatus(t *testing.T, client *http.Client, target, csrf string, payload any) (int, string, map[string]string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, target, strings.NewReader(string(mustJSONBytes(t, payload))))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("Origin", "http://test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	defer resp.Body.Close()
	var raw map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&raw)
	body := map[string]string{}
	for key, value := range raw {
		if s, ok := value.(string); ok {
			body[key] = s
		}
	}
	_, code, _ := strings.Cut(body["type"], "error:")
	return resp.StatusCode, code, body
}

// learnHome は最初のサインインを 203.0.113.10 の端末で完了し、その端末と /24 を見慣れたものにする。
func learnHome(t *testing.T, base string) *http.Client {
	t.Helper()
	home := browserAt(t, "203.0.113.10")
	if got := directLogin(t, home, base); got["redirect_to"] != directLoginReturnTo {
		t.Fatalf("learning sign-in = %v, want completion while the user has no history", got)
	}
	return home
}

//spec:covers REQ-AUTHENTICATION-046: 見慣れない端末と見慣れないネットワークのサインインは medium になり、SignInRiskDetected を発行し、UserAuthenticated に水準と信号を載せる。
//spec:covers REQ-APPLICATION-016: IdMagic 自身の画面へのサインインで、min_sign_in_risk が medium の MFA の規則は、見慣れた端末では評価せず、見慣れない端末と見慣れないネットワークでは第二要素を求める。
func TestRiskyDirectLoginRequiresTheSecondFactor(t *testing.T) {
	t.Parallel()
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, signInRisk: true,
		defaultRules: []policydomain.SignInRule{riskRule(policydomain.SignInRiskMedium, false)},
	})
	defer srv.Close()
	home := learnHome(t, srv.URL)

	// 同じ端末の再訪は none のままで、第二要素を求めない。
	if got := directLogin(t, home, srv.URL); got["redirect_to"] != directLoginReturnTo {
		t.Fatalf("familiar sign-in = %v, want completion without MFA", got)
	}

	elsewhere := browserAt(t, "198.51.100.7")
	got := directLogin(t, elsewhere, srv.URL)
	if !strings.HasPrefix(got["next"], "/realms/default/totp") {
		t.Fatalf("risky sign-in = %v, want the TOTP step", got)
	}
	detected := emittedOf[*authdomain.SignInRiskDetected](events)
	if len(detected) != 1 || detected[0].RiskLevel != "medium" || detected[0].IP != "198.51.100.7" ||
		!slices.Equal(detected[0].RiskSignals, []string{authdomain.SignalUnfamiliarDevice, authdomain.SignalUnfamiliarNetwork}) {
		t.Fatalf("SignInRiskDetected = %+v, want one medium event for 198.51.100.7", detected)
	}

	totpTransaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, elsewhere, srv.URL+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo))
	code, err := authentication.GenerateTOTP(totpTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	completed := postJSON[map[string]string](t, elsewhere, srv.URL+"/realms/default/api/auth/totp", totpTransaction.CSRFToken,
		map[string]string{"code": code, "return_to": directLoginReturnTo})
	if completed["redirect_to"] != directLoginReturnTo {
		t.Fatalf("after TOTP = %v, want completion", completed)
	}
	authenticated := emittedOf[*authdomain.UserAuthenticated](events)
	last := authenticated[len(authenticated)-1]
	if last.RiskLevel != "medium" || len(last.RiskSignals) != 2 {
		t.Fatalf("UserAuthenticated = %+v, want the medium risk of the session", last)
	}
}

// loginAfterFailures は wrong 回だけ誤ったパスワードを送ってから正しいパスワードでログインし、
// 状態コードと problem の code、成功したときの応答を返す。
func loginAfterFailures(t *testing.T, base string, wrong int) (int, string, map[string]string) {
	t.Helper()
	client := browserAt(t, "203.0.113.10")
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, client, base+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo))
	login := base + "/realms/default/api/auth/login"
	for range wrong {
		if status, _, _ := postJSONStatus(t, client, login, transaction.CSRFToken,
			map[string]string{"username": demoUsername, "password": "wrong-password", "return_to": directLoginReturnTo}); status != http.StatusUnauthorized {
			t.Fatalf("wrong password = %d, want 401", status)
		}
	}
	return postJSONStatus(t, client, login, transaction.CSRFToken,
		map[string]string{"username": demoUsername, "password": demoPassword, "return_to": directLoginReturnTo})
}

// 基本の MFA の規則が登録の方針を持ち、リスクの規則も第二要素を求めるテナント。利用者は第二要素を持たない。
func enrollmentAndRiskServer(t *testing.T) (string, *[]spec.DomainEvent, func()) {
	t.Helper()
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{
		requireMFA: true, enrollment: true, signInRisk: true, loginThrottle: true,
		extraDefaultRules: []policydomain.SignInRule{riskRule(policydomain.SignInRiskMedium, false)},
	})
	return srv.URL, events, srv.Close
}

//spec:covers REQ-APPLICATION-016: リスクの規則が第二要素を求め、利用者が第二要素を持たないとき、登録を始めずに 403 access_denied で拒否する。
func TestRiskyDirectLoginIsRefusedWithoutARemediation(t *testing.T) {
	// 対照: リスクが none なら、同じテナントの同じ利用者は MFA の登録へ進む。
	base, _, closeControl := enrollmentAndRiskServer(t)
	defer closeControl()
	if status, code, got := loginAfterFailures(t, base, 0); status != http.StatusOK || got["next"] == "" ||
		!strings.Contains(got["next"], "/mfa-enrollment") {
		t.Fatalf("sign-in without risk = %d %q %v, want the MFA enrollment step", status, code, got)
	}

	// 直前の 5 回の失敗で account_failure_burst (medium) になると、登録を始めずに拒否する。
	base, events, closeRisky := enrollmentAndRiskServer(t)
	defer closeRisky()
	status, code, _ := loginAfterFailures(t, base, authdomain.AccountFailureBurstThreshold)
	if status != http.StatusForbidden || code != "access_denied" {
		t.Fatalf("risky sign-in without a second factor = %d %q, want 403 access_denied", status, code)
	}
	detected := emittedOf[*authdomain.SignInRiskDetected](events)
	if len(detected) != 1 || !slices.Equal(detected[0].RiskSignals, []string{authdomain.SignalAccountFailureBurst}) {
		t.Fatalf("SignInRiskDetected = %+v, want account_failure_burst", detected)
	}
	if n := len(emittedOf[*authdomain.UserAuthenticated](events)); n != 0 {
		t.Fatalf("UserAuthenticated = %d, want none for a refused sign-in", n)
	}
}

//spec:covers REQ-APPLICATION-009: block_access の規則は、条件を満たすサインインをステップアップの機会なしに拒否し、AppAccessDeniedByPolicy を発行する。
func TestRiskyFederationIsBlockedByTheApplicationPolicy(t *testing.T) {
	t.Parallel()
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, signInRisk: true,
		defaultRules: []policydomain.SignInRule{},
		appRules:     []policydomain.SignInRule{riskRule(policydomain.SignInRiskMedium, true)},
	})
	defer srv.Close()
	learnHome(t, srv.URL)

	elsewhere := browserAt(t, "198.51.100.7")
	resp := startAuthorization(t, elsewhere, srv.URL+"/realms/default", "verifier-for-risky-federation-1234567890", "state")
	resp.Body.Close()
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, elsewhere, srv.URL+"/realms/default/api/auth/transaction")
	got := postJSON[map[string]string](t, elsewhere, srv.URL+"/realms/default/api/auth/login", transaction.CSRFToken,
		map[string]string{"username": demoUsername, "password": demoPassword})
	if !strings.Contains(got["redirect_to"], "error=access_denied") || got["next"] != "" {
		t.Fatalf("risky federation = %v, want access_denied without a step-up", got)
	}
	assertEmitted(t, events, (&appdomain.AppAccessDeniedByPolicy{}).EventType())
	if stepUps := emittedOf[*appdomain.AppStepUpRequired](events); len(stepUps) != 0 {
		t.Fatalf("AppStepUpRequired = %+v, want none for a blocking rule", stepUps)
	}
}
