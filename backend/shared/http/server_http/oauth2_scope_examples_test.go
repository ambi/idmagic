package server_http_test

// docs/modules/oauth2/features/admin-access.md の REQ-OAUTH2-003 が宣言する具体例のうち、
// API アクセストークンのテナントへの束縛を、実際に発行したトークンで観測する。
//
// 束縛は ApiTokens が照合し、OAuth2 の管理 API がその結果で拒否する。両方を結線するのは組み立て
// 地点なので、ここに置く。スコープの粒度の具体例は OAuth2 の HTTP のテストが確かめる。
// EX-SAML-005-03 と同じ置き方である。
import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	oauthScopeClientsPath = "/api/admin/v1/clients"
	oauthScopeMcpPath     = "/api/admin/v1/mcp-resource-servers"

	oauthScopeNewClientName = "scoped-client"
	oauthScopeNewMcpName    = "scoped-mcp"
)

func oauthScopeClientBody() string {
	return `{"client_name":"` + oauthScopeNewClientName + `","client_type":"confidential",` +
		`"redirect_uris":["https://scoped.example.com/callback"],` +
		`"token_endpoint_auth_method":"client_secret_basic"}`
}

func oauthScopeMcpBody() string {
	return `{"resource":"https://scoped-mcp.example.com","name":"` + oauthScopeNewMcpName + `"}`
}

// oauthAdminRequest は 1 本のトークンで OAuth2 の管理 API を 1 回叩く。
func oauthAdminRequest(s *stack.Stack, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method, stack.Issuer+"/realms/"+tenancydomain.DefaultRealm+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder
}

// storedClientNames などは保存先を読み直して名前の一覧を返す。応答だけを見るテストは、
// 拒否を書いてから保存する実装を見分けられない。
func storedClientNames(t *testing.T, s *stack.Stack) []string {
	t.Helper()
	realm := tenancydomain.DefaultRealm
	clients, err := s.Clients.FindAll(s.RealmContext(t, realm), s.TenantID(t, realm))
	if err != nil {
		t.Fatalf("list clients: %v", err)
	}
	names := make([]string, 0, len(clients))
	for _, client := range clients {
		name := client.ClientID
		if client.ClientName != nil {
			name = *client.ClientName
		}
		names = append(names, name)
	}
	return names
}

func storedMcpResourceServers(t *testing.T, s *stack.Stack) []string {
	t.Helper()
	realm := tenancydomain.DefaultRealm
	servers, err := s.McpResourceServers.ListAll(s.RealmContext(t, realm), s.TenantID(t, realm))
	if err != nil {
		t.Fatalf("list mcp resource servers: %v", err)
	}
	names := make([]string, 0, len(servers))
	for _, server := range servers {
		names = append(names, server.Name)
	}
	return names
}

// テナントの一致しない API アクセストークンは、OAuth2 クライアント・MCP リソースサーバー・
// MCP リソースサーバーのどの管理 API でも 401 invalid_token で拒否する。管理発行トークンの
// 照合はリクエスト先テナントで jti を探し (`apitoken/usecases` の `AuthenticateClaims`)、
// 見つからなければ RFC 7662 の非開示に従って active: false を返す。403 AccessDeniedError に
// すると、「このトークン自体は有効だが、このテナントでは使えない」という事実を別テナントの
// 提示者へ伝えてしまう。EX-SAML-005-03 と同じ経路、同じ結論である。
// 両方の API でテナント境界を確かめる。
//
//spec:covers EX-OAUTH2-003-04: トークンのテナントとリクエスト先のテナントが一致しないとき、操作を 401 の InvalidAccessTokenError で拒否する。
func TestForeignTenantApiTokenCannotOperateOAuth2AdminResources(t *testing.T) {
	s := stack.New(t, stack.WithApiTokens(), stack.WithOAuth2Clients())
	foreignClientsRead, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeOAuthClientsRead)
	foreignClientsWrite, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeOAuthClientsWrite)
	foreignMcpRead, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeMcpResourceServersRead)

	// OAuth2 クライアント: 参照は届かず、登録も届かず何も保存されない。
	assertOAuth2InvalidToken(t, oauthAdminRequest(s, http.MethodGet, oauthScopeClientsPath, foreignClientsRead, ""))
	beforeClients := storedClientNames(t, s)
	assertOAuth2InvalidToken(t, oauthAdminRequest(s, http.MethodPost, oauthScopeClientsPath, foreignClientsWrite, oauthScopeClientBody()))
	if after := storedClientNames(t, s); len(after) != len(beforeClients) {
		t.Fatalf("拒否されたのに OAuth2 クライアントが登録されている: before=%v after=%v", beforeClients, after)
	}

	// MCP リソースサーバー: 参照は届かず、登録も届かず何も保存されない。
	assertOAuth2InvalidToken(t, oauthAdminRequest(s, http.MethodGet, oauthScopeMcpPath, foreignMcpRead, ""))
	assertOAuth2InvalidToken(t, oauthAdminRequest(s, http.MethodPost, oauthScopeMcpPath, foreignMcpRead, oauthScopeMcpBody()))
	if stored := storedMcpResourceServers(t, s); len(stored) != 0 {
		t.Fatalf("拒否されたのに MCP リソースサーバーが登録されている: %v", stored)
	}

	// 対照: 同じテナントで発行したトークンなら OAuth2 クライアントの参照が通る。
	// 拒否したのがテナントの食い違いであって、スタックの配線そのものではないと示す。
	sameRealmRead, _ := s.IssueApiToken(t, tenancydomain.DefaultRealm, apitokendomain.ScopeOAuthClientsRead)
	if allowed := oauthAdminRequest(s, http.MethodGet, oauthScopeClientsPath, sameRealmRead, ""); allowed.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 同一テナントの参照が status=%d body=%s", allowed.Code, allowed.Body.String())
	}
}

func assertOAuth2InvalidToken(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s, want 401", recorder.Code, recorder.Body.String())
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body %s: %v", recorder.Body.String(), err)
	}
	if problem.Type != "urn:idmagic:error:invalid_token" {
		t.Fatalf("problem type=%q, want invalid_token", problem.Type)
	}
	if got := recorder.Header().Get("WWW-Authenticate"); !strings.Contains(got, `Bearer error="invalid_token"`) {
		t.Fatalf("WWW-Authenticate=%q, want invalid_token challenge", got)
	}
}
