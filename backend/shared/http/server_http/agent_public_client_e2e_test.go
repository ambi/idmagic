package server_http_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

const publicAgentRedirect = "http://localhost/callback"

// publicAgentPath は、Claude Code と同じく Client ID Metadata Document の公開クライアントで動く Agent と、
// IdMagic が中継する MCP サーバーを、管理 API だけで組み立てる。
type publicAgentPath struct {
	*publicSetupPath
	agentID, clientID, resource string
	forwarded                   *int
}

func newPublicAgentPath(t *testing.T) *publicAgentPath {
	t.Helper()
	f := &publicAgentPath{forwarded: new(int)}
	host := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"client_id": f.clientID, "client_name": "Claude Code", "redirect_uris": []string{publicAgentRedirect},
			"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
			"token_endpoint_auth_method": "none",
		}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(host.Close)
	f.clientID = host.URL + "/oauth/claude-code-client-metadata"
	upstream := &http.Client{Transport: managedMcpTransport(func(*http.Request) (*http.Response, error) {
		*f.forwarded++
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}`)),
		}, nil
	})}
	f.publicSetupPath = newPublicSetupPath(t, stack.WithApplicationApi(), stack.WithAccessControl(),
		stack.WithClientMetadataDocuments(host.Client()), stack.WithManagedMcpHTTPClient(upstream))
	f.request(t, http.MethodPost, "/api/admin/v1/clients", map[string]any{
		"client_id_metadata_document": f.clientID, "scope": "read offline_access",
	}, f.admin, http.StatusCreated)
	server := f.request(t, http.MethodPost, "/api/admin/v1/mcp-resource-servers", map[string]any{
		"name": "Wiki", "scopes": []string{"read"}, "dpop_bound_access_tokens_required": false,
		"relay": map[string]any{"path": "wiki", "upstream_url": "https://wiki.example/mcp", "authentication": "token_exchange", "gateway_rules": readOnlyGatewayRules},
	}, f.admin, http.StatusCreated)
	f.mcpServerID, f.resource = setupString(t, server, "id"), setupString(t, server, "resource")
	return f
}

func (f *publicAgentPath) token(t *testing.T, form url.Values, want int) map[string]any {
	t.Helper()
	form.Set("client_id", f.clientID)
	request := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default/token", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	result := map[string]any{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != want {
		t.Fatalf("token status=%d body=%v, want %d", recorder.Code, result, want)
	}
	return result
}

func (f *publicAgentPath) authorization() map[string]string {
	return map[string]string{
		"client_id": f.clientID, "redirect_uri": publicAgentRedirect, "scope": "read offline_access", "resource": f.resource,
	}
}

// requireUnknownClient は、許可した URL を未知のクライアントとして扱うことを確かめる。
func (f *publicAgentPath) requireUnknownClient(t *testing.T) {
	t.Helper()
	response := f.s.Browser(t, "default").Authorize(t, stack.AuthorizationQuery(setupVerifier, f.authorization()))
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("authorization by an unbound client=%d", response.StatusCode)
	}
}

// Claude Code を Agent として登録し、ユーザーの Group とともに MCP サーバーへ割り当てると、Group のユーザーは
// 代理のトークンを得て tools/call を実行できる。公開クライアントなので、Agent 自身の ID ではトークンを得られない。
//
//spec:covers REQ-OAUTH2-118, REQ-OAUTH2-122, REQ-OAUTH2-055, EX-OAUTH2-055-04: Agent に束縛した公開クライアントは、割当のあるユーザーの代理のトークンだけを得て、発行の監査に両者を残す
//verify:operation CreateAdminOAuth2Client: 許可する Client ID Metadata Document の URL でクライアントを作る。
func TestPublicClientAgentActsOnlyForAssignedUsers(t *testing.T) {
	t.Parallel()
	f := newPublicAgentPath(t)
	f.requireUnknownClient(t)
	f.agentID = f.agent(t, f.user(t, "agent-owner"), f.clientID, "autonomous")
	member := f.user(t, "group-member")
	group := setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Developers"}, f.admin, http.StatusCreated), "id")
	f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/members/"+member, nil, f.admin, http.StatusNoContent)
	f.request(t, http.MethodPost, "/api/admin/v1/mcp-assignments", map[string]any{"writes": []any{
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": f.mcpServerID, "relation": "use", "scopes": []string{"read"}, "subject_type": "group", "subject_id": group, "subject_relation": "member"},
		map[string]any{"resource_type": "idmagic_mcp_operation", "resource_id": f.mcpServerID, "relation": "use", "scopes": []string{"read"}, "subject_type": "agent", "subject_id": f.agentID},
	}}, f.admin, http.StatusOK)

	got := authorizeWithConsent(t, f.publicSetupPath, "group-member", f.authorization())
	if got.Get("code") == "" {
		t.Fatalf("authorization=%v", got)
	}
	issued := f.token(t, url.Values{
		"grant_type": {"authorization_code"}, "code": {got.Get("code")}, "redirect_uri": {publicAgentRedirect},
		"code_verifier": {setupVerifier}, "resource": {f.resource},
	}, http.StatusOK)
	access := setupString(t, issued, "access_token")
	managedMcpCall(t, f.publicSetupPath, f.resource, access, "read_document", http.StatusOK)
	if *f.forwarded != 1 {
		t.Fatalf("forwarded %d calls, want one", *f.forwarded)
	}
	f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {setupString(t, issued, "refresh_token")}}, http.StatusOK)
	recorded := 0
	for _, event := range f.s.Events.All() {
		if issuance, ok := event.(*oauthdomain.AccessTokenIssued); ok && issuance.ClientID == f.clientID {
			recorded++
			if issuance.UserID != member || issuance.AgentID != f.agentID {
				t.Fatalf("issuance=%+v, want user %s and agent %s", issuance, member, f.agentID)
			}
		}
	}
	if recorded != 2 {
		t.Fatalf("recorded %d issuances, want the code exchange and the refresh", recorded)
	}

	for _, form := range []url.Values{
		{"grant_type": {"client_credentials"}, "resource": {f.resource}},
		{
			"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token": {access},
			"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "resource": {f.resource},
		},
	} {
		if refused := f.token(t, form, http.StatusUnauthorized); refused["error"] != "invalid_client" || refused["access_token"] != nil {
			t.Fatalf("%s=%v", form.Get("grant_type"), refused)
		}
	}

	// 本人が Claude Code への同意を取り消すと、残ったトークンでの中継も止まる。
	f.request(t, http.MethodDelete, "/api/admin/v1/consents/"+member+"/"+url.PathEscape(f.clientID), nil, f.admin, http.StatusNoContent)
	managedMcpCall(t, f.publicSetupPath, f.resource, access, "read_document", http.StatusUnauthorized)
	f.request(t, http.MethodDelete, "/api/admin/v1/agents/"+f.agentID+"/credentials/"+url.PathEscape(f.clientID), nil, f.admin, http.StatusNoContent)
	f.requireUnknownClient(t)
}

//spec:covers REQ-OAUTH2-118: 文書から得る項目との併用と、登録済みの URL を拒否する
//verify:operation CreateAdminOAuth2Client: 併用は 400 invalid_client_metadata、登録済みの URL は 409 protocol_already_registered
func TestAllowedClientMetadataDocumentIsUniqueAndSelfDescribing(t *testing.T) {
	t.Parallel()
	f := newPublicAgentPath(t)
	for name, tc := range map[string]struct {
		body map[string]any
		want int
		code string
	}{
		"combined":  {map[string]any{"client_id_metadata_document": "https://client.example/other", "redirect_uris": []string{setupRedirect}}, http.StatusBadRequest, "invalid_client_metadata"},
		"malformed": {map[string]any{"client_id_metadata_document": "http://client.example/other"}, http.StatusBadRequest, "invalid_client_metadata"},
		"duplicate": {map[string]any{"client_id_metadata_document": f.clientID}, http.StatusConflict, "protocol_already_registered"},
	} {
		if problem := f.request(t, http.MethodPost, "/api/admin/v1/clients", tc.body, f.admin, tc.want); problem["type"] != "urn:idmagic:error:"+tc.code {
			t.Errorf("%s=%v", name, problem)
		}
	}
}
