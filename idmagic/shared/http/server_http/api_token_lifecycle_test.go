package server_http_test

// 管理発行の API アクセストークンの発行と失効が、ほかのモジュールの入口へ届くことを確かめる。
//
// 発行と失効は ApiTokens、トークンで呼ぶ操作は IdManagement と Authentication、`/introspect` は
// OAuth2 が持つので、それらを結んだ組み立て地点で確かめる。発行の入力の検証と記録の照合は
// ApiTokens のテストが確かめる。
//
// 管理 API の操作にはグループを使う。参照と変更で別の粒度スコープが宣言されていて、
// 変更の効果を保存先から読み直せるためである。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	"github.com/ambi/idmagic/idmagic/authentication"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	lifecycleRealm        = tenancydomain.DefaultRealm
	lifecycleAudience     = stack.Issuer + "/realms/" + tenancydomain.DefaultRealm
	lifecycleTokensPath   = "/realms/" + tenancydomain.DefaultRealm + "/api/admin/v1/api-tokens"
	lifecycleGroupsPath   = "/realms/" + tenancydomain.DefaultRealm + "/api/admin/v1/groups"
	lifecyclePersonalPath = "/realms/" + tenancydomain.DefaultRealm + "/api/account/v1/api-tokens"
	lifecycleCSRFToken    = "csrf-token-for-examples"
)

func newApiTokenLifecycleStack(t *testing.T) *stack.Stack {
	t.Helper()
	return stack.New(t, stack.WithApiTokens(), stack.WithAuthorizationCodeFlow(), stack.WithTokenIssuance())
}

// apiTokenSession はログインセッションを持つブラウザーとして管理 API を呼ぶ。
// Origin と CSRF の二重送信は成立させておき、拒否があれば認証と認可によるものだけにする。
type apiTokenSession struct {
	s         *stack.Stack
	sessionID string
	// csrfHeader は X-Csrf-Token に載せる値である。cookie 側は常に lifecycleCSRFToken なので、
	// 空にすると二重送信が成立しない要求になる。
	csrfHeader string
}

func apiTokenSignIn(t *testing.T, s *stack.Stack, sub string) apiTokenSession {
	t.Helper()
	authn, err := s.Sessions.Create(s.RealmContext(t, lifecycleRealm), sub, []string{"pwd"}, time.Now().UTC())
	if err != nil || authn == nil || authn.SessionID == "" {
		t.Fatalf("create session for %s: authn=%+v err=%v", sub, authn, err)
	}
	return apiTokenSession{s: s, sessionID: authn.SessionID, csrfHeader: lifecycleCSRFToken}
}

func (c apiTokenSession) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	request := apiTokenJSONRequest(t, method, path, body)
	request.Header.Set("Origin", stack.Issuer)
	if c.csrfHeader != "" {
		request.Header.Set(support.CSRFHeader, c.csrfHeader)
	}
	request.AddCookie(&http.Cookie{Name: "__Secure-" + authentication.SessionCookie, Value: c.sessionID})
	request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: lifecycleCSRFToken})
	recorder := httptest.NewRecorder()
	c.s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func callWithApiToken(t *testing.T, s *stack.Stack, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	request := apiTokenJSONRequest(t, method, path, body)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func apiTokenJSONRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	payload := []byte{}
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), method, stack.Issuer+path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func lifecycleApiTokens(t *testing.T, s *stack.Stack) []*apitokendomain.ApiToken {
	t.Helper()
	tokens, err := s.ApiTokens.List(s.RealmContext(t, lifecycleRealm), s.TenantID(t, lifecycleRealm))
	if err != nil {
		t.Fatalf("list stored tokens: %v", err)
	}
	return tokens
}

// lifecycleJWTPart は JWT の header（0）または payload（1）を復号する。
func lifecycleJWTPart(t *testing.T, token string, index int) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts, want a JWS compact serialization", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[index])
	if err != nil {
		t.Fatalf("decode JWT part %d: %v", index, err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatalf("unmarshal JWT part %d: %v", index, err)
	}
	return claims
}

