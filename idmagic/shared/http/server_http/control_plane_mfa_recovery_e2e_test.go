package server_http_test

// MFA の端末と復旧コードを失った制御面の運用者が、デフォルトのテナントの管理者による認証器の
// リセットから再登録して、MFA で成立したセッションへ戻れることを確かめる
// (REQ-AUTHENTICATION-022)。システムコンソールが MFA を求める前に、締め出された運用者の
// 復旧の経路が成立することを固定する。

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"
)

// 別の管理者のリセットから直接のログインで再登録する経路は、Authentication の
// TestControlPlaneOperatorRecoversMfaThroughAnotherAdmin が確かめる。ここでは、MFA の水準を
// 求める OAuth2 の再認可で、自分で登録し直した TOTP を使う経路を確かめる。
//
//spec:covers REQ-AUTHENTICATION-022, REQ-OAUTH2-005: admin と system_admin を持つ運用者は、デフォルトのポリシーが MFA を求めない間、パスワードで管理画面へ入って自分の認証器を全リセットし、アカウントの画面で新しい TOTP を登録し、MFA の水準を求める再認可でその TOTP を使って MFA で成立したセッションを得ることを固定する。
func TestControlPlaneOperatorRecoversMfaBySelfResetWithoutDefaultMfa(t *testing.T) {
	t.Parallel()
	srv, _ := newServerForAuthenticatorResetWithEvents(t, resetServerOptions{
		aliceRoles: []string{"admin", "system_admin"}, noDefaultMFA: true,
	})
	defer srv.Close()
	base := srv.URL + "/realms/default"

	// 端末と復旧コードを失っていても、MFA を求めないポリシーではパスワードで管理画面へ入れる。
	self := loginDirectAdmin(t, srv, demoUsername, demoPassword, "")
	resetAllAuthenticators(t, srv, self, rows.ID("user_alice"))

	// この経路はリセット前に成立したセッションでの復旧を確かめる。
	// 全リセット後の新しいログインは TestAdminResetUserAuthenticatorsWithoutMfaPolicyAllowsPasswordLogin で扱う。
	csrf := adminCSRFToken(t, self, srv)
	enrollment := postJSON[struct {
		Secret string `json:"secret"`
	}](t, self, base+"/api/account/v1/mfa/totp/enroll/start", csrf, map[string]string{})
	code, err := authentication.GenerateTOTP(enrollment.Secret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	postNoContent(t, self, base+"/api/account/v1/mfa/totp/enroll/confirm", csrf, map[string]any{
		"secret": enrollment.Secret, "code": code,
	})

	// システムコンソールの再認可と同じく、MFA の水準を求める認可で第二要素を求められる。
	resp := startAuthorizationWith(t, self, base, "verifier-for-control-plane-recovery-123456", "state",
		map[string][]string{"acr_values": {"urn:idmagic:acr:mfa"}})
	resp.Body.Close()
	if location := resp.Header.Get("Location"); location != "/realms/default/totp" {
		t.Fatalf("status=%d location=%q, want 第二要素の画面", resp.StatusCode, location)
	}
	second := getJSON[authTransaction](t, self, base+"/api/auth/transaction")
	code, err = authentication.GenerateTOTP(enrollment.Secret, time.Now().UTC().Add(30*time.Second).Unix())
	if err != nil {
		t.Fatal(err)
	}
	postJSON[browserFlow](t, self, base+"/api/auth/totp", second.CSRFToken, map[string]any{"code": code})
	assertRecoveredControlPlaneOperator(t, srv, self)
}

func resetAllAuthenticators(t *testing.T, srv *httptest.Server, actor *http.Client, sub string) {
	t.Helper()
	result := postJSON[map[string]any](
		t, actor, srv.URL+"/realms/default/api/admin/v1/users/"+sub+"/authenticator-reset", adminCSRFToken(t, actor, srv),
		map[string]any{"targets": []string{"totp", "webauthn", "recovery_code"}},
	)
	if required, _ := result["reenrollment_required"].(bool); !required {
		t.Fatalf("reset result=%+v, want reenrollment_required=true", result)
	}
}

// reenrollAfterAuthenticatorReset は、リセットされた alice がパスワードでログインし、再登録の
// 保留から新しい TOTP を登録して管理画面へ戻るまでを行い、そのブラウザーを返す。

// assertRecoveredControlPlaneOperator は、再登録した運用者のセッションが実際の第二要素で MFA を
// 満たし、system_admin のロールを保っていることを確かめる。システムコンソールの判定は、この
// amr と所属とロールを読む。
func assertRecoveredControlPlaneOperator(t *testing.T, srv *httptest.Server, operator *http.Client) {
	t.Helper()
	base := srv.URL + "/realms/default"
	session := currentSessionOf(t, operator, base)
	if !slices.Contains(session.AMR, "otp") || session.ACR != "urn:idmagic:acr:mfa" {
		t.Fatalf("amr=%v acr=%q, want otp と mfa", session.AMR, session.ACR)
	}
	account := getJSON[struct {
		Roles []string `json:"roles"`
	}](t, operator, base+"/api/auth/account")
	if !slices.Contains(account.Roles, "system_admin") {
		t.Fatalf("roles=%v, want system_admin を保つ", account.Roles)
	}
}
