package handlers_http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	"github.com/labstack/echo/v5"
)

// gatewayIssuer は既定のテナントの issuer で、マネージド型の公開 URL はこれに /mcp/{公開パス} を継ぐ。
const gatewayIssuer = "http://idp.test/realms/default"

type gatewayAdminFixture struct {
	e        *echo.Echo
	csrf     string
	cookie   *http.Cookie
	servers  *oauth2memory.McpResourceServerRepository
	clients  oauthports.OAuth2ClientRepository
	gateways oauthports.McpGatewayRepository
	relays   *conflictingMcpRelays
	// connectors は UpstreamOAuth の代役である。
	connectors *recordedMcpConnectors
	apiTokens  *testing_http.Identities
}

// recordedMcpConnectors は、中継の登録が作ったコネクタを覚える。検証と名前の重複は err で起こす。
type recordedMcpConnectors struct {
	saved map[string]oauthports.McpConnectorDefinition
	// discovered は、検出した認可サーバーへの登録として届いた定義である。
	discovered []oauthports.McpDiscoveredConnectorDefinition
	err        error
	made       int
}

func (r *recordedMcpConnectors) CreateConnector(_ context.Context, definition oauthports.McpConnectorDefinition) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	r.made++
	id := fmt.Sprintf("connector-%d", r.made)
	r.saved[id] = definition
	return id, nil
}

func (r *recordedMcpConnectors) CreateDiscoveredConnector(ctx context.Context, definition oauthports.McpDiscoveredConnectorDefinition) (string, error) {
	id, err := r.CreateConnector(ctx, oauthports.McpConnectorDefinition{TenantID: definition.TenantID, Name: definition.Name})
	if err == nil {
		r.discovered = append(r.discovered, definition)
	}
	return id, err
}

func (r *recordedMcpConnectors) DeleteConnector(_ context.Context, tenantID, id string) error {
	if r.saved[id].TenantID != tenantID {
		return errors.New("connector not found")
	}
	delete(r.saved, id)
	return nil
}

// conflictingMcpRelays は、検証と保存の間に別の要求が Gateway を変えた場合を起こす。
type conflictingMcpRelays struct {
	oauthports.McpRelayRepository
	conflict bool
	err      error
}

func (r *conflictingMcpRelays) Save(ctx context.Context, registration oauthports.McpRelayRegistration) (bool, error) {
	if r.conflict {
		return false, r.err
	}
	return r.McpRelayRepository.Save(ctx, registration)
}

// newGatewayAdminFixture は、Gateway のクライアントの候補と接続先を用意した管理 API である。withKeys が偽なら
// マネージド型の鍵を用意できない。
func newGatewayAdminFixture(t *testing.T, withKeys bool) *gatewayAdminFixture {
	t.Helper()
	ctx := context.Background()
	clients := oauth2.NewMemoryModule().ClientRepo
	for _, client := range []*oauthdomain.OAuth2Client{
		{ClientID: "gateway", ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials}},
		{ClientID: "gateway-2", ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials}},
		{ClientID: "exchanging", ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials, spec.GrantTokenExchange}},
		{ClientID: "spa", ClientType: spec.ClientPublic, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode}},
	} {
		client.TenantID = tenancydomain.DefaultTenantID
		client.TokenEndpointAuthMethod = oauthdomain.AuthMethodClientSecretBasic
		if client.ClientType == spec.ClientPublic {
			client.TokenEndpointAuthMethod = oauthdomain.AuthMethodNone
		}
		if err := clients.Save(ctx, client); err != nil {
			t.Fatal(err)
		}
	}
	servers := oauth2memory.NewMcpResourceServerRepository()
	for id, resource := range map[string]string{
		"rs-docs":   gatewayIssuer + "/mcp/docs",
		"rs-files":  gatewayIssuer + "/mcp/files",
		"rs-all":    gatewayIssuer + "/mcp/all",
		"rs-tools":  "https://tools.example/mcp",
		"rs-backup": "https://backup.example/mcp",
		"rs-target": "https://target.example/mcp",
	} {
		servers.Seed(&oauthdomain.McpResourceServer{
			TenantID: tenancydomain.DefaultTenantID, ID: id, Resource: resource, Name: id,
			Scopes: []string{}, State: oauthdomain.McpResourceServerActive,
		})
	}
	users := idmanagement.NewMemoryModule().UserRepo
	now := time.Now().UTC()
	_ = users.Save(ctx, &userdomain.User{
		ID: "admin", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin",
		PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	_ = users.Save(ctx, &userdomain.User{
		ID: "regular", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "regular",
		PasswordHash: "unused", CreatedAt: now, UpdatedAt: now,
	})
	gateways := oauth2memory.NewMcpGatewayRepository()
	relays := &conflictingMcpRelays{McpRelayRepository: oauth2memory.NewMcpRelayRepository(servers, gateways)}
	connectors := &recordedMcpConnectors{saved: map[string]oauthports.McpConnectorDefinition{}}
	apiTokens := testing_http.NewIdentities()
	apiTokens.AddPrincipal("admin", tenancydomain.DefaultTenantID, "admin")
	apiTokens.AddPrincipal("regular", tenancydomain.DefaultTenantID)
	deps := serverDeps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(), ApiTokens: apiTokens,
		Emit: func(spec.DomainEvent) {}, UserRepo: users,
		OAuth2:        oauth2.Module{McpResourceServerRepo: servers, McpGatewayRepo: gateways, McpRelayRepo: relays, ClientRepo: clients}.WithMemoryClientDeletion(nil, nil).WithMcpToolDiscoveryHTTPClient(unreachableMcpServers()),
		McpConnectors: connectors,
		AuthnResolver: authentication.DemoHeaderResolver{},
	}
	if withKeys {
		keyStore, err := testing_keys.NewDefaultTenantKeyStore()
		if err != nil {
			t.Fatal(err)
		}
		deps.KeyStore = keyStore
	}
	e := echo.New()
	registerOAuth2Server(e, deps)
	csrf, cookie := adminCSRF(t, e)
	return &gatewayAdminFixture{e: e, csrf: csrf, cookie: cookie, servers: servers, clients: clients, gateways: gateways, relays: relays, connectors: connectors, apiTokens: apiTokens}
}