//spec:covers EX-APITOKENS-003-01: 管理者のセッションで発行すると、sub が発行者で client_id が組み込みクライアントの RFC 9068 JWT (typ at+jwt) が応答にだけ載り、一覧は JWT 本文を含まずにライフサイクルを返し、失効後は同じトークンが管理 API と /introspect の双方で拒否されること。
func TestAdministratorIssuesListsAndRevokesAnApiToken(t *testing.T) {
	s := newApiTokenLifecycleStack(t)
	admin := apiTokenSignIn(t, s, stack.AdminUserID)

	issued := admin.do(t, http.MethodPost, lifecycleTokensPath, map[string]any{
		"description": "Directory sync", "scopes": []string{"groups:read"}, "expiry_days": 7,
	})
	if issued.Code != http.StatusCreated || issued.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("issue status=%d cache=%q body=%s", issued.Code, issued.Header().Get("Cache-Control"), issued.Body.String())
	}
	var issueBody struct {
		Token string `json:"token"`
		Meta  struct {
			ID string `json:"id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(issued.Body.Bytes(), &issueBody); err != nil {
		t.Fatal(err)
	}
	if typ := lifecycleJWTPart(t, issueBody.Token, 0)["typ"]; typ != "at+jwt" {
		t.Fatalf("JWT typ = %v, want at+jwt (RFC 9068)", typ)
	}
	claims := lifecycleJWTPart(t, issueBody.Token, 1)
	if claims["sub"] != stack.AdminUserID || claims["client_id"] != apitokendomain.BuiltinClientID ||
		claims["iss"] != lifecycleAudience || claims["aud"] != lifecycleAudience || claims["scope"] != "groups:read" {
		t.Fatalf("JWT claims = %v", claims)
	}
	for _, claim := range []string{"exp", "iat", "jti"} {
		if _, ok := claims[claim]; !ok {
			t.Fatalf("JWT claims lack %s required by RFC 9068: %v", claim, claims)
		}
	}

	listed := admin.do(t, http.MethodGet, lifecycleTokensPath, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	if strings.Contains(listed.Body.String(), issueBody.Token) || strings.Contains(listed.Body.String(), `"token"`) {
		t.Fatalf("listing returned the JWT again: %s", listed.Body.String())
	}
	var listBody struct {
		Tokens []struct {
			ID        string   `json:"id"`
			UserID    string   `json:"user_id"`
			Scopes    []string `json:"scopes"`
			ExpiresAt *string  `json:"expires_at"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Tokens) != 1 || listBody.Tokens[0].ID != issueBody.Meta.ID ||
		listBody.Tokens[0].UserID != stack.AdminUserID || listBody.Tokens[0].ExpiresAt == nil {
		t.Fatalf("listing = %+v, want the issued token's lifecycle", listBody.Tokens)
	}

	// 失効前に通ることを見ておく。これが無いと、常に拒否する配線と区別できない。
	if before := callWithApiToken(t, s, http.MethodGet, lifecycleGroupsPath, issueBody.Token, nil); before.Code != http.StatusOK {
		t.Fatalf("before revoke status=%d body=%s, want 200", before.Code, before.Body.String())
	}
	if revoked := admin.do(t, http.MethodDelete, lifecycleTokensPath+"/"+issueBody.Meta.ID, nil); revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d body=%s", revoked.Code, revoked.Body.String())
	}
	after := callWithApiToken(t, s, http.MethodGet, lifecycleGroupsPath, issueBody.Token, nil)
	if after.Code != http.StatusUnauthorized || decodeProblemType(t, after) != "urn:idmagic:error:invalid_token" {
		t.Fatalf("after revoke status=%d body=%s, want 401 invalid_token", after.Code, after.Body.String())
	}
	if active := s.Introspect(t, lifecycleRealm, issueBody.Token)["active"]; active != false {
		t.Fatalf("introspection after revoke active=%v, want false", active)
	}
}

func lifecycleGroupNames(t *testing.T, s *stack.Stack) []string {
	t.Helper()
	groups, err := s.Groups.ListAll(s.RealmContext(t, lifecycleRealm), s.TenantID(t, lifecycleRealm))
	if err != nil {
		t.Fatalf("list groups: %v", err)
	}
	names := make([]string, len(groups))
	for i, group := range groups {
		names[i] = group.Name
	}
	return names
}

// portalAccessToken はブラウザーのポータルが提示する通常の OAuth アクセストークンを作る。
// 管理記録を持たず、粒度スコープではなくポータル境界のスコープ idmagic.admin を持つ。
func adminPortalToken(t *testing.T, s *stack.Stack) string {
	t.Helper()
	token, _, err := s.Signer.SignAccessToken(s.RealmContext(t, lifecycleRealm), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), TenantID: s.TenantID(t, lifecycleRealm), ClientID: "admin-portal"},
		Sub:    stack.AdminUserID,
		Scopes: []string{"openid", "idmagic.admin"}, ScopesNarrowed: true,
		Audiences: []string{lifecycleAudience},
	})
	if err != nil {
		t.Fatalf("sign portal token: %v", err)
	}
	return token
}

