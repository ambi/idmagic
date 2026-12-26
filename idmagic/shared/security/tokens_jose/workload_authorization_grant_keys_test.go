package tokens_jose

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

//spec:covers REQ-WORKLOADIDENTITY-022: kid の不一致で取得し直し、再取得の間隔とキャッシュの有効期限を守る。
func TestWAGKeyResolverRefreshesForUnknownKeyAndExpiresCachedKeys(t *testing.T) {
	const uri = "https://keys.example.test/customer/jwks"
	clock := time.Unix(1_800_000_000, 0)
	payload := `{"keys":[{"kid":"first"}]}`
	status := http.StatusOK
	fetched := 0
	resolver := NewWAGKeyResolver()
	resolver.now = func() time.Time { return clock }
	resolver.client.Transport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		fetched++
		if request.URL.String() != uri || request.Method != http.MethodGet {
			t.Fatalf("unexpected JWKS request: %s %s", request.Method, request.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(payload)), Header: http.Header{}}, nil
	})
	check := func(kid string, wantSuccess bool, wantFetches int) {
		t.Helper()
		keys, err := resolver.Resolve(t.Context(), uri, kid)
		if (err == nil) != wantSuccess || (wantSuccess && !hasWAGKey(keys, kid)) || fetched != wantFetches {
			t.Fatalf("kid %q: keys = %v, err = %v, fetches = %d, want success = %v and %d fetches", kid, keys, err, fetched, wantSuccess, wantFetches)
		}
	}
	check("first", true, 1)
	check("first", true, 1)
	payload = `{"keys":[{"kid":"next"}]}`
	check("next", true, 2)
	check("first", false, 2)
	clock = clock.Add(wagKeyRetryInterval)
	check("unknown", false, 3)
	status = http.StatusServiceUnavailable
	clock = clock.Add(jwksReuse)
	check("next", false, 4)
	check("next", false, 4)
}

//spec:covers REQ-WORKLOADIDENTITY-022: 同時の取得は一件だけが外へ接続し、待つ側は自身の期限で終了できる。
func TestWAGKeyResolverCoalescesAnInFlightRequest(t *testing.T) {
	resolver := NewWAGKeyResolver()
	var fetched atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	resolver.client.Transport = roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		if fetched.Add(1) == 1 {
			close(started)
			<-release
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"keys":[{"kid":"first"}]}`))}, nil
	})
	const uri = "https://keys.example.test/jwks"
	firstResult := make(chan error, 1)
	go func() {
		_, err := resolver.Resolve(t.Context(), uri, "first")
		firstResult <- err
	}()
	<-started
	secondCtx, cancel := context.WithCancel(t.Context())
	cancel()
	_, secondErr := resolver.Resolve(secondCtx, uri, "first")
	close(release)
	if err := <-firstResult; err != nil || !errors.Is(secondErr, context.Canceled) || fetched.Load() != 1 {
		t.Fatalf("first result = %v, second result = %v, fetches = %d", err, secondErr, fetched.Load())
	}
}

//spec:covers REQ-WORKLOADIDENTITY-022: 取得先の形式、内部 IP、リダイレクトを拒否する。
func TestWAGKeyResolverRejectsUnsafeDestinations(t *testing.T) {
	resolver := NewWAGKeyResolver()
	for _, uri := range []string{"http://keys.example.test/jwks", "https://127.0.0.1/jwks", "https://[::1]/jwks"} {
		if _, err := resolver.Resolve(t.Context(), uri, "key"); err == nil {
			t.Fatalf("accepted %s", uri)
		}
	}
	redirect, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://other.example.test/jwks", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if err := resolver.client.CheckRedirect(redirect, nil); err == nil {
		t.Fatal("allowed redirect to a different JWKS URI")
	}
}
