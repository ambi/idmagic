package server_http_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

const (
	wagRealm          = "default"
	wagProviderIssuer = "https://workloads.example.test"
	wagResource       = "https://mcp.example.test/mcp"
	wagScope          = "tools:read"
	wagSettingsPath   = "/api/admin/v1/workload-identity/wag-settings"
	wagProvidersPath  = "/api/admin/v1/workload-identity/wag-providers"
	wagLinksPath      = "/api/admin/v1/workload-identity/wag-agent-links"
	// wagAgentID は registerProvider が条件の対応付けの対応先にする Agent である。
	wagAgentID      = "00000000-0000-4000-8000-000000000302"
	wagOtherAgentID = "00000000-0000-4000-8000-000000000303"
)

func wagFixtureAgentID(realm string) string {
	if realm == stack.OtherRealm {
		return wagOtherAgentID
	}
	return wagAgentID
}

//spec:covers REQ-WORKLOADIDENTITY-020, REQ-OAUTH2-110, REQ-OAUTH2-112, REQ-OAUTH2-113, REQ-OAUTH2-114
func TestWorkloadAuthorizationGrantReachesOnlyTheRegisteredMCPResource(t *testing.T) {
	t.Parallel()
	f := newWAGFixture(t)
	f.assertMetadata(wagRealm, false)
	f.setEnabled(wagRealm, true)
	f.assertMetadata(wagRealm, true)
	provider := f.registerProvider(wagRealm, f.key)
	if res := f.admin(wagRealm, http.MethodGet, wagProvidersPath+"/"+provider, nil); res.Code != http.StatusOK {
		t.Fatalf("GET provider: %d %s", res.Code, res.Body)
	}
	f.registerResource(wagRealm)
	assertion := f.assertion(wagRealm, f.key, "initial", nil)
	exchange := f.exchange(wagRealm, assertion, wagResource, "")
	issued := requireWAGStatus(t, exchange, http.StatusOK)
	accessToken := issued["access_token"].(string)
	if issued["refresh_token"] != nil || issued["token_type"] != "Bearer" || issued["scope"] != wagScope || issued["expires_in"].(float64) > 60 {
		t.Fatalf("unexpected token metadata: %+v", issued)
	}
	keysResponse := f.request(wagRealm, http.MethodGet, "/jwks", "", "", nil)
	if keysResponse.Code != http.StatusOK {
		t.Fatalf("JWKS: %d %s", keysResponse.Code, keysResponse.Body)
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(keysResponse.Body.Bytes(), &keys); err != nil {
		t.Fatal(err)
	}
	resourceClaims := exerciseMCPResource(t, accessToken, keys, f.issuer(wagRealm), wagResource, wagScope)
	if !strings.HasPrefix(resourceClaims.Subject, "wag:") {
		t.Fatalf("wrong workload subject: %s", resourceClaims.Subject)
	}
	form := url.Values{"token": {accessToken}, "token_type_hint": {"access_token"}}
	introspection := requireWAGStatus(t, f.request(wagRealm, http.MethodPost, "/introspect", "application/x-www-form-urlencoded", form.Encode(), func(req *http.Request) {
		req.SetBasicAuth(stack.ResourceServerClientID, stack.ResourceServerSecret)
	}), http.StatusOK)
	if introspection["active"] != true || introspection["principal_type"] != "agent" || introspection["agent_id"] != wagAgentID || introspection["sub"] != resourceClaims.Subject || introspection["client_id"] != resourceClaims.Subject {
		t.Fatalf("unexpected introspection response: %+v", introspection)
	}

	if rejected := f.exchange(wagRealm, assertion, wagResource, wagScope); rejected.Code != http.StatusBadRequest {
		t.Fatalf("replay: %d %s", rejected.Code, rejected.Body)
	}
	wrongKey := newWAGKey(t)
	badAssertion := f.assertion(wagRealm, wrongKey, "invalid-signature", func(_, claims map[string]any) {
		claims["sub"] = "unverified-not-for-audit"
	})
	requireWAGStatus(t, f.exchange(wagRealm, badAssertion, wagResource, wagScope), http.StatusBadRequest)
	log := requireWAGStatus(t, f.admin(wagRealm, http.MethodGet, "/api/admin/v1/audit-events?type=WorkloadAuthorizationGrantExchanged", nil), http.StatusOK)
	raw, err := json.Marshal(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{provider, wagAgentID, resourceClaims.Subject, "workload/one", wagResource, wagScope, "issued", "replayed"} {
		if !strings.Contains(string(raw), value) {
			t.Fatalf("audit does not contain %q: %s", value, raw)
		}
	}
	if strings.Contains(string(raw), assertion) || strings.Contains(string(raw), accessToken) || strings.Contains(string(raw), "unverified-not-for-audit") {
		t.Fatal("audit carries credentials or an unverified subject")
	}
	f.setEnabled(wagRealm, false)
	f.assertMetadata(wagRealm, false)
}

//spec:covers REQ-WORKLOADIDENTITY-020, REQ-WORKLOADIDENTITY-021, REQ-OAUTH2-109, REQ-OAUTH2-110, REQ-OAUTH2-111
func TestWorkloadAuthorizationGrantRefusesOtherTenantsAndInvalidGrants(t *testing.T) {
	t.Parallel()
	f := newWAGFixture(t)
	f.setEnabled(wagRealm, true)
	f.setEnabled(stack.OtherRealm, true)
	provider := f.registerProvider(wagRealm, f.key)
	otherKey := newWAGKey(t)
	f.registerProvider(stack.OtherRealm, otherKey)
	f.registerResource(wagRealm)
	f.registerResource(stack.OtherRealm)
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		if response := f.admin(stack.OtherRealm, method, wagProvidersPath+"/"+provider, map[string]any{"enabled": false}); response.Code != http.StatusNotFound {
			t.Fatalf("cross tenant %s provider: %d %s", method, response.Code, response.Body)
		}
	}

	for _, tc := range []struct {
		name     string
		resource string
		scope    string
		key      *ecdsa.PrivateKey
		alter    func(map[string]any, map[string]any)
		status   int
		code     string
	}{
		{name: "unknown issuer", resource: wagResource, status: 400, code: "invalid_grant", alter: func(_, c map[string]any) { c["iss"] = "https://unknown.example.test" }},
		{name: "other tenant key", resource: wagResource, key: otherKey, status: 400, code: "invalid_grant"},
		{name: "other type", resource: wagResource, status: 401, code: "invalid_client", alter: func(h, _ map[string]any) { h["typ"] = tokens_jose.IDJAGType }},
		{name: "other audience", resource: wagResource, status: 400, code: "invalid_grant", alter: func(_, c map[string]any) { c["aud"] = f.issuer(stack.OtherRealm) }},
		{name: "other issuer partition", resource: wagResource, status: 400, code: "invalid_grant", alter: func(_, c map[string]any) { c["tenant"] = stack.OtherRealm }},
		{name: "other audience tenant", resource: wagResource, status: 400, code: "invalid_grant", alter: func(_, c map[string]any) { c["aud_tenant"] = "account-" + stack.OtherRealm }},
		{name: "expired", resource: wagResource, status: 400, code: "invalid_grant", alter: func(_, c map[string]any) { c["exp"] = time.Now().Add(-time.Second).Unix() }},
		{name: "resource", resource: "https://other.example.test/mcp", status: 400, code: "invalid_target"},
		{name: "scope", resource: wagResource, scope: "tools:write", status: 400, code: "invalid_scope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := tc.key
			if key == nil {
				key = f.key
			}
			assertion := f.assertion(wagRealm, key, tc.name, tc.alter)
			refusal := requireWAGStatus(t, f.exchange(wagRealm, assertion, tc.resource, tc.scope), tc.status)
			if refusal["error"] != tc.code || refusal["access_token"] != nil {
				t.Fatalf("refusal = %+v, want %s and no access token", refusal, tc.code)
			}
		})
	}

	assertion := f.assertion(wagRealm, f.key, "retry", nil)
	requireWAGStatus(t, f.exchange(wagRealm, assertion, wagResource, "tools:write"), http.StatusBadRequest)
	requireWAGStatus(t, f.exchange(wagRealm, assertion, wagResource, wagScope), http.StatusOK)
	requireWAGStatus(t, f.admin(wagRealm, http.MethodPatch, wagProvidersPath+"/"+provider, map[string]any{"enabled": false}), http.StatusOK)
	refusal := requireWAGStatus(t, f.exchange(wagRealm, f.assertion(wagRealm, f.key, "disabled", nil), wagResource, wagScope), http.StatusBadRequest)
	if refusal["error"] != "invalid_grant" || refusal["access_token"] != nil {
		t.Fatalf("disabled provider: %+v", refusal)
	}
	otherWAG := f.assertion(stack.OtherRealm, otherKey, "other-tenant", nil)
	requireWAGStatus(t, f.exchange(stack.OtherRealm, otherWAG, wagResource, wagScope), http.StatusOK)
}

