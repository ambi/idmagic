package cli_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_invalidinput"
	"github.com/ambi/idmagic/mcpgateway"
)

const sweepTenant = "beta"

// sweepScreens は、契約の外にある、ログイン、接続の画面、中継の経路である。net/http の ServeMux は登録した
// 経路を列挙できないので、ここへ書く。管理 API の経路は、契約から自動で加わる。
var sweepScreens = map[string]testing_invalidinput.Operation{
	"GET /t/{tenant}/admin":                                           {},
	"GET /t/{tenant}/admin/servers/{view}":                            {},
	"GET /t/{tenant}/admin/assets/{name}":                             {},
	"GET /t/{tenant}/admin/login":                                     queryOperation("return_to"),
	"GET /t/{tenant}/admin/login/callback":                            queryOperation("code", "state", "error"),
	"GET /t/{tenant}/connections":                                     {},
	"GET /t/{tenant}/connections/login":                               queryOperation("return_to"),
	"GET /t/{tenant}/connections/login/callback":                      queryOperation("code", "state", "error"),
	"POST /t/{tenant}/connections/{connector}/authorize":              formOperation("csrf_token"),
	"GET /t/{tenant}/connections/{connector}/callback":                queryOperation("code", "state", "error", "iss"),
	"GET /t/{tenant}/connections/{connector}/client":                  {},
	"POST /t/{tenant}/connections/{connector}/unlink":                 formOperation("csrf_token"),
	"POST /t/{tenant}/mcp/{path}":                                     mcpOperation(),
	"GET /t/{tenant}/mcp/{path}":                                      {},
	"DELETE /t/{tenant}/mcp/{path}":                                   {},
	"GET /.well-known/oauth-protected-resource/t/{tenant}/mcp/{path}": {},
}

func queryOperation(names ...string) testing_invalidinput.Operation {
	var operation testing_invalidinput.Operation
	for _, name := range names {
		operation.Parameters = append(operation.Parameters, testing_invalidinput.Parameter{Name: name, In: "query"})
	}
	return operation
}

func bodyOperation(mediaType, schema string) testing_invalidinput.Operation {
	var operation testing_invalidinput.Operation
	var decoded map[string]any
	if err := json.Unmarshal([]byte(schema), &decoded); err != nil {
		panic(err)
	}
	operation.RequestBody.Content = map[string]testing_invalidinput.Content{mediaType: {Schema: decoded}}
	return operation
}

func formOperation(name string) testing_invalidinput.Operation {
	return bodyOperation("application/x-www-form-urlencoded", `{"type":"object","properties":{"`+name+`":{"type":"string"}}}`)
}

func mcpOperation() testing_invalidinput.Operation {
	return bodyOperation("application/json", `{"type":"object","properties":{
		"jsonrpc":{"enum":["2.0"]},"id":{"type":"integer"},"method":{"enum":["tools/call"]},
		"params":{"type":"object","properties":{"name":{"enum":["read"]},"arguments":{"type":"object"},"cursor":{"type":"string"},
			"_meta":{"type":"object","properties":{
				"io.modelcontextprotocol/protocolVersion":{"enum":["2026-07-28"]},
				"io.modelcontextprotocol/clientCapabilities":{"type":"object"}}}}}}}`)
}

// gatewaySweep は、一つのテナントの管理者と本人として要求を送る。
type gatewaySweep struct {
	t          *testing.T
	f          *managedFixture
	server     *mcpgateway.Server
	admin      *administrator
	user       *http.Cookie
	token      string
	connector  string
	logins     int
	connectors int
	sent       int
	statusSeen map[string]map[int]bool
}

// createConnector は、名前の重ならないコネクタを作り、その ID を返す。
func (s *gatewaySweep) createConnector() string {
	s.t.Helper()
	s.connectors++
	body := strings.Replace(managedConnector, `"Example"`, `"Example `+strconv.Itoa(s.connectors)+`"`, 1)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(s.admin.call(http.MethodPost, "connectors", body, http.StatusCreated), &created); err != nil {
		s.t.Fatal(err)
	}
	return created.ID
}

// renewAdministrator は、別の管理者としてログインし直す。外へ接続する操作の回数は、管理者ごとに数える。
func (s *gatewaySweep) renewAdministrator() {
	s.t.Helper()
	s.logins++
	response, cookie := s.f.login(sweepTenant, "admin", map[string]any{"roles": "gateway-admin", "sub": "sweep-" + strconv.Itoa(s.logins)})
	if cookie == nil {
		s.t.Fatalf("administrator login: %d %s", response.Code, response.Body)
	}
	s.admin = &administrator{f: s.f, tenant: sweepTenant, cookie: cookie}
	var session struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(s.admin.call(http.MethodGet, "session", nil, http.StatusOK), &session); err != nil {
		s.t.Fatal(err)
	}
	s.admin.csrf = session.CSRF
}

