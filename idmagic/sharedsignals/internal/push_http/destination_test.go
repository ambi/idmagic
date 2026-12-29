package push_http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

func resolvingTo(addrs ...string) safehttp.Destinations {
	return safehttp.Destinations{Lookup: func(context.Context, string) ([]netip.Addr, error) {
		out := make([]netip.Addr, len(addrs))
		for i, addr := range addrs {
			out[i] = netip.MustParseAddr(addr)
		}
		return out, nil
	}}
}

//spec:covers REQ-SHAREDSIGNALS-017: 解決先に一つでも非公開があれば接続しない。
//spec:covers EX-SHAREDSIGNALS-017-02: 登録後に非公開へ解決が変わった宛先へ接続しない。
func TestPusherRefusesNonPublicResolution(t *testing.T) {
	connected := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { connected = true }))
	defer server.Close()
	port := server.URL[strings.LastIndex(server.URL, ":"):]
	for name, addrs := range map[string][]string{"loopback": {"127.0.0.1"}, "mixed": {"8.8.8.8", "127.0.0.1"}, "metadata": {"169.254.169.254"}, "cgnat": {"100.100.1.1"}} {
		t.Run(name, func(t *testing.T) {
			p := newPusher(resolvingTo(addrs...))
			err := p.Push(t.Context(), "https://hooks.example.com"+port+"/in", "", "set")
			if !errors.Is(err, errNonPublicDestination) {
				t.Fatalf("Push = %v", err)
			}
			if err := p.CheckDestination(t.Context(), "https://hooks.example.com/"); !errors.Is(err, ssdomain.ErrDeliveryEndpointNotAllowed) {
				t.Fatalf("CheckDestination = %v", err)
			}
		})
	}
	if connected {
		t.Fatal("connected to a non-public destination")
	}
}

//spec:covers REQ-SHAREDSIGNALS-017: プロキシの設定がなければ直接接続し、接続を再利用せず、リダイレクトに従わない。
func TestProductionClientRefusesBypasses(t *testing.T) {
	for _, variable := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(variable, "")
	}
	p := newPusher(resolvingTo("8.8.8.8"))
	transport := p.Client.Transport.(*http.Transport)
	if transport.Proxy != nil || !transport.DisableKeepAlives {
		t.Fatalf("proxy set=%v keepalives disabled=%v", transport.Proxy != nil, transport.DisableKeepAlives)
	}
	followed := false
	final := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer final.Close()
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, final.URL, http.StatusFound) }))
	defer first.Close()
	client := first.Client()
	client.CheckRedirect = p.Client.CheckRedirect
	testPusher := &HTTPSecurityEventPusher{Client: client}
	if err := testPusher.Push(t.Context(), first.URL, "", "set"); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("Push = %v", err)
	}
	if followed {
		t.Fatal("followed a redirect")
	}
}

//spec:covers REQ-SYSTEM-038: 転送プロキシの設定があるとき、検査済みの宛先の配送はプロキシへ CONNECT する。
func TestPusherConnectsThroughTheConfiguredProxy(t *testing.T) {
	var connectTarget atomic.Value
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			t.Errorf("proxy method = %s, want CONNECT", r.Method)
			return
		}
		connectTarget.Store(r.Host)
		hijacker, _ := w.(http.Hijacker)
		conn, _, _ := hijacker.Hijack()
		conn.Close()
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("https_proxy", proxy.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	p := newPusher(resolvingTo("8.8.8.8"))
	// The tunnel is closed by the test proxy, so the push fails; what
	// matters is that the delivery was handed to the proxy for the
	// checked destination.
	_ = p.Push(t.Context(), "https://hooks.example.com/in", "", "set")
	if got, _ := connectTarget.Load().(string); got != "hooks.example.com:443" {
		t.Fatalf("proxy CONNECT target = %q, want hooks.example.com:443", got)
	}
}

//spec:covers REQ-SYSTEM-038: 私的アドレスへ解決する宛先は、プロキシを通しても接続しない。
func TestPusherRejectsPrivateDestinationBeforeTheProxy(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("https_proxy", proxy.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	p := newPusher(resolvingTo("127.0.0.1"))
	if err := p.Push(t.Context(), "https://hooks.example.com/in", "", "set"); !errors.Is(err, errNonPublicDestination) {
		t.Fatalf("Push = %v, want errNonPublicDestination", err)
	}
	if proxied.Load() != 0 {
		t.Fatalf("proxy saw %d requests, want 0", proxied.Load())
	}
}

func TestTransportErrorDoesNotLeakAddress(t *testing.T) {
	p := newPusher(resolvingTo("8.8.8.8"))
	p.Client.Transport.(*http.Transport).DialContext = func(context.Context, string, string) (netConn, error) {
		return nil, errors.New("dial tcp 10.0.0.1:443: refused")
	}
	if err := p.Push(t.Context(), "https://hooks.example.com/", "", "set"); err == nil || strings.Contains(err.Error(), "10.0.0.1") {
		t.Fatalf("Push = %v", err)
	}
}

type netConn = net.Conn