//spec:covers REQ-OAUTH2-111, REQ-OAUTH2-137: 束縛が必須の接続先への WAG は拒否し、同じアサーションを Bearer の接続先で償還できる。
func TestWAGResourceDPoPRefusalDoesNotConsumeAssertion(t *testing.T) {
	t.Parallel()
	f := newWAGFixture(t)
	f.setEnabled(wagRealm, true)
	f.registerProvider(wagRealm, f.key)
	id := f.registerResource(wagRealm)
	path := "/api/admin/v1/mcp-resource-servers/" + id
	requireWAGStatus(t, f.admin(wagRealm, http.MethodPatch, path, map[string]any{"dpop_bound_access_tokens_required": true}), http.StatusOK)
	assertion := f.assertion(wagRealm, f.key, "binding-refusal", nil)
	denied := requireWAGStatus(t, f.exchange(wagRealm, assertion, wagResource, wagScope), http.StatusBadRequest)
	if denied["error"] != "invalid_target" {
		t.Fatalf("refusal=%v", denied)
	}
	requireWAGStatus(t, f.admin(wagRealm, http.MethodPatch, path, map[string]any{"dpop_bound_access_tokens_required": false}), http.StatusOK)
	issued := requireWAGStatus(t, f.exchange(wagRealm, assertion, wagResource, wagScope), http.StatusOK)
	if issued["token_type"] != "Bearer" {
		t.Fatalf("token_type=%v", issued["token_type"])
	}
}

