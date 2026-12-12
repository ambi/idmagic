package handlers_http_test

// OpenID Foundation の適合試験スイート（release-v5.3.5）の OIDC basic の計画が確かめる振る舞いを、
// ブラウザーの流れで /authorize から /token、/userinfo まで通して確かめる。スイートの試験モジュールとの
// 対応は wi-33 の対応表が持つ。スイートそのものは重いので手動で実行し（wi-56538）、毎回の CI はこの
// テストが担う。
//
// 期待値は OIDC Core 1.0 と RFC 6749 の条文から書き、IdMagic の定数から作らない。発行者と署名方式は
// Discovery の文書から、署名の鍵は jwks_uri から読み、署名した側の鍵を直接使わない。

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

// 試験モジュール oidcc-server。Core §3.1.3.7 が RP に求める ID トークンの検証を、OP の側から確かめる。
// nonce を送らない認可コードの流れも成立することを同じ流れで読む（oidcc-ensure-request-without-nonce-succeeds-for-code-flow、
// Core §3.1.2.1 は nonce を認可コードの流れでは任意とする）。
//
//spec:covers OIDC-CORE-ID-TOKEN, OIDC-CORE-ID-TOKEN-SIGNING: 公開の JWKS と Discovery が示す方式で ID トークンの署名を検証でき、iss、aud、sub、exp、iat が Core §2 の意味を持つ。
func TestOIDCIDTokenVerifiesWithThePublishedJWKSAndCarriesTheCoreClaims(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	discovery := discoveryDocument(t, browser)

	before := time.Now().Add(-time.Minute).Unix()
	query := stack.AuthorizationQuery(codeVerifier, map[string]string{"scope": "openid"})
	query.Del("nonce")
	code, _ := browser.AuthorizationCode(t, query)
	_, tokens := exchangeOrFail(t, browser, code)
	idToken, _ := tokens["id_token"].(string)

	claims := verifyIDToken(t, browser, discovery, idToken)
	if claims["iss"] != discovery["issuer"] {
		t.Fatalf("iss=%v, want the Discovery issuer %v (Core §3.1.3.7 step 2)", claims["iss"], discovery["issuer"])
	}
	if !audienceContains(claims["aud"], stack.BrowserClientID) {
		t.Fatalf("aud=%v does not contain the client_id %q (Core §3.1.3.7 step 3)", claims["aud"], stack.BrowserClientID)
	}
	if sub, _ := claims["sub"].(string); sub == "" {
		t.Fatalf("sub is missing: %v", claims)
	}
	iat, _ := claims["iat"].(float64)
	exp, _ := claims["exp"].(float64)
	if int64(iat) < before || int64(exp) <= time.Now().Unix() || exp <= iat {
		t.Fatalf("iat=%v exp=%v are not a current validity window", iat, exp)
	}
	if _, present := claims["nonce"]; present {
		t.Fatalf("the request sent no nonce, but the ID Token carries one: %v", claims["nonce"])
	}
}

// 試験モジュール oidcc-display-page、oidcc-display-popup、oidcc-ui-locales、oidcc-claims-locales、
// oidcc-login-hint、oidcc-ensure-request-with-unknown-parameter-succeeds。Core §15.1 は display、
// ui_locales、claims_locales を「使っても誤りにならない」水準で必須とし、§3.1.2.2 は知らない
// パラメーターを無視するよう求める。
func TestOIDCOptionalAndUnknownAuthorizationParametersDoNotCauseErrors(t *testing.T) {
	for name, extra := range map[string]map[string]string{
		"display=page":        {"display": "page"},
		"display=popup":       {"display": "popup"},
		"ui_locales":          {"ui_locales": "se"},
		"claims_locales":      {"claims_locales": "se"},
		"login_hint":          {"login_hint": "buffy@idp.example"},
		"unknown parameter":   {"extra": "foobar"},
		"all of them at once": {"display": "page", "ui_locales": "se", "claims_locales": "se", "login_hint": "buffy@idp.example", "extra": "foobar"},
	} {
		t.Run(name, func(t *testing.T) {
			// 同意はスタックに残るので、事例ごとにスタックを分けて、毎回ログインと同意を通す。
			s := stack.New(t, stack.WithBrowserFlow())
			browser := s.Browser(t, tenancydomain.DefaultRealm)
			code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(codeVerifier, extra))
			exchangeOrFail(t, browser, code)
		})
	}
}

