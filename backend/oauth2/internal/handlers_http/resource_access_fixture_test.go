package handlers_http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"
	agentdomain "github.com/ambi/idmagic/backend/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/oauth2/testing_clientauth"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	rlports "github.com/ambi/idmagic/backend/shared/ratelimit/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	resourceAccessURI       = "https://mcp.resource-access.example/"
	resourceAccessAgentID   = "A1"
	resourceAccessClientID  = "agent-client-a1"
	resourceAccessPeerAgent = "B1"
	resourceAccessPeer      = "agent-client-b1"
	// evaluatorClientID は、接続先を中継するセルフホスト型の Gateway のクライアントである。
	evaluatorClientID     = "rs-gateway-client"
	evaluatorClientSecret = "rs-gateway-client-secret"
)

// permittedRelations は、接続先の割当の判定としてどの主体にも許可を返す。割当から判断を導く規則は
// AccessControl のテストが、管理 API で変えた割当が発行と承認に効く結線は組み立て地点のテストが確かめる。
type permittedRelations struct{}

func (permittedRelations) CheckRelation(context.Context, accessports.RelationCheck) (accessports.RelationDecision, error) {
	return accessports.RelationDecision{Permitted: true}, nil
}

// withAgents は Agent の保存先、承認リクエスト、発行の上限、接続先の割当の判断、流量制限を配線する。
func withAgents(agents agentports.AgentRepository, limiter rlports.RateLimiter) stackOption {
	return func(s *oauthStack) {
		memory := oauth2.NewMemoryModule()
		s.deps.IdManagement.AgentRepo = agents
		s.deps.OAuth2.ApprovalRequestStore = memory.ApprovalRequestStore
		s.deps.OAuth2.AgentGuardrailPolicies = memory.AgentGuardrailPolicies
		s.deps.RelationChecker = permittedRelations{}
		s.deps.RateLimiter = limiter
	}
}

// resourceAccessFixture は、クライアントを束縛した Agent と、その Agent が使う接続先、承認 API を呼ぶ
// Gateway を置いた OAuth2 の経路である。
type resourceAccessFixture struct {
	*oauthStack
	agents      agentports.AgentRepository
	approvals   oauthports.ApprovalRequestStore
	credentials map[string]*testing_clientauth.PrivateKeyJWT
}