type wagFixture struct {
	t       *testing.T
	stack   *stack.Stack
	key     *ecdsa.PrivateKey
	cookies map[string]*http.Cookie
}

func newWAGFixture(t *testing.T, options ...stack.Option) *wagFixture {
	t.Helper()
	defaults := []stack.Option{stack.WithAuthorizationCodeFlow(), stack.WithTokenIssuance(), stack.WithAgentRevocation(), stack.WithAudit(), stack.WithAccessControl()}
	s := stack.New(t, append(defaults, options...)...)
	return &wagFixture{t: t, stack: s, key: newWAGKey(t), cookies: map[string]*http.Cookie{
		wagRealm: s.AdminSessionCookie(t, wagRealm), stack.OtherRealm: s.AdminSessionCookie(t, stack.OtherRealm),
	}}
}

func newWAGKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (f *wagFixture) issuer(realm string) string { return stack.Issuer + "/realms/" + realm }

func (f *wagFixture) request(realm, method, path, contentType, body string, modify func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, f.issuer(realm)+path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if modify != nil {
		modify(req)
	}
	response := httptest.NewRecorder()
	f.stack.Echo.ServeHTTP(response, req)
	return response
}

func (f *wagFixture) admin(realm, method, path string, value any) *httptest.ResponseRecorder {
	f.t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.request(realm, method, path, "application/json", string(data), func(req *http.Request) {
		req.Header.Set("Origin", stack.Issuer)
		req.Header.Set(support.CSRFHeader, "wag-test-csrf")
		req.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "wag-test-csrf"})
		req.AddCookie(f.cookies[realm])
	})
}