// 試験モジュール oidcc-alternate-happy-flow。RFC 6749 §3.3 は scope を順序のない集合とし、
// 問い合わせのパラメーターの順序にも意味はない。
func TestOIDCAuthorizationDoesNotDependOnScopeOrParameterOrder(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)

	// url.Values.Encode はキーを並べ替えるので、逆順の文字列を手で組む。
	ordered := stack.AuthorizationQuery(codeVerifier, map[string]string{"scope": "profile openid"})
	keys := make([]string, 0, len(ordered))
	for key := range ordered {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	slices.Reverse(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(ordered.Get(key)))
	}
	_ = browser.AuthorizeRawQuery(t, strings.Join(parts, "&")).Body.Close()
	browser.SignIn(t, "user", stack.UserPassword)
	redirect, err := url.Parse(browser.Consent(t, "allow"))
	if err != nil {
		t.Fatal(err)
	}
	code := redirect.Query().Get("code")
	if code == "" {
		t.Fatalf("no authorization code for the reordered request: %s", redirect)
	}
	_, tokens := exchangeOrFail(t, browser, code)
	scope, _ := tokens["scope"].(string)
	if granted := strings.Fields(scope); !slices.Contains(granted, "openid") || !slices.Contains(granted, "profile") {
		t.Fatalf("scope=%q, want both openid and profile", scope)
	}
}

// 試験モジュール oidcc-prompt-none-logged-in、oidcc-id-token-hint。Core §3.1.2.1 は prompt=none で
// 認証と同意の画面を出さないことを求め、id_token_hint は「あれば成功を返すべき」入力である。
//
//spec:covers OIDC-CORE-CODE-FLOW, OIDC-CORE-PROMPT-NONE: セッションと同意のある prompt=none は UI を経ずに登録済みの redirect_uri へコードを返し、id_token_hint を添えても成功し、二つの ID トークンの sub が一致する。
func TestOIDCPromptNoneWithASessionReturnsACodeForTheSameSubject(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(codeVerifier, nil))
	_, first := exchangeOrFail(t, browser, code)
	firstIDToken, _ := first["id_token"].(string)

	for name, extra := range map[string]map[string]string{
		"prompt=none":                 {"prompt": "none"},
		"prompt=none + id_token_hint": {"prompt": "none", "id_token_hint": firstIDToken},
	} {
		t.Run(name, func(t *testing.T) {
			response := browser.Authorize(t, stack.AuthorizationQuery(codeVerifier, extra))
			code := codeAtRedirectURI(t, response)
			_, second := exchangeOrFail(t, browser, code)
			secondIDToken, _ := second["id_token"].(string)
			if got, want := jwtClaims(t, secondIDToken)["sub"], jwtClaims(t, firstIDToken)["sub"]; got != want {
				t.Fatalf("sub=%v, want the first sign-in's sub %v", got, want)
			}
		})
	}
}

// 試験モジュール oidcc-max-age-10000 と oidcc-max-age-1 の auth_time の部分。Core §3.1.2.1 は、経過が
// max_age を超えたときだけ再認証を求め、max_age を使った ID トークンに auth_time を必須とする。
// 期間を超えたときの再認証は TestAuthorizeMaxAgeBeyondLastAuthForcesReauthentication が確かめる。
func TestOIDCMaxAgeWithinTheWindowSkipsLoginAndReturnsAuthTime(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(codeVerifier,
		map[string]string{"max_age": "15000"}))
	_, first := exchangeOrFail(t, browser, code)
	firstIDToken, _ := first["id_token"].(string)
	firstAuthTime, present := jwtClaims(t, firstIDToken)["auth_time"]
	if !present {
		t.Fatalf("the ID Token for a max_age request has no auth_time: %v", jwtClaims(t, firstIDToken))
	}

	response := browser.Authorize(t, stack.AuthorizationQuery(codeVerifier,
		map[string]string{"max_age": "10000"}))
	code = codeAtRedirectURI(t, response)
	_, second := exchangeOrFail(t, browser, code)
	secondIDToken, _ := second["id_token"].(string)
	if got := jwtClaims(t, secondIDToken)["auth_time"]; got != firstAuthTime {
		t.Fatalf("auth_time=%v, want the unchanged sign-in time %v", got, firstAuthTime)
	}
}

