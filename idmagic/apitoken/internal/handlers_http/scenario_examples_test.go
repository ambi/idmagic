package handlers_http_test

// ApiTokens が宣言する具体例のうち、認証、発行と失効、対話セッションに限る操作の拒否を、
// ApiTokens の経路だけを載せたサーバーで観測する。
//
// トークンは OAuth2 の実署名器で作る。認証の拒否が「JWT のどの部分が不正だったか」に
// よるものかを区別するには、偽の検証器ではなく、製品が使う署名検証と記録の突き合わせを
// 通す必要がある。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	apitokenusecases "github.com/ambi/idmagic/idmagic/apitoken/internal/usecases"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	realm          = tenancydomain.DefaultRealm
	realmAudience  = exampleIssuer + "/realms/" + tenancydomain.DefaultRealm
	apiTokensPath  = "/realms/" + tenancydomain.DefaultRealm + "/api/admin/v1/api-tokens"
	csrfTokenValue = "csrf-token-for-examples"
)

// ---- REQ-APITOKENS-002: AuthenticateApiToken ----

// authenticate は製品が組み立てるのと同じ overlay（記録の保存先と実署名器）で JWT を認証する。
func authenticate(t *testing.T, s *exampleStack, token string) (apitokendomain.Principal, error) {
	t.Helper()
	service := apitokenusecases.New(s.ApiTokens, apitokenusecases.WithTokenIntrospector(s.Signer))
	return service.Authenticate(s.RealmContext(t, realm), token)
}

// managedToken は、JWT と管理記録をそれぞれ 1 か所だけ壊せるように別々に組み立てる。
// 既定値のまま作ったトークンは認証を通る。各拒否の事例はこの既定から 1 か所だけを変え、
// 拒否がその 1 か所によるものであることを、既定のままの成功と対にして示す。
type managedToken struct {
	signContext context.Context
	audience    string
	scopes      []string
	expiresAt   time.Time
	// record が nil のときは記録を保存しない。
	record func(*apitokendomain.ApiToken)
}

func validManagedToken(t *testing.T, s *exampleStack) managedToken {
	t.Helper()
	return managedToken{
		signContext: s.RealmContext(t, realm),
		audience:    realmAudience,
		scopes:      []string{string(apitokendomain.ScopeGroupsRead)},
		expiresAt:   time.Now().Add(time.Hour),
		record:      func(*apitokendomain.ApiToken) {},
	}
}

func (m managedToken) sign(t *testing.T, s *exampleStack) string {
	t.Helper()
	tenantID := s.TenantID(t, realm)
	literal, jti, err := s.Signer.SignAccessToken(m.signContext, oauthports.AccessTokenInput{
		Client:    &oauthdomain.OAuth2Client{TenantID: tenantID, ClientID: apitokendomain.BuiltinClientID},
		Sub:       exampleAdminID,
		Scopes:    m.scopes,
		Audiences: []string{m.audience},
		ExpiresAt: m.expiresAt.Unix(),
		Managed:   true,
	})
	if err != nil {
		t.Fatalf("sign managed token: %v", err)
	}
	if m.record == nil {
		return literal
	}
	recordExpiry := time.Now().Add(time.Hour)
	record := &apitokendomain.ApiToken{
		ID: rows.ID("token-" + jti), TenantID: tenantID, UserID: exampleAdminID, JTI: jti,
		ClientID: apitokendomain.BuiltinClientID, Scopes: apitokendomain.Scopes{apitokendomain.ScopeGroupsRead},
		Audience: realmAudience, CreatedAt: time.Now().UTC(), ExpiresAt: &recordExpiry,
	}
	m.record(record)
	if err := s.ApiTokens.Create(s.RealmContext(t, realm), record); err != nil {
		t.Fatalf("save record: %v", err)
	}
	return literal
}

func assertDenied(t *testing.T, principal apitokendomain.Principal, err error) {
	t.Helper()
	if !errors.Is(err, apitokenusecases.ErrAccessDenied) {
		t.Fatalf("err = %v, want ErrAccessDenied", err)
	}
	if principal.UserID != "" || principal.TenantID != "" || principal.TokenID != "" || len(principal.Scopes) != 0 {
		t.Fatalf("denied authentication still returned a principal: %+v", principal)
	}
}

