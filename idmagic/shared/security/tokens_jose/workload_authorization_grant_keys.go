package tokens_jose

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
)

const wagKeyRetryInterval = 10 * time.Second

// WAGKeyResolver は登録済み URI の公開鍵をキャッシュする。
// WAG の kid は署名前の入力なので、同じ URI の取得をまとめ、再取得の間隔を制限する。
type WAGKeyResolver struct {
	client *http.Client
	now    func() time.Time
	mu     sync.Mutex
	cache  map[string]*wagKeyEntry
}

type wagKeyEntry struct {
	cachedJWKS
	retryAt  time.Time
	fetching chan struct{}
}

func NewWAGKeyResolver() *WAGKeyResolver {
	return &WAGKeyResolver{
		client: safehttp.NewClient(safehttp.Config{
			DialTimeout: 2 * time.Second, TLSTimeout: 2 * time.Second, RequestTimeout: 3 * time.Second,
			ValidateURL: ValidateWAGKeyURI,
		}),
		now: clock.Now, cache: make(map[string]*wagKeyEntry),
	}
}

// WithTransport は、JWKResolver.WithTransport と同じである。
func (r *WAGKeyResolver) WithTransport(wrap func(http.RoundTripper) http.RoundTripper) *WAGKeyResolver {
	r.client.Transport = wrap(r.client.Transport)
	return r
}

func ValidateWAGKeyURI(uri string) error {
	if len(uri) > 2048 || strings.Contains(uri, "#") {
		return errors.New("wag: the JWKS URI is invalid")
	}
	return ValidateJWKSURI(uri)
}

func (r *WAGKeyResolver) Resolve(ctx context.Context, uri, kid string) ([]map[string]any, error) {
	if kid == "" || len(kid) > 255 {
		return nil, ErrWAGKey
	}
	if err := ValidateWAGKeyURI(uri); err != nil {
		return nil, err
	}
	for {
		r.mu.Lock()
		entry := r.cache[uri]
		if entry == nil {
			entry = &wagKeyEntry{}
			r.cache[uri] = entry
		}
		now := r.now()
		fresh := now.Before(entry.expiresAt)
		if fresh && hasWAGKey(entry.keys, kid) {
			keys := entry.keys
			r.mu.Unlock()
			return keys, nil
		}
		if wait := entry.fetching; wait != nil {
			r.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-wait:
				continue
			}
		}
		if now.Before(entry.retryAt) {
			r.mu.Unlock()
			return nil, ErrWAGKey
		}
		entry.fetching = make(chan struct{})
		r.mu.Unlock()
		return r.fetch(ctx, entry, uri, kid, fresh)
	}
}

func (r *WAGKeyResolver) fetch(ctx context.Context, entry *wagKeyEntry, uri, kid string, refresh bool) ([]map[string]any, error) {
	document, err := readJWKS(ctx, r.client, uri)
	var keys []map[string]any
	if err == nil {
		keys, err = InlineJWKs(document)
		if len(keys) > 32 {
			err = ErrWAGKey
		}
	}
	now := r.now()
	found := err == nil && hasWAGKey(keys, kid)
	r.mu.Lock()
	if err == nil {
		entry.cachedJWKS = cachedJWKS{keys: keys, expiresAt: now.Add(jwksReuse)}
	}
	if refresh || !found {
		entry.retryAt = now.Add(wagKeyRetryInterval)
	}
	close(entry.fetching)
	entry.fetching = nil
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrWAGKey
	}
	return keys, nil
}

func hasWAGKey(keys []map[string]any, kid string) bool {
	return slices.ContainsFunc(keys, func(key map[string]any) bool { return key["kid"] == kid })
}