//spec:covers EX-APITOKENS-004-01: 対応スコープと admin ロールを満たす API アクセストークンは参照と変更の操作を実行し、ポータルの OAuth アクセストークンとログインセッションは粒度スコープを持たずに同じ変更操作を実行できること。効果はグループの保存先で読み直す。
func TestAdminApiRunsAnOperationThatScopeAndRoleBothAllow(t *testing.T) {
	s := newApiTokenLifecycleStack(t)

	reader, _ := s.IssueApiToken(t, lifecycleRealm, apitokendomain.ScopeGroupsRead)
	if listed := callWithApiToken(t, s, http.MethodGet, lifecycleGroupsPath, reader, nil); listed.Code != http.StatusOK {
		t.Fatalf("groups:read list status=%d body=%s, want 200", listed.Code, listed.Body.String())
	}
	writer, _ := s.IssueApiToken(t, lifecycleRealm, apitokendomain.ScopeGroupsWrite)
	for name, send := range map[string]func(body any) *httptest.ResponseRecorder{
		"api token": func(body any) *httptest.ResponseRecorder {
			return callWithApiToken(t, s, http.MethodPost, lifecycleGroupsPath, writer, body)
		},
		"portal token": func(body any) *httptest.ResponseRecorder {
			return callWithApiToken(t, s, http.MethodPost, lifecycleGroupsPath, adminPortalToken(t, s), body)
		},
		"login session": func(body any) *httptest.ResponseRecorder {
			return apiTokenSignIn(t, s, stack.AdminUserID).do(t, http.MethodPost, lifecycleGroupsPath, body)
		},
	} {
		t.Run(name, func(t *testing.T) {
			created := send(map[string]any{"name": name})
			if created.Code != http.StatusCreated {
				t.Fatalf("create status=%d body=%s, want 201", created.Code, created.Body.String())
			}
			if names := lifecycleGroupNames(t, s); !slices.Contains(names, name) {
				t.Fatalf("stored groups = %v, want %q to be created", names, name)
			}
		})
	}
}

//spec:covers EX-APITOKENS-004-02: 参照スコープだけの API アクセストークンで変更操作を要求すると、必要な groups:write を WWW-Authenticate に示す insufficient_scope で拒否し、グループの保存先が変わらないこと。
func TestAdminApiRejectsATokenWithoutTheOperationsScope(t *testing.T) {
	s := newApiTokenLifecycleStack(t)
	reader, _ := s.IssueApiToken(t, lifecycleRealm, apitokendomain.ScopeGroupsRead)

	rejected := callWithApiToken(t, s, http.MethodPost, lifecycleGroupsPath, reader, map[string]any{"name": "not-created"})
	assertLifecycleInsufficientScope(t, rejected, "groups:write")
	if names := lifecycleGroupNames(t, s); len(names) != 0 {
		t.Fatalf("stored groups = %v, want none after the refusal", names)
	}
}

//spec:covers EX-APITOKENS-004-05: 対応スコープを持つ API アクセストークンでも、発行者が admin ロールを失った後は参照と変更の双方を insufficient_scope ではなく access_denied で拒否し、グループの保存先が変わらないこと。ロールを失う前に同じトークンが通ることで、拒否がロールによるものだと示す。
func TestAdminApiRejectsATokenWhoseIssuerLostTheRole(t *testing.T) {
	s := newApiTokenLifecycleStack(t)
	token, _ := s.IssueApiToken(t, lifecycleRealm, apitokendomain.ScopeGroupsRead, apitokendomain.ScopeGroupsWrite)
	if before := callWithApiToken(t, s, http.MethodGet, lifecycleGroupsPath, token, nil); before.Code != http.StatusOK {
		t.Fatalf("before losing the role status=%d body=%s, want 200", before.Code, before.Body.String())
	}

	issuer, err := s.Users.FindBySub(context.Background(), stack.AdminUserID)
	if err != nil || issuer == nil {
		t.Fatalf("find issuer: %v", err)
	}
	demoted := *issuer
	demoted.Roles = []string{"user"}
	mustSave(t, testing_put.User(context.Background(), s.Users, &demoted))

	for _, tc := range []struct {
		method string
		body   any
	}{
		{http.MethodGet, nil},
		{http.MethodPost, map[string]any{"name": "not-created"}},
	} {
		rejected := callWithApiToken(t, s, tc.method, lifecycleGroupsPath, token, tc.body)
		if rejected.Code != http.StatusForbidden || decodeProblemType(t, rejected) != "urn:idmagic:error:access_denied" {
			t.Fatalf("%s status=%d body=%s, want 403 access_denied", tc.method, rejected.Code, rejected.Body.String())
		}
	}
	if names := lifecycleGroupNames(t, s); len(names) != 0 {
		t.Fatalf("stored groups = %v, want none after the refusal", names)
	}
}