//spec:covers EX-APITOKENS-002-01: 管理コンソールと同じ発行経路で作った JWT を提示すると、発行したテナントの tenant_id、発行者の user_id、組み込みの client_id、発行時のスコープ集合を持つ主体が返ること。
func TestAuthenticateApiTokenReturnsTheIssuedPrincipal(t *testing.T) {
	s := newExampleStack(t)
	token, metadata := s.IssueApiToken(t, realm, apitokendomain.ScopeGroupsRead, apitokendomain.ScopeUsersWrite)

	principal, err := authenticate(t, s, token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if principal.TenantID != s.TenantID(t, realm) || principal.UserID != exampleAdminID ||
		principal.ClientID != apitokendomain.BuiltinClientID || principal.TokenID != metadata.ID {
		t.Fatalf("principal = %+v, want tenant %q, user %q, client %q, token %q",
			principal, s.TenantID(t, realm), exampleAdminID, apitokendomain.BuiltinClientID, metadata.ID)
	}
	want := apitokendomain.Scopes{apitokendomain.ScopeGroupsRead, apitokendomain.ScopeUsersWrite}.Strings()
	if got := principal.Scopes.Strings(); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("scopes = %v, want %v", got, want)
	}
}

//spec:covers EX-APITOKENS-002-02: JWT の形式、署名、発行者、audience、exp のどれか 1 つだけが不正で記録は正しいトークンを、主体を返さずに AccessDeniedError で拒否すること。既定のままのトークンが通ることで、拒否がその 1 か所によるものだと示す。
func TestAuthenticateApiTokenRejectsAnInvalidJWT(t *testing.T) {
	s := newExampleStack(t)
	if _, err := authenticate(t, s, validManagedToken(t, s).sign(t, s)); err != nil {
		t.Fatalf("the unmodified token must authenticate, err = %v", err)
	}
	tenant, err := s.Tenants.FindByRealm(context.Background(), realm)
	if err != nil || tenant == nil {
		t.Fatalf("tenant: %v", err)
	}

	for _, tc := range []struct {
		name  string
		token func() string
	}{
		{"not a JWT", func() string { return "not-a-jwt" }},
		{"signature", func() string {
			return tamperSignature(t, validManagedToken(t, s).sign(t, s))
		}},
		{"issuer", func() string {
			token := validManagedToken(t, s)
			// 同じテナントの鍵で署名し、発行者だけを別の値にする。
			token.signContext = tenantports.WithTenant(context.Background(), tenant,
				"https://attacker.example/realms/"+realm, "/realms/"+realm)
			return token.sign(t, s)
		}},
		{"audience", func() string {
			token := validManagedToken(t, s)
			token.audience = exampleIssuer + "/realms/" + exampleOtherRealm
			return token.sign(t, s)
		}},
		{"exp", func() string {
			token := validManagedToken(t, s)
			token.expiresAt = time.Now().Add(-time.Minute)
			return token.sign(t, s)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			principal, err := authenticate(t, s, tc.token())
			assertDenied(t, principal, err)
		})
	}
}

//spec:covers EX-APITOKENS-002-03: JWT は正しく、管理記録が無い、失効済み、期限切れ、スコープ集合が空のどれかであるトークンを、主体を返さずに AccessDeniedError で拒否すること。既定のままのトークンが通ることで、拒否が記録の状態によるものだと示す。
func TestAuthenticateApiTokenRejectsAnUnusableRecord(t *testing.T) {
	s := newExampleStack(t)
	if _, err := authenticate(t, s, validManagedToken(t, s).sign(t, s)); err != nil {
		t.Fatalf("the unmodified token must authenticate, err = %v", err)
	}

	for _, tc := range []struct {
		name   string
		modify func(*managedToken)
	}{
		{"unknown", func(m *managedToken) { m.record = nil }},
		{"revoked", func(m *managedToken) {
			m.record = func(r *apitokendomain.ApiToken) {
				revokedAt := time.Now().Add(-time.Minute)
				r.RevokedAt = &revokedAt
			}
		}},
		{"expired", func(m *managedToken) {
			m.record = func(r *apitokendomain.ApiToken) {
				expiredAt := time.Now().Add(-time.Minute)
				r.ExpiresAt = &expiredAt
			}
		}},
		{"empty scope set", func(m *managedToken) {
			// JWT の scope も空にし、記録と JWT の不一致ではなく空であること自体で拒否させる。
			m.scopes = nil
			m.record = func(r *apitokendomain.ApiToken) { r.Scopes = nil }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := validManagedToken(t, s)
			tc.modify(&token)
			principal, err := authenticate(t, s, token.sign(t, s))
			assertDenied(t, principal, err)
		})
	}
}

