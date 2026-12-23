package cimd_http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 取得と検証の成功は recording_test.go が、実在のクライアントの文書の記録の再生で検査する。

func TestFetcher_FetchRejectsNon200Status(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	f := NewFetcherWithClient(srv.Client())
	if _, err := f.Fetch(t.Context(), srv.URL+"/client.json"); err == nil {
		t.Fatal("expected error for non-200 status")
	}
}

func TestFetcher_FetchRejectsOversizedResponse(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"client_id":"` + strings.Repeat("a", maxDocumentBytes+1) + `"}`))
	}))
	t.Cleanup(srv.Close)
	f := NewFetcherWithClient(srv.Client())
	if _, err := f.Fetch(t.Context(), srv.URL+"/client.json"); err == nil {
		t.Fatal("expected error for oversized response")
	}
}

func TestFetcher_FetchCachesSuccessfulResolution(t *testing.T) {
	hits := 0
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"client_id":"%s/client.json","client_name":"Example","redirect_uris":["http://127.0.0.1:3000/cb"]}`, srv.URL)
	}))
	t.Cleanup(srv.Close)
	f := NewFetcherWithClient(srv.Client())
	url := srv.URL + "/client.json"
	if _, err := f.Fetch(t.Context(), url); err != nil {
		t.Fatalf("unexpected error on first fetch: %v", err)
	}
	if _, err := f.Fetch(t.Context(), url); err != nil {
		t.Fatalf("unexpected error on second fetch: %v", err)
	}
	if hits != 1 {
		t.Errorf("server hit %d times, want 1 (second Fetch should hit cache)", hits)
	}
}

func TestFetcher_FetchRejectsUnsafeURLShapeWithoutNetworkCall(t *testing.T) {
	f := NewFetcherWithClient(http.DefaultClient)
	if _, err := f.Fetch(t.Context(), "http://insecure.example.com/client.json"); err == nil {
		t.Fatal("expected error for non-https client_id URL")
	}
}

func TestFetcher_RealFetcherRejectsLoopbackViaSSRFDialer(t *testing.T) {
	// NewFetcher (not NewFetcherWithClient) wires the SSRF-safe dialer; a
	// loopback target must be rejected before any request is attempted.
	f := NewFetcher()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := f.Fetch(ctx, "https://127.0.0.1:1/client.json"); err == nil {
		t.Fatal("expected error for loopback target via SSRF-safe dialer")
	}
}

// 環境にプロキシが設定されていても、非公開アドレスへ解決する宛先はプロキシの前で拒否する。
//
// プロキシを経由すると、宛先の名前解決と接続がこの transport の検査経路の外で行われ、
// SSRF の境界がまるごと迂回され得る。だから接続の前に宛先を検査することが要点になる。
//
// 観測は、記録するプロキシを環境へ置いたうえでループバック宛の取得を 1 回試み、その
// プロキシが 1 度も呼ばれないことで行う。検査せずにプロキシを使う実装ならここで
// CONNECT が届く。
//
//spec:covers EX-OAUTH2-017-02: Authorization Server は私的アドレスへ解決する宛先へ、プロキシを通しても接続しない。
func TestFetcher_RealFetcherRejectsPrivateTargetsBeforeTheProxy(t *testing.T) {
	var proxied atomic.Int64
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	for _, variable := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(variable, proxy.URL)
	}

	f := NewFetcher()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := f.Fetch(ctx, "https://127.0.0.1:1/client.json"); err == nil {
		t.Fatal("expected error for loopback target via SSRF-safe dialer")
	}
	if count := proxied.Load(); count != 0 {
		t.Fatalf("環境のプロキシへ %d 回接続した。非公開の宛先はプロキシの前で拒否しなければならない", count)
	}
}