// 試験モジュール oidcc-response-type-missing。RFC 6749 §4.1.1 は response_type を必須とし、ない要求に
// コードを発行してはならない。
func TestOIDCAuthorizationWithoutResponseTypeIssuesNoCode(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	response := browser.Authorize(t, stack.AuthorizationQuery(codeVerifier, map[string]string{"response_type": ""}))
	assertNoAuthorizationCode(t, response, "response_type のない認可要求")
	s.Events.AssertNotEmitted(t, "AuthorizationCodeIssued")
}

// 試験モジュール oidcc-ensure-request-with-acr-values-succeeds。Core §15.1 は acr_values の要求を
// 「使っても誤りにならない」水準で必須とし、スイートは Discovery の acr_values_supported を全部並べて送る。
// §3.1.2.1 の acr_values は優先順の希望の並びなので、パスワードだけで認証した利用者にも成功を返す。
// 第二要素を持たない利用者に MFA の値だけを求めた要求の拒否は、OIDC-UNMET-AUTHENTICATION-REQUIREMENTS が定める別の振る舞いである。
func TestOIDCAuthorizationWithTheAdvertisedACRValuesSucceeds(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	advertised := stringList(t, discoveryDocument(t, browser)["acr_values_supported"])
	if len(advertised) == 0 {
		t.Fatal("Discovery advertises no acr_values_supported")
	}

	code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(codeVerifier,
		map[string]string{"acr_values": strings.Join(advertised, " ")}))
	exchangeOrFail(t, browser, code)
}

// 試験モジュール oidcc-userinfo-get、oidcc-userinfo-post-header。Core §5.3 は UserInfo に GET と POST の
// 両方を求め、§5.3.2 は sub を必ず返し ID トークンの sub と一致させることを求める。
//
//spec:covers OIDC-CORE-USERINFO: GET と POST のどちらの UserInfo も、Bearer のアクセストークンに ID トークンと同じ sub を返す。
func TestOIDCUserInfoAnswersGETAndPOSTWithTheIDTokenSubject(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(codeVerifier, nil))
	_, tokens := exchangeOrFail(t, browser, code)
	accessToken, _ := tokens["access_token"].(string)
	idToken, _ := tokens["id_token"].(string)
	want := jwtClaims(t, idToken)["sub"]

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			status, body := browser.UserInfo(t, method, accessToken)
			if status != http.StatusOK {
				t.Fatalf("%s /userinfo status=%d body=%v", method, status, body)
			}
			if body["sub"] != want {
				t.Fatalf("%s /userinfo sub=%v, want the ID Token's sub %v", method, body["sub"], want)
			}
		})
	}
}