func (f *gatewayAdminFixture) send(t *testing.T, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	recorder := adminJSONRequest(t, f.e, method, path, f.csrf, f.cookie, body)
	decoded := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &decoded)
	return recorder, decoded
}

// sendWithToken は、管理者の API アクセストークンで要求を送る。
func (f *gatewayAdminFixture) sendWithToken(t *testing.T, token, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, "/realms/default"+path, bytes.NewReader(encoded))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	f.e.ServeHTTP(recorder, request)
	return recorder
}

func (f *gatewayAdminFixture) get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/realms/default"+path, http.NoBody)
	request.Header.Set("X-Demo-Sub", "admin")
	recorder := httptest.NewRecorder()
	f.e.ServeHTTP(recorder, request)
	decoded := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &decoded)
	return recorder.Code, decoded
}

func (f *gatewayAdminFixture) saved(t *testing.T) []*oauthdomain.McpGateway {
	t.Helper()
	gateways, err := f.gateways.ListAll(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return gateways
}

func selfHostedGateway(clientID string, upstreams ...map[string]any) map[string]any {
	return map[string]any{"name": "Self-hosted", "hosting": "self_hosted", "client_id": clientID, "upstreams": upstreams}
}

func managedGateway(clientID string, upstreams ...map[string]any) map[string]any {
	return map[string]any{"name": "Managed", "hosting": "managed", "client_id": clientID, "upstreams": upstreams}
}

func vaultUpstream(path, resourceServerID string) map[string]any {
	return map[string]any{
		"path": path, "resource_server_id": resourceServerID, "upstream_url": "https://upstream.example/" + path,
		"authentication": "upstream_oauth", "connector_id": "external",
	}
}

func listMcpResourceServers(t *testing.T, e *echo.Echo) []map[string]any {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/mcp-resource-servers", http.NoBody)
	request.Header.Set("X-Demo-Sub", "admin")
	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, request)
	var list struct {
		ResourceServers []map[string]any `json:"resource_servers"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &list); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("list status=%d err=%v", recorder.Code, err)
	}
	return list.ResourceServers
}

//spec:covers REQ-OAUTH2-127: 作成、一覧、取得、本文にある項目だけの更新、上流の全体の置き換え、削除
//spec:covers REQ-OAUTH2-117: セルフホスト型の上流の宛先の作成と応答、省いた更新での維持、置き換えでの除去
//verify:operation CreateAdminMcpGateway: 本文と 201 の応答
//verify:operation UpdateAdminMcpGateway: 省略した項目の維持と一覧の置き換え
//verify:operation DeleteAdminMcpGateway: 204 と、接続先を残すこと
func TestAdminMcpGatewayLifecycle(t *testing.T) {
	f := newGatewayAdminFixture(t, false)
	downstream := map[string]any{"resource": "https://storage.example/mcp", "scopes": []any{"files.read"}}
	created, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", selfHostedGateway("gateway",
		map[string]any{"path": "tools", "resource_server_id": "rs-tools", "downstream": downstream},
		map[string]any{"path": "backup", "resource_server_id": "rs-backup"},
	))
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	upstreams, _ := body["upstreams"].([]any)
	first, _ := upstreams[0].(map[string]any)
	if len(upstreams) != 2 || first["resource"] != "https://tools.example/mcp" || !jsonEqual(first["downstream"], downstream) || body["gateway_dpop_jwk"] != nil {
		t.Fatalf("created=%s", created.Body.String())
	}
	id, _ := body["id"].(string)
	path := "/api/admin/v1/mcp-gateways/" + id

	if status, listed := f.get(t, "/api/admin/v1/mcp-gateways"); status != http.StatusOK || len(listed["gateways"].([]any)) != 1 {
		t.Fatalf("list: %d %v", status, listed)
	}
	renamed, renamedBody := f.send(t, http.MethodPatch, path, map[string]any{"name": "renamed"})
	if renamed.Code != http.StatusOK || renamedBody["name"] != "renamed" || len(renamedBody["upstreams"].([]any)) != 2 ||
		!strings.Contains(renamed.Body.String(), `"downstream":{"resource":"https://storage.example/mcp","scopes":["files.read"]}`) {
		t.Fatalf("省いた更新: status=%d body=%s", renamed.Code, renamed.Body.String())
	}
	replaced, replacedBody := f.send(t, http.MethodPatch, path, map[string]any{"upstreams": []any{map[string]any{"path": "tools", "resource_server_id": "rs-tools"}}})
	if replaced.Code != http.StatusOK || len(replacedBody["upstreams"].([]any)) != 1 || strings.Contains(replaced.Body.String(), `"downstream"`) {
		t.Fatalf("置き換え: status=%d body=%s", replaced.Code, replaced.Body.String())
	}
	if status, got := f.get(t, path); status != http.StatusOK || got["name"] != "renamed" {
		t.Fatalf("get: %d %v", status, got)
	}
	if deleted, _ := f.send(t, http.MethodDelete, path, nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d", deleted.Code)
	}
	if status, got := f.get(t, path); status != http.StatusNotFound || !strings.Contains(got["type"].(string), "mcp_gateway_not_found") {
		t.Fatalf("after delete: %d %v", status, got)
	}
	if updated, _ := f.send(t, http.MethodPatch, path, map[string]any{"name": "gone"}); updated.Code != http.StatusNotFound {
		t.Fatalf("update after delete: %d", updated.Code)
	}
	if len(listMcpResourceServers(t, f.e)) != 6 {
		t.Fatal("deleting a gateway removed resource servers")
	}
}

func jsonEqual(a, b any) bool {
	left, leftErr := json.Marshal(a)
	right, rightErr := json.Marshal(b)
	return leftErr == nil && rightErr == nil && bytes.Equal(left, right)
}

//spec:covers REQ-OAUTH2-127: 未知の項目、必須の項目、配置方法の変更、Gateway のクライアント、公開パス、接続先の重複を拒否する
//spec:covers REQ-OAUTH2-117: 宛先の検証とマネージド型の宛先の拒否
//spec:covers REQ-OAUTH2-091: マネージド型の接続先の resource と交換の上流の条件
//verify:operation CreateAdminMcpGateway: 拒否の状態コードとエラーの種類
func TestAdminMcpGatewayRejectsInvalidRegistrations(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	if created, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", selfHostedGateway("gateway", map[string]any{"path": "tools", "resource_server_id": "rs-tools"})); created.Code != http.StatusCreated {
		t.Fatalf("existing gateway: %d %v", created.Code, body)
	}
	withDownstream := func(downstream any) map[string]any {
		return selfHostedGateway("gateway-2", map[string]any{"path": "backup", "resource_server_id": "rs-backup", "downstream": downstream})
	}
	withField := func(gateway map[string]any, field string, value any) map[string]any {
		out := maps.Clone(gateway)
		out[field] = value
		return out
	}
	exchange := vaultUpstream("files", "rs-files")
	exchange["authentication"] = "token_exchange"
	exchange["upstream_url"] = "https://target.example/mcp"
	exchange["connector_id"] = ""
	selfHostedWithURL := map[string]any{"path": "backup", "resource_server_id": "rs-backup", "upstream_url": "https://upstream.example/mcp"}
	cases := map[string]struct {
		body any
		kind string
	}{
		"unknown field":            {withField(selfHostedGateway("gateway-2"), "surprise", true), "invalid_request"},
		"not json":                 {"not an object", "invalid_request"},
		"no hosting":               {map[string]any{"name": "x", "client_id": "gateway-2", "upstreams": []any{}}, "invalid_mcp_gateway"},
		"no client":                {map[string]any{"name": "x", "hosting": "self_hosted", "upstreams": []any{}}, "invalid_mcp_gateway"},
		"unknown client":           {selfHostedGateway("missing"), "invalid_mcp_gateway"},
		"public client":            {selfHostedGateway("spa"), "invalid_mcp_gateway"},
		"bound client":             {selfHostedGateway("gateway"), "invalid_mcp_gateway"},
		"bad path":                 {selfHostedGateway("gateway-2", map[string]any{"path": "Bad_Path", "resource_server_id": "rs-backup"}), "invalid_mcp_gateway"},
		"duplicate path":           {selfHostedGateway("gateway-2", map[string]any{"path": "a", "resource_server_id": "rs-backup"}, map[string]any{"path": "a", "resource_server_id": "rs-target"}), "invalid_mcp_gateway"},
		"unknown resource server":  {selfHostedGateway("gateway-2", map[string]any{"path": "x", "resource_server_id": "missing"}), "invalid_mcp_gateway"},
		"resource server in use":   {selfHostedGateway("gateway-2", map[string]any{"path": "x", "resource_server_id": "rs-tools"}), "invalid_mcp_gateway"},
		"self-hosted upstream url": {selfHostedGateway("gateway-2", selfHostedWithURL), "invalid_mcp_gateway"},
		"http downstream":          {withDownstream(map[string]any{"resource": "http://storage.example/mcp", "scopes": []string{"files.read"}}), "invalid_mcp_gateway"},
		"offline_access":           {withDownstream(map[string]any{"resource": "https://storage.example/mcp", "scopes": []string{"offline_access"}}), "invalid_mcp_gateway"},
		"downstream is resource":   {withDownstream(map[string]any{"resource": "https://backup.example/mcp", "scopes": []string{"files.read"}}), "invalid_mcp_gateway"},
		"downstream not object":    {withDownstream("https://storage.example/mcp"), "invalid_request"},
		"managed downstream":       {managedGateway("gateway-2", withField(vaultUpstream("docs", "rs-docs"), "downstream", map[string]any{"resource": "https://storage.example/mcp", "scopes": []string{"files.read"}})), "invalid_mcp_gateway"},
		"managed wrong resource":   {managedGateway("gateway-2", vaultUpstream("docs", "rs-files")), "invalid_mcp_gateway"},
		"self-hosted rules":        {selfHostedGateway("gateway-2", withField(map[string]any{"path": "backup", "resource_server_id": "rs-backup"}, "gateway_rules", map[string]any{"tools": map[string]any{"restore": map[string]any{"impact": "irreversible"}}})), "invalid_mcp_gateway"},
		"exchange without grant":   {managedGateway("gateway-2", exchange), "invalid_mcp_gateway"},
		"exchange to unknown":      {managedGateway("exchanging", withField(exchange, "upstream_url", "https://unknown.example/mcp")), "invalid_mcp_gateway"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rec, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", tc.body)
			if rec.Code != http.StatusBadRequest || !strings.HasSuffix(body["type"].(string), tc.kind) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
	if len(f.saved(t)) != 1 {
		t.Fatalf("a rejected registration was saved: %v", f.saved(t))
	}
	if rec, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", managedGateway("exchanging", exchange)); rec.Code != http.StatusCreated || body["gateway_dpop_jwk"] == nil {
		t.Fatalf("token exchange upstream: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var selfHosted string
	for _, gateway := range f.saved(t) {
		if !gateway.IsManaged() {
			selfHosted = gateway.ID
		}
	}
	if rec, body := f.send(t, http.MethodPatch, "/api/admin/v1/mcp-gateways/"+selfHosted, map[string]any{"hosting": "managed"}); rec.Code != http.StatusBadRequest || !strings.HasSuffix(body["type"].(string), "invalid_mcp_gateway") {
		t.Fatalf("hosting change: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

//spec:covers REQ-OAUTH2-127: マネージド型の公開パスはテナントの中で一意で、Gateway の削除で解放される
func TestManagedMcpGatewayPathsAreUniqueInTheTenant(t *testing.T) {
	f := newGatewayAdminFixture(t, true)
	created, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", managedGateway("gateway", vaultUpstream("docs", "rs-docs")))
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	upstreams, _ := body["upstreams"].([]any)
	if first, _ := upstreams[0].(map[string]any); first["resource"] != gatewayIssuer+"/mcp/docs" {
		t.Fatalf("resource = %v", first["resource"])
	}
	// 別の接続先を同じ公開パスで登録しようとしても、公開パスで拒否する。
	f.servers.Seed(&oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "rs-docs-2", Resource: gatewayIssuer + "/mcp/docs-2", Name: "docs-2",
		Scopes: []string{}, State: oauthdomain.McpResourceServerActive,
	})
	duplicate := vaultUpstream("docs", "rs-docs-2")
	if rec, _ := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", managedGateway("gateway-2", duplicate)); rec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate path: %d %s", rec.Code, rec.Body.String())
	}
	if deleted, _ := f.send(t, http.MethodDelete, "/api/admin/v1/mcp-gateways/"+body["id"].(string), nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", deleted.Code)
	}
	if rec, _ := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", managedGateway("gateway-2", vaultUpstream("docs", "rs-docs"))); rec.Code != http.StatusCreated {
		t.Fatalf("path after delete: %d %s", rec.Code, rec.Body.String())
	}
}

//spec:covers REQ-OAUTH2-091, REQ-SIGNINGKEYS-014: 専用鍵を取得できなければ登録を保存せず、拒否後に成功応答へ進まない。
func TestManagedMcpGatewayStopsAfterKeyFailure(t *testing.T) {
	f := newGatewayAdminFixture(t, false)
	response, _ := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", managedGateway("gateway", vaultUpstream("docs", "rs-docs")))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	decoder := json.NewDecoder(strings.NewReader(response.Body.String()))
	var body map[string]any
	if err := decoder.Decode(&body); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&body); !errors.Is(err, io.EOF) {
		t.Fatalf("more than one response was written: %v", err)
	}
	if saved := f.saved(t); len(saved) != 0 {
		t.Fatalf("key failure persisted a registration: %v", saved)
	}
}

//spec:covers REQ-OAUTH2-128: 上流が参照する接続先の削除を 409 で拒否し、Gateway の削除の後は削除できる
//verify:operation DeleteAdminMcpResourceServer: 参照された接続先の 409
func TestAdminMcpResourceServerDeleteInUse(t *testing.T) {
	f := newGatewayAdminFixture(t, false)
	created, body := f.send(t, http.MethodPost, "/api/admin/v1/mcp-gateways", selfHostedGateway("gateway", map[string]any{"path": "tools", "resource_server_id": "rs-tools"}))
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	rec, problem := f.send(t, http.MethodDelete, "/api/admin/v1/mcp-resource-servers/rs-tools", nil)
	if rec.Code != http.StatusConflict || !strings.HasSuffix(problem["type"].(string), "resource_server_in_use") {
		t.Fatalf("in use: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if status, _ := f.get(t, "/api/admin/v1/mcp-resource-servers/rs-tools"); status != http.StatusOK {
		t.Fatalf("the resource server was removed: %d", status)
	}
	if deleted, _ := f.send(t, http.MethodDelete, "/api/admin/v1/mcp-gateways/"+body["id"].(string), nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete gateway: %d", deleted.Code)
	}
	if deleted, _ := f.send(t, http.MethodDelete, "/api/admin/v1/mcp-resource-servers/rs-tools", nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete after release: %d %s", deleted.Code, deleted.Body.String())
	}
}

//spec:covers REQ-FRONTEND-011: ゲートウェイ コンソールが使う API は、admin のロールを持たない利用者を拒否する。
func TestAdminMcpGatewayRequiresAdmin(t *testing.T) {
	f := newGatewayAdminFixture(t, false)
	for _, path := range []string{"/api/admin/v1/mcp-gateways", "/api/admin/v1/mcp-resource-servers"} {
		request := httptest.NewRequest(http.MethodGet, "/realms/default"+path, http.NoBody)
		request.Header.Set("X-Demo-Sub", "regular")
		recorder := httptest.NewRecorder()
		f.e.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("GET %s by a non-admin = %d", path, recorder.Code)
		}
	}
}
