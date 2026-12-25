package managed_test

// 中継先からの検出と登録を、公開の操作と登録の口で確かめる。中継先と認可サーバーは通信の層で演じる。

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/upstreamoauth/managed"
)

const (
	discoveryPath   = "/api/admin/v1/upstream-oauth/discoveries"
	notesTarget     = "https://notes.example/mcp"
	notesIssuer     = "https://login.example"
	notesPRM        = "https://notes.example/.well-known/oauth-protected-resource/mcp"
	notesOriginPRM  = "https://notes.example/.well-known/oauth-protected-resource"
	notesMetadata   = notesIssuer + "/.well-known/oauth-authorization-server"
	notesOIDC       = notesIssuer + "/.well-known/openid-configuration"
	notesRegister   = notesIssuer + "/register"
	notesToken      = notesIssuer + "/token"
	notesSecret     = "registered-secret"
	unusedConnector = "00000000-0000-4000-8000-000000000000"
)

type cannedResponse struct {
	status int
	header http.Header
	body   any
}

// notesWorld は URL ごとの応答を返し、届いた要求を覚える。応答のない URL は 404 を返す。
type notesWorld struct {
	responses map[string]cannedResponse
	requested []string
	bodies    map[string]string
}

func (w *notesWorld) RoundTrip(request *http.Request) (*http.Response, error) {
	target := request.URL.String()
	w.requested = append(w.requested, target)
	if request.Body != nil {
		body, _ := io.ReadAll(request.Body)
		w.bodies[target] = string(body)
	}
	canned, ok := w.responses[target]
	if !ok {
		canned.status = http.StatusNotFound
	}
	if canned.status == 0 {
		return nil, errors.New("connection refused")
	}
	recorder := httptest.NewRecorder()
	maps.Copy(recorder.Header(), canned.header)
	recorder.Header().Set("Content-Type", "application/json")
	recorder.WriteHeader(canned.status)
	if text, ok := canned.body.(string); ok {
		_, _ = recorder.WriteString(text)
	} else if err := json.NewEncoder(recorder).Encode(canned.body); err != nil {
		return nil, err
	}
	return recorder.Result(), nil
}

func ok(body any) cannedResponse { return cannedResponse{status: http.StatusOK, body: body} }

func resourceDocument(resource string, servers ...string) map[string]any {
	return map[string]any{"resource": resource, "authorization_servers": servers, "scopes_supported": []string{"notes.read"}}
}

// serverDocument は、動的な登録に対応する認可サーバーのメタデータに changes を重ねる。nil の値は項目を消す。
func serverDocument(changes map[string]any) map[string]any {
	document := map[string]any{
		"issuer": notesIssuer, "authorization_endpoint": notesIssuer + "/authorize", "token_endpoint": notesToken,
		"registration_endpoint": notesRegister, "code_challenge_methods_supported": []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic"}, "authorization_response_iss_parameter_supported": true,
	}
	for name, value := range changes {
		if value == nil {
			delete(document, name)
		} else {
			document[name] = value
		}
	}
	return document
}

func newNotesWorld() *notesWorld {
	return &notesWorld{bodies: map[string]string{}, responses: map[string]cannedResponse{
		notesTarget:   {status: http.StatusUnauthorized},
		notesPRM:      ok(resourceDocument(notesTarget, notesIssuer)),
		notesMetadata: ok(serverDocument(nil)),
		notesRegister: {status: http.StatusCreated, body: map[string]any{"client_id": "registered", "client_secret": notesSecret, "client_secret_expires_at": 0}},
		notesToken:    ok(map[string]any{"access_token": "notes-access", "refresh_token": "notes-refresh", "token_type": "Bearer", "expires_in": 3600}),
	}}
}

func challenge(value string) cannedResponse {
	return cannedResponse{status: http.StatusUnauthorized, header: http.Header{"Www-Authenticate": {value}}}
}

func (f *vaultFixture) discover(t *testing.T, target string) map[string]any {
	t.Helper()
	return vaultObject(t, f.session(t, vaultOwner, http.MethodPost, discoveryPath, map[string]any{"url": target}), http.StatusOK)
}