// 試験モジュール oidcc-scope-profile と oidcc-scope-email。スイートは UserInfo に返るクレームを読み、
// ID トークンに載ることを警告するが、IdMagic は両方に同じクレームを載せる。未確認のメールアドレスでは、
// 省かれた email_verified と false の email_verified を区別できるように、両方が false を返すことも読む。
//
//spec:covers REQ-OAUTH2-106: profile と email を許可した認可コードの流れで、ID トークンが UserInfo の返す sub とクレームをすべて同じ値で持つ。
//spec:covers REQ-OAUTH2-013: 未確認のメールアドレスの email_verified を UserInfo が省かずに false で返す。
func TestOIDCIDTokenCarriesTheSameScopeClaimsAsUserInfo(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	user, err := s.Users.FindBySub(context.Background(), stack.UserID)
	if err != nil || user == nil {
		t.Fatalf("seeded user: user=%v err=%v", user, err)
	}
	user.Name, user.GivenName, user.FamilyName = new("Carol Q"), new("Carol"), new("Q")
	user.Email, user.EmailVerified = new("carol@example.com"), false
	if err := s.Users.Save(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	browser := s.Browser(t, tenancydomain.DefaultRealm)
	discovery := discoveryDocument(t, browser)
	code, _ := browser.AuthorizationCode(t, stack.AuthorizationQuery(codeVerifier, map[string]string{"scope": "openid profile email"}))
	_, tokens := exchangeOrFail(t, browser, code)
	accessToken, _ := tokens["access_token"].(string)
	idToken := verifyIDToken(t, browser, discovery, tokens["id_token"].(string))

	status, userInfo := browser.UserInfo(t, http.MethodGet, accessToken)
	if status != http.StatusOK {
		t.Fatalf("/userinfo status=%d body=%v", status, userInfo)
	}
	for _, claim := range []string{"name", "given_name", "family_name", "preferred_username", "updated_at", "email", "email_verified"} {
		if _, present := userInfo[claim]; !present {
			t.Fatalf("UserInfo lacks %s for the profile and email scopes: %v", claim, userInfo)
		}
	}
	if userInfo["email_verified"] != false {
		t.Fatalf("UserInfo email_verified=%v, want false for an unverified address", userInfo["email_verified"])
	}
	for claim, want := range userInfo {
		if got, present := idToken[claim]; !present || got != want {
			t.Errorf("ID Token %s=%v (present=%v), want the UserInfo value %v", claim, got, present, want)
		}
	}
}

// 試験モジュール oidcc-ensure-post-request-succeeds。Core §3.1.2.1 は認可エンドポイントに GET と POST の
// 両方を求め、POST ではパラメーターをフォームの本文で送る。
//
//spec:covers OIDC-CORE-CODE-FLOW: フォームの本文で POST した認可要求が、ログインと同意を経て登録済みの redirect_uri へ交換できるコードを返す。
//verify:operation PostAuthorize: フォームの本文の認可要求からログインへの 303 と、同意の後のコードと state
func TestOIDCPostAuthorizationRequestIssuesAnExchangeableCode(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)

	response := browser.AuthorizeForm(t, stack.AuthorizationQuery(codeVerifier, nil))
	if response.StatusCode != http.StatusSeeOther || !strings.HasSuffix(response.Header.Get("Location"), "/login") {
		t.Fatalf("status=%d Location=%q, want 303 to the sign-in page", response.StatusCode, response.Header.Get("Location"))
	}
	browser.SignIn(t, "user", stack.UserPassword)
	redirect := browser.Consent(t, "allow")
	if !strings.HasPrefix(redirect, stack.BrowserRedirectURI) {
		t.Fatalf("redirect_to=%q does not point at the registered redirect_uri", redirect)
	}
	parsed, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Query().Get("state"); got != "opaque-state" {
		t.Fatalf("state=%q, want the value sent in the body", got)
	}
	exchangeOrFail(t, browser, parsed.Query().Get("code"))
}

// POST の認可要求は本文だけを読み、問い合わせ文字列の値を使わない（Keycloak、node-oidc-provider、
// Spring Authorization Server と同じ扱い）。本文はフォームの形式で送る（Core §3.1.2.1）。
//
//spec:covers OIDC-CORE-CODE-FLOW: POST の認可要求は本文のフォームだけから読み、問い合わせ文字列の値で要求の意味を変えず、フォームでない本文を invalid_request で拒否する。
//spec:covers RFC6749-DUPLICATE-PARAMETERS: POST の本文で重ねた単一値のパラメーターを invalid_request で拒否する。
//verify:operation PostAuthorize: 問い合わせだけの値、フォームでない本文、本文の重複への 400 JSON の invalid_request
func TestOIDCPostAuthorizationRequestReadsOnlyTheFormBody(t *testing.T) {
	t.Run("query values do not override the body", func(t *testing.T) {
		s := stack.New(t, stack.WithBrowserFlow())
		browser := s.Browser(t, tenancydomain.DefaultRealm)
		overriding := url.Values{
			"response_type": {"token"},
			"redirect_uri":  {"https://attacker.example/cb"},
			"state":         {"from-the-query"},
		}
		body := stack.AuthorizationQuery(codeVerifier, nil).Encode()
		_ = browser.AuthorizePost(t, "application/x-www-form-urlencoded", body, overriding.Encode()).Body.Close()
		browser.SignIn(t, "user", stack.UserPassword)
		redirect, err := url.Parse(browser.Consent(t, "allow"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(redirect.String(), stack.BrowserRedirectURI) || redirect.Query().Get("state") != "opaque-state" {
			t.Fatalf("redirect=%s, want the body's redirect_uri and state", redirect)
		}
		exchangeOrFail(t, browser, redirect.Query().Get("code"))
	})

	duplicated := stack.AuthorizationQuery(codeVerifier, nil)
	duplicated.Add("client_id", stack.BrowserClientID)
	for name, request := range map[string]struct{ contentType, body, query string }{
		"parameters only in the query": {
			"application/x-www-form-urlencoded", "", stack.AuthorizationQuery(codeVerifier, nil).Encode(),
		},
		"JSON body": {
			"application/json", `{"client_id":"` + stack.BrowserClientID + `","response_type":"code"}`, "",
		},
		"duplicated client_id in the body": {
			"application/x-www-form-urlencoded", duplicated.Encode(), "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := stack.New(t, stack.WithBrowserFlow())
			browser := s.Browser(t, tenancydomain.DefaultRealm)
			response := browser.AuthorizePost(t, request.contentType, request.body, request.query)
			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status=%d Location=%q, want 400", response.StatusCode, response.Header.Get("Location"))
			}
			var body map[string]any
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["error"] != "invalid_request" {
				t.Fatalf("error=%v, want invalid_request", body["error"])
			}
			s.Events.AssertNotEmitted(t, "AuthorizationCodeIssued")
		})
	}
}

