package selfhost_test

// 接続先からの検出、登録、連携、転送を、管理の操作と連携の操作で確かめる。接続先と認可サーバーは通信の層で演じる。

import (
	"crypto/sha256"
	"encoding/base64"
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

	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/testing_postgres"
	upstreamoauthusecases "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/usecases"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
)

const (
	tenantID        = "00000000-0000-4000-8000-000000000001"
	tenantIssuer    = "https://idp.example/realms/acme"
	screenURL       = "https://gateway.example/connections"
	owner           = "00000000-0000-4000-8000-0000000000a1"
	otherUser       = "00000000-0000-4000-8000-0000000000b2"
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

// fixture は、コネクタのないテナントを、transport が演じる上流に結ぶ。
type fixture struct {
	module     upstreamoauth.Module
	management selfhost.Management
	deps       upstreamoauthusecases.Deps
	events     *eventLog
}

func newFixture(t *testing.T, world *notesWorld) *fixture {
	t.Helper()
	return newFixtureAt(t, world, screenURL)
}

func newFixtureAt(t *testing.T, world *notesWorld, screen string) *fixture {
	t.Helper()
	log := &eventLog{}
	module := upstreamoauth.NewPostgresModule(testing_postgres.Pool(t), testing_postgres.PlainCipher{}).WithUpstreamHTTPClient(&http.Client{Transport: world})
	return &fixture{
		module: module, events: log, management: selfhost.NewManagement(module, tenantID, tenantIssuer, screen, log.Record),
		deps: upstreamoauthusecases.Deps{Connectors: module.Connectors, Connections: module.Connections, Attempts: module.Attempts, Upstream: module.Upstream, Emit: log.Record},
	}
}

func (f *fixture) discover(t *testing.T) selfhost.Discovery {
	t.Helper()
	result, err := f.management.Discover(t.Context(), notesTarget)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (f *fixture) connectors(t *testing.T) []selfhost.ConnectorView {
	t.Helper()
	connectors, err := f.management.Connectors(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return connectors
}

func (f *fixture) register(t *testing.T, change func(*selfhost.DiscoveredConnector)) (selfhost.ConnectorView, error) {
	t.Helper()
	definition := selfhost.DiscoveredConnector{Name: "Notes", Upstream: notesTarget, Issuer: notesIssuer, AllowedScopes: []string{"notes.read"}}
	if change != nil {
		change(&definition)
	}
	return f.management.CreateDiscoveredConnector(t.Context(), definition)
}

// authorize は本人の連携を始め、認可要求のパラメーターを返す。
func (f *fixture) authorize(t *testing.T, connectorID string) url.Values {
	t.Helper()
	target, err := upstreamoauthusecases.StartLink(t.Context(), f.deps, upstreamoauthusecases.StartLinkInput{
		TenantID: tenantID, ConnectorID: connectorID, UserID: owner, RedirectURI: screenURL + "/" + connectorID + "/callback",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query()
}

func (f *fixture) callback(t *testing.T, connectorID, user string, query url.Values) string {
	t.Helper()
	result, err := upstreamoauthusecases.CompleteLink(t.Context(), f.deps, upstreamoauthusecases.CompleteLinkInput{
		TenantID: tenantID, ConnectorID: connectorID, UserID: user, State: query.Get("state"), Code: query.Get("code"),
		UpstreamError: query.Get("error"), ResponseIssuer: query.Get("iss"), RedirectURI: screenURL + "/" + connectorID + "/callback",
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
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
			result := newFixture(t, world).discover(t)
			if result.Authentication != "unknown" || result.Failure != tc.want || result.Server != nil {
				t.Fatalf("result = %+v, want %s", result, tc.want)
			}
			if tc.last != "" && world.requested[len(world.requested)-1] != tc.last {
				t.Fatalf("requested %v, want to stop at %s", world.requested, tc.last)
			}
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-020: 認可サーバー、スコープの候補、選ぶ登録方法を示し、テナントの IdP を信頼する接続先を見分ける。
func TestDiscoveryFindsTheAuthorizationServer(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change       func(*notesWorld)
		method       string
		scopes       []string
		resource     string
		authenticate string
	}{
		"dynamic registration": {func(*notesWorld) {}, "dynamic", []string{"notes.read"}, notesTarget, ""},
		"client metadata document first": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true, "token_endpoint_auth_methods_supported": nil}))
		}, "client_id_metadata_document", []string{"notes.read"}, notesTarget, ""},
		"metadata document without public clients": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true}))
		}, "dynamic", []string{"notes.read"}, notesTarget, ""},
		"manual": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"registration_endpoint": nil}))
		}, "manual", []string{"notes.read"}, notesTarget, ""},
		"unsupported authentication": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"token_endpoint_auth_methods_supported": []string{"private_key_jwt"}}))
		}, "manual", []string{"notes.read"}, notesTarget, ""},
		"OpenID Connect discovery": {func(w *notesWorld) {
			w.responses[notesOIDC] = w.responses[notesMetadata]
			delete(w.responses, notesMetadata)
		}, "dynamic", []string{"notes.read"}, notesTarget, ""},
		"challenge scope and refresh": {func(w *notesWorld) {
			w.responses[notesTarget] = challenge(`Basic realm="a, b", Bearer error="invalid_token", scope="notes.write  notes.admin"`)
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"scopes_supported": []string{"openid", "offline_access"}}))
		}, "dynamic", []string{"notes.write", "notes.admin", "offline_access"}, notesTarget, ""},
		"origin resource": {func(w *notesWorld) {
			delete(w.responses, notesPRM)
			w.responses[notesOriginPRM] = ok(resourceDocument("https://notes.example/", notesIssuer))
		}, "dynamic", []string{"notes.read"}, "https://notes.example/", ""},
		"tenant issuer": {func(w *notesWorld) {
			w.responses[notesPRM] = ok(resourceDocument(notesTarget, notesIssuer, tenantIssuer))
		}, "", nil, "", "tenant_token"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newNotesWorld()
			tc.change(world)
			f := newFixture(t, world)
			result := f.discover(t)
			if slices.Contains(world.requested, notesRegister) || len(f.connectors(t)) != 0 {
				t.Fatalf("discovery registered a client or a connector: %v", world.requested)
			}
			if tc.authenticate != "" {
				if result.Authentication != tc.authenticate || result.Server != nil {
					t.Fatalf("result = %+v", result)
				}
				return
			}
			server := result.Server
			if result.Authentication != "upstream_oauth" || result.Failure != "" || server == nil || server.Issuer != notesIssuer || server.RegistrationMethod != tc.method ||
				server.Resource != tc.resource || server.TokenEndpoint != notesToken || !slices.Equal(server.Scopes, tc.scopes) {
				t.Fatalf("result = %+v, server = %+v", result, server)
			}
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-020: 使えない URL では外へ接続しない。
func TestDiscoveryRefusesBeforeConnecting(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newFixture(t, world)
	for _, target := range []string{"", "http://notes.example/mcp", "https://127.0.0.1/mcp", "https://localhost/mcp", "https://user@notes.example/mcp"} {
		if _, err := f.management.Discover(t.Context(), target); !errors.Is(err, selfhost.ErrInvalidDiscoveryTarget) {
			t.Fatalf("%q: %v", target, err)
		}
	}
	if len(world.requested) != 0 {
		t.Fatalf("a refused discovery connected to %v", world.requested)
	}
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
		definition func(*selfhost.DiscoveredConnector)
		want       error
		registers  bool
	}{
		"other issuer":     {nil, func(d *selfhost.DiscoveredConnector) { d.Issuer = "https://other.example" }, selfhost.ErrAuthorizationServerChanged, false},
		"no issuer":        {nil, func(d *selfhost.DiscoveredConnector) { d.Issuer = "" }, selfhost.ErrAuthorizationServerChanged, false},
		"undiscoverable":   {func(w *notesWorld) { delete(w.responses, notesPRM) }, nil, selfhost.ErrAuthorizationServerChanged, false},
		"internal target":  {nil, func(d *selfhost.DiscoveredConnector) { d.Upstream = "https://127.0.0.1/mcp" }, selfhost.ErrInvalidConnector, false},
		"half credentials": {nil, func(d *selfhost.DiscoveredConnector) { d.ClientID = "manual" }, selfhost.ErrInvalidConnector, false},
		"no method": {func(w *notesWorld) {
			w.responses[notesMetadata] = ok(serverDocument(map[string]any{"registration_endpoint": nil}))
		}, nil, selfhost.ErrClientRegistrationFailed, false},
		"refused": {func(w *notesWorld) {
			w.responses[notesRegister] = cannedResponse{status: 400, body: map[string]any{"error": "invalid_redirect_uri"}}
		}, nil, selfhost.ErrClientRegistrationFailed, true},
		"no client ID":    {registered(map[string]any{"client_secret": notesSecret}), nil, selfhost.ErrClientRegistrationFailed, true},
		"no secret":       {registered(map[string]any{"client_id": "registered"}), nil, selfhost.ErrClientRegistrationFailed, true},
		"expiring secret": {registered(map[string]any{"client_id": "registered", "client_secret": notesSecret, "client_secret_expires_at": 1900000000}), nil, selfhost.ErrClientRegistrationFailed, true},
		"other method":    {registered(map[string]any{"client_id": "registered", "client_secret": notesSecret, "token_endpoint_auth_method": "private_key_jwt"}), nil, selfhost.ErrClientRegistrationFailed, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newNotesWorld()
			if tc.world != nil {
				tc.world(world)
			}
			f := newFixture(t, world)
			if _, err := f.register(t, tc.definition); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(f.connectors(t)) != 0 || slices.Contains(world.requested, notesRegister) != tc.registers {
				t.Fatalf("connectors = %v, requested = %v", f.connectors(t), world.requested)
			}
			for _, event := range f.events.All() {
				if event.EventType() == "UpstreamOAuthConnectorCreated" {
					t.Fatalf("UpstreamOAuthConnectorCreated が発行されている")
				}
			}
		})
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021: 名前が重なる登録は、認可サーバーへ要求する前に拒む。
func TestDiscoveredRegistrationChecksTheNameFirst(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newFixture(t, world)
	if _, err := f.register(t, nil); err != nil {
		t.Fatal(err)
	}
	sent := len(world.requested)
	if _, err := f.register(t, nil); !errors.Is(err, selfhost.ErrConnectorConflict) || len(world.requested) != sent {
		t.Fatalf("err = %v, requested = %v", err, world.requested[sent:])
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021, REQ-UPSTREAMOAUTH-022: 文書を外へ公開できない接続画面では、文書に対応する認可サーバーにも動的に登録する。
func TestDiscoveredRegistrationWithoutAPublicScreen(t *testing.T) {
	t.Parallel()
	for _, screen := range []string{"http://gateway.example/connections", "https://localhost/connections", "https://192.168.0.10/connections"} {
		world := newNotesWorld()
		world.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true, "token_endpoint_auth_methods_supported": []string{"client_secret_post", "none"}}))
		connector, err := newFixtureAt(t, world, screen).register(t, nil)
		if err != nil {
			t.Fatal(err)
		}
		if connector.RegistrationMethod != "dynamic" || connector.TokenEndpointAuthMethod != "none" {
			t.Fatalf("connector = %+v", connector)
		}
		if !strings.Contains(world.bodies[notesRegister], `"redirect_uris":["`+screen+"/"+connector.ID+`/callback"]`) {
			t.Fatalf("registration = %s", world.bodies[notesRegister])
		}
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021: 手入力の資格情報は、検出したエンドポイントと認可サーバーが対応する認証方式で使い、動的に登録しない。
func TestDiscoveredRegistrationWithManualCredentials(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	world.responses[notesMetadata] = ok(serverDocument(map[string]any{"token_endpoint_auth_methods_supported": []string{"client_secret_post"}}))
	connector, err := newFixture(t, world).register(t, func(d *selfhost.DiscoveredConnector) {
		d.ClientID, d.ClientSecret = "manual", "manual-secret"
	})
	if err != nil {
		t.Fatal(err)
	}
	if connector.RegistrationMethod != "manual" || connector.ClientID != "manual" || connector.TokenEndpointAuthMethod != "client_secret_post" ||
		connector.TokenEndpoint != notesToken || slices.Contains(world.requested, notesRegister) {
		t.Fatalf("connector = %v, requested = %v", connector, world.requested)
	}
}

//spec:covers REQ-UPSTREAMOAUTH-021: 検出で登録したコネクタの束縛は更新で変えられず、シークレットは結果とイベントに現れない。
func TestDiscoveredConnectorKeepsItsBinding(t *testing.T) {
	t.Parallel()
	f := newFixture(t, newNotesWorld())
	created, err := f.register(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*selfhost.ConnectorDefinition){
		"authorization_endpoint":     func(d *selfhost.ConnectorDefinition) { d.AuthorizationEndpoint = "https://attacker.example/authorize" },
		"token_endpoint":             func(d *selfhost.ConnectorDefinition) { d.TokenEndpoint = "https://attacker.example/token" },
		"revocation_endpoint":        func(d *selfhost.ConnectorDefinition) { d.RevocationEndpoint = "https://attacker.example/revoke" },
		"client_id":                  func(d *selfhost.ConnectorDefinition) { d.ClientID = "other" },
		"client_secret":              func(d *selfhost.ConnectorDefinition) { d.ClientSecret = "other" },
		"token_endpoint_auth_method": func(d *selfhost.ConnectorDefinition) { d.TokenEndpointAuthMethod = "client_secret_post" },
	} {
		definition := selfhost.ConnectorDefinition{ConnectorFields: created.ConnectorFields}
		change(&definition)
		if _, err := f.management.UpdateConnector(t.Context(), created.ID, created.Version, definition); !errors.Is(err, selfhost.ErrInvalidConnector) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	definition := selfhost.ConnectorDefinition{ConnectorFields: created.ConnectorFields}
	definition.Name, definition.AllowedScopes = "Renamed", []string{"notes.write"}
	updated, err := f.management.UpdateConnector(t.Context(), created.ID, created.Version, definition)
	if err != nil || updated.Name != "Renamed" || updated.Issuer != notesIssuer {
		t.Fatalf("updated = %+v, %v", updated, err)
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
			f := newFixture(t, world)
			connector, err := f.register(t, nil)
			if err != nil {
				t.Fatal(err)
			}
			tc.query.Set("state", f.authorize(t, connector.ID).Get("state"))
			if result := f.callback(t, connector.ID, owner, tc.query); result != tc.want || slices.Contains(world.requested, notesToken) != (tc.want == "linked") {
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
	f := newFixture(t, world)
	connector, err := f.register(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := f.callback(t, connector.ID, owner, url.Values{"state": {f.authorize(t, connector.ID).Get("state")}, "code": {"c"}, "iss": {notesIssuer}}); result != "linked" {
		t.Fatalf("link = %q", result)
	}
	sent := len(world.requested)
	forward := func(target string) error {
		response, err := f.module.ForwardMCP(t.Context(), upstreamoauth.ForwardRequest{
			TenantID: tenantID, ConnectorID: connector.ID, URL: target, Method: http.MethodPost, Caller: upstreamoauth.Caller{Subject: owner, ClientID: "agent-client"},
		}, f.events.Record)
		if err == nil {
			_ = response.Body.Close()
		}
		return err
	}
	for _, target := range []string{"https://attacker.example/mcp", "https://notes.example/", "https://notes.example/mcp-admin", "https://notes.example:8443/mcp"} {
		if err := forward(target); !errors.Is(err, upstreamoauth.ErrAccessDenied) {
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
func TestClientMetadataDocument(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newFixture(t, world)
	dynamic, err := f.register(t, func(d *selfhost.DiscoveredConnector) { d.Name = "Dynamic" })
	if err != nil {
		t.Fatal(err)
	}
	world.responses[notesMetadata] = ok(serverDocument(map[string]any{"client_id_metadata_document_supported": true, "token_endpoint_auth_methods_supported": []string{"none"}}))
	published, err := f.register(t, func(d *selfhost.DiscoveredConnector) { d.Name = "Private project name" })
	if err != nil {
		t.Fatal(err)
	}
	urls := upstreamoauthusecases.ClientURLs{
		Public:   screenURL,
		Callback: func(id string) string { return screenURL + "/" + id + "/callback" },
		Document: func(id string) string { return screenURL + "/" + id + "/client" },
	}
	document, err := upstreamoauthusecases.GetClientDocument(t.Context(), f.deps, tenantID, urls, published.ID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"client_id":"` + screenURL + "/" + published.ID + `/client","client_name":"MCP Gateway","redirect_uris":["` + screenURL + "/" + published.ID +
		`/callback"],"grant_types":["authorization_code","refresh_token"],"response_types":["code"],"token_endpoint_auth_method":"none"}`
	if string(encoded) != want {
		t.Fatalf("document = %s, want %s", encoded, want)
	}
	refused := func(id string) {
		t.Helper()
		if _, err := upstreamoauthusecases.GetClientDocument(t.Context(), f.deps, tenantID, urls, id); !errors.Is(err, selfhost.ErrConnectorNotFound) {
			t.Fatalf("document of %s: %v", id, err)
		}
	}
	refused(dynamic.ID)
	refused(unusedConnector)
	definition := selfhost.ConnectorDefinition{ConnectorFields: published.ConnectorFields}
	definition.Status = "disabled"
	if _, err := f.management.UpdateConnector(t.Context(), published.ID, published.Version, definition); err != nil {
		t.Fatal(err)
	}
	refused(published.ID)
}

//spec:covers REQ-UPSTREAMOAUTH-005: PKCE と state を持つ連携の開始、REQ-UPSTREAMOAUTH-004: state の本人への束縛と一回性
func TestCallbackBindsStateToUserAndConsumesItOnce(t *testing.T) {
	t.Parallel()
	world := newNotesWorld()
	f := newFixture(t, world)
	connector, err := f.register(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := f.authorize(t, connector.ID)
	if query.Get("code_challenge_method") != "S256" || query.Get("response_type") != "code" || query.Get("client_id") != "registered" {
		t.Fatalf("authorization request: %v", query)
	}
	callback := url.Values{"state": {query.Get("state")}, "code": {"code-1"}, "iss": {notesIssuer}}
	forged := url.Values{"state": {"forged"}, "code": {"code-1"}, "iss": {notesIssuer}}
	for name, result := range map[string]string{
		"without a session": f.callback(t, connector.ID, "", callback), "another user": f.callback(t, connector.ID, otherUser, callback), "forged state": f.callback(t, connector.ID, owner, forged),
	} {
		if result != "invalid_state" {
			t.Fatalf("%s: %q", name, result)
		}
	}
	if slices.Contains(world.requested, notesToken) {
		t.Fatal("a refused callback exchanged the code")
	}
	if result := f.callback(t, connector.ID, owner, callback); result != "linked" {
		t.Fatalf("owner: %q", result)
	}
	sent, err := url.ParseQuery(world.bodies[notesToken])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(sent.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != query.Get("code_challenge") {
		t.Fatal("the verifier does not match the challenge")
	}
	exchanged := len(world.requested)
	if result := f.callback(t, connector.ID, owner, callback); result != "invalid_state" || len(world.requested) != exchanged {
		t.Fatalf("replay: %q", result)
	}
}