func newResourceAccessFixture(t *testing.T, limiter rlports.RateLimiter, extra ...stackOption) *resourceAccessFixture {
	t.Helper()
	ctx, now := t.Context(), time.Now().UTC()
	f := &resourceAccessFixture{agents: idmanagement.NewMemoryModule().AgentRepo, credentials: map[string]*testing_clientauth.PrivateKeyJWT{}}
	f.oauthStack = newOAuthStack(t, append([]stackOption{
		withOAuth2Clients(), withAuthorizationCodeFlow(), withTokenIssuance(), withAgents(f.agents, limiter),
	}, extra...)...)
	f.approvals = f.deps.OAuth2.ApprovalRequestStore
	f.saveResource(t, "mcp-resource-access", resourceAccessURI, func(server *oauthdomain.McpResourceServer) {
		server.AccessRules = []oauthdomain.ResourceAccessRule{{ResourceType: "document", Relation: "viewer", Scopes: []string{"tools:read"}}}
	})
	f.addAgent(t, resourceAccessAgentID, resourceAccessClientID)
	f.addSecretClient(t, tenancydomain.DefaultTenantID, evaluatorClientID, evaluatorClientSecret)
	if err := f.deps.OAuth2.McpGatewayRepo.Create(ctx, &oauthdomain.McpGateway{
		TenantID: tenancydomain.DefaultTenantID, ID: "00000000-0000-4000-8000-0000000000a7", Name: "Evaluator", Hosting: oauthdomain.McpGatewaySelfHosted,
		ClientID: evaluatorClientID, Upstreams: []oauthdomain.McpGatewayUpstream{{Path: "agent", ResourceServerID: "mcp-resource-access"}},
		Aggregations: []oauthdomain.McpGatewayAggregation{}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *resourceAccessFixture) saveResource(t *testing.T, id, resource string, change func(*oauthdomain.McpResourceServer)) {
	t.Helper()
	now := time.Now().UTC()
	server := &oauthdomain.McpResourceServer{
		DPoPRequired: new(false), TenantID: tenancydomain.DefaultTenantID, ID: id, Resource: resource, Name: id,
		Scopes: []string{"tools:read"}, State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now,
	}
	if change != nil {
		change(server)
	}
	if err := f.McpResourceServers.Save(t.Context(), server); err != nil {
		t.Fatal(err)
	}
}

// changeResource は登録済みの接続先を書き換える。
func (f *resourceAccessFixture) changeResource(t *testing.T, change func(*oauthdomain.McpResourceServer)) {
	t.Helper()
	server, err := f.McpResourceServers.FindByResource(t.Context(), tenancydomain.DefaultTenantID, resourceAccessURI)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	change(server)
	if err := f.McpResourceServers.Save(t.Context(), server); err != nil {
		t.Fatal(err)
	}
}

// addKeyClient は private_key_jwt で認証するクライアントを置く。
func (f *resourceAccessFixture) addKeyClient(t *testing.T, clientID string) {
	t.Helper()
	credential := testing_clientauth.NewPrivateKeyJWT(t, clientID)
	f.credentials[clientID] = credential
	if err := f.Clients.Save(t.Context(), &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: clientID, ClientType: spec.ClientConfidential,
		GrantTypes:              []spec.GrantType{spec.GrantClientCredentials, spec.GrantTokenExchange, spec.GrantCiba},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodPrivateKeyJwt, JWKS: credential.JWKS(),
		Scope: "openid tools:read", FapiProfile: oauthdomain.FapiNone, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
}

// addAgent は Agent と、その Agent が使うクライアントを置いて束縛する。
func (f *resourceAccessFixture) addAgent(t *testing.T, agentID, clientID string) {
	t.Helper()
	f.addKeyClient(t, clientID)
	f.saveAgent(t, tenancydomain.DefaultTenantID, agentID)
	if _, err := f.agents.AddBinding(t.Context(), &agentdomain.AgentCredentialBinding{AgentID: agentID, ClientID: clientID, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
}

func (f *resourceAccessFixture) saveAgent(t *testing.T, tenantID, agentID string) {
	t.Helper()
	now := time.Now().UTC()
	if err := f.agents.Save(t.Context(), &agentdomain.Agent{
		ID: agentID, TenantID: tenantID, Name: agentID, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: stackUserID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *resourceAccessFixture) addSecretClient(t *testing.T, tenantID, clientID, secret string) {
	t.Helper()
	now, hash := time.Now().UTC(), oauthdomain.HashClientSecret(secret)
	if err := f.Clients.Save(t.Context(), &oauthdomain.OAuth2Client{
		TenantID: tenantID, ClientID: clientID, ClientType: spec.ClientConfidential,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, ClientSecretHash: &hash,
		GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *resourceAccessFixture) serve(request *http.Request) (*httptest.ResponseRecorder, map[string]any) {
	recorder := httptest.NewRecorder()
	f.Echo.ServeHTTP(recorder, request)
	body := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	return recorder, body
}

// post は clientID の Agent の資格情報を添えたフォームを送る。
func (f *resourceAccessFixture) post(t *testing.T, path, clientID string, values url.Values, mutate ...func(*http.Request)) (int, map[string]any) {
	t.Helper()
	form := f.credentials[clientID].AuthenticateForm(t, values, stackIssuer+"/realms/default/token")
	request := httptest.NewRequest(http.MethodPost, stackIssuer+"/realms/default/"+path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, change := range mutate {
		change(request)
	}
	recorder, body := f.serve(request)
	return recorder.Code, body
}

// resourceToken は Agent の client_credentials で resource 宛てのトークンを得る。
func (f *resourceAccessFixture) resourceToken(t *testing.T, resource string, mutate ...func(*http.Request)) string {
	t.Helper()
	status, body := f.post(t, "token", resourceAccessClientID, url.Values{
		"grant_type": {"client_credentials"}, "scope": {"tools:read mcp.read mcp.write mcp.destructive"}, "resource": {resource},
	}, mutate...)
	token, _ := body["access_token"].(string)
	if status != http.StatusOK || token == "" {
		t.Fatalf("token status=%d body=%v", status, body)
	}
	return token
}

// evaluate は Gateway のクライアント認証で承認 API を呼ぶ。
func (f *resourceAccessFixture) evaluate(t *testing.T, clientID, secret string, values url.Values, mutate ...func(*http.Request)) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, stackIssuer+"/realms/default/resource-access/approval", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(clientID, secret)
	for _, change := range mutate {
		change(request)
	}
	return f.serve(request)
}

// sessionJSON は subject のログインセッションで JSON の要求を送る。セッションはパスワードと TOTP で
// 認証済みとし、承認の判断に要るステップアップ認証を満たす。
func (s *oauthStack) sessionJSON(t *testing.T, subject, method, path string, body any) (int, map[string]any) {
	t.Helper()
	authn, err := s.Sessions.Create(s.RealmContext(t, "default"), subject, []string{"pwd", "otp"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&raw).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, stackIssuer+"/realms/default"+path, &raw)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", stackIssuer)
	request.Header.Set(support.CSRFHeader, "session-csrf")
	request.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "session-csrf"})
	request.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: authn.SessionID})
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	result := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &result)
	return recorder.Code, result
}

// mustAdmin は管理者のログインセッションで管理 API を呼び、想定した状態コードの本文を返す。
func (f *resourceAccessFixture) mustAdmin(t *testing.T, method, path string, body any, want int) map[string]any {
	t.Helper()
	status, decoded := f.sessionJSON(t, stackAdminUserID, method, path, body)
	if status != want {
		t.Fatalf("%s %s: status=%d body=%v, want %d", method, path, status, decoded, want)
	}
	return decoded
}

func requireString(t *testing.T, body map[string]any, field string) string {
	t.Helper()
	value, _ := body[field].(string)
	if value == "" {
		t.Fatalf("response has no %s: %v", field, body)
	}
	return value
}

// mcpServerTransport は MCP サーバーへの通信を関数で演じる。
type mcpServerTransport func(*http.Request) (*http.Response, error)

func (f mcpServerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
