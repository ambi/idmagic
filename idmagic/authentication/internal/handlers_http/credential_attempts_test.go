package handlers_http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	totpusecases "github.com/ambi/idmagic/idmagic/authentication/internal/totp/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const attemptLimit = 3

func withAttemptLimit(t *testing.T) func(*testing_server.Server) {
	t.Helper()
	limit := sessionports.LoginThrottleConfig{MaxFailures: attemptLimit, WindowSeconds: 900, LockoutSeconds: 900}
	return func(server *testing_server.Server) {
		server.Module.LoginAttemptThrottle = newPostgresAuthentication(t).NewLoginAttemptThrottle(
			sessionports.LoginThrottleConfigs{Account: limit, IP: limit},
		)
	}
}

func awaitingSecondFactor(session *sessiondomain.LoginSession) {
	session.AuthenticationPending, session.PendingPurpose = true, sessiondomain.LoginPendingChallenge
}

// 制限に達した後は正しい値も 429 で拒む。正しい値で試すのは、照合していないことを応答から読むためである。
//
//spec:covers REQ-AUTHENTICATION-060: 推測できる値を受けるどの入口でも、続けて失敗した試行が制限に達すると、正しい値も照合せずに 429 と Retry-After で拒み、LoginThrottled を一度だけ発行すること
//verify:operation SubmitBrowserTotp: 試行の制限の 429
//verify:operation SubmitBrowserRecoveryCode: 試行の制限の 429
//verify:operation CompleteStepUpAuthentication: 試行の制限の 429
//verify:operation RemoveTotpFactor: 試行の制限の 429
//verify:operation ChangePassword: 試行の制限の 429
//verify:operation ChangeRequiredPassword: 試行の制限の 429
func TestGuessableCredentialsAreThrottledPerUser(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	code := func(t *testing.T) string {
		t.Helper()
		value, err := totpusecases.GenerateTOTP(secret, time.Now().Unix())
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	passwordChange := func(current string) any {
		return map[string]string{"current_password": current, "new_password": "another-long-secret-5678", "return_to": secondFactorReturnTo}
	}
	for name, tc := range map[string]struct {
		path    string
		kind    string
		session func(*sessiondomain.LoginSession)
		body    func(t *testing.T, right bool) any
	}{
		"ログインの TOTP": {"/api/auth/totp", "second_factor", awaitingSecondFactor, func(t *testing.T, right bool) any {
			t.Helper()
			if right {
				return map[string]string{"code": code(t), "return_to": secondFactorReturnTo}
			}
			return map[string]string{"code": "abcdef", "return_to": secondFactorReturnTo}
		}},
		"ログインの復旧コード": {"/api/auth/recovery-code", "second_factor", awaitingSecondFactor, func(*testing.T, bool) any {
			return map[string]string{"code": "zzzz-zzzz-zz", "return_to": secondFactorReturnTo}
		}},
		"ステップアップの TOTP": {"/api/account/v1/step-up/complete", "second_factor", nil, func(t *testing.T, right bool) any {
			t.Helper()
			if right {
				return map[string]string{"method": "totp", "code": code(t)}
			}
			return map[string]string{"method": "totp", "code": "abcdef"}
		}},
		"ステップアップの復旧コード": {"/api/account/v1/step-up/complete", "second_factor", nil, func(*testing.T, bool) any {
			return map[string]string{"method": "recovery_code", "code": "zzzz-zzzz-zz"}
		}},
		"TOTP の解除": {"/api/account/v1/mfa/totp/remove", "second_factor", withFreshStepUp, func(t *testing.T, right bool) any {
			t.Helper()
			if right {
				return map[string]string{"code": code(t)}
			}
			return map[string]string{"code": "abcdef"}
		}},
		"ステップアップのパスワード": {"/api/account/v1/step-up/complete", "reauthentication", nil, func(_ *testing.T, right bool) any {
			if right {
				return map[string]string{"method": "password", "password": authRefusalPassword}
			}
			return map[string]string{"method": "password", "password": "wrong"}
		}},
		"パスワードの変更": {"/api/auth/change-password", "reauthentication", withFreshStepUp, func(_ *testing.T, right bool) any {
			if right {
				return passwordChange(authRefusalPassword)
			}
			return passwordChange("wrong")
		}},
		"必須のパスワードの変更": {"/api/auth/required-password-change", "reauthentication", func(session *sessiondomain.LoginSession) {
			session.AuthenticationPending, session.PendingPurpose = true, sessiondomain.LoginPendingPasswordChange
		}, func(_ *testing.T, right bool) any {
			if right {
				return passwordChange(authRefusalPassword)
			}
			return passwordChange("wrong")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAuthRefusalServer(t, withAttemptLimit(t))
			f.seedTotpFactor(t, secret)
			f.seedRecoveryCodes(t)
			mutate := []func(*sessiondomain.LoginSession){}
			if tc.session != nil {
				mutate = append(mutate, tc.session)
			}
			session := f.seedSession(t, "attempts", tenancydomain.DefaultTenantID, authRefusalAlice, mutate...)
			send := func(right bool) *httptest.ResponseRecorder {
				return f.send(t, authRefusalRequest{
					method: http.MethodPost, path: tc.path, sessionID: session, csrf: authRefusalCSRF, body: tc.body(t, right),
				})
			}
			for i := range attemptLimit {
				if got := send(false); got.Code == http.StatusTooManyRequests || got.Code < 400 {
					t.Fatalf("%d 回目の誤った値 status=%d body=%s", i+1, got.Code, got.Body.String())
				}
			}
			got := send(true)
			if got.Code != http.StatusTooManyRequests || got.Header().Get("Retry-After") == "" {
				t.Fatalf("制限の後の正しい値 status=%d headers=%v body=%s", got.Code, got.Header(), got.Body.String())
			}
			throttled := []*authdomain.LoginThrottled{}
			for _, event := range *f.events {
				if e, ok := event.(*authdomain.LoginThrottled); ok {
					throttled = append(throttled, e)
				}
			}
			if len(throttled) != 1 || throttled[0].Kind != tc.kind {
				t.Fatalf("LoginThrottled = %+v、kind=%s の一件のはず", throttled, tc.kind)
			}
		})
	}
}

// パスワードを知る攻撃者が、再認証の成功で第二要素の回数を消せないことを固定する。
//
//spec:covers REQ-AUTHENTICATION-060: 第二要素の回数は入口をまたいで一つに数え、再認証のパスワードの成功では消えず、再認証のパスワードを止めないこと
func TestPasswordReauthenticationKeepsSecondFactorAttempts(t *testing.T) {
	f := newAuthRefusalServer(t, withAttemptLimit(t))
	f.seedTotpFactor(t, "JBSWY3DPEHPK3PXP")
	session := f.seedSession(t, "attempts-mixed", tenancydomain.DefaultTenantID, authRefusalAlice)
	pending := f.seedSession(t, "attempts-pending", tenancydomain.DefaultTenantID, authRefusalAlice, awaitingSecondFactor)
	send := func(sessionID, path string, body any) int {
		return f.send(t, authRefusalRequest{method: http.MethodPost, path: path, sessionID: sessionID, csrf: authRefusalCSRF, body: body}).Code
	}
	stepUp := "/api/account/v1/step-up/complete"
	wrong := map[string]string{"method": "totp", "code": "abcdef"}
	password := map[string]string{"method": "password", "password": authRefusalPassword}
	for range attemptLimit - 1 {
		if got := send(session, stepUp, wrong); got != http.StatusForbidden {
			t.Fatalf("誤ったコード status=%d", got)
		}
	}
	if got := send(session, stepUp, password); got != http.StatusNoContent {
		t.Fatalf("正しいパスワード status=%d", got)
	}
	login := map[string]string{"code": "abcdef", "return_to": secondFactorReturnTo}
	if got := send(pending, "/api/auth/totp", login); got != http.StatusUnauthorized {
		t.Fatalf("ログインの誤ったコード status=%d", got)
	}
	if got := send(pending, "/api/auth/totp", login); got != http.StatusTooManyRequests {
		t.Fatalf("入口をまたいだ制限の後 status=%d, want 429", got)
	}
	if got := send(session, stepUp, password); got != http.StatusNoContent {
		t.Fatalf("第二要素の制限の間の正しいパスワード status=%d, want 204", got)
	}
}
