package handlers_http_test

// docs/modules/oauth2/features/admin-access.md の REQ-OAUTH2-003 が宣言する具体例を、
// 実際に発行した API アクセストークンで OAuth2 の管理 API を叩いて観測する。
//
// 判定関数 `requireAdminApiTokenScope` だけを呼ぶテストは、判定が正しくても配線されて
// いない実装を素通しさせる。ここでは OAuth2 の経路を組み立ててそのまま通し、拒否の
// たびに保存先を読み直して、拒否が防いだ効果まで確かめる。
//
// API アクセストークンの発行と検証は ApiTokens が持つので、提示したトークンの記録は testing_http の
// ダブルが返す。トークンのテナントへの束縛（EX-OAUTH2-003-04）は ApiTokens の照合なので、組み立て
// 地点のテストが確かめる。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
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
func oauthAdminRequest(s *oauthStack, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method, stackIssuer+"/realms/"+tenancydomain.DefaultRealm+path, strings.NewReader(body))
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
func storedClientNames(t *testing.T, s *oauthStack) []string {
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

func storedMcpResourceServers(t *testing.T, s *oauthStack) []string {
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

// `mcp-resource-servers:read` は MCP リソースサーバーの参照だけを許す。
//
// 具体例は `Then` を 3 つ並べていて、resource ごとに別のスコープを名指ししている。
// 「だけ」の観測には resource あたり 2 方向が要る。許す側だけを読むとどのスコープでも
// 全部通す実装と、拒む側だけを読むと何も通さない実装と区別できない。
//
//spec:covers EX-OAUTH2-003-01: `oauth-clients:read` は OAuth2 クライアントの参照だけを、
func TestOAuth2AdminOperationsFollowTheGranularScopes(t *testing.T) {
	s := newOAuthStack(t, withApiTokens(), withOAuth2Clients())
	clientsRead := s.IssueApiToken(t, apitokendomain.ScopeOAuthClientsRead)

	mcpRead := s.IssueApiToken(t, apitokendomain.ScopeMcpResourceServersRead)

	// oauth-clients:read は参照へ届く。
	if recorder := oauthAdminRequest(s,
		http.MethodGet, oauthScopeClientsPath, clientsRead, "",
	); recorder.Code != http.StatusOK {
		t.Fatalf("oauth-clients:read の参照 status=%d body=%s, want 200", recorder.Code, recorder.Body.String())
	}
	// oauth-clients:read は登録へ届かず、保存先も変わらない。
	before := storedClientNames(t, s)
	if recorder := oauthAdminRequest(s,
		http.MethodPost, oauthScopeClientsPath, clientsRead, oauthScopeClientBody(),
	); recorder.Code != http.StatusForbidden {
		t.Fatalf("oauth-clients:read の登録 status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}
	if after := storedClientNames(t, s); len(after) != len(before) {
		t.Fatalf("参照スコープの登録が保存された: before=%v after=%v", before, after)
	}

	// mcp-resource-servers:read は参照へ届く。
	if recorder := oauthAdminRequest(s,
		http.MethodGet, oauthScopeMcpPath, mcpRead, "",
	); recorder.Code != http.StatusOK {
		t.Fatalf("mcp-resource-servers:read の参照 status=%d body=%s, want 200",
			recorder.Code, recorder.Body.String())
	}
	// mcp-resource-servers:read は登録へ届かず、保存先も変わらない。
	if recorder := oauthAdminRequest(s,
		http.MethodPost, oauthScopeMcpPath, mcpRead, oauthScopeMcpBody(),
	); recorder.Code != http.StatusForbidden {
		t.Fatalf("mcp-resource-servers:read の登録 status=%d body=%s, want 403",
			recorder.Code, recorder.Body.String())
	}
	if stored := storedMcpResourceServers(t, s); len(stored) != 0 {
		t.Fatalf("参照スコープの登録が保存された: %v", stored)
	}
}

// 契約 `CreateAdminOAuth2Client` などは 403 の本文として `InsufficientScopeError` を宣言して
// いる。状態コードに加えて `WWW-Authenticate` が要求スコープ名を名指ししていることまで読み、
// 変更 3 種 (登録、更新、削除) のどれについても保存先が変わっていないことを読み直す。
//
//spec:covers EX-OAUTH2-003-02: `oauth-clients:read` だけで OAuth2 クライアントの変更を要求すると拒否される。
func TestOAuth2ReadScopeCannotChangeOAuth2Clients(t *testing.T) {
	s := newOAuthStack(t, withApiTokens(), withOAuth2Clients())
	clientsRead := s.IssueApiToken(t, apitokendomain.ScopeOAuthClientsRead)
	before := storedClientNames(t, s)

	for _, attempt := range []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "登録", method: http.MethodPost, path: oauthScopeClientsPath, body: oauthScopeClientBody()},
		{name: "更新", method: http.MethodPatch, path: oauthScopeClientsPath + "/" + resourceServerClientID, body: `{"client_name":"renamed"}`},
		{name: "削除", method: http.MethodDelete, path: oauthScopeClientsPath + "/" + resourceServerClientID},
	} {
		recorder := oauthAdminRequest(s, attempt.method, attempt.path, clientsRead, attempt.body)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("%s status=%d body=%s, want 403", attempt.name, recorder.Code, recorder.Body.String())
		}
		if challenge := recorder.Header().Get("WWW-Authenticate"); !strings.Contains(challenge, "oauth-clients:write") {
			t.Fatalf("%s の WWW-Authenticate が要求スコープを名指ししない: %q", attempt.name, challenge)
		}
	}

	// 3 回の拒否のあとも、クライアントの一覧は 1 件も増減していない。
	if after := storedClientNames(t, s); len(after) != len(before) {
		t.Fatalf("拒否された変更が保存先を動かした: before=%v after=%v", before, after)
	}
}

// スコープの粒度は resource で切ってあるので、`mcp-resource-servers:write` を持って
// いても OAuth2 クライアントには届かず、`oauth-clients:write` を持っていてもMCP リソースサーバー
// には届かない。両方向を読むのは、片方向だけでは「この resource は誰にも書けない」実装と
// 区別できないためである。対照として、正しいスコープなら同じ要求が通ることも読む。
//
//spec:covers EX-OAUTH2-003-03: 別 resource のスコープで操作を要求すると拒否される。
func TestOAuth2ScopeOfAnotherResourceCannotReachTheOperation(t *testing.T) {
	s := newOAuthStack(t, withApiTokens(), withOAuth2Clients())
	clientsWrite := s.IssueApiToken(t, apitokendomain.ScopeOAuthClientsWrite)
	mcpWrite := s.IssueApiToken(t, apitokendomain.ScopeMcpResourceServersWrite)

	// MCP リソースサーバーのスコープは OAuth2 クライアントの登録へ届かない。
	before := storedClientNames(t, s)
	refused := oauthAdminRequest(s,
		http.MethodPost, oauthScopeClientsPath, mcpWrite, oauthScopeClientBody())
	if refused.Code != http.StatusForbidden {
		t.Fatalf("別 resource のスコープでのクライアント登録 status=%d body=%s, want 403",
			refused.Code, refused.Body.String())
	}
	if after := storedClientNames(t, s); len(after) != len(before) {
		t.Fatalf("別 resource のスコープでの登録が保存された: before=%v after=%v", before, after)
	}

	// OAuth2 クライアントのスコープはMCP リソースサーバーの登録へ届かない。
	refused = oauthAdminRequest(s,
		http.MethodPost, oauthScopeMcpPath, clientsWrite, oauthScopeMcpBody())
	if refused.Code != http.StatusForbidden {
		t.Fatalf("別 resource のスコープでのMCP リソースサーバー登録 status=%d body=%s, want 403",
			refused.Code, refused.Body.String())
	}
	if stored := storedMcpResourceServers(t, s); len(stored) != 0 {
		t.Fatalf("別 resource のスコープでの登録が保存された: %v", stored)
	}

	// 対照: それぞれ正しいスコープなら同じ要求が通る。拒否したのが resource の食い違いで
	// あって、要求そのものではないと示す。
	if allowed := oauthAdminRequest(s,
		http.MethodPost, oauthScopeClientsPath, clientsWrite, oauthScopeClientBody(),
	); allowed.Code != http.StatusCreated {
		t.Fatalf("前提が壊れている: oauth-clients:write の登録が status=%d body=%s",
			allowed.Code, allowed.Body.String())
	}
	if allowed := oauthAdminRequest(s,
		http.MethodPost, oauthScopeMcpPath, mcpWrite, oauthScopeMcpBody(),
	); allowed.Code != http.StatusCreated {
		t.Fatalf("前提が壊れている: mcp-resource-servers:write の登録が status=%d body=%s",
			allowed.Code, allowed.Body.String())
	}
}