// POST の本文で送った PAR の request_uri と prompt=none は、GET と同じ処理を通る（RFC 9126 §4、Core §3.1.2.1）。
//
//spec:covers RFC6749-AUTHORIZATION-CODE: POST の本文の request_uri が事前送信した要求を引き、prompt=none がセッションのない要求に login_required を、セッションと同意のある要求にコードを返す。
func TestOIDCPostAuthorizationRequestHonorsPARAndPromptNone(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	browser := s.Browser(t, tenancydomain.DefaultRealm)

	response := browser.AuthorizeForm(t, stack.AuthorizationQuery(codeVerifier, map[string]string{"prompt": "none"}))
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(location.String(), stack.BrowserRedirectURI) || location.Query().Get("error") != "login_required" {
		t.Fatalf("status=%d Location=%s, want login_required at the redirect_uri", response.StatusCode, location)
	}

	status, pushed := browser.PushAuthorizationRequest(t, stack.AuthorizationQuery(codeVerifier, nil))
	if status != http.StatusCreated {
		t.Fatalf("/par status=%d body=%v", status, pushed)
	}
	requestURI, _ := pushed["request_uri"].(string)
	_ = browser.AuthorizeForm(t, url.Values{"client_id": {stack.BrowserClientID}, "request_uri": {requestURI}}).Body.Close()
	browser.SignIn(t, "user", stack.UserPassword)
	redirect, err := url.Parse(browser.Consent(t, "allow"))
	if err != nil {
		t.Fatal(err)
	}
	exchangeOrFail(t, browser, redirect.Query().Get("code"))

	response = browser.AuthorizeForm(t, stack.AuthorizationQuery(codeVerifier, map[string]string{"prompt": "none"}))
	exchangeOrFail(t, browser, codeAtRedirectURI(t, response))
}

func exchangeOrFail(t *testing.T, browser *stack.Browser, code string) (int, map[string]any) {
	t.Helper()
	status, body := browser.ExchangeCode(t, code, codeVerifier)
	if status != http.StatusOK {
		t.Fatalf("認可コードの交換 status=%d body=%v", status, body)
	}
	return status, body
}

// codeAtRedirectURI は、UI を経ずに登録済みの redirect_uri へコードが返ったことを確かめて、そのコードを返す。
func codeAtRedirectURI(t *testing.T, response *http.Response) string {
	t.Helper()
	location := response.Header.Get("Location")
	if !strings.HasPrefix(location, stack.BrowserRedirectURI) {
		t.Fatalf("status=%d Location=%q does not point at the registered redirect_uri", response.StatusCode, location)
	}
	redirect, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	code := redirect.Query().Get("code")
	if code == "" {
		t.Fatalf("the redirect carries no code: %s", location)
	}
	return code
}

