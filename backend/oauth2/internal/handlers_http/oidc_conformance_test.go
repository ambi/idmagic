package handlers_http_test

// OpenID Foundation の適合試験スイート（release-v5.3.5）の OIDC basic の計画が確かめる振る舞いを、
// ブラウザーの流れで /authorize から /token、/userinfo まで通して確かめる。スイートの試験モジュールとの
// 対応は wi-33 の対応表が持つ。スイートそのものは重いので手動で実行し（wi-56538）、毎回の CI はこの
// テストが担う。
//
// 期待値は OIDC Core 1.0 と RFC 6749 の条文から書き、IdMagic の定数から作らない。発行者と署名方式は
// Discovery の文書から、署名の鍵は jwks_uri から読み、署名した側の鍵を直接使わない。

import (
	"encoding/json"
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
//spec:covers OIDC-CORE-ID-TOKEN: 公開の JWKS と Discovery が示す方式で ID トークンの署名を検証でき、iss、aud、sub、exp、iat が Core §2 の意味を持つ。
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
//spec:covers OIDC-CORE-CODE-FLOW: セッションと同意のある prompt=none は UI を経ずに登録済みの redirect_uri へコードを返し、id_token_hint を添えても成功し、二つの ID トークンの sub が一致する。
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
