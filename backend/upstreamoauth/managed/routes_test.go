package managed_test

// UpstreamOAuth の管理と本人の操作を、UpstreamOAuth の経路だけを載せたサーバーで確かめる。
// 上流は通信の層で演じるので、認可、失効、外向きの要求の形が実際の経路を通る。

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	ratelimitmemory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/upstreamoauth"
	"github.com/ambi/idmagic/backend/upstreamoauth/managed"
)

const (
	vaultIssuer       = "https://idp.example"
	vaultRealm        = vaultIssuer + "/realms/default"
	vaultTokenURL     = "https://idp.upstream.example/token"
	vaultAuthorizeURL = "https://idp.upstream.example/authorize"
	vaultRevokeURL    = "https://idp.upstream.example/revoke"
	// vaultOwner は連携する本人であり、コネクタを管理する管理者でもある。
	vaultOwner     = "admin-1"
	vaultOtherUser = "user-1"
)

// vaultUpstream は上流の認可サーバーを演じ、認可コードの交換に届いた PKCE の検証子を覚える。
type vaultUpstream struct {
	verifiers []string
}

func (u *vaultUpstream) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := request.ParseForm(); err != nil {
		return nil, err
	}
	recorder := httptest.NewRecorder()
	switch request.URL.String() {
	case vaultTokenURL:
		if grant := request.PostForm.Get("grant_type"); grant != "authorization_code" {
			return nil, fmt.Errorf("unexpected grant %q", grant)
		}
		u.verifiers = append(u.verifiers, request.PostForm.Get("code_verifier"))
		recorder.Header().Set("Content-Type", "application/json")
		_, _ = recorder.WriteString(`{"access_token":"upstream-access-1","token_type":"Bearer","refresh_token":"upstream-refresh-1","expires_in":3600,"scope":"read"}`)
	case vaultRevokeURL:
	default:
		return nil, fmt.Errorf("unexpected upstream request to %s", request.URL)
	}
	return recorder.Result(), nil
}

// vaultSession は subject のログインセッションを表す。
type vaultSession struct{ subject string }

func (s vaultSession) Subject() string      { return s.subject }
func (vaultSession) AuthenticatedAt() int64 { return 0 }
func (s vaultSession) Session() string      { return "session-" + s.subject }
func (vaultSession) Pending() bool          { return false }

type vaultFixture struct {
	server      *echo.Echo
	identities  *testing_http.Identities
	events      *testing_http.EventLog
	upstream    *vaultUpstream
	module      upstreamoauth.Module
	connectorID string
}

// newVaultServer はコネクタのないサーバーを、transport が演じる上流に結んで組み立てる。
func newVaultServer(t *testing.T, transport http.RoundTripper) *vaultFixture {
	t.Helper()
	f := &vaultFixture{identities: testing_http.NewIdentities(), events: &testing_http.EventLog{}}
	f.identities.AddPrincipal(vaultOwner, tenancydomain.DefaultTenantID, "admin")
	f.identities.AddPrincipal(vaultOtherUser, tenancydomain.DefaultTenantID)
	tenants := tenancy.NewMemoryModule()
	if err := tenants.TenantRepo.Save(t.Context(), &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	deps := support.Deps{Issuer: vaultIssuer, Contract: spec.CurrentRuntimeContract(), Emit: f.events.Record, RateLimiter: ratelimitmemory.NewRateLimiter(nil)}
	f.module = upstreamoauth.NewMemoryModule().WithUpstreamHTTPClient(&http.Client{Transport: transport})
	hostTenant, pathTenant := tenants.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	f.server = testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		managed.Register(f.module, g, deps, f.identities.Authenticator())
	})
	return f
}

func newVaultFixture(t *testing.T) *vaultFixture {
	t.Helper()
	upstream := &vaultUpstream{}
	f := newVaultServer(t, upstream)
	f.upstream = upstream
	created := f.session(t, vaultOwner, http.MethodPost, "/api/admin/v1/upstream-oauth/connectors", map[string]any{
		"name": "upstream", "authorization_endpoint": vaultAuthorizeURL, "token_endpoint": vaultTokenURL, "revocation_endpoint": vaultRevokeURL,
		"client_id": "vault-client", "client_secret": "vault-client-secret", "allowed_scopes": []string{"read"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create connector: %d %s", created.Code, created.Body.String())
	}
	if strings.Contains(created.Body.String(), "vault-client-secret") {
		t.Fatal("the client secret appeared in the response")
	}
	var connector struct {
		ID string `json:"id"`
	}
	decodeVault(t, created, &connector)
	f.connectorID = connector.ID
	return f
}

func decodeVault(t *testing.T, recorder *httptest.ResponseRecorder, destination any) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), destination); err != nil {
		t.Fatalf("decode %s: %v", recorder.Body.String(), err)
	}
}