func discoveryDocument(t *testing.T, browser *stack.Browser) map[string]any {
	t.Helper()
	status, document := browser.Get(t, "/.well-known/openid-configuration")
	if status != http.StatusOK {
		t.Fatalf("GET /.well-known/openid-configuration status=%d", status)
	}
	return document
}

// verifyIDToken は Discovery の jwks_uri から鍵を読み、id_token_signing_alg_values_supported の方式で
// 署名を検証して、payload を返す。
func verifyIDToken(t *testing.T, browser *stack.Browser, discovery map[string]any, idToken string) map[string]any {
	t.Helper()
	issuer, _ := discovery["issuer"].(string)
	jwksURI, _ := discovery["jwks_uri"].(string)
	if !strings.HasPrefix(jwksURI, issuer) {
		t.Fatalf("jwks_uri=%q is not under the issuer %q", jwksURI, issuer)
	}
	status, rawSet := browser.Get(t, strings.TrimPrefix(jwksURI, issuer))
	if status != http.StatusOK {
		t.Fatalf("GET jwks_uri status=%d", status)
	}
	encoded, err := json.Marshal(rawSet)
	if err != nil {
		t.Fatal(err)
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(encoded, &keys); err != nil {
		t.Fatalf("jwks_uri is not a JWK Set: %v", err)
	}
	var algorithms []jose.SignatureAlgorithm
	for _, alg := range stringList(t, discovery["id_token_signing_alg_values_supported"]) {
		algorithms = append(algorithms, jose.SignatureAlgorithm(alg))
	}
	// Core §2 は ID トークンを JWS Compact Serialization で表す。
	signed, err := jose.ParseSignedCompact(idToken, algorithms)
	if err != nil {
		t.Fatalf("the ID Token is not signed with an advertised algorithm %v: %v", algorithms, err)
	}
	kid := signed.Signatures[0].Header.KeyID
	matching := keys.Key(kid)
	if len(matching) == 0 {
		t.Fatalf("no key with kid %q in jwks_uri", kid)
	}
	payload, err := signed.Verify(matching[0])
	if err != nil {
		t.Fatalf("the ID Token signature does not verify with the published key: %v", err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func stringList(t *testing.T, value any) []string {
	t.Helper()
	raw, ok := value.([]any)
	if !ok {
		t.Fatalf("not a JSON array of strings: %#v", value)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		text, ok := item.(string)
		if !ok {
			t.Fatalf("not a string: %#v", item)
		}
		out = append(out, text)
	}
	return out
}

// 試験モジュール oidcc-unsigned-request-object-supported-correctly-or-rejected-as-unsupported、
// oidcc-request-uri-unsigned-supported-correctly-or-rejected-as-unsupported ほか。IdMagic は request object
// に対応しないので、Core §6.1 は request を、§6.2 は request_uri を、それぞれ request_not_supported と
// request_uri_not_supported で拒否するよう求める。PAR が発行した request_uri（RFC 9126 の URN）は
// 対象外で、無効なら RFC 9126 §4 の invalid_request_uri のままである。拒否は redirect_uri を安全に
// 確定できたときだけ、state と発行者の識別子を添えて redirect_uri へ返す。
//
//spec:covers OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED, OIDC-CORE-REQUEST-OBJECT-ERROR-REDIRECT, OIDC-CORE-REQUEST-OBJECT-PAR: request と PAR 以外の request_uri を、確定した redirect_uri へ request_not_supported と request_uri_not_supported で返し、確定できなければリダイレクトしない。
func TestOIDCAuthorizationRejectsRequestObjectsAsUnsupported(t *testing.T) {
	const unsignedRequestObject = "eyJhbGciOiJub25lIn0.eyJzdGF0ZSI6Im9wYXF1ZS1zdGF0ZSJ9."

	for _, test := range []struct {
		name  string
		extra map[string]string
		want  string
	}{
		{"request", map[string]string{"request": unsignedRequestObject}, "request_not_supported"},
		{"request_uri that PAR did not issue", map[string]string{"request_uri": "https://client.example.org/request.jwt"}, "request_uri_not_supported"},
	} {
		t.Run(test.name+" over GET", func(t *testing.T) {
			s := stack.New(t, stack.WithBrowserFlow())
			browser := s.Browser(t, tenancydomain.DefaultRealm)
			assertAuthorizationErrorAtRedirectURI(t, browser.Authorize(t, stack.AuthorizationQuery(codeVerifier, test.extra)), test.want)
			s.Events.AssertNotEmitted(t, "AuthorizationCodeIssued")
		})
		t.Run(test.name+" over POST", func(t *testing.T) {
			s := stack.New(t, stack.WithBrowserFlow())
			browser := s.Browser(t, tenancydomain.DefaultRealm)
			assertAuthorizationErrorAtRedirectURI(t, browser.AuthorizeForm(t, stack.AuthorizationQuery(codeVerifier, test.extra)), test.want)
		})
		t.Run(test.name+" with an unregistered redirect_uri", func(t *testing.T) {
			s := stack.New(t, stack.WithBrowserFlow())
			browser := s.Browser(t, tenancydomain.DefaultRealm)
			extra := map[string]string{"redirect_uri": "https://evil.example.com/callback"}
			maps.Copy(extra, test.extra)
			response := browser.Authorize(t, stack.AuthorizationQuery(codeVerifier, extra))
			if location := response.Header.Get("Location"); location != "" || response.StatusCode < http.StatusBadRequest {
				t.Fatalf("status=%d Location=%q, want a direct error without a redirect", response.StatusCode, location)
			}
		})
	}

	t.Run("an unknown PAR request_uri stays invalid_request_uri", func(t *testing.T) {
		s := stack.New(t, stack.WithBrowserFlow())
		browser := s.Browser(t, tenancydomain.DefaultRealm)
		response := browser.Authorize(t, url.Values{
			"client_id":   {stack.BrowserClientID},
			"request_uri": {"urn:ietf:params:oauth:request_uri:unknown"},
		})
		var body map[string]any
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusBadRequest || body["error"] != "invalid_request_uri" {
			t.Fatalf("status=%d body=%v, want 400 invalid_request_uri", response.StatusCode, body)
		}
	})

	t.Run("PAR refuses a request object", func(t *testing.T) {
		s := stack.New(t, stack.WithBrowserFlow())
		browser := s.Browser(t, tenancydomain.DefaultRealm)
		status, body := browser.PushAuthorizationRequest(t,
			stack.AuthorizationQuery(codeVerifier, map[string]string{"request": unsignedRequestObject}))
		if status != http.StatusBadRequest || body["error"] != "request_not_supported" {
			t.Fatalf("/par status=%d body=%v, want 400 request_not_supported", status, body)
		}
	})
}

// Discovery 1.0 §3 は request_parameter_supported の省略を false、request_uri_parameter_supported の
// 省略を true と読ませる。後者を省けば、拒否する request_uri に対応すると宣言することになる。
//
//spec:covers OIDC-DISCOVERY-REQUEST-OBJECT: request object を受け取らないことを request_parameter_supported と request_uri_parameter_supported の false で示す。
func TestOIDCDiscoveryDeclaresThatRequestObjectsAreUnsupported(t *testing.T) {
	s := stack.New(t, stack.WithBrowserFlow())
	discovery := discoveryDocument(t, s.Browser(t, tenancydomain.DefaultRealm))
	for _, field := range []string{"request_parameter_supported", "request_uri_parameter_supported"} {
		if value, present := discovery[field]; !present || value != false {
			t.Errorf("%s=%v (present=%t), want an explicit false", field, value, present)
		}
	}
}

// assertAuthorizationErrorAtRedirectURI は、認可要求が登録済みの redirect_uri へ want のエラーを、
// state と発行者の識別子を添えて、コードなしで返したことを確かめる。
func assertAuthorizationErrorAtRedirectURI(t *testing.T, response *http.Response, want string) {
	t.Helper()
	location := response.Header.Get("Location")
	if !strings.HasPrefix(location, stack.BrowserRedirectURI) {
		t.Fatalf("status=%d Location=%q, want %s at the registered redirect_uri", response.StatusCode, location, want)
	}
	redirect, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	query := redirect.Query()
	if query.Get("error") != want || query.Get("state") != "opaque-state" || query.Get("iss") == "" || query.Has("code") {
		t.Fatalf("Location=%q, want error=%s with state and iss and no code", location, want)
	}
}
