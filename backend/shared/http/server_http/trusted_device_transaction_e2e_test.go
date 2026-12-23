package server_http_test

// 「このデバイスを記憶する」の導線を出すかどうかは、Authentication の PendingStep が決めた
// 値を OAuth2 の transaction 応答が運ぶ。値の規則は Authentication のテストが、ここでは
// 二つのモジュールを結線した応答だけを確かめる。

import (
	"net/url"
	"strings"
	"testing"
)

//spec:covers REQ-AUTHENTICATION-026: テナントの trusted_device_max_age_seconds が設定されていれば第二要素の画面へ can_remember_device を返し、未設定なら返さないことを固定する。
func TestTrustedDeviceConsentIsAdvertisedOnlyWhenTheTenantEnablesIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		maxAge int
		want   bool
	}{
		{"テナントが有効にしていれば導線を出す", trustedDeviceMaxAge, true},
		{"テナントが無効なら導線を出さない", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTOTPServer(t, totpServerOptions{
				totpSecret: totpTestSecret, requireMFA: true,
				trustedDeviceMaxAgeSeconds: tc.maxAge,
			})
			defer srv.Close()
			base := srv.URL + "/realms/default"
			client := browserClient(t)

			transaction := getJSON[struct {
				CSRFToken string `json:"csrf_token"`
			}](t, client, base+"/api/auth/transaction?return_to="+url.QueryEscape("/realms/default/admin"))
			login := postJSON[map[string]string](t, client, base+"/api/auth/login", transaction.CSRFToken,
				map[string]string{"username": demoUsername, "password": demoPassword, "return_to": "/realms/default/admin"})
			if !strings.HasPrefix(login["next"], "/realms/default/totp") {
				t.Fatalf("login next=%q, want the second-factor step", login["next"])
			}

			pending := getJSON[struct {
				Kind              string `json:"kind"`
				CanRememberDevice bool   `json:"can_remember_device"`
			}](t, client, base+"/api/auth/transaction?return_to="+url.QueryEscape("/realms/default/admin"))
			if pending.Kind != "totp" || pending.CanRememberDevice != tc.want {
				t.Fatalf("transaction = %+v, want kind=totp can_remember_device=%v", pending, tc.want)
			}
		})
	}
}
