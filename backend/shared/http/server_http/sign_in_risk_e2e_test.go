package server_http_test

// サインインのリスクが、外部のアプリケーションへのサインインに掛かるアプリケーションのポリシーを
// 変えることを確かめる。OAuth2 の認可要求、Application のポリシーの評価、Authentication の
// リスクの算出を結線して初めて観測できるので、組み立て地点に置く。IdMagic 自身の画面への
// 直接のログインに掛かるリスクは、Authentication のテストが Authentication の経路だけで確かめる。

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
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

// blockingRiskRule は、サインインのリスクが minimum 以上なら、ステップアップの機会なしに拒否する規則である。
func blockingRiskRule(minimum policydomain.SignInRiskLevel) policydomain.SignInRule {
	return policydomain.SignInRule{
		RuleID: "risk", Name: "Risky sign-in", Enabled: true,
		Condition:   policydomain.AccessCondition{MinSignInRisk: &minimum},
		BlockAccess: true,
	}
}

// learnHome は最初のサインインを 203.0.113.10 の端末で完了し、その端末と /24 を見慣れたものにする。
func learnHome(t *testing.T, base string) *http.Client {
	t.Helper()
	home := browserAt(t, "203.0.113.10")
	transaction := getJSON[struct {
		CSRFToken string `json:"csrf_token"`
	}](t, home, base+"/realms/default/api/auth/transaction?return_to="+url.QueryEscape(directLoginReturnTo))
	got := postJSON[map[string]string](t, home, base+"/realms/default/api/auth/login", transaction.CSRFToken,
		map[string]string{"username": demoUsername, "password": demoPassword, "return_to": directLoginReturnTo})
	if got["redirect_to"] != directLoginReturnTo {
		t.Fatalf("learning sign-in = %v, want completion while the user has no history", got)
	}
	return home
}

//spec:covers REQ-APPLICATION-009: block_access の規則は、条件を満たすサインインをステップアップの機会なしに拒否し、AppAccessDeniedByPolicy を発行する。
func TestRiskyFederationIsBlockedByTheApplicationPolicy(t *testing.T) {
	t.Parallel()
	srv, events := newTOTPServerWithEvents(t, totpServerOptions{
		totpSecret: totpTestSecret, requireMFA: true, signInRisk: true,
		defaultRules: []policydomain.SignInRule{},
		appRules:     []policydomain.SignInRule{blockingRiskRule(policydomain.SignInRiskMedium)},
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
