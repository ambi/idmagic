package safehttp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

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

// 転送を追わないクライアントは、転送の応答をそのまま返し、転送先へ要求を送らない。
//
//spec:covers REQ-SYSTEM-043: 固定の宛先のクライアントは、転送の応答を受けても転送先へ接続しない。
func TestRefuseRedirectReturnsTheRedirectWithoutFollowingIt(t *testing.T) {
	var reached atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer target.Close()
	origin := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer origin.Close()

	client := &http.Client{CheckRedirect: RefuseRedirect}
	response, err := client.Post(origin.URL, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("status = %d, want the redirect itself", response.StatusCode)
	}
	if reached.Load() {
		t.Error("the redirect target received a request")
	}
}