func (f *wagFixture) setEnabled(realm string, enabled bool) {
	f.t.Helper()
	requireWAGStatus(f.t, f.admin(realm, http.MethodPut, wagSettingsPath, map[string]bool{"enabled": enabled}), http.StatusOK)
}

func (f *wagFixture) registerResource(realm string) string {
	f.t.Helper()
	clientID := f.stack.FixtureClientID(realm, stack.ResourceServerClientID)
	server := requireWAGStatus(f.t, f.admin(realm, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{"dpop_bound_access_tokens_required": false, "name": "WAG test resource", "resource": wagResource, "scopes": []string{wagScope}, "client_id": clientID}), http.StatusCreated)
	id := setupString(f.t, server, "id")
	agentID := wagFixtureAgentID(realm)
	f.seedAgent(realm, agentID, idmdomain.AgentKindAutonomous)
	f.assign(realm, id, agentID)
	return id
}

// seedAgent は、レルムの利用者が所有する Agent を、OAuth クライアントの束縛なしで置く。
func (f *wagFixture) seedAgent(realm, id string, kind idmdomain.AgentKind) {
	f.t.Helper()
	owner := stack.UserID
	if realm != wagRealm {
		owner = f.stack.FixtureAdminID(realm)
	}
	now := time.Now().UTC()
	if err := testing_put.Agent(f.stack.RealmContext(f.t, realm), f.stack.Agents, &agentdomain.Agent{
		ID: id, TenantID: f.stack.TenantID(f.t, realm), Name: id, Kind: kind, OwnerUserID: owner,
		Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		f.t.Fatal(err)
	}
}

// assign は接続先の割当を Agent に付ける。scopes を省くと「すべて」を付ける。
func (f *wagFixture) assign(realm, serverID, agentID string, scopes ...string) map[string]any {
	f.t.Helper()
	tuple := map[string]any{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": serverID, "relation": spec.RelationMcpUse,
		"subject_type": "agent", "subject_id": agentID,
	}
	if len(scopes) > 0 {
		tuple["scopes"] = scopes
	}
	requireWAGStatus(f.t, f.admin(realm, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{tuple}}), http.StatusOK)
	return tuple
}

// link は発行元の外部主体を Agent に対応付け、対応付けの ID を返す。target は subject か claims の一方を持つ。
func (f *wagFixture) link(realm, provider, agentID string, target map[string]any) string {
	f.t.Helper()
	body := map[string]any{"provider_id": provider, "agent_id": agentID}
	maps.Copy(body, target)
	return setupString(f.t, requireWAGStatus(f.t, f.admin(realm, http.MethodPost, wagLinksPath, body), http.StatusCreated), "id")
}

func wagEngineering() map[string]any {
	return map[string]any{"claims": []map[string]string{{"name": "workspace", "value": "engineering"}}}
}

// createProvider は対応付けのない発行元を登録する。
func (f *wagFixture) createProvider(realm string, key *ecdsa.PrivateKey) string {
	f.t.Helper()
	return setupString(f.t, requireWAGStatus(f.t, f.admin(realm, http.MethodPost, wagProvidersPath, map[string]any{
		"name": "WAG test provider", "issuer": wagProviderIssuer,
		"issuer_partition": map[string]string{"name": "tenant", "value": realm}, "audience_tenant": "account-" + realm,
		"jwks": wagPublicKeys(key),
	}), http.StatusCreated), "id")
}