func assertLifecycleInsufficientScope(t *testing.T, recorder *httptest.ResponseRecorder, required string) {
	t.Helper()
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}
	// 後ろに RFC 9728 の resource_metadata が続くので、error と scope の 2 つだけを読む。
	want := `Bearer error="insufficient_scope", scope="` + required + `"`
	if got := recorder.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, want) {
		t.Fatalf("WWW-Authenticate = %q, want it to start with %q", got, want)
	}
	if got := decodeProblemType(t, recorder); got != "urn:idmagic:error:insufficient_scope" {
		t.Fatalf("problem type = %q, want insufficient_scope", got)
	}
}

//spec:covers REQ-APITOKENS-005: 一般ユーザーの発行、所有者の分離、利用と失効を正式な HTTP 経路で確認する。
//verify:operation IssuePersonalApiToken: 本人向け発行の JSON、主体と利用可能なトークン。
//verify:operation ListPersonalApiTokens: 本人の記録だけを返す一覧。
//verify:operation RevokePersonalApiToken: 所有者を照合した失効と拒否後の有効性。
func TestPersonalApiTokenLifecycle(t *testing.T) {
	s := newApiTokenLifecycleStack(t)
	user := apiTokenSignIn(t, s, stack.UserID)
	admin := apiTokenSignIn(t, s, stack.AdminUserID)
	body := map[string]any{"description": "personal", "scopes": []string{"account:read"}, "expiry_days": 7}
	issued := user.do(t, http.MethodPost, lifecyclePersonalPath, body)
	if issued.Code != http.StatusCreated {
		t.Fatalf("issue status=%d body=%s", issued.Code, issued.Body.String())
	}
	var result struct {
		Token string `json:"token"`
		Meta  struct {
			ID     string `json:"id"`
			UserID string `json:"user_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(issued.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Token == "" || result.Meta.UserID != stack.UserID {
		t.Fatalf("issue=%+v", result)
	}
	if got := callWithApiToken(t, s, http.MethodGet, "/realms/default/api/account/v1/summary", result.Token, nil); got.Code != http.StatusOK {
		t.Fatalf("use status=%d body=%s", got.Code, got.Body.String())
	}
	if got := callWithApiToken(t, s, http.MethodGet, lifecyclePersonalPath, result.Token, nil); got.Code != http.StatusForbidden {
		t.Fatalf("token can manage tokens: %d %s", got.Code, got.Body.String())
	}
	other := admin.do(t, http.MethodGet, lifecyclePersonalPath, nil)
	if other.Code != http.StatusOK {
		t.Fatalf("other list=%d %s", other.Code, other.Body.String())
	}
	var list struct {
		Tokens []json.RawMessage `json:"tokens"`
	}
	if err := json.Unmarshal(other.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Tokens) != 0 {
		t.Fatalf("other user sees token: %s", other.Body.String())
	}
	if got := admin.do(t, http.MethodDelete, lifecyclePersonalPath+"/"+result.Meta.ID, nil); got.Code != http.StatusNoContent {
		t.Fatalf("foreign revoke=%d", got.Code)
	}
	if got := callWithApiToken(t, s, http.MethodGet, "/realms/default/api/account/v1/summary", result.Token, nil); got.Code != http.StatusOK {
		t.Fatalf("foreign revoke changed token: %d", got.Code)
	}
	if got := user.do(t, http.MethodDelete, lifecyclePersonalPath+"/"+result.Meta.ID, nil); got.Code != http.StatusNoContent {
		t.Fatalf("revoke=%d", got.Code)
	}
	if got := callWithApiToken(t, s, http.MethodGet, "/realms/default/api/account/v1/summary", result.Token, nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token usable: %d", got.Code)
	}
	for _, input := range []map[string]any{
		{"scopes": []string{"users:write"}, "expiry_days": 7},
		{"scopes": []string{"account:read"}, "expiry_days": 0},
		{"scopes": []string{"account:read"}, "expiry_days": 366},
		{"scopes": []string{}, "expiry_days": 7},
	} {
		if got := user.do(t, http.MethodPost, lifecyclePersonalPath, input); got.Code != http.StatusBadRequest {
			t.Fatalf("invalid input accepted: %d %s", got.Code, got.Body.String())
		}
	}
	if got := user.do(t, http.MethodGet, lifecyclePersonalPath, nil); got.Code != http.StatusOK {
		t.Fatalf("own list=%d", got.Code)
	}
	if len(lifecycleApiTokens(t, s)) != 1 {
		t.Fatal("refused requests mutated token records")
	}
	user.csrfHeader = ""
	if got := user.do(t, http.MethodPost, lifecyclePersonalPath, body); got.Code != http.StatusForbidden {
		t.Fatalf("missing csrf=%d", got.Code)
	}
}

func decodeProblemType(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body=%s err=%v", recorder.Body.String(), err)
	}
	return problem.Type
}
