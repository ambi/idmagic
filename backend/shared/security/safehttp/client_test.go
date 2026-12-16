package safehttp

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func mustParseIP(t *testing.T, s string) net.IP {
	t.Helper()
	ip := net.ParseIP(s)
	if ip == nil {
		t.Fatalf("invalid test IP literal %q", s)
	}
	return ip
}

func TestIsPublicIPRejectsInternalRanges(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1", "10.0.0.1", "169.254.169.254", "192.168.1.1", "100.64.0.1", "0.0.0.0"} {
		if IsPublicIP(mustParseIP(t, host)) {
			t.Errorf("%s accepted, want rejected", host)
		}
	}
}

func TestIsPublicIPAcceptsPublicAddresses(t *testing.T) {
	for _, host := range []string{"8.8.8.8", "1.1.1.1"} {
		if !IsPublicIP(mustParseIP(t, host)) {
			t.Errorf("%s rejected, want accepted", host)
		}
	}
}

func TestIsPublicIPRejectsEntireCGNATRange(t *testing.T) {
	for _, host := range []string{"100.64.0.0", "100.127.255.255"} {
		if IsPublicIP(mustParseIP(t, host)) {
			t.Errorf("%s accepted, want rejected as CGNAT", host)
		}
	}
	if !IsPublicIP(mustParseIP(t, "100.128.0.1")) {
		t.Error("100.128.0.1 rejected, want accepted outside CGNAT range")
	}
}

//spec:covers REQ-SYSTEM-038: プロキシの設定がなければ検査済みの直接接続だけを使う。
func TestNewClientWithoutProxyEnvironmentStaysDirect(t *testing.T) {
	for _, variable := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(variable, "")
	}
	client := NewClient(Config{})
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", client.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("Transport.Proxy is configured, want direct connections only")
	}
}

//spec:covers REQ-SYSTEM-038: 公開の宛先への取得は、設定した転送プロキシを通る。
func TestNewClientSendsPublicDestinationThroughTheProxy(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		if !r.URL.IsAbs() {
			t.Errorf("proxy request URL = %q, want absolute-form", r.URL)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")

	client := NewClient(Config{})
	response, err := client.Get("http://93.184.216.34/")
	if err != nil {
		t.Fatalf("request via proxy failed: %v", err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if proxied.Load() != 1 {
		t.Fatalf("proxy saw %d requests, want 1", proxied.Load())
	}
}

//spec:covers REQ-SYSTEM-038: 私的アドレスへ解決する宛先は、プロキシを通しても通信前に拒否する。
func TestNewClientRejectsPrivateDestinationBeforeTheProxy(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")

	client := NewClient(Config{})
	if _, err := client.Get("http://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("request to a link-local destination succeeded, want rejection")
	}
	if proxied.Load() != 0 {
		t.Fatalf("proxy saw %d requests, want 0", proxied.Load())
	}
}

//spec:covers REQ-SYSTEM-038: NO_PROXY に当たる宛先は検査済みの直接接続を使う。
func TestNewClientBypassesTheProxyForNoProxyDestinations(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	// Go と curl は小文字を優先するので、両方を同じ値に揃える。
	t.Setenv("NO_PROXY", "93.184.216.34")
	t.Setenv("no_proxy", "93.184.216.34")

	client := NewClient(Config{DialTimeout: 100 * time.Millisecond})
	// The destination is a public address, so the checked direct dial is
	// attempted rather than rejected; it must not touch the proxy.
	_, _ = client.Get("http://93.184.216.34/")
	if proxied.Load() != 0 {
		t.Fatalf("proxy saw %d requests, want 0", proxied.Load())
	}
}

//spec:covers REQ-SYSTEM-038: 使えないプロキシの設定はその要求を失敗させる。
func TestNewClientFailsTheRequestOnAnUnusableProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "://unusable")
	client := NewClient(Config{})
	if _, err := client.Get("http://93.184.216.34/"); err == nil {
		t.Fatal("request with an unusable proxy configuration succeeded, want failure")
	}
}

func TestSafeIPsRejectsNonPublicIPLiteralHost(t *testing.T) {
	if _, err := SafeIPs(t.Context(), nil, "127.0.0.1"); err == nil {
		t.Fatal("expected error for loopback IP literal host")
	}
}