// registerProvider は発行元を登録し、workspace が engineering の個体を wagAgentID に対応付ける。
func (f *wagFixture) registerProvider(realm string, key *ecdsa.PrivateKey) string {
	f.t.Helper()
	provider := f.createProvider(realm, key)
	agentID := wagFixtureAgentID(realm)
	f.seedAgent(realm, agentID, idmdomain.AgentKindAutonomous)
	f.link(realm, provider, agentID, wagEngineering())
	return provider
}

func wagPublicKeys(key *ecdsa.PrivateKey) jose.JSONWebKeySet {
	return jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "local-test", Algorithm: "ES256", Use: "sig"}}}
}

func (f *wagFixture) assertion(realm string, key *ecdsa.PrivateKey, id string, alter func(map[string]any, map[string]any)) string {
	f.t.Helper()
	now := time.Now().UTC()
	header := map[string]any{"typ": tokens_jose.WAGType, "kid": "local-test"}
	claims := map[string]any{
		"iss": wagProviderIssuer, "sub": "workload/one", "aud": f.issuer(realm), "iat": now.Unix(),
		"exp": now.Add(45 * time.Second).Unix(), "jti": id, "workspace": "engineering", "scope": wagScope,
		"tenant": realm, "aud_tenant": "account-" + realm,
	}
	if alter != nil {
		alter(header, claims)
	}
	value, err := tokens_jose.SignJWT(key, "ES256", header, claims)
	if err != nil {
		f.t.Fatal(err)
	}
	return value
}

func (f *wagFixture) exchange(realm, assertion, resource, scope string) *httptest.ResponseRecorder {
	form := url.Values{"grant_type": {string(spec.GrantJWTBearer)}, "assertion": {assertion}, "resource": {resource}}
	if scope != "" {
		form.Set("scope", scope)
	}
	return f.request(realm, http.MethodPost, "/token", "application/x-www-form-urlencoded", form.Encode(), nil)
}

func (f *wagFixture) assertMetadata(realm string, wantWAG bool) {
	f.t.Helper()
	metadata := requireWAGStatus(f.t, f.request(realm, http.MethodGet, "/.well-known/openid-configuration", "", "", nil), http.StatusOK)
	profiles := metadata["authorization_grant_profiles_supported"].([]any)
	grants := metadata["grant_types_supported"].([]any)
	if slices.Contains(profiles, any("urn:ietf:params:oauth:grant-profile:wag")) != wantWAG ||
		!slices.Contains(profiles, any("urn:ietf:params:oauth:grant-profile:id-jag")) || !slices.Contains(grants, any(string(spec.GrantJWTBearer))) {
		f.t.Fatalf("unexpected metadata: profiles = %v, grants = %v", profiles, grants)
	}
}

func requireWAGStatus(t *testing.T, response *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, status, response.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func exerciseMCPResource(t *testing.T, accessToken string, keys jose.JSONWebKeySet, issuer, resource, scope string) jwt.Claims {
	t.Helper()
	var claims jwt.Claims
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var call struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(req.Body).Decode(&call); err != nil || call.Method != "tools/list" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		signed, err := jwt.ParseSigned(strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer "), []jose.SignatureAlgorithm{jose.PS256})
		if err != nil || len(signed.Headers) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		publicKeys := keys.Key(signed.Headers[0].KeyID)
		var privateClaims struct {
			Scope string `json:"scope"`
		}
		if len(publicKeys) != 1 || signed.Claims(publicKeys[0].Key, &claims, &privateClaims) != nil ||
			claims.Validate(jwt.Expected{Issuer: issuer, AnyAudience: jwt.Audience{resource}, Time: time.Now()}) != nil || privateClaims.Scope != scope {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"sample"}]}}`))
	})
	req := httptest.NewRequest(http.MethodPost, resource, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Authorization", "Bearer "+accessToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"name":"sample"`) || len(claims.Audience) != 1 {
		t.Fatalf("MCP rejected the token: status = %d, claims = %+v", response.Code, claims)
	}
	return claims
}