//spec:covers REQ-UPSTREAMOAUTH-020: 検出できない理由を分け、発行者か保護リソースの一致しない応答と、HTTPS でないか内部を指す宛先を使わない。
func TestDiscoveryReportsWhyItCannotConnect(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(*notesWorld)
		want   string
		// last は最後に送ってよい要求である。空なら確かめない。
		last string
	}{
		"no authentication":  {func(w *notesWorld) { w.responses[notesTarget] = ok("{}"); delete(w.responses, notesPRM) }, "authentication_not_required", notesOriginPRM},
		"no metadata":        {func(w *notesWorld) { delete(w.responses, notesPRM) }, "metadata_not_found", notesOriginPRM},
		"broken metadata":    {func(w *notesWorld) { w.responses[notesPRM] = ok("<html>") }, "metadata_invalid", notesPRM},
		"oversized metadata": {func(w *notesWorld) { w.responses[notesPRM] = ok(strings.Repeat(" ", 64<<10) + "{}") }, "metadata_invalid", notesPRM},
		"failing metadata":   {func(w *notesWorld) { w.responses[notesPRM] = cannedResponse{status: 500} }, "metadata_invalid", notesPRM},
		"no server":          {func(w *notesWorld) { w.responses[notesPRM] = ok(resourceDocument(notesTarget)) }, "metadata_invalid", notesPRM},
		"other resource": {func(w *notesWorld) {
			w.responses[notesPRM] = ok(resourceDocument("https://notes.example/other", notesIssuer))
		}, "resource_mismatch", notesPRM},
		"origin at the path URL": {func(w *notesWorld) {
			w.responses[notesPRM] = ok(resourceDocument("https://notes.example", notesIssuer))
		}, "resource_mismatch", notesPRM},
		"other origin": {func(w *notesWorld) {
			delete(w.responses, notesPRM)
			w.responses[notesOriginPRM] = ok(resourceDocument("https://bank.example", notesIssuer))
		}, "resource_mismatch", notesOriginPRM},
		"plain http metadata URL": {func(w *notesWorld) {
			w.responses[notesTarget] = challenge(`Bearer resource_metadata="http://notes.example/prm"`)
		}, "metadata_invalid", notesTarget},
		"internal metadata URL": {func(w *notesWorld) {
			w.responses[notesTarget] = challenge(`Bearer resource_metadata="https://169.254.169.254/prm"`)
		}, "metadata_invalid", notesTarget},
		"plain http server":  {func(w *notesWorld) { w.responses[notesPRM] = ok(resourceDocument(notesTarget, "http://login.example")) }, "authorization_server_metadata_invalid", notesPRM},
		"internal server":    {func(w *notesWorld) { w.responses[notesPRM] = ok(resourceDocument(notesTarget, "https://10.0.0.1")) }, "authorization_server_metadata_invalid", notesPRM},
		"no server metadata": {func(w *notesWorld) { delete(w.responses, notesMetadata) }, "authorization_server_metadata_not_found", notesOIDC},
		"other issuer": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"issuer": "https://honest.example"}))
		}, "issuer_mismatch", ""},
		"no PKCE": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"code_challenge_methods_supported": nil}))
		}, "pkce_not_supported", ""},
		"internal token endpoint": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"token_endpoint": "https://127.0.0.1/token"}))
		}, "authorization_server_metadata_invalid", ""},
		"internal registration": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"registration_endpoint": "http://login.example/register"}))
		}, "authorization_server_metadata_invalid", ""},
		"unreachable":        {func(w *notesWorld) { w.responses[notesTarget] = cannedResponse{} }, "unreachable", notesTarget},
		"unreachable server": {func(w *notesWorld) { w.responses[notesMetadata] = cannedResponse{} }, "unreachable", notesMetadata},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newNotesWorld()
			tc.change(world)
			result := newVaultServer(t, world).discover(t, notesTarget)
			if result["authentication"] != "unknown" || result["failure"] != tc.want || result["authorization_server"] != nil {
				t.Fatalf("result = %v, want %s", result, tc.want)
			}
			if tc.last != "" && world.requested[len(world.requested)-1] != tc.last {
				t.Fatalf("requested %v, want to stop at %s", world.requested, tc.last)
			}
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-020: 認可サーバー、スコープの候補、選ぶ登録方法を示し、IdMagic を信頼する中継先を見分ける。
//verify:operation DiscoverUpstreamOAuth: 200 JSON は認証の種類と認可サーバーを返し、何も保存しない。
func TestDiscoveryFindsTheAuthorizationServer(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change       func(*notesWorld)
		method       string
		scopes       []any
		resource     string
		authenticate string
	}{
		"dynamic registration": {func(*notesWorld) {}, "dynamic", []any{"notes.read"}, notesTarget, ""},
		"client metadata document first": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true, "token_endpoint_auth_methods_supported": nil}))
		}, "client_id_metadata_document", []any{"notes.read"}, notesTarget, ""},
		"metadata document without public clients": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true}))
		}, "dynamic", []any{"notes.read"}, notesTarget, ""},
		"manual": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"registration_endpoint": nil}))
		}, "manual", []any{"notes.read"}, notesTarget, ""},
		"unsupported authentication": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"token_endpoint_auth_methods_supported": []string{"private_key_jwt"}}))
		}, "manual", []any{"notes.read"}, notesTarget, ""},
		"OpenID Connect discovery": {func(w *notesWorld) {
			w.responses[notesOIDC] = w.responses[notesMetadata]
			delete(w.responses, notesMetadata)
		}, "dynamic", []any{"notes.read"}, notesTarget, ""},
		"challenge scope and refresh": {func(w *notesWorld) {
			w.responses[notesTarget] = challenge(`Basic realm="a, b", Bearer error="invalid_token", scope="notes.write  notes.admin"`)
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"scopes_supported": []string{"openid", "offline_access"}}))
		}, "dynamic", []any{"notes.write", "notes.admin", "offline_access"}, notesTarget, ""},
		"origin resource": {func(w *notesWorld) {
			delete(w.responses, notesPRM)
			w.responses[notesOriginPRM] = ok(resourceDocument("https://notes.example/", notesIssuer))
		}, "dynamic", []any{"notes.read"}, "https://notes.example/", ""},
		"IdMagic issuer": {func(w *notesWorld) {
			w.responses[notesPRM] = ok(resourceDocument(notesTarget, notesIssuer, vaultRealm))
		}, "", nil, "", "idmagic_token"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newNotesWorld()
			tc.change(world)
			f := newVaultServer(t, world)
			result := f.discover(t, notesTarget)
			if slices.Contains(world.requested, notesRegister) || strings.Contains(fmt.Sprint(f.connectors(t)), "id") {
				t.Fatalf("discovery registered a client or a connector: %v", world.requested)
			}
			if tc.authenticate != "" {
				if result["authentication"] != tc.authenticate || result["authorization_server"] != nil {
					t.Fatalf("result = %v", result)
				}
				return
			}
			server, _ := result["authorization_server"].(map[string]any)
			scopes, _ := server["scopes"].([]any)
			if result["authentication"] != "upstream_oauth" || result["failure"] != nil || server["issuer"] != notesIssuer || server["registration_method"] != tc.method ||
				server["resource"] != tc.resource || server["token_endpoint"] != notesToken || !slices.Equal(scopes, tc.scopes) {
				t.Fatalf("result = %v", result)
			}
		})
	}
}

