package server_http_test

// ブラウザーのログイン経路を組み立て地点のテストが共有するヘルパー。
// 対話のログイン、第二要素、同意の JSON API と cookie の扱いをここに集める。

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"
)

const (
	trustedDeviceCookieName = "idmagic_trusted_device"
	trustedDeviceMaxAge     = 30 * 24 * 60 * 60
)

type browserFlow struct {
	Next       string `json:"next"`
	RedirectTo string `json:"redirect_to"`
}

type authTransaction struct {
	Kind              string `json:"kind"`
	CSRFToken         string `json:"csrf_token"`
	CanRememberDevice bool   `json:"can_remember_device"`
}

// signInWithTOTP はパスワードと TOTP で 1 回サインインし、rememberDevice を送るかどうかを
// 切り替える。第二要素まで到達しなかった場合は失敗させる。
func signInWithTOTP(
	t *testing.T,
	client *http.Client,
	base string,
	rememberDevice bool,
) authTransaction {
	t.Helper()
	resp := startAuthorization(t, client, base, "verifier-for-trusted-device-test-1234567890", "state")
	resp.Body.Close()
	login := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
	next := postJSON[browserFlow](t, client, base+"/api/auth/login", login.CSRFToken, map[string]any{
		"username": demoUsername, "password": demoPassword,
	})
	if next.Next != "/realms/default/totp" {
		t.Fatalf("login next=%q, want the second-factor step", next.Next)
	}
	second := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
	code, err := authentication.GenerateTOTP(totpTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	done, setCookies := postForCookies(t, client, base+"/api/auth/totp", second.CSRFToken, map[string]any{
		"code": code, "remember_device": rememberDevice,
	})
	if done.Next != "/realms/default/consent" {
		t.Fatalf("totp next=%q, want the consent step", done.Next)
	}
	if issued := findCookie(setCookies, trustedDeviceCookieName); rememberDevice && issued != nil {
		// cookiejar は属性を落とすので、発行時の Set-Cookie でしか確認できない。
		if !issued.HttpOnly || issued.SameSite != http.SameSiteLaxMode || issued.Path == "" {
			t.Fatalf("trusted device cookie attributes = %+v, want HttpOnly / SameSite=Lax / realm path", issued)
		}
	}
	return second
}

// postForCookies は postJSON と同じ POST を行い、レスポンスボディに加えて Set-Cookie を返す。
// cookiejar は属性を保持しないため、cookie の属性はここでしか検証できない。
func postForCookies(
	t *testing.T,
	client *http.Client,
	target, csrf string,
	payload any,
) (browserFlow, []*http.Cookie) {
	t.Helper()
	body := mustJSONBytes(t, payload)
	req, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("Origin", "http://test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST %s status=%d body=%s", target, resp.StatusCode, raw)
	}
	var result browserFlow
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
	return result, resp.Cookies()
}

// signInWithPasswordOn は指定したブラウザーでパスワードだけのログインを行う。
func signInWithPasswordOn(t *testing.T, client *http.Client, base string) (string, *http.Client) {
	t.Helper()
	resp := startAuthorization(t, client, base, "verifier-for-trusted-device-test-0987654321", "state2")
	resp.Body.Close()
	login := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
	if login.Kind != "login" {
		t.Fatalf("transaction kind=%q, want login", login.Kind)
	}
	next := postJSON[browserFlow](t, client, base+"/api/auth/login", login.CSRFToken, map[string]any{
		"username": demoUsername, "password": demoPassword,
	})
	return next.Next, client
}

// nextLoginClient は現在のブラウザーが持つ信頼済みデバイス cookie だけを引き継いだ、
// 新しいセッションのブラウザーを返す。セッション cookie は引き継がないので、次の
// /authorize は必ずログイン画面から始まる。
func nextLoginClient(t *testing.T, client *http.Client, base string) *http.Client {
	t.Helper()
	value := ""
	if cookie := trustedDeviceCookieOf(t, client, base); cookie != nil {
		value = cookie.Value
	}
	return browserClientWithCookie(t, base, value)
}

func trustedDeviceCookieOf(t *testing.T, client *http.Client, base string) *http.Cookie {
	t.Helper()
	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse %s: %v", base, err)
	}
	return findCookie(client.Jar.Cookies(parsed), trustedDeviceCookieName)
}

// sessionView は自分のセッション一覧の 1 行のうち、認可の判定が読む部分である。
type sessionView struct {
	Current bool     `json:"current"`
	AMR     []string `json:"amr"`
	ACR     string   `json:"acr"`
}

// currentSessionOf は、そのブラウザーがいま使っているセッションを返す。
// 一覧には前のログインのセッションも残るので、current の印で選ぶ。
func currentSessionOf(t *testing.T, client *http.Client, base string) sessionView {
	t.Helper()
	listed := getJSON[struct {
		Sessions []sessionView `json:"sessions"`
	}](t, client, base+"/api/account/v1/sessions")
	for _, session := range listed.Sessions {
		if session.Current {
			return session
		}
	}
	t.Fatalf("current と印の付いたセッションが無い: %+v", listed.Sessions)
	return sessionView{}
}

// postNoContent は 204 を返す self-service 操作を叩く。
func postNoContent(t *testing.T, client *http.Client, target, csrf string, payload any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader(mustJSONBytes(t, payload)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("Origin", "http://test")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST %s status=%d body=%s", target, resp.StatusCode, raw)
	}
}

// browserClientWithCookie は指定した信頼済みデバイス cookie だけを持つ別ブラウザーを作る。
func browserClientWithCookie(t *testing.T, base, value string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse %s: %v", base, err)
	}
	jar.SetCookies(parsed, []*http.Cookie{{Name: trustedDeviceCookieName, Value: value, Path: "/"}})
	return &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
