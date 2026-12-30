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

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/oauth2/testing_clientauth"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	resourceAccessURI      = "https://mcp.resource-access.example/"
	resourceAccessClientID = "agent-client-a1"
	resourceAccessPeer     = "agent-client-b1"
	// evaluatorClientID は、接続先の登録に結んだ、承認を求めるクライアントである。
	// evaluatorClientID は、二つのテナントに同じ client_id のクライアントを置けるように、メタデータ文書の URL にする。
	evaluatorClientID     = "https://rs-gateway.example/client"
	evaluatorClientSecret = "rs-gateway-client-secret"
)

var (
	resourceAccessAgentID   = pgstore.ID("A1")
	resourceAccessPeerAgent = pgstore.ID("B1")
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
		stores := oauth2.NewPostgresModule(pgstore.DB(s.owner))
		s.deps.IdManagement.AgentRepo = agents
		s.deps.OAuth2.ApprovalRequestStore = stores.ApprovalRequestStore
		s.deps.OAuth2.AgentGuardrailPolicies = stores.AgentGuardrailPolicies
		s.deps.RelationChecker = permittedRelations{}
		s.deps.RateLimiter = limiter
	}
}

// resourceAccessFixture は、クライアントを束縛した Agent と、その Agent が使う接続先、承認 API を呼ぶ
// クライアントを置いた OAuth2 の経路である。
type resourceAccessFixture struct {
	*oauthStack
	agents      agentports.AgentRepository
	approvals   oauthports.ApprovalRequestStore
	credentials map[string]*testing_clientauth.PrivateKeyJWT
}

func newResourceAccessFixture(t *testing.T, limiter rlports.RateLimiter, extra ...stackOption) *resourceAccessFixture {
	t.Helper()
	f := &resourceAccessFixture{agents: idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo, credentials: map[string]*testing_clientauth.PrivateKeyJWT{}}
	f.oauthStack = newOAuthStack(t, append([]stackOption{
		withOAuth2Clients(), withAuthorizationCodeFlow(), withTokenIssuance(), withAgents(f.agents, limiter),
	}, extra...)...)
	f.approvals = f.deps.OAuth2.ApprovalRequestStore
	f.saveResource(t, "mcp-resource-access", resourceAccessURI, func(server *oauthdomain.McpResourceServer) { server.ClientID = evaluatorClientID })
	f.addAgent(t, resourceAccessAgentID, resourceAccessClientID)
	f.addSecretClient(t, tenancydomain.DefaultTenantID, evaluatorClientID, evaluatorClientSecret)
	return f
}

func (f *resourceAccessFixture) saveResource(t *testing.T, id, resource string, change func(*oauthdomain.McpResourceServer)) {
	t.Helper()
	server := activeMcpServer(id, resource, "tools:read")
	if change != nil {
		change(server)
	}
	seedMcpServers(t, f.McpResourceServers, server)
}

// changeResource は登録済みの接続先を書き換える。
func (f *resourceAccessFixture) changeResource(t *testing.T, change func(*oauthdomain.McpResourceServer)) {
	t.Helper()
	server, err := f.McpResourceServers.FindByResource(t.Context(), tenancydomain.DefaultTenantID, resourceAccessURI)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	change(server)
	if err := testing_oauth2.PutMcpResourceServer(t.Context(), f.McpResourceServers, server); err != nil {
		t.Fatal(err)
	}
}

// addKeyClient は private_key_jwt で認証するクライアントを置く。
func (f *resourceAccessFixture) addKeyClient(t *testing.T, clientID string) {
	t.Helper()
	credential := testing_clientauth.NewPrivateKeyJWT(t, clientID)
	f.credentials[clientID] = credential
	seedClients(t, f.Clients, testing_client.PrivateKeyJWT(
		clientID, credential.JWKS(),
		testing_client.Grants(spec.GrantClientCredentials, spec.GrantTokenExchange, spec.GrantCiba), testing_client.Scope("openid tools:read"),
	))
}

// addAgent は Agent と、その Agent が使うクライアントを置いて束縛する。
func (f *resourceAccessFixture) addAgent(t *testing.T, agentID, clientID string) {
	t.Helper()
	f.addKeyClient(t, clientID)
	f.saveAgent(t, tenancydomain.DefaultTenantID, agentID)
	if _, err := f.agents.AddBinding(t.Context(), &agentdomain.AgentCredentialBinding{AgentID: agentID, ClientID: clientID, CreatedAt: clock.Now()}); err != nil {
		t.Fatal(err)
	}
}

func (f *resourceAccessFixture) saveAgent(t *testing.T, tenantID, agentID string) {
	t.Helper()
	now := clock.Now()
	if err := testing_put.Agent(t.Context(), f.agents, &agentdomain.Agent{
		ID: agentID, TenantID: tenantID, Name: agentID, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: stackUserID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *resourceAccessFixture) addSecretClient(t *testing.T, tenantID, clientID, secret string) {
	t.Helper()
	seedClients(t, f.Clients, testing_client.Confidential(
		clientID, secret, testing_client.Tenant(tenantID), testing_client.Grants(spec.GrantClientCredentials), testing_client.Scope(""),
		func(c *oauthdomain.OAuth2Client) { c.MetadataDocument = strings.HasPrefix(clientID, "https://") },
	))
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
		"grant_type": {"client_credentials"}, "scope": {"tools:read"}, "resource": {resource},
	}, mutate...)
	token, _ := body["access_token"].(string)
	if status != http.StatusOK || token == "" {
		t.Fatalf("token status=%d body=%v", status, body)
	}
	return token
}

// evaluate は clientID のクライアント認証で承認 API を呼ぶ。
func (f *resourceAccessFixture) evaluate(t *testing.T, clientID, secret string, values url.Values, mutate ...func(*http.Request)) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, stackIssuer+"/realms/default/resource-access/approval", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(secret))
	for _, change := range mutate {
		change(request)
	}
	return f.serve(request)
}

// sessionJSON は subject のログインセッションで JSON の要求を送る。セッションはパスワードと TOTP で
// 認証済みとし、承認の判断に要るステップアップ認証を満たす。
func (s *oauthStack) sessionJSON(t *testing.T, subject, method, path string, body any) (int, map[string]any) {
	t.Helper()
	authn, err := s.Sessions.Create(s.RealmContext(t, "default"), subject, []string{"pwd", "otp"}, clock.Now())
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
	request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "session-csrf"})
	request.AddCookie(&http.Cookie{Name: "__Secure-" + authentication.SessionCookie, Value: authn.SessionID})
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	result := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &result)
	return recorder.Code, result
}

// mcpServerTransport は MCP サーバーへの通信を関数で演じる。
type mcpServerTransport func(*http.Request) (*http.Response, error)

func (f mcpServerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