func (f *vaultFixture) connectors(t *testing.T) []any {
	t.Helper()
	items, _ := vaultObject(t, f.session(t, vaultOwner, http.MethodGet, "/api/admin/v1/upstream-oauth/connectors", nil), http.StatusOK)["items"].([]any)
	return items
}

//spec:covers REQ-UPSTREAMOAUTH-020: 使えない URL、権限のない要求、多すぎる要求では外へ接続しない。
//verify:operation DiscoverUpstreamOAuth: 不正な URL は 400 invalid_request、管理者でなければ 403、上限を超えると Retry-After を持つ 429 となる。
func TestDiscoveryRefusesBeforeConnecting(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newVaultServer(t, world)
	for _, target := range []string{"", "http://notes.example/mcp", "https://127.0.0.1/mcp", "https://localhost/mcp", "https://user@notes.example/mcp"} {
		vaultProblem(t, f.session(t, vaultOwner, http.MethodPost, discoveryPath, map[string]any{"url": target}), http.StatusBadRequest, "invalid_request")
	}
	if forbidden := f.session(t, vaultOtherUser, http.MethodPost, discoveryPath, map[string]any{"url": notesTarget}); forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-admin: %d", forbidden.Code)
	}
	if len(world.requested) != 0 {
		t.Fatalf("a refused discovery connected to %v", world.requested)
	}
	for range 15 {
		f.discover(t, notesTarget)
	}
	sent := len(world.requested)
	limited := f.session(t, vaultOwner, http.MethodPost, discoveryPath, map[string]any{"url": notesTarget})
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") == "" || len(world.requested) != sent {
		t.Fatalf("limited: %d %v, sent %d more", limited.Code, limited.Header(), len(world.requested)-sent)
	}
}

