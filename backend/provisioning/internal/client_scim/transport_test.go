package client_scim

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

//spec:covers REQ-SYSTEM-038: SCIM の配送も、公開の宛先は転送プロキシを通り、私的アドレスの宛先は通信前に拒否する。
func TestNewSafeHTTPClientFollowsTheSharedProxyRule(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	client := newSafeHTTPClient()
	if _, err := client.Get("http://169.254.169.254/latest"); err == nil {
		t.Fatal("request to a link-local destination succeeded, want rejection")
	}
	if proxied.Load() != 0 {
		t.Fatalf("proxy saw %d requests before the check, want 0", proxied.Load())
	}

	response, err := client.Get("http://93.184.216.34/scim/v2/Users")
	if err != nil {
		t.Fatalf("request via proxy failed: %v", err)
	}
	response.Body.Close()
	if proxied.Load() != 1 {
		t.Fatalf("proxy saw %d requests, want 1", proxied.Load())
	}
}