// tamperSignature は署名部の中央の 1 文字を差し替える。末尾の文字は base64 の詰め物の
// ビットだけを変えることがあり、署名の値が変わらない場合がある。
func tamperSignature(t *testing.T, token string) string {
	t.Helper()
	signatureStart := strings.LastIndex(token, ".") + 1
	i := signatureStart + (len(token)-signatureStart)/2
	replacement := byte('A')
	if token[i] == 'A' {
		replacement = 'B'
	}
	return token[:i] + string(replacement) + token[i+1:]
}

// ---- REQ-APITOKENS-003: IssueApiToken / ListApiTokens / RevokeApiToken ----

// sessionClient はログインセッションを持つブラウザーとして管理 API を呼ぶ。
// Origin と CSRF の二重送信は成立させておき、拒否があれば認証と認可によるものだけにする。
type sessionClient struct {
	s         *exampleStack
	sessionID string
	// csrfHeader は X-Csrf-Token に載せる値である。cookie 側は常に csrfTokenValue なので、
	// 空にすると二重送信が成立しない要求になる。
	csrfHeader string
}

func signedIn(t *testing.T, s *exampleStack, sub string) sessionClient {
	t.Helper()
	authn, err := s.Sessions.Create(s.RealmContext(t, realm), sub, []string{"pwd"}, time.Now().UTC())
	if err != nil || authn == nil || authn.SessionID == "" {
		t.Fatalf("create session for %s: authn=%+v err=%v", sub, authn, err)
	}
	return sessionClient{s: s, sessionID: authn.SessionID, csrfHeader: csrfTokenValue}
}

func (c sessionClient) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	request := newJSONRequest(t, method, path, body)
	request.Header.Set("Origin", exampleIssuer)
	if c.csrfHeader != "" {
		request.Header.Set(support.CSRFHeader, c.csrfHeader)
	}
	request.AddCookie(&http.Cookie{Name: "__Secure-" + authentication.SessionCookie, Value: c.sessionID})
	request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: csrfTokenValue})
	recorder := httptest.NewRecorder()
	c.s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func bearer(t *testing.T, s *exampleStack, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	request := newJSONRequest(t, method, path, body)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func newJSONRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	payload := []byte{}
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), method, exampleIssuer+path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func storedApiTokens(t *testing.T, s *exampleStack) []*apitokendomain.ApiToken {
	t.Helper()
	tokens, err := s.ApiTokens.List(s.RealmContext(t, realm), s.TenantID(t, realm))
	if err != nil {
		t.Fatalf("list stored tokens: %v", err)
	}
	return tokens
}

func problemType(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v; body=%s", err, recorder.Body.String())
	}
	return problem.Type
}

//spec:covers EX-APITOKENS-003-02: expiry_days が 0、負の値、9999 年を超える値の発行要求を invalid_request で拒否し、保存先に記録が 1 件も増えないこと。
func TestIssueApiTokenRejectsANonPositiveExpiry(t *testing.T) {
	s := newExampleStack(t)
	admin := signedIn(t, s, exampleAdminID)

	for _, expiryDays := range []int{0, -3, 2_914_000, math.MaxInt64} {
		rejected := admin.do(t, http.MethodPost, apiTokensPath, map[string]any{
			"description": "Directory sync", "scopes": []string{"groups:read"}, "expiry_days": expiryDays,
		})
		if rejected.Code != http.StatusBadRequest || problemType(t, rejected) != "urn:idmagic:error:invalid_request" {
			t.Fatalf("expiry_days=%d: status=%d body=%s, want 400 invalid_request", expiryDays, rejected.Code, rejected.Body.String())
		}
		if strings.Contains(rejected.Body.String(), `"token"`) {
			t.Fatalf("expiry_days=%d: refusal carried a token: %s", expiryDays, rejected.Body.String())
		}
	}
	if stored := storedApiTokens(t, s); len(stored) != 0 {
		t.Fatalf("stored tokens = %d, want none after the refusals", len(stored))
	}
}

