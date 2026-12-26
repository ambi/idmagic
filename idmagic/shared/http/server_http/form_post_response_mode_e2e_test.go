package server_http_test

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const formPostVerifier = "verifier-for-the-form-post-response-mode-1234567890"

// readFormPost は自動送信の HTML を構文解析し、送信先と hidden の入力を返す。
func readFormPost(t *testing.T, resp *http.Response) (string, url.Values) {
	t.Helper()
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("status=%d content-type=%q body=%s, want a 200 HTML form", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if resp.Header.Get("Cache-Control") != "no-store" ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "form-action http://localhost:3000;") {
		t.Fatalf("headers Cache-Control=%q CSP=%q", resp.Header.Get("Cache-Control"), resp.Header.Get("Content-Security-Policy"))
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("parse form post: %v", err)
	}
	var method, action string
	fields := url.Values{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			attrs := map[string]string{}
			for _, a := range n.Attr {
				attrs[a.Key] = a.Val
			}
			switch {
			case n.Data == "form":
				method, action = attrs["method"], attrs["action"]
			case n.Data == "input" && attrs["type"] == "hidden":
				fields.Add(attrs["name"], attrs["value"])
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if !strings.EqualFold(method, "post") {
		t.Fatalf("form method=%q, want post: %s", method, body)
	}
	return action, fields
}

// followBrowserRedirect は SPA が redirect_to へ移るのと同じく、IdMagic の相対パスを取得する。
func followBrowserRedirect(t *testing.T, client *http.Client, origin, redirectTo string) *http.Response {
	t.Helper()
	if redirectTo != "/realms/default/authorize/response" {
		t.Fatalf("redirect_to=%q, want the delivery URL without the response in it", redirectTo)
	}
	resp, err := client.Get(origin + redirectTo)
	if err != nil {
		t.Fatalf("GET %s: %v", redirectTo, err)
	}
	return resp
}

// TestFormPostResponseModeDeliversTheCodeAfterBrowserConsent は、SPA のログインと同意の API を
// 通った form_post の認可が、配送の URL のフォームで認可コードを返し、そのコードを正式な
// トークンエンドポイントで交換できることを確かめる。
//
//spec:covers REQ-OAUTH2-103: 同意の API の続きの form_post の応答を保存して redirect_to に /authorize/response を返し、最初の取得だけが code、state、iss を hidden に持つ redirect_uri へのフォームを返し、二度目は 401 の transaction_unavailable になること
//spec:covers OAUTH-FORM-POST-RESPONSE, OAUTH-FORM-POST-NO-STORE: 認可コードを redirect_uri を action とする自動送信のフォームで返し、no-store を付けること
//verify:operation DeliverAuthorizationResponse: 保存した応答の 200 text/html のフォーム（action、hidden の code、state、iss、no-store、CSP）と、二度目の取得への 401 transaction_unavailable
func TestFormPostResponseModeDeliversTheCodeAfterBrowserConsent(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	defer srv.Close()
	base := srv.URL + "/realms/default"
	client := browserClient(t)
	resp := startAuthorizationWith(t, client, base, formPostVerifier, "opaque-state", url.Values{"response_mode": {"form_post"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("/authorize status=%d, want 303 to the login", resp.StatusCode)
	}
	login := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
	if next := postJSON[browserFlow](t, client, base+"/api/auth/login", login.CSRFToken, map[string]any{
		"username": demoUsername, "password": demoPassword,
	}); next.Next != "/realms/default/consent" {
		t.Fatalf("login next=%q redirect=%q, want the consent", next.Next, next.RedirectTo)
	}
	consent := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
	allowed := postJSON[browserFlow](t, client, base+"/api/auth/consent", consent.CSRFToken, map[string]string{"action": "allow"})
	// 配送の後に Cookie を消すだけでなく、応答そのものを一度しか返さないことを観測するため、
	// 配送の前の Cookie を控えて再送する。
	deliveryURL, _ := url.Parse(srv.URL + allowed.RedirectTo)
	cookiesBeforeDelivery := client.Jar.Cookies(deliveryURL)

	action, fields := readFormPost(t, followBrowserRedirect(t, client, srv.URL, allowed.RedirectTo))
	if action != demoRedirectURI || fields.Get("code") == "" || fields.Get("state") != "opaque-state" ||
		fields.Get("iss") != "http://test/realms/default" || fields.Has("error") {
		t.Fatalf("form action=%q fields=%v", action, fields)
	}
	token := postTokenForm(t, client, srv.URL, url.Values{
		"grant_type": {"authorization_code"}, "code": {fields.Get("code")},
		"code_verifier": {formPostVerifier}, "redirect_uri": {demoRedirectURI},
	})
	if token.status != http.StatusOK || token.body["access_token"] == nil {
		t.Fatalf("the code from the form was not exchanged: status=%d body=%v", token.status, token.body)
	}

	replay, _ := http.NewRequest(http.MethodGet, deliveryURL.String(), http.NoBody)
	for _, cookie := range cookiesBeforeDelivery {
		replay.AddCookie(cookie)
	}
	again, err := http.DefaultClient.Do(replay)
	if err != nil {
		t.Fatalf("GET %s again: %v", allowed.RedirectTo, err)
	}
	defer again.Body.Close()
	body, _ := io.ReadAll(again.Body)
	if again.StatusCode != http.StatusUnauthorized || !bytes.Contains(body, []byte("transaction_unavailable")) {
		t.Fatalf("second delivery status=%d body=%s, want 401 transaction_unavailable", again.StatusCode, body)
	}
}

// TestFormPostResponseModeDeliversBrowserDenials は、同意の拒否と、Authentication のログインが
// 決める拒否も、配送の URL のフォームで返すことを確かめる。
//
//spec:covers REQ-OAUTH2-103: 同意の API の拒否と、ログインの API が決める unmet_authentication_requirements を、配送の URL の error、state、iss を持つフォームで返すこと
func TestFormPostResponseModeDeliversBrowserDenials(t *testing.T) {
	t.Parallel()
	t.Run("consent denied", func(t *testing.T) {
		srv := newServer(t)
		defer srv.Close()
		base := srv.URL + "/realms/default"
		client := browserClient(t)
		resp := startAuthorizationWith(t, client, base, formPostVerifier, "deny-state", url.Values{"response_mode": {"form_post"}})
		resp.Body.Close()
		login := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
		postJSON[browserFlow](t, client, base+"/api/auth/login", login.CSRFToken, map[string]any{
			"username": demoUsername, "password": demoPassword,
		})
		consent := getJSON[authTransaction](t, client, base+"/api/auth/transaction")
		denied := postJSON[browserFlow](t, client, base+"/api/auth/consent", consent.CSRFToken, map[string]string{"action": "deny"})
		action, fields := readFormPost(t, followBrowserRedirect(t, client, srv.URL, denied.RedirectTo))
		if action != demoRedirectURI || fields.Get("error") != "access_denied" || fields.Get("state") != "deny-state" ||
			fields.Get("iss") != "http://test/realms/default" || fields.Has("code") {
			t.Fatalf("form action=%q fields=%v", action, fields)
		}
	})
	t.Run("sign-in cannot meet the requested level", func(t *testing.T) {
		srv := newTOTPServer(t, totpServerOptions{})
		defer srv.Close()
		base := srv.URL + "/realms/default"
		client := browserClient(t)
		denied := loginWithPasswordAfter(t, client, base, url.Values{"acr_values": {requestedMFA}, "response_mode": {"form_post"}})
		action, fields := readFormPost(t, followBrowserRedirect(t, client, srv.URL, denied.RedirectTo))
		if action != demoRedirectURI || fields.Get("error") != "unmet_authentication_requirements" ||
			fields.Get("state") != "state" || fields.Get("iss") != "http://test/realms/default" || fields.Has("code") {
			t.Fatalf("form action=%q fields=%v", action, fields)
		}
	})
}
