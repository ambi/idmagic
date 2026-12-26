package discovery_http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

//spec:covers REQ-OAUTH2-137: 平文の HTTP は、手元の開発でだけ、接続時のアドレスがループバックの宛先へ送り、リダイレクトを追わない。
func TestFetcherSendsPlainHTTPOnlyToLoopbackInDevelopment(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	defer server.Close()
	get := func(fetcher *Fetcher, target string) (int, error) {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		status, _, err := fetcher.Do(request, 64)
		return status, err
	}
	production := NewFetcher(nil)
	if _, err := get(production, server.URL); !errors.Is(err, errPlainHTTP) || hits != 0 {
		t.Fatalf("production: err=%v hits=%d", err, hits)
	}
	development := production.AllowLoopbackHTTP()
	if status, err := get(development, server.URL); err != nil || status != http.StatusFound || hits != 1 {
		t.Fatalf("development: status=%d err=%v hits=%d", status, err, hits)
	}
	if _, err := get(development, "http://192.0.2.1/"); !errors.Is(err, errNotLoopback) {
		t.Fatalf("non-loopback address: err=%v", err)
	}
}

//spec:covers REQ-OAUTH2-137: 取得は非公開アドレスへ接続せず、リダイレクトを追わず、上限を超えた本文を失敗にする。
func TestFetcherRejectsUnsafeDestinationsAndResponses(t *testing.T) {
	redirected := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/target", http.StatusFound)
		case "/target":
			redirected = true
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", 65)))
		case "/exact":
			_, _ = w.Write([]byte(strings.Repeat("x", 64)))
		}
	}))
	defer server.Close()
	ctx := context.Background()

	production := NewFetcher(nil)
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/exact", http.NoBody)
	// 証明書の検証より前に、接続の時点で宛先のアドレスを拒否することを確かめる。
	if _, _, err := production.Do(request, 64); err == nil || !strings.Contains(err.Error(), "non-public address") {
		t.Fatalf("loopback destination: err=%v; want a refusal of the non-public address", err)
	}

	fetcher := NewFetcher(server.Client())
	request, _ = http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/redirect", http.NoBody)
	status, _, err := fetcher.Do(request, 64)
	if err != nil || status != http.StatusFound || redirected {
		t.Fatalf("redirect: status=%d err=%v followed=%v", status, err, redirected)
	}

	request, _ = http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/large", http.NoBody)
	if _, _, err := fetcher.Do(request, 64); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("oversized body: err=%v", err)
	}
	request, _ = http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/exact", http.NoBody)
	if status, body, err := fetcher.Do(request, 64); err != nil || status != http.StatusOK || len(body) != 64 {
		t.Fatalf("body at the limit: status=%d len=%d err=%v", status, len(body), err)
	}
}