//spec:covers EX-APITOKENS-003-03: admin も system_admin も持たない利用者のセッションで発行を要求すると access_denied で拒否し、保存先に記録が増えないこと。system_admin だけを持つ利用者の発行が通ることで、拒否の境界が 2 つのロールの双方にあることを示す。
func TestIssueApiTokenRequiresTheAdminOrSystemAdminRole(t *testing.T) {
	s := newExampleStack(t)
	systemAdmin, err := s.Users.FindBySub(context.Background(), exampleUserID)
	if err != nil || systemAdmin == nil {
		t.Fatalf("find user: %v", err)
	}
	withSystemAdmin := *systemAdmin
	withSystemAdmin.ID, withSystemAdmin.PreferredUsername = rows.ID("system-admin-1"), "system-admin"
	withSystemAdmin.Roles = []string{"system_admin"}
	_ = testing_put.User(context.Background(), s.Users, &withSystemAdmin)
	issueRequest := map[string]any{
		"description": "Directory sync", "scopes": []string{"groups:read"}, "expiry_days": 7,
	}

	rejected := signedIn(t, s, exampleUserID).do(t, http.MethodPost, apiTokensPath, issueRequest)
	if rejected.Code != http.StatusForbidden || problemType(t, rejected) != "urn:idmagic:error:access_denied" {
		t.Fatalf("status=%d body=%s, want 403 access_denied", rejected.Code, rejected.Body.String())
	}
	if stored := storedApiTokens(t, s); len(stored) != 0 {
		t.Fatalf("stored tokens = %d, want none after the refusal", len(stored))
	}

	systemAdminSession := signedIn(t, s, withSystemAdmin.ID)
	issued := systemAdminSession.do(t, http.MethodPost, apiTokensPath, issueRequest)
	if issued.Code != http.StatusCreated {
		t.Fatalf("system_admin issue status=%d body=%s, want 201", issued.Code, issued.Body.String())
	}
	stored := storedApiTokens(t, s)
	if len(stored) != 1 || stored[0].UserID != withSystemAdmin.ID {
		t.Fatalf("stored tokens = %+v, want one issued by the system_admin", stored)
	}
	if listed := systemAdminSession.do(t, http.MethodGet, apiTokensPath, nil); listed.Code != http.StatusOK ||
		!strings.Contains(listed.Body.String(), stored[0].ID) {
		t.Fatalf("system_admin list status=%d body=%s, want the issued token", listed.Code, listed.Body.String())
	}
	if revoked := systemAdminSession.do(t, http.MethodDelete, apiTokensPath+"/"+stored[0].ID, nil); revoked.Code != http.StatusNoContent {
		t.Fatalf("system_admin revoke status=%d body=%s, want 204", revoked.Code, revoked.Body.String())
	}
	if after := storedApiTokens(t, s); after[0].RevokedAt == nil {
		t.Fatalf("stored token after system_admin revoke = %+v, want it revoked", after[0])
	}
}

//spec:covers EX-APITOKENS-003-04: 存在しない id の失効を 204 で成功として扱い、既存トークンの記録は失効されず、そのトークンが引き続き認証を通ること。
func TestRevokeApiTokenForAnUnknownIDSucceedsWithoutSideEffects(t *testing.T) {
	s := newExampleStack(t)
	admin := signedIn(t, s, exampleAdminID)
	token, _ := s.IssueApiToken(t, realm, apitokendomain.ScopeGroupsRead)

	revoked := admin.do(t, http.MethodDelete, apiTokensPath+"/00000000-0000-4000-8000-000000000000", nil)
	if revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d body=%s, want 204", revoked.Code, revoked.Body.String())
	}
	stored := storedApiTokens(t, s)
	if len(stored) != 1 || stored[0].RevokedAt != nil {
		t.Fatalf("stored tokens = %+v, want the existing token unrevoked", stored)
	}
	if principal, err := authenticate(t, s, token); err != nil || principal.TokenID != stored[0].ID {
		t.Fatalf("existing token principal=%+v err=%v, want it to authenticate", principal, err)
	}
}