// session は subject のログインセッションで要求する。subject が空ならセッションを持たない。
func (f *vaultFixture) session(t *testing.T, subject, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = strings.NewReader(string(raw))
	}
	request := httptest.NewRequest(method, vaultRealm+path, reader)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", vaultIssuer)
	request.Header.Set(support.CSRFHeader, "vault-csrf")
	request.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "vault-csrf"})
	f.identities.UseSession(nil)
	if subject != "" {
		f.identities.UseSession(vaultSession{subject: subject})
	}
	recorder := httptest.NewRecorder()
	f.server.ServeHTTP(recorder, request)
	return recorder
}

func (f *vaultFixture) authorize(t *testing.T) url.Values {
	t.Helper()
	response := f.session(t, vaultOwner, http.MethodPost, "/api/account/v1/upstream-oauth/connections/"+f.connectorID+"/authorize", map[string]any{})
	if response.Code != http.StatusOK {
		t.Fatalf("authorize: %d %s", response.Code, response.Body.String())
	}
	var body struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	decodeVault(t, response, &body)
	parsed, err := url.Parse(body.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query()
}

func (f *vaultFixture) callback(t *testing.T, subject string, query url.Values) string {
	t.Helper()
	response := f.session(t, subject, http.MethodGet, "/api/upstream-oauth/v1/callback/"+f.connectorID+"?"+query.Encode(), nil)
	if response.Code != http.StatusFound {
		t.Fatalf("callback: %d %s", response.Code, response.Body.String())
	}
	location, err := url.Parse(response.Header().Get("Location"))
	if err != nil || location.Path != "/realms/default/account/connections" {
		t.Fatalf("location: %q, %v", response.Header().Get("Location"), err)
	}
	return location.Query().Get("result")
}

func (f *vaultFixture) link(t *testing.T) {
	t.Helper()
	query := f.authorize(t)
	if result := f.callback(t, vaultOwner, url.Values{"state": {query.Get("state")}, "code": {"code-1"}}); result != "linked" {
		t.Fatalf("link result = %q", result)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-005: PKCE と state を持つ連携の開始、REQ-UPSTREAMOAUTH-004: state の本人への束縛と一回性、REQ-UPSTREAMOAUTH-006: 一覧にトークンが現れないこと
func TestCallbackBindsStateToUserAndConsumesItOnce(t *testing.T) {
	t.Parallel()
	f := newVaultFixture(t)
	query := f.authorize(t)
	if query.Get("code_challenge_method") != "S256" || query.Get("response_type") != "code" || query.Get("client_id") != "vault-client" {
		t.Fatalf("authorization request: %v", query)
	}
	callback := url.Values{"state": {query.Get("state")}, "code": {"code-1"}}

	if result := f.callback(t, "", callback); result != "invalid_state" {
		t.Fatalf("without a session: %q", result)
	}
	if result := f.callback(t, vaultOtherUser, callback); result != "invalid_state" {
		t.Fatalf("another user: %q", result)
	}
	if result := f.callback(t, vaultOwner, url.Values{"state": {"forged"}, "code": {"code-1"}}); result != "invalid_state" {
		t.Fatalf("forged state: %q", result)
	}
	if len(f.upstream.verifiers) != 0 {
		t.Fatal("a refused callback exchanged the code")
	}
	f.events.AssertNotEmitted(t, "UpstreamOAuthConnectionLinked")

	if result := f.callback(t, vaultOwner, callback); result != "linked" {
		t.Fatalf("owner: %q", result)
	}
	sum := sha256.Sum256([]byte(f.upstream.verifiers[0]))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != query.Get("code_challenge") {
		t.Fatal("the verifier does not match the challenge")
	}
	f.events.AssertEmitted(t, "UpstreamOAuthConnectionLinked")
	if result := f.callback(t, vaultOwner, callback); result != "invalid_state" {
		t.Fatalf("replay: %q", result)
	}
	if len(f.upstream.verifiers) != 1 {
		t.Fatal("a replayed state exchanged the code again")
	}

	list := f.session(t, vaultOwner, http.MethodGet, "/api/account/v1/upstream-oauth/connections", nil)
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), "upstream-access") || strings.Contains(list.Body.String(), "upstream-refresh") {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	if !strings.Contains(list.Body.String(), `"status":"active"`) {
		t.Fatalf("list: %s", list.Body.String())
	}

	denied := f.authorize(t)
	if result := f.callback(t, vaultOwner, url.Values{"state": {denied.Get("state")}, "error": {"access_denied"}}); result != "denied" {
		t.Fatalf("upstream error: %q", result)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-005: トークンでは連携を開始、解除できないこと
func TestLinkingRequiresBrowserSession(t *testing.T) {
	t.Parallel()
	f := newVaultFixture(t)
	f.link(t)
	token := f.identities.IssueAccessToken(vaultOwner, "tools:read")
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/account/v1/upstream-oauth/connections/" + f.connectorID + "/authorize"},
		{http.MethodDelete, "/api/account/v1/upstream-oauth/connections/" + f.connectorID},
	} {
		request := httptest.NewRequest(tc.method, vaultRealm+tc.path, strings.NewReader("{}"))
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		f.server.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "access_denied") {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, recorder.Code, recorder.Body.String())
		}
	}
}

//spec:covers REQ-UPSTREAMOAUTH-001: 管理 API の検証、シークレットの維持、スコープとテナントの境界
func TestConnectorManagementValidatesAndIsolates(t *testing.T) {
	t.Parallel()
	f := newVaultFixture(t)
	bad := f.session(t, vaultOwner, http.MethodPost, "/api/admin/v1/upstream-oauth/connectors", map[string]any{
		"name": "bad", "authorization_endpoint": "http://idp.example/a", "token_endpoint": vaultTokenURL, "client_id": "c", "client_secret": "s",
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid: %d", bad.Code)
	}
	duplicate := f.session(t, vaultOwner, http.MethodPost, "/api/admin/v1/upstream-oauth/connectors", map[string]any{
		"name": "upstream", "authorization_endpoint": vaultAuthorizeURL, "token_endpoint": vaultTokenURL, "client_id": "c", "client_secret": "s",
	})
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate: %d", duplicate.Code)
	}
	if missing := f.session(t, vaultOwner, http.MethodGet, "/api/admin/v1/upstream-oauth/connectors/00000000-0000-4000-8000-000000000000", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", missing.Code)
	}
	if forbidden := f.session(t, vaultOtherUser, http.MethodGet, "/api/admin/v1/upstream-oauth/connectors", nil); forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-admin: %d", forbidden.Code)
	}
	renamed := f.session(t, vaultOwner, http.MethodPatch, "/api/admin/v1/upstream-oauth/connectors/"+f.connectorID, map[string]any{"name": "renamed"})
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"client_secret_configured":true`) {
		t.Fatalf("rename: %d %s", renamed.Code, renamed.Body.String())
	}
}

func vaultProblem(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status || recorder.Header().Get("Content-Type") != support.ProblemContentType {
		t.Fatalf("got %d %q: %s", recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body.String())
	}
	var problem struct {
		Type   string `json:"type"`
		Status int    `json:"status"`
	}
	decodeVault(t, recorder, &problem)
	if problem.Type != "urn:idmagic:error:"+code || problem.Status != status {
		t.Fatalf("problem: %+v", problem)
	}
}

func vaultObject(t *testing.T, recorder *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	body := map[string]any{}
	decodeVault(t, recorder, &body)
	return body
}

//spec:covers REQ-UPSTREAMOAUTH-001, REQ-UPSTREAMOAUTH-006: 管理と本人の操作の応答の形、シークレットとトークンを含めないこと
//verify:operation CreateUpstreamOAuthConnector: 201 JSON は既定の認証方式と client_secret_configured を返しシークレットを含めず、重複は 409 connector_conflict、不正な定義は 400 invalid_request の Problem Details となる。
//verify:operation ListUpstreamOAuthConnectors: 200 JSON の items は作成したコネクタを返す。
//verify:operation GetUpstreamOAuthConnector: 200 JSON は同じコネクタを返し、未知の ID は 404 connector_not_found の Problem Details となる。
//verify:operation UpdateUpstreamOAuthConnector: 200 JSON は更新した status を返し、未知の ID は 404 の Problem Details となる。
//verify:operation DeleteUpstreamOAuthConnector: 空の 204 を返し、再度の削除は 404 の Problem Details となる。
//verify:operation ListMyUpstreamOAuthConnections: 200 JSON の items はコネクタと接続の状態を返し、トークンを含めない。
//verify:operation AuthorizeMyUpstreamOAuthConnection: 200 JSON は authorization_url を返し、許可されないスコープは 400 invalid_scope、未知のコネクタは 404、トークンの提示は 403 access_denied の Problem Details となる。
//verify:operation UnlinkMyUpstreamOAuthConnection: 空の 204 を返し、接続がなければ 404 connection_not_found の Problem Details となる。
//verify:operation CompleteUpstreamOAuthConnection: 302 の Location は結果だけを持ち、上流の値を含めない。
func TestUpstreamOAuthHTTPContracts(t *testing.T) {
	t.Parallel()
	f := newVaultFixture(t)
	base := "/api/admin/v1/upstream-oauth/connectors"
	definition := map[string]any{
		"name": "contract", "authorization_endpoint": vaultAuthorizeURL, "token_endpoint": vaultTokenURL,
		"client_id": "c", "client_secret": "contract-secret", "allowed_scopes": []string{"read"},
	}
	createdRecorder := f.session(t, vaultOwner, http.MethodPost, base, definition)
	created := vaultObject(t, createdRecorder, http.StatusCreated)
	if created["token_endpoint_auth_method"] != "client_secret_basic" || created["client_secret_configured"] != true || created["status"] != "active" {
		t.Fatalf("created: %v", created)
	}
	if strings.Contains(createdRecorder.Body.String(), "contract-secret") {
		t.Fatal("the secret appeared in the response")
	}
	id, _ := created["id"].(string)
	vaultProblem(t, f.session(t, vaultOwner, http.MethodPost, base, definition), http.StatusConflict, "connector_conflict")
	vaultProblem(t, f.session(t, vaultOwner, http.MethodPost, base, map[string]any{"name": "x"}), http.StatusBadRequest, "invalid_request")

	listed := vaultObject(t, f.session(t, vaultOwner, http.MethodGet, base, nil), http.StatusOK)
	if items, _ := listed["items"].([]any); len(items) != 2 {
		t.Fatalf("listed: %v", listed)
	}
	if got := vaultObject(t, f.session(t, vaultOwner, http.MethodGet, base+"/"+id, nil), http.StatusOK); got["id"] != id {
		t.Fatalf("got: %v", got)
	}
	unknown := base + "/00000000-0000-4000-8000-000000000000"
	vaultProblem(t, f.session(t, vaultOwner, http.MethodGet, unknown, nil), http.StatusNotFound, "connector_not_found")
	vaultProblem(t, f.session(t, vaultOwner, http.MethodPatch, unknown, map[string]any{"name": "y"}), http.StatusNotFound, "connector_not_found")
	if got := vaultObject(t, f.session(t, vaultOwner, http.MethodPatch, base+"/"+id, map[string]any{"status": "disabled"}), http.StatusOK); got["status"] != "disabled" {
		t.Fatalf("updated: %v", got)
	}
	deleted := f.session(t, vaultOwner, http.MethodDelete, base+"/"+id, nil)
	if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 {
		t.Fatalf("deleted: %d %s", deleted.Code, deleted.Body.String())
	}
	vaultProblem(t, f.session(t, vaultOwner, http.MethodDelete, base+"/"+id, nil), http.StatusNotFound, "connector_not_found")

	account := "/api/account/v1/upstream-oauth/connections/"
	vaultProblem(t, f.session(t, vaultOwner, http.MethodPost, account+f.connectorID+"/authorize", map[string]any{"scopes": []string{"admin"}}), http.StatusBadRequest, "invalid_scope")
	vaultProblem(t, f.session(t, vaultOwner, http.MethodPost, account+"00000000-0000-4000-8000-000000000000/authorize", map[string]any{}), http.StatusNotFound, "connector_not_found")
	vaultProblem(t, f.session(t, vaultOwner, http.MethodDelete, account+f.connectorID, nil), http.StatusNotFound, "connection_not_found")
	if query := f.authorize(t); query.Get("state") == "" {
		t.Fatalf("authorize: %v", query)
	}
	f.link(t)
	listing := f.session(t, vaultOwner, http.MethodGet, "/api/account/v1/upstream-oauth/connections", nil)
	items, _ := vaultObject(t, listing, http.StatusOK)["items"].([]any)
	if len(items) != 1 || strings.Contains(listing.Body.String(), "upstream-") {
		t.Fatalf("listing: %s", listing.Body.String())
	}
	entry, _ := items[0].(map[string]any)
	if entry["connector_id"] != f.connectorID || entry["connector_name"] != "upstream" || entry["status"] != "active" {
		t.Fatalf("entry: %v", entry)
	}

	unlinked := f.session(t, vaultOwner, http.MethodDelete, account+f.connectorID, nil)
	if unlinked.Code != http.StatusNoContent || unlinked.Body.Len() != 0 {
		t.Fatalf("unlinked: %d", unlinked.Code)
	}
}