func (s *gatewaySweep) send(method, path string, p testing_invalidinput.Probe) *httptest.ResponseRecorder {
	s.sent++
	r := httptest.NewRequest(method, managedPublic, strings.NewReader(p.Body))
	// httptest.NewRequest は不正なパスで panic するので、URL は組み立て直す。
	r.URL = &url.URL{Scheme: "https", Host: r.Host, Path: path, RawQuery: p.Query}
	if p.ContentType != "" {
		r.Header.Set("Content-Type", p.ContentType)
	}
	r.Header.Set("Origin", managedPublic)
	switch {
	case p.Header != nil:
		maps.Copy(r.Header, p.Header)
	case strings.Contains(path, "/mcp/"):
		r.Header.Set("Authorization", "Bearer "+s.token)
		r.Header.Set("Mcp-Protocol-Version", "2026-07-28")
		r.Header.Set("Mcp-Method", "tools/call")
		r.Header.Set("Mcp-Name", "read")
	case strings.Contains(path, "/admin"):
		r.AddCookie(s.admin.cookie)
		r.Header.Set("X-Csrf-Token", s.admin.csrf)
	default:
		r.AddCookie(s.user)
	}
	return serve(s.server, r)
}

// 外部入力だけが原因のサーバーの障害は不具合である。担保するルールは docs/development/trust-boundaries.md の
// 「外部入力の扱い」。管理 API の経路と本文は公開契約から取るので、操作を足せば自動で対象になる。
func TestGatewayInvalidInputNeverCausesServerErrors(t *testing.T) {
	t.Parallel()
	document, err := testing_invalidinput.Load("../../../spec/mcpgateway/generated/openapi/mcpgateway.openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	operations := document.Operations()
	if len(operations) == 0 {
		t.Fatal("the contract declares no operation")
	}
	maps.Copy(operations, sweepScreens)

	f := newManagedFixture(t, "gateway_invalid_input")
	s := &gatewaySweep{t: t, f: f, server: f.first, statusSeen: map[string]map[int]bool{}}
	s.renewAdministrator()
	s.token = f.token(sweepTenant, "docs", "docs.read docs.write", nil)
	settings := docsSettings(`"read":{"scopes":["docs.read"]}`)
	prepare := func() {
		t.Helper()
		if _, s.user = f.login(sweepTenant, "connections", nil); s.user == nil {
			t.Fatal("user login failed")
		}
		s.connector = s.createConnector()
		var current struct {
			Version int `json:"version"`
		}
		if err := json.Unmarshal(s.admin.call(http.MethodGet, "settings", nil, http.StatusOK), &current); err != nil {
			t.Fatal(err)
		}
		s.admin.save(current.Version, settings, http.StatusOK)
	}

	for _, key := range slices.Sorted(maps.Keys(operations)) {
		prepare()
		method, pattern, _ := strings.Cut(key, " ")
		names := map[string]string{
			"{tenant}": sweepTenant, "{id}": s.connector, "{connector}": s.connector, "{user}": "user-1",
			"{path}": "docs", "{view}": "a", "{name}": "a",
		}
		build := func(broken, value string) string {
			segments := strings.Split(pattern, "/")
			for i, segment := range segments {
				if segment == broken {
					segments[i] = value
				} else if replacement, ok := names[segment]; ok {
					segments[i] = replacement
				} else if strings.HasPrefix(segment, "{") {
					t.Fatalf("%s: no value for %s", key, segment)
				}
			}
			return strings.Join(segments, "/")
		}
		send := func(path string, p testing_invalidinput.Probe) {
			rec := s.send(method, path, p)
			if rec.Code == http.StatusTooManyRequests || rec.Code == http.StatusUnauthorized && p.Header == nil {
				s.renewAdministrator()
				rec = s.send(method, path, p)
			}
			if s.statusSeen[key] == nil {
				s.statusSeen[key] = map[int]bool{}
			}
			s.statusSeen[key][rec.Code] = true
			// 画面をビルドしていない checkout では、画面へ届いたことを示すこの応答だけを障害としない。
			if strings.Contains(rec.Body.String(), "without the administration screen") {
				return
			}
			// gateway は、予期しない失敗を 500 ではなく 503 で返す。
			if rec.Code >= http.StatusInternalServerError || rec.Code == http.StatusTooManyRequests {
				t.Errorf("%s: status=%d path=%.200q query=%.200q header=%.200q body=%.300q response=%.200s", key, rec.Code, path, p.Query, p.Header, p.Body, rec.Body)
			}
		}
		for segment := range strings.SplitSeq(pattern, "/") {
			if strings.HasPrefix(segment, "{") {
				for _, value := range testing_invalidinput.BrokenSegments {
					send(build(segment, value), testing_invalidinput.Probe{ContentType: "application/json", Body: "{}"})
				}
			}
		}
		for _, p := range document.Probes(method, operations[key]) {
			if method == http.MethodDelete && strings.HasSuffix(pattern, "/connectors/{id}") {
				names["{id}"] = s.createConnector()
			}
			send(build("", ""), p)
		}
	}
	for key, statuses := range s.statusSeen {
		delete(statuses, http.StatusUnauthorized)
		delete(statuses, http.StatusForbidden)
		delete(statuses, http.StatusNotFound)
		if len(statuses) == 0 {
			t.Errorf("%s は、どの要求も認証、認可、不在の拒否より先へ進まない", key)
		}
	}
	if s.sent < 1_000 {
		t.Errorf("sent=%d, want every operation", s.sent)
	}
	if strings.Contains(f.audit.String(), "panic") {
		t.Errorf("a handler panicked: %.500s", f.audit)
	}
}