// ログインセッションは cookie で運ばれるので、別サイトから送られた要求でも付いてくる。
// 発行と失効は状態を変えるので、ほかの管理 API と同じく Origin と CSRF の二重送信が
// 揃わない要求を拒否し、トークンの記録を変えない。
func TestApiTokenStateChangesRequireTheCSRFToken(t *testing.T) {
	s := newExampleStack(t)
	admin := signedIn(t, s, exampleAdminID)
	_, existing := s.IssueApiToken(t, realm, apitokendomain.ScopeGroupsRead)
	forged := admin
	forged.csrfHeader = ""

	issued := forged.do(t, http.MethodPost, apiTokensPath, map[string]any{
		"description": "forged", "scopes": []string{"groups:write"}, "expiry_days": 7,
	})
	if issued.Code != http.StatusForbidden || problemType(t, issued) != "urn:idmagic:error:csrf_failed" {
		t.Fatalf("issue without CSRF status=%d body=%s, want 403 csrf_failed", issued.Code, issued.Body.String())
	}
	revoked := forged.do(t, http.MethodDelete, apiTokensPath+"/"+existing.ID, nil)
	if revoked.Code != http.StatusForbidden || problemType(t, revoked) != "urn:idmagic:error:csrf_failed" {
		t.Fatalf("revoke without CSRF status=%d body=%s, want 403 csrf_failed", revoked.Code, revoked.Body.String())
	}
	stored := storedApiTokens(t, s)
	if len(stored) != 1 || stored[0].ID != existing.ID || stored[0].RevokedAt != nil {
		t.Fatalf("stored tokens = %+v, want only the existing token, unrevoked", stored)
	}
}

// ---- REQ-APITOKENS-004: 管理 API の粒度スコープ ----

// portalAccessToken はブラウザーのポータルが提示する通常の OAuth アクセストークンを作る。
// 管理記録を持たず、粒度スコープではなくポータル境界のスコープ idmagic.admin を持つ。
func portalAccessToken(t *testing.T, s *exampleStack) string {
	t.Helper()
	token, _, err := s.Signer.SignAccessToken(s.RealmContext(t, realm), oauthports.AccessTokenInput{
		Client:    &oauthdomain.OAuth2Client{TenantID: s.TenantID(t, realm), ClientID: "admin-portal"},
		Sub:       exampleAdminID,
		Scopes:    []string{"openid", "idmagic.admin"},
		Audiences: []string{realmAudience}, ScopesNarrowed: true,
	})
	if err != nil {
		t.Fatalf("sign portal token: %v", err)
	}
	return token
}

//spec:covers EX-APITOKENS-004-04: 対話セッション限定の発行操作は、全スコープを持つ API アクセストークンでも interactive_session を示す insufficient_scope で拒否し、トークンの記録が増えないこと。
func TestAdminApiRejectsATokenForAnInteractiveSessionOnlyOperation(t *testing.T) {
	s := newExampleStack(t)
	all := make([]apitokendomain.Scope, 0)
	for _, scope := range apitokendomain.AllScopes() {
		all = append(all, apitokendomain.Scope(scope))
	}
	token, _ := s.IssueApiToken(t, realm, all...)

	rejected := bearer(t, s, http.MethodPost, apiTokensPath, token, map[string]any{
		"description": "escalation", "scopes": []string{"groups:write"}, "expiry_days": 7,
	})
	assertInsufficientScope(t, rejected, spec.InteractiveSessionScope)
	if stored := storedApiTokens(t, s); len(stored) != 1 {
		t.Fatalf("stored tokens = %d, want only the presenting token", len(stored))
	}
}

func assertInsufficientScope(t *testing.T, recorder *httptest.ResponseRecorder, required string) {
	t.Helper()
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}
	// 後ろに RFC 9728 の resource_metadata が続くので、error と scope の 2 つだけを読む。
	want := `Bearer error="insufficient_scope", scope="` + required + `"`
	if got := recorder.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, want) {
		t.Fatalf("WWW-Authenticate = %q, want it to start with %q", got, want)
	}
	if got := problemType(t, recorder); got != "urn:idmagic:error:insufficient_scope" {
		t.Fatalf("problem type = %q, want insufficient_scope", got)
	}
}
