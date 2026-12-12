package handlers_http_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// postedForm は、自動送信の HTML から読み取った送信先と hidden の入力である。
type postedForm struct {
	Method string
	Action string
	Fields url.Values
	Script string
}

// parsePostedForm は HTML を構文解析し、最初の form と script を取り出す。文字列の照合で読むと、
// escape の誤りでも値が一致して見えるためである。
func parsePostedForm(t *testing.T, body string) postedForm {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse form post HTML: %v", err)
	}
	form := postedForm{Fields: url.Values{}}
	forms := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			attrs := map[string]string{}
			for _, a := range n.Attr {
				attrs[a.Key] = a.Val
			}
			switch n.Data {
			case "form":
				forms++
				form.Method, form.Action = attrs["method"], attrs["action"]
			case "input":
				if attrs["type"] == "hidden" {
					form.Fields.Add(attrs["name"], attrs["value"])
				}
			case "script":
				if n.FirstChild != nil {
					form.Script += n.FirstChild.Data
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if forms != 1 {
		t.Fatalf("form post HTML has %d forms, want 1: %s", forms, body)
	}
	return form
}

// assertFormPostHeaders は、フォームの応答のヘッダーを OAuth 2.0 Form Post Response Mode と
// REQ-OAUTH2-103 の文面から検査する。期待値は製品の定数から作らない。
func assertFormPostHeaders(t *testing.T, header http.Header, redirectOrigin string) {
	t.Helper()
	if got := header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type=%q, want text/html", got)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", got)
	}
	csp := header.Get("Content-Security-Policy")
	directives := map[string]string{}
	for d := range strings.SplitSeq(csp, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(d), " ")
		directives[name] = value
	}
	if directives["form-action"] != redirectOrigin {
		t.Fatalf("CSP form-action=%q, want %q (csp=%q)", directives["form-action"], redirectOrigin, csp)
	}
	if script := directives["script-src"]; !strings.HasPrefix(script, "'sha256-") || strings.Contains(script, " ") {
		t.Fatalf("CSP script-src=%q, want a single script hash (csp=%q)", script, csp)
	}
	if directives["frame-ancestors"] != "'none'" {
		t.Fatalf("CSP frame-ancestors=%q, want 'none' (csp=%q)", directives["frame-ancestors"], csp)
	}
}

//spec:covers OAUTH-FORM-POST-RESPONSE, OAUTH-FORM-POST-ESCAPE, OAUTH-FORM-POST-NO-STORE: セッションのない prompt=none の拒否を、redirect_uri を action とする自動送信のフォームの hidden の error、state、iss で返し、属性の値を escape し、no-store を付けること
//spec:covers REQ-OAUTH2-103: form_post の要求の redirect_uri を確定した後のエラーを 200 のフォームで返し、form-action を redirect_uri のオリジンだけに、script-src を一つのハッシュだけにすること
//verify:operation Authorize: response_mode=form_post の拒否への 200 text/html のフォーム（action、hidden の error、state、iss、no-store、CSP）
func TestAuthorizeFormPostReturnsTheErrorAsAnAutoSubmittingForm(t *testing.T) {
	e, _ := newAuthorizeTestServer(t, nil, nil)
	// 属性の区切りとタグを閉じる文字を含め、escape を外すとフォームの構造が変わる値にする。
	state := `s"><script>alert(1)</script>&x=1`
	rec := runAuthorize(t, e, authorizeQuery(url.Values{
		"prompt": {"none"}, "response_mode": {"form_post"}, "state": {state},
	}))
	if rec.Code != http.StatusOK || rec.Header().Get("Location") != "" {
		t.Fatalf("status=%d Location=%q, want 200 without a redirect", rec.Code, rec.Header().Get("Location"))
	}
	assertFormPostHeaders(t, rec.Header(), "https://app.example.com")
	form := parsePostedForm(t, rec.Body.String())
	if !strings.EqualFold(form.Method, "post") || form.Action != authRedirectURI {
		t.Fatalf("form method=%q action=%q, want POST to %q", form.Method, form.Action, authRedirectURI)
	}
	want := url.Values{"error": {"login_required"}, "state": {state}, "iss": {"http://test/realms/default"}}
	for key, values := range want {
		if got := form.Fields[key]; len(got) != 1 || got[0] != values[0] {
			t.Fatalf("hidden %s=%q, want %q (fields=%v)", key, got, values, form.Fields)
		}
	}
	if form.Fields.Has("code") {
		t.Fatalf("an error response must not carry a code: %v", form.Fields)
	}
	if strings.Count(rec.Body.String(), "<script") != 1 {
		t.Fatalf("form post HTML must contain only the fixed auto-submit script: %s", rec.Body.String())
	}
}

