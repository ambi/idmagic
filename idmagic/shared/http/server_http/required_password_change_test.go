package server_http_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	"github.com/ambi/idmagic/idmagic/authentication"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const requiredChangeBody = `{"current_password":"ValidPassword123!","new_password":"Fresh-Required-Password-9"}`

// signInWithRequiredChange は、update_password を持つ利用者を認可要求の途中でログインさせ、その
// セッションを以降の要求に使わせる。
func signInWithRequiredChange(t *testing.T) *transactionErrorFixture {
	t.Helper()
	f := newTransactionErrorFixture(t, false)
	setRequiredActions(t, f, idmdomain.RequiredActionUpdatePassword)
	response := f.send(t, http.MethodPost, "/api/auth/login", "", `{"username":"alice","password":"ValidPassword123!"}`, true)
	if body := oauthContractJSON(t, response, http.StatusOK); body["next"] != "/realms/default/change_password" {
		t.Fatalf("login=%v, want the password change", body)
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == authentication.SessionCookie {
			f.cookie = cookie.Name + "=" + cookie.Value
		}
	}
	return f
}

func setRequiredActions(t *testing.T, f *transactionErrorFixture, actions ...idmdomain.RequiredAction) {
	t.Helper()
	user, err := f.users()
	if err != nil {
		t.Fatal(err)
	}
	user.Lifecycle.RequiredActions = actions
	if err := f.saveUser(user); err != nil {
		t.Fatal(err)
	}
}

func (f *transactionErrorFixture) issuedCode() bool {
	for _, event := range *f.events {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			return true
		}
	}
	return false
}

//spec:covers REQ-AUTHENTICATION-051: 必須の変更を待つ間の認可要求は変更の画面へ進み、prompt=none には login_required を返し、認可コードを出さず、変更の後に中断した認可が続くこと。
func TestRequiredPasswordChangeInterruptsAndResumesAuthorization(t *testing.T) {
	f := signInWithRequiredChange(t)

	if body := oauthContractJSON(t, f.send(t, http.MethodGet, "/api/auth/transaction", "", "", true), http.StatusOK); body["kind"] != "password_change" {
		t.Fatalf("transaction=%v, want password_change", body)
	}
	for prompt, want := range map[string]string{"": "/realms/default/change_password", "none": "error=login_required"} {
		q := authorizeQuery(url.Values{})
		q.Set("client_id", authFirstPartyClientID)
		if prompt != "" {
			q.Set("prompt", prompt)
		}
		request := httptest.NewRequest(http.MethodGet, "/realms/default/authorize?"+q.Encode(), http.NoBody)
		request.Header.Set("Cookie", f.cookie)
		response := httptest.NewRecorder()
		f.e.ServeHTTP(response, request)
		if location := response.Header().Get("Location"); !strings.Contains(location, want) {
			t.Fatalf("prompt=%q: status=%d location=%q body=%s, want %s", prompt, response.Code, location, response.Body, want)
		}
	}
	if f.issuedCode() {
		t.Fatal("an authorization code was issued before the password change")
	}

	response := f.send(t, http.MethodPost, "/api/auth/required-password-change", "", requiredChangeBody, true)
	if body := oauthContractJSON(t, response, http.StatusOK); body["next"] != "/realms/default/consent" {
		t.Fatalf("required change=%v, want the interrupted authorization", body)
	}
	user, err := f.users()
	if err != nil || len(user.Lifecycle.RequiredActions) != 0 {
		t.Fatalf("required actions=%v err=%v, want none", user.Lifecycle.RequiredActions, err)
	}
}

// 第二要素の完了は待ちの理由を問わずセッションを完了させるので、受け付けると変更を飛ばせる。
//
//spec:covers REQ-AUTHENTICATION-051: 必須の変更を待つセッションは正しい第二要素でも完了せず、リカバリーコードも消費しないこと。
func TestSecondFactorDoesNotCompleteARequiredPasswordChange(t *testing.T) {
	f := signInWithRequiredChange(t)
	code, err := authentication.GenerateTOTP("JBSWY3DPEHPK3PXP", time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		"/api/auth/totp":               `{"code":"` + code + `"}`,
		"/api/auth/recovery-code":      `{"code":"abcdefghijkl"}`,
		"/api/auth/webauthn/challenge": `{}`,
		"/api/auth/webauthn":           `{"assertion":{}}`,
	} {
		t.Run(path, func(t *testing.T) {
			oauthContractProblem(t, f.send(t, http.MethodPost, path, "", body, true), http.StatusUnauthorized, "authentication_required")
		})
	}
	codes, err := f.auth.RecoveryCodeRepo.ListBySub(testing_tenant.Default(t.Context()), f.user.ID)
	if err != nil || len(codes) != 1 || codes[0].ConsumedAt != nil {
		t.Fatalf("recovery codes=%+v err=%v, want the unused code", codes, err)
	}
	if body := oauthContractJSON(t, f.send(t, http.MethodGet, "/api/auth/transaction", "", "", true), http.StatusOK); body["kind"] != "password_change" {
		t.Fatalf("transaction=%v, want password_change", body)
	}
}

//spec:covers REQ-AUTHENTICATION-051: 保留の間に update_password が外れたら、変更の画面に残さず、ログインの画面からやり直させること。
func TestClearedPasswordChangeReturnsToLogin(t *testing.T) {
	f := signInWithRequiredChange(t)
	setRequiredActions(t, f)

	if body := oauthContractJSON(t, f.send(t, http.MethodGet, "/api/auth/transaction", "", "", true), http.StatusOK); body["kind"] != "login" {
		t.Fatalf("transaction=%v, want login", body)
	}
	response := f.send(t, http.MethodPost, "/api/auth/login", "", `{"username":"alice","password":"ValidPassword123!"}`, true)
	if body := oauthContractJSON(t, response, http.StatusOK); body["next"] != "/realms/default/consent" {
		t.Fatalf("login=%v, want the authorization to continue", body)
	}
}

// 待ちの間に、より強い認証を求める認可要求へ変わることがある。ログインの時点の評価だけで
// 続けると、変更の API がポリシーを抜ける経路になる。
//
//spec:covers REQ-AUTHENTICATION-051: 変更の後にサインインポリシーを評価し直し、MFA を求めるなら第二要素へ進ませ、認可コードを出さないこと。
func TestRequiredPasswordChangeEvaluatesTheSignInPolicyAgain(t *testing.T) {
	f := signInWithRequiredChange(t)
	f.request.ClientID = authFirstPartyClientID
	mustSave(t, testing_oauth2.ReplaceRequest(testing_tenant.Default(t.Context()), f.db, f.requests, f.request))
	if err := testing_signinpolicy.PutDefault(testing_tenant.Default(t.Context()), f.policies, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID,
		Rules: []policydomain.SignInRule{{
			RuleID: "mfa-required", Name: "mfa", Enabled: true,
			RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	response := f.send(t, http.MethodPost, "/api/auth/required-password-change", "", requiredChangeBody, true)
	if body := oauthContractJSON(t, response, http.StatusOK); body["next"] != "/realms/default/totp" {
		t.Fatalf("required change=%v, want the second factor", body)
	}
	if f.issuedCode() {
		t.Fatal("an authorization code was issued without the second factor")
	}
}