func (f *vaultFixture) register(t *testing.T, change func(*oauthports.McpDiscoveredConnectorDefinition)) (string, error) {
	t.Helper()
	definition := oauthports.McpDiscoveredConnectorDefinition{
		TenantID: tenancydomain.DefaultTenantID, TenantIssuer: vaultRealm, Name: "Notes", UpstreamURL: notesTarget,
		ConfirmedIssuer: notesIssuer, AllowedScopes: []string{"notes.read"},
	}
	if change != nil {
		change(&definition)
	}
	return managed.McpConnectorRegistrar(f.module, f.events.Record).CreateDiscoveredConnector(t.Context(), definition)
}

//spec:covers REQ-UPSTREAMOAUTH-021: 確かめた発行者が変わったとき、登録を拒まれたとき、使えない資格情報を受けたときに、コネクタを作らない。
func TestDiscoveredRegistrationRefusals(t *testing.T) {
	t.Parallel()
	registered := func(body map[string]any) func(*notesWorld) {
		return func(w *notesWorld) {
			w.responses[notesRegister] = cannedResponse{status: http.StatusCreated, body: body}
		}
	}
	for name, tc := range map[string]struct {
		world      func(*notesWorld)
		definition func(*oauthports.McpDiscoveredConnectorDefinition)
		want       error
		registers  bool
	}{
		"other issuer":     {nil, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.ConfirmedIssuer = "https://other.example" }, oauthports.ErrMcpAuthorizationServerChanged, false},
		"no issuer":        {nil, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.ConfirmedIssuer = "" }, oauthports.ErrMcpAuthorizationServerChanged, false},
		"undiscoverable":   {func(w *notesWorld) { delete(w.responses, notesPRM) }, nil, oauthports.ErrMcpAuthorizationServerChanged, false},
		"internal target":  {nil, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.UpstreamURL = "https://127.0.0.1/mcp" }, oauthports.ErrMcpConnectorInvalid, false},
		"half credentials": {nil, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.ClientID = "manual" }, oauthports.ErrMcpConnectorInvalid, false},
		"no method": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"registration_endpoint": nil}))
		}, nil, oauthports.ErrMcpClientRegistrationFailed, false},
		"refused": {func(w *notesWorld) {
			w.responses[notesRegister] = cannedResponse{status: 400, body: map[string]any{"error": "invalid_redirect_uri"}}
		}, nil, oauthports.ErrMcpClientRegistrationFailed, true},
		"no client ID":    {registered(map[string]any{"client_secret": notesSecret}), nil, oauthports.ErrMcpClientRegistrationFailed, true},
		"no secret":       {registered(map[string]any{"client_id": "registered"}), nil, oauthports.ErrMcpClientRegistrationFailed, true},
		"expiring secret": {registered(map[string]any{"client_id": "registered", "client_secret": notesSecret, "client_secret_expires_at": 1900000000}), nil, oauthports.ErrMcpClientRegistrationFailed, true},
		"other method":    {registered(map[string]any{"client_id": "registered", "client_secret": notesSecret, "token_endpoint_auth_method": "private_key_jwt"}), nil, oauthports.ErrMcpClientRegistrationFailed, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newNotesWorld()
			if tc.world != nil {
				tc.world(world)
			}
			f := newVaultServer(t, world)
			if _, err := f.register(t, tc.definition); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(f.connectors(t)) != 0 || slices.Contains(world.requested, notesRegister) != tc.registers {
				t.Fatalf("connectors = %v, requested = %v", f.connectors(t), world.requested)
			}
			f.events.AssertNotEmitted(t, "UpstreamOAuthConnectorCreated")
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021: 名前が重なる登録は、認可サーバーへ要求する前に拒む。
func TestDiscoveredRegistrationChecksTheNameFirst(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newVaultServer(t, world)
	if _, err := f.register(t, nil); err != nil {
		t.Fatal(err)
	}
	sent := len(world.requested)
	if _, err := f.register(t, nil); !errors.Is(err, oauthports.ErrMcpConnectorConflict) || len(world.requested) != sent {
		t.Fatalf("err = %v, requested = %v", err, world.requested[sent:])
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021, REQ-UPSTREAMOAUTH-022: 文書を外へ公開できない issuer では、文書に対応する認可サーバーにも動的に登録する。
func TestDiscoveredRegistrationWithoutAPublicIssuer(t *testing.T) {
	t.Parallel()
	for _, issuer := range []string{"http://idp.example/realms/default", "https://localhost/realms/default", "https://192.168.0.10/realms/default"} {
		world := newNotesWorld()
		world.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true, "token_endpoint_auth_methods_supported": []string{"client_secret_post", "none"}}))
		f := newVaultServer(t, world)
		id, err := f.register(t, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.TenantIssuer = issuer })
		if err != nil {
			t.Fatal(err)
		}
		connector, _ := f.connectors(t)[0].(map[string]any)
		if connector["registration_method"] != "dynamic" || connector["token_endpoint_auth_method"] != "none" || connector["client_secret_configured"] != false {
			t.Fatalf("connector = %v", connector)
		}
		if !strings.Contains(world.bodies[notesRegister], `"redirect_uris":["`+issuer+"/api/upstream-oauth/v1/callback/"+id+`"]`) {
			t.Fatalf("registration = %s", world.bodies[notesRegister])
		}
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021: 手入力の資格情報は、検出したエンドポイントと認可サーバーが対応する認証方式で使い、動的に登録しない。
func TestDiscoveredRegistrationWithManualCredentials(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	world.responses[notesMetadata] = ok(serverDocument(map[string]any{"token_endpoint_auth_methods_supported": []string{"client_secret_post"}}))
	f := newVaultServer(t, world)
	if _, err := f.register(t, func(d *oauthports.McpDiscoveredConnectorDefinition) {
		d.ClientID, d.ClientSecret = "manual", "manual-secret"
	}); err != nil {
		t.Fatal(err)
	}
	connector, _ := f.connectors(t)[0].(map[string]any)
	if connector["registration_method"] != "manual" || connector["client_id"] != "manual" || connector["token_endpoint_auth_method"] != "client_secret_post" ||
		connector["token_endpoint"] != notesToken || slices.Contains(world.requested, notesRegister) {
		t.Fatalf("connector = %v, requested = %v", connector, world.requested)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021: 検出で登録したコネクタの束縛は更新で変えられず、シークレットは応答とイベントに現れない。
//verify:operation UpdateUpstreamOAuthConnector: 検出したエンドポイントと自動で登録した資格情報の変更は 400 invalid_request となる。
func TestDiscoveredConnectorKeepsItsBinding(t *testing.T) {
	t.Parallel()
	f := newVaultServer(t, newNotesWorld())
	id, err := f.register(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/admin/v1/upstream-oauth/connectors/" + id
	for name, value := range map[string]string{
		"authorization_endpoint": "https://attacker.example/authorize", "token_endpoint": "https://attacker.example/token", "revocation_endpoint": "https://attacker.example/revoke",
		"client_id": "other", "client_secret": "other", "token_endpoint_auth_method": "client_secret_post",
	} {
		vaultProblem(t, f.session(t, vaultOwner, http.MethodPatch, path, map[string]any{name: value}), http.StatusBadRequest, "invalid_request")
	}
	updated := f.session(t, vaultOwner, http.MethodPatch, path, map[string]any{"name": "Renamed", "allowed_scopes": []string{"notes.write"}})
	if body := vaultObject(t, updated, http.StatusOK); body["name"] != "Renamed" || body["issuer"] != notesIssuer || strings.Contains(updated.Body.String(), notesSecret) {
		t.Fatalf("updated = %s", updated.Body.String())
	}
	for _, event := range f.events.All() {
		if recorded := fmt.Sprintf("%+v", event); strings.Contains(recorded, notesSecret) {
			t.Fatalf("event = %s", recorded)
		}
	}
}

//spec:covers REQ-UPSTREAMOAUTH-004: 発行者の一致しない応答と、宣言に反して iss のない応答では、コードを送らない。
func TestCallbackChecksTheResponseIssuer(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		declared bool
		query    url.Values
		want     string
	}{
		"matching":            {true, url.Values{"code": {"c"}, "iss": {notesIssuer}}, "linked"},
		"other issuer":        {true, url.Values{"code": {"c"}, "iss": {"https://attacker.example"}}, "invalid_state"},
		"normalized issuer":   {true, url.Values{"code": {"c"}, "iss": {notesIssuer + "/"}}, "invalid_state"},
		"declared but absent": {true, url.Values{"code": {"c"}}, "invalid_state"},
		"undeclared":          {false, url.Values{"code": {"c"}}, "linked"},
		"undeclared mismatch": {false, url.Values{"code": {"c"}, "iss": {"https://attacker.example"}}, "invalid_state"},
		"error":               {true, url.Values{"error": {"access_denied"}, "iss": {notesIssuer}}, "denied"},
		"forged error":        {true, url.Values{"error": {"access_denied"}, "iss": {"https://attacker.example"}}, "invalid_state"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newNotesWorld()
			world.responses[notesMetadata] = ok(serverDocument(map[string]any{"authorization_response_iss_parameter_supported": tc.declared}))
			f := newVaultServer(t, world)
			id, err := f.register(t, nil)
			if err != nil {
				t.Fatal(err)
			}
			f.connectorID = id
			tc.query.Set("state", f.authorize(t).Get("state"))
			if result := f.callback(t, vaultOwner, tc.query); result != tc.want || slices.Contains(world.requested, notesToken) != (tc.want == "linked") {
				t.Fatalf("result = %q, requested = %v", result, world.requested)
			}
			if tc.want == "linked" && !strings.Contains(world.bodies[notesToken], "resource="+url.QueryEscape(notesTarget)) {
				t.Fatalf("token request = %s", world.bodies[notesToken])
			}
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-016: 保護リソースに束縛した接続のトークンを、その外の URL へ送らない。
func TestForwardStaysWithinTheResource(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newVaultServer(t, world)
	id, err := f.register(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.connectorID = id
	if result := f.callback(t, vaultOwner, url.Values{"state": {f.authorize(t).Get("state")}, "code": {"c"}, "iss": {notesIssuer}}); result != "linked" {
		t.Fatalf("link = %q", result)
	}
	sent := len(world.requested)
	forward := func(target string) error {
		response, err := managed.McpForwarder(f.module, f.events.Record).ForwardMCP(t.Context(), oauthports.McpForwardRequest{
			TenantID: tenancydomain.DefaultTenantID, ConnectorID: id, URL: target, Method: http.MethodPost, Caller: &oauthports.IntrospectionResult{Active: true, Sub: vaultOwner, ClientID: "agent-client"},
		})
		if err == nil {
			_ = response.Body.Close()
		}
		return err
	}
	for _, target := range []string{"https://attacker.example/mcp", "https://notes.example/", "https://notes.example/mcp-admin", "https://notes.example:8443/mcp"} {
		if err := forward(target); !errors.Is(err, oauthports.ErrMcpForwardDenied) {
			t.Fatalf("%s: %v", target, err)
		}
	}
	if len(world.requested) != sent {
		t.Fatalf("sent the token to %v", world.requested[sent:])
	}
	world.responses["https://notes.example/mcp/items"] = ok("{}")
	if err := forward("https://notes.example/mcp/items"); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-022: 文書で登録した有効なコネクタの文書だけを、名前とスコープを含めずに公開する。
//verify:operation GetUpstreamOAuthClientMetadataDocument: 200 JSON は文書を返し、ほかの方法で登録したか、無効か、未知のコネクタは 404 connector_not_found となる。
func TestClientMetadataDocument(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newVaultServer(t, world)
	dynamic, err := f.register(t, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.Name = "Dynamic" })
	if err != nil {
		t.Fatal(err)
	}
	world.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true, "token_endpoint_auth_methods_supported": []string{"none"}}))
	id, err := f.register(t, func(d *oauthports.McpDiscoveredConnectorDefinition) { d.Name = "Private project name" })
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/upstream-oauth/v1/clients/"
	document := f.session(t, "", http.MethodGet, base+id, nil)
	body := vaultObject(t, document, http.StatusOK)
	keys := slices.Sorted(maps.Keys(body))
	if !slices.Equal(keys, []string{"client_id", "client_name", "grant_types", "redirect_uris", "response_types", "token_endpoint_auth_method"}) ||
		body["client_id"] != vaultRealm+base+id || body["client_name"] != "IdMagic" || body["token_endpoint_auth_method"] != "none" ||
		fmt.Sprint(body["redirect_uris"]) != "["+vaultRealm+"/api/upstream-oauth/v1/callback/"+id+"]" || fmt.Sprint(body["grant_types"]) != "[authorization_code refresh_token]" {
		t.Fatalf("document = %s", document.Body.String())
	}
	for _, other := range []string{dynamic, unusedConnector} {
		vaultProblem(t, f.session(t, "", http.MethodGet, base+other, nil), http.StatusNotFound, "connector_not_found")
	}
	vaultObject(t, f.session(t, vaultOwner, http.MethodPatch, "/api/admin/v1/upstream-oauth/connectors/"+id, map[string]any{"status": "disabled"}), http.StatusOK)
	vaultProblem(t, f.session(t, "", http.MethodGet, base+id, nil), http.StatusNotFound, "connector_not_found")
}