//spec:covers REQ-OAUTH2-103: 同意済みのセッションへの form_post の要求に、認可コード、state、iss を hidden に持つフォームを /authorize から直接返し、トランザクションの Cookie を消すこと
func TestAuthorizeFormPostIssuesTheCodeAsAForm(t *testing.T) {
	authn := &authdomain.AuthenticationContext{
		UserID: "user_alice", AuthTime: time.Now().Unix(), AMR: []string{"pwd"}, SessionID: "sess-1",
	}
	consent := &oauthdomain.Consent{
		UserID: "user_alice", ClientID: authClientID, Scopes: []string{"openid", "profile"},
		State: oauthdomain.ConsentGranted, GrantedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Hour),
	}
	e, _ := newAuthorizeTestServer(t, authn, consent)
	rec := runAuthorize(t, e, authorizeQuery(url.Values{"response_mode": {"form_post"}, "state": {"st"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d Location=%q body=%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	assertFormPostHeaders(t, rec.Header(), "https://app.example.com")
	form := parsePostedForm(t, rec.Body.String())
	if form.Action != authRedirectURI || form.Fields.Get("code") == "" ||
		form.Fields.Get("state") != "st" || form.Fields.Get("iss") != "http://test/realms/default" {
		t.Fatalf("form action=%q fields=%v", form.Action, form.Fields)
	}
	cleared := false
	for _, cookie := range rec.Result().Cookies() {
		if strings.HasSuffix(cookie.Name, "idmagic_transaction") && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("the transaction cookie must be cleared after delivering the response: %v", rec.Result().Cookies())
	}
}

//spec:covers OAUTH-MULTIPLE-RESPONSE-MODE, OAUTH-RESPONSE-MODE-DEFAULT, OAUTH-RESPONSE-MODE-INVALID: 省いた要求と query の要求は query で返し、未知の値、大文字と小文字だけ異なる値、重複した値を invalid_request として redirect_uri のクエリで返すこと
//spec:covers OAUTH-MULTIPLE-RESPONSE-FRAGMENT: fragment の要求を応答方式として受け入れず、invalid_request を query で返すこと
//spec:covers REQ-OAUTH2-103: query と form_post 以外の response_mode か重複した response_mode を、state と iss を含む invalid_request として query で返すこと
func TestAuthorizeAnswersUnsupportedResponseModesInTheQuery(t *testing.T) {
	cases := []struct {
		name      string
		modes     []string
		wantError string
	}{
		{name: "omitted", modes: nil, wantError: "login_required"},
		{name: "query", modes: []string{"query"}, wantError: "login_required"},
		{name: "fragment", modes: []string{"fragment"}, wantError: "invalid_request"},
		{name: "unknown", modes: []string{"web_message"}, wantError: "invalid_request"},
		{name: "case differs", modes: []string{"Form_Post"}, wantError: "invalid_request"},
		{name: "empty", modes: []string{""}, wantError: "invalid_request"},
		{name: "duplicated", modes: []string{"form_post", "form_post"}, wantError: "invalid_request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newAuthorizeTestServer(t, nil, nil)
			extra := url.Values{"prompt": {"none"}, "state": {"st"}}
			if tc.modes != nil {
				extra["response_mode"] = tc.modes
			}
			rec := runAuthorize(t, e, authorizeQuery(extra))
			location, err := url.Parse(rec.Header().Get("Location"))
			if rec.Code != http.StatusSeeOther || err != nil {
				t.Fatalf("status=%d Location=%q body=%s, want a redirect", rec.Code, rec.Header().Get("Location"), rec.Body.String())
			}
			q := location.Query()
			if location.Scheme+"://"+location.Host+location.Path != authRedirectURI || location.Fragment != "" ||
				q.Get("error") != tc.wantError || q.Get("state") != "st" || q.Get("iss") != "http://test/realms/default" || q.Has("code") {
				t.Fatalf("Location=%q, want %s with state and iss in the query", location, tc.wantError)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-103: request object の拒否を、request object の中の response_mode を読まずに外側の response_mode で返すこと
//spec:covers OIDC-CORE-REQUEST-OBJECT-OUTER-PARAMETERS: 拒否の応答方式と state を外側のパラメーターだけで決め、request object の中を読まないこと
func TestAuthorizeAnswersRequestObjectRejectionsInTheOuterResponseMode(t *testing.T) {
	// 署名のない request object。中の値は外側と異なるので、読めば応答方式か state が変わる。
	unsignedRequestObject := func(claims string) string {
		encode := base64.RawURLEncoding.EncodeToString
		return encode([]byte(`{"alg":"none"}`)) + "." + encode([]byte(claims)) + "."
	}
	formPostInside := unsignedRequestObject(`{"response_mode":"form_post","state":"inner"}`)
	queryInside := unsignedRequestObject(`{"response_mode":"query","state":"inner"}`)
	const externalRequestURI = "https://client.example.org/request.jwt"

	for _, tc := range []struct {
		name      string
		extra     url.Values
		wantError string
		wantForm  bool
	}{
		{"request with form_post only inside", url.Values{"request": {formPostInside}}, "request_not_supported", false},
		{"request with form_post outside", url.Values{"request": {queryInside}, "response_mode": {"form_post"}}, "request_not_supported", true},
		{"request_uri without response_mode", url.Values{"request_uri": {externalRequestURI}}, "request_uri_not_supported", false},
		{"request_uri with form_post outside", url.Values{"request_uri": {externalRequestURI}, "response_mode": {"form_post"}}, "request_uri_not_supported", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newAuthorizeTestServer(t, nil, nil)
			tc.extra.Set("state", "st")
			rec := runAuthorize(t, e, authorizeQuery(tc.extra))
			var fields url.Values
			if tc.wantForm {
				if rec.Code != http.StatusOK || rec.Header().Get("Location") != "" {
					t.Fatalf("status=%d Location=%q, want a 200 form", rec.Code, rec.Header().Get("Location"))
				}
				form := parsePostedForm(t, rec.Body.String())
				if form.Action != authRedirectURI {
					t.Fatalf("form action=%q, want %q", form.Action, authRedirectURI)
				}
				fields = form.Fields
			} else {
				location, err := url.Parse(rec.Header().Get("Location"))
				if rec.Code != http.StatusSeeOther || err != nil ||
					location.Scheme+"://"+location.Host+location.Path != authRedirectURI {
					t.Fatalf("status=%d Location=%q body=%s, want a redirect in the query", rec.Code, rec.Header().Get("Location"), rec.Body.String())
				}
				fields = location.Query()
			}
			if fields.Get("error") != tc.wantError || fields.Get("state") != "st" ||
				fields.Get("iss") != "http://test/realms/default" || fields.Has("code") {
				t.Fatalf("response fields=%v, want %s with the outer state and iss", fields, tc.wantError)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-103: 保存した応答のないトランザクションの /authorize/response を 401 と transaction_unavailable で拒否すること
//verify:operation DeliverAuthorizationResponse: Cookie のない取得と保存した応答のないトランザクションへの 401 transaction_unavailable の Problem Details
func TestDeliverAuthorizationResponseWithoutAStoredResponseIsRejected(t *testing.T) {
	e, _ := newAuthorizeTestServer(t, nil, nil)
	start := runAuthorize(t, e, authorizeQuery(url.Values{"response_mode": {"form_post"}}))
	if start.Code != http.StatusSeeOther {
		t.Fatalf("/authorize status=%d, want 303 to the login", start.Code)
	}
	for _, withTransaction := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize/response", http.NoBody)
		if withTransaction {
			for _, cookie := range start.Result().Cookies() {
				req.AddCookie(cookie)
			}
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "transaction_unavailable") {
			t.Fatalf("transaction=%v status=%d body=%s, want 401 transaction_unavailable", withTransaction, rec.Code, rec.Body.String())
		}
	}
}
