package proxy_http

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/evaluation_http"
	"github.com/ambi/idmagic/backend/mcpgateway/internal/exchange_http"
)

const filesResourceURL = "https://mcp.example.test/files"

// routedGateway は /mcp と /files の二つの上流を一つの待ち受けで中継する。
type routedGateway struct {
	gateway   *httptest.Server
	evaluator *stubEvaluator
	reached   map[string]*atomic.Int32
}

func newRoutedGateway(t *testing.T, resources ...string) *routedGateway {
	t.Helper()
	g := &routedGateway{
		evaluator: &stubEvaluator{result: evaluation_http.Result{Available: true, Permitted: true, RequestID: "eval-1", TokenExchangeGrant: "grant"}},
		reached:   map[string]*atomic.Int32{},
	}
	tokens := &stubVerifier{scopes: []string{"mcp.read", "mcp.write", "mcp.destructive"}}
	handlers := make([]*Handler, 0, len(resources))
	for _, raw := range resources {
		destination := raw + "/downstream"
		exchanger := &stubExchanger{credential: exchange_http.Credential{Token: destination, Proof: "downstream-proof"}}
		calls := &atomic.Int32{}
		g.reached[raw] = calls
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if r.Header.Get("Authorization") != "DPoP "+destination || r.Header.Get("DPoP") != "downstream-proof" {
				t.Errorf("wrong downstream credential for %s", raw)
			}
			accepted(w, r)
		}))
		t.Cleanup(upstream.Close)
		upstreamURL, _ := url.Parse(upstream.URL + "/internal")
		resource, _ := url.Parse(raw)
		handler, err := NewHandler(Options{
			Resource: resource, Upstream: upstreamURL, RealmURL: "https://id.example.test/realms/default",
			MaxBodyBytes: 4096, Rules: harnessRules(t), Limits: &mcpgatewaydomain.LimitCounter{},
			Tokens: tokens, Evaluator: g.evaluator, Audit: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), Metrics: NewMetrics(),
			Transport:          http.DefaultTransport,
			DownstreamResource: destination, Downstream: exchanger,
		})
		if err != nil {
			t.Fatal(err)
		}
		handlers = append(handlers, handler)
	}
	g.gateway = httptest.NewServer(NewRouter(handlers...))
	t.Cleanup(g.gateway.Close)
	return g
}

func routedToolRequest(t *testing.T, base, path string) *http.Request {
	t.Helper()
	request := toolRequest(t, base, "read")
	request.URL.Path = path
	return request
}

//spec:covers REQ-MCPGATEWAY-022, REQ-MCPGATEWAY-008: 要求の経路で上流を選び、その上流の resource と交換先で評価し、交換した資格情報をその上流だけへ送る
func TestRouterSendsEachPathToItsUpstream(t *testing.T) {
	g := newRoutedGateway(t, resourceURL, filesResourceURL)
	for path, resource := range map[string]string{"/mcp": resourceURL, "/files": filesResourceURL} {
		before := g.reached[resource].Load()
		if response, _ := do(t, routedToolRequest(t, g.gateway.URL, path)); response.StatusCode != http.StatusOK {
			t.Fatalf("%s: status=%d", path, response.StatusCode)
		}
		if g.evaluator.last.Resource != resource || g.evaluator.last.HTU != resource || g.evaluator.last.TokenExchangeResource != resource+"/downstream" {
			t.Fatalf("%s: evaluation = %+v", path, g.evaluator.last)
		}
		if g.reached[resource].Load() != before+1 {
			t.Fatalf("%s did not reach its upstream", path)
		}
	}
	if g.reached[resourceURL].Load() != 1 || g.reached[filesResourceURL].Load() != 1 {
		t.Fatal("a request reached another upstream")
	}
}

//spec:covers REQ-MCPGATEWAY-022: どの上流にも当たらない経路は評価せず、どの上流へも送らずに 404 を返す
func TestRouterRejectsUnknownPaths(t *testing.T) {
	g := newRoutedGateway(t, resourceURL, filesResourceURL)
	for _, path := range []string{"/other", "/mcp/extra", "/files/", "/"} {
		if response, _ := do(t, routedToolRequest(t, g.gateway.URL, path)); response.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: status=%d", path, response.StatusCode)
		}
	}
	if g.evaluator.calls.Load() != 0 || g.reached[resourceURL].Load() != 0 || g.reached[filesResourceURL].Load() != 0 {
		t.Fatal("an unknown path was evaluated or forwarded")
	}
}

//spec:covers REQ-MCPGATEWAY-005: 上流ごとのメタデータを返し、経路のないメタデータは上流が一つのときだけ返す
func TestRouterServesMetadataPerUpstream(t *testing.T) {
	get := func(base, path string) (int, map[string]any) {
		request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, base+path, http.NoBody)
		response, body := do(t, request)
		return response.StatusCode, body
	}
	two := newRoutedGateway(t, resourceURL, filesResourceURL)
	if status, body := get(two.gateway.URL, "/.well-known/oauth-protected-resource/files"); status != http.StatusOK || body["resource"] != filesResourceURL {
		t.Fatalf("files metadata: %d %v", status, body)
	}
	if status, _ := get(two.gateway.URL, "/.well-known/oauth-protected-resource"); status != http.StatusNotFound {
		t.Fatalf("bare metadata with two upstreams: %d", status)
	}
	one := newRoutedGateway(t, filesResourceURL)
	if status, body := get(one.gateway.URL, "/.well-known/oauth-protected-resource"); status != http.StatusOK || !strings.HasSuffix(body["resource"].(string), "/files") {
		t.Fatalf("bare metadata with one upstream: %d %v", status, body)
	}
	if two.evaluator.calls.Load() != 0 || one.evaluator.calls.Load() != 0 {
		t.Fatal("metadata was evaluated")
	}
}
