package verification_http

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
)

const resource = "https://mcp.example.test/mcp"

type realm struct {
	server     *httptest.Server
	key        *rsa.PrivateKey
	kid        atomic.Value
	discovery  atomic.Int32
	jwks       atomic.Int32
	failJWKS   atomic.Bool
	failConfig atomic.Bool
}

func newRealm(t *testing.T) *realm {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	r := &realm{key: key}
	r.kid.Store("k1")
	r.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/realms/default/.well-known/openid-configuration":
			r.discovery.Add(1)
			if r.failConfig.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"issuer": r.issuer(), "jwks_uri": r.server.URL + "/realms/default/jwks"}); err != nil {
				t.Error(err)
			}
		case "/realms/default/jwks":
			r.jwks.Add(1)
			if r.failJWKS.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
				"kty": "RSA", "kid": r.kid.Load(), "use": "sig", "alg": "PS256",
				"n": b64(r.key.N.Bytes()), "e": b64(big.NewInt(int64(r.key.E)).Bytes()),
			}}}); err != nil {
				t.Error(err)
			}
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(r.server.Close)
	return r
}

func (r *realm) issuer() string { return r.server.URL + "/realms/default" }

func (r *realm) verifier(now func() time.Time) *Verifier {
	return &Verifier{RealmURL: r.issuer(), Resource: resource, Client: r.server.Client(), Now: now}
}

func (r *realm) token(t *testing.T, header, claims map[string]any) string {
	t.Helper()
	h := map[string]any{"typ": "at+jwt", "kid": r.kid.Load()}
	maps.Copy(h, header)
	c := map[string]any{
		"iss": r.issuer(), "aud": resource, "sub": "agent", "scope": "docs.read docs.write",
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	for name, value := range claims {
		if value == nil {
			delete(c, name)
			continue
		}
		c[name] = value
	}
	token, err := tokens_jose.SignJWT(r.key, "PS256", h, c)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func b64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

//spec:covers REQ-MCPGATEWAY-018: 署名、typ、iss、aud、exp を手元で確かめ、scope の段階を判定へ渡す
func TestVerifyChecksTheAccessToken(t *testing.T) {
	r := newRealm(t)
	v := r.verifier(nil)
	verified, err := v.Verify(t.Context(), "Bearer", r.token(t, nil, nil), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(verified.Scopes) != 2 || verified.Scopes[0] != "docs.read" || verified.Scopes[1] != "docs.write" {
		t.Fatalf("scopes = %v", verified.Scopes)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := tokens_jose.SignJWT(other, "PS256", map[string]any{"typ": "at+jwt", "kid": r.kid.Load()}, map[string]any{
		"iss": r.issuer(), "aud": resource, "exp": time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	rs256, err := tokens_jose.SignJWT(r.key, "RS256", map[string]any{"typ": "at+jwt", "kid": r.kid.Load()}, map[string]any{
		"iss": r.issuer(), "aud": resource, "exp": time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{
		"other signer":   forged,
		"RS256":          rs256,
		"id token typ":   r.token(t, map[string]any{"typ": "JWT"}, nil),
		"other issuer":   r.token(t, nil, map[string]any{"iss": "https://other.example/realms/default"}),
		"other audience": r.token(t, nil, map[string]any{"aud": "https://other.example/mcp"}),
		"expired":        r.token(t, nil, map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}),
		"no expiration":  r.token(t, nil, map[string]any{"exp": nil}),
		"not yet valid":  r.token(t, nil, map[string]any{"nbf": time.Now().Add(time.Hour).Unix()}),
		"not a jwt":      "opaque",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(t.Context(), "Bearer", token, ""); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("err = %v, want invalid token", err)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-018: 未知の鍵 ID では JWKS を取り直すが、30 秒に一回までにする
func TestVerifyRefetchesKeysAtMostEveryThirtySeconds(t *testing.T) {
	r := newRealm(t)
	now := time.Now()
	v := r.verifier(func() time.Time { return now })
	if _, err := v.Verify(t.Context(), "Bearer", r.token(t, nil, nil), ""); err != nil {
		t.Fatal(err)
	}
	unknown := r.token(t, map[string]any{"kid": "rotated"}, nil)
	for range 3 {
		if _, err := v.Verify(t.Context(), "Bearer", unknown, ""); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("err = %v", err)
		}
	}
	if got := r.jwks.Load(); got != 1 {
		t.Fatalf("jwks fetched %d times within 30 seconds, want 1", got)
	}
	// 鍵を入れ替えた後は、30 秒を過ぎた最初の未知の鍵 ID で取り直して受け入れる。
	r.kid.Store("rotated")
	now = now.Add(refetchInterval)
	if _, err := v.Verify(t.Context(), "Bearer", r.token(t, nil, nil), ""); err != nil {
		t.Fatal(err)
	}
	if r.jwks.Load() != 2 || r.discovery.Load() != 1 {
		t.Fatalf("jwks=%d discovery=%d", r.jwks.Load(), r.discovery.Load())
	}
}

//spec:covers REQ-MCPGATEWAY-018: Discovery か JWKS を取得できなければ、トークンの誤りではなく利用不可として拒否する
func TestVerifyIsUnavailableWithoutDiscoveryOrKeys(t *testing.T) {
	r := newRealm(t)
	token := r.token(t, nil, nil)
	r.failConfig.Store(true)
	if _, err := r.verifier(nil).Verify(t.Context(), "Bearer", token, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("discovery failure: err = %v", err)
	}
	r.failConfig.Store(false)
	r.failJWKS.Store(true)
	if _, err := r.verifier(nil).Verify(t.Context(), "Bearer", token, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("jwks failure: err = %v", err)
	}
}

type proofKey struct {
	key *ecdsa.PrivateKey
	jwk map[string]any
	jkt string
}

func newProofKey(t *testing.T) proofKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	x, y := b64(key.X.FillBytes(make([]byte, 32))), b64(key.Y.FillBytes(make([]byte, 32)))
	// RFC 7638 の正規形は、必須のメンバーを辞書順に並べた空白のない JSON である。
	sum := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"` + x + `","y":"` + y + `"}`))
	return proofKey{key: key, jwk: map[string]any{"kty": "EC", "crv": "P-256", "x": x, "y": y}, jkt: b64(sum[:])}
}

func (p proofKey) proof(t *testing.T, token, htm, htu, jti string, iat time.Time) string {
	t.Helper()
	proof, err := tokens_jose.SignJWT(p.key, "ES256", map[string]any{"typ": "dpop+jwt", "jwk": p.jwk}, map[string]any{
		"htm": htm, "htu": htu, "jti": jti, "iat": iat.Unix(), "ath": tokens_jose.AccessTokenHash(token),
	})
	if err != nil {
		t.Fatal(err)
	}
	return proof
}

//spec:covers REQ-MCPGATEWAY-018: cnf.jkt を持つトークンは DPoP の方式と、鍵、メソッド、URL、ath の合う未使用の証明だけを受け入れる
func TestVerifyBindsSenderConstrainedTokens(t *testing.T) {
	r := newRealm(t)
	holder := newProofKey(t)
	now := time.Now()
	v := r.verifier(func() time.Time { return now })
	bound := r.token(t, nil, map[string]any{"cnf": map[string]any{"jkt": holder.jkt}})
	good := holder.proof(t, bound, http.MethodPost, resource, "jti-1", now)
	if _, err := v.Verify(t.Context(), "DPoP", bound, good); err != nil {
		t.Fatal(err)
	}
	plain := r.token(t, nil, nil)
	for name, attempt := range map[string]struct{ scheme, token, proof string }{
		"replayed proof":          {"DPoP", bound, good},
		"bearer scheme":           {"Bearer", bound, holder.proof(t, bound, http.MethodPost, resource, "jti-2", now)},
		"missing proof":           {"DPoP", bound, ""},
		"other key":               {"DPoP", bound, newProofKey(t).proof(t, bound, http.MethodPost, resource, "jti-3", now)},
		"other method":            {"DPoP", bound, holder.proof(t, bound, http.MethodGet, resource, "jti-4", now)},
		"other url":               {"DPoP", bound, holder.proof(t, bound, http.MethodPost, "https://other.example/mcp", "jti-5", now)},
		"stale proof":             {"DPoP", bound, holder.proof(t, bound, http.MethodPost, resource, "jti-6", now.Add(-time.Hour))},
		"proof for other token":   {"DPoP", bound, holder.proof(t, plain, http.MethodPost, resource, "jti-7", now)},
		"DPoP scheme, no cnf":     {"DPoP", plain, holder.proof(t, plain, http.MethodPost, resource, "jti-8", now)},
		"bearer with stray proof": {"Bearer", plain, holder.proof(t, plain, http.MethodPost, resource, "jti-9", now)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(t.Context(), attempt.scheme, attempt.token, attempt.proof); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("err = %v, want invalid token", err)
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-018: 使用済みの jti は 120 秒覚え、上限の件数を超えて覚えられなければ利用不可にする
func TestReplayMemoryKeepsProofsForTheRetention(t *testing.T) {
	var memory replayMemory
	now := time.Now()
	if fresh, err := memory.RecordIfNew(t.Context(), "a", 0, now); !fresh || err != nil {
		t.Fatalf("fresh=%v err=%v", fresh, err)
	}
	if fresh, _ := memory.RecordIfNew(t.Context(), "a", 0, now.Add(replayRetention-time.Second)); fresh {
		t.Fatal("accepted a replay within the retention")
	}
	if fresh, _ := memory.RecordIfNew(t.Context(), "a", 0, now.Add(replayRetention)); !fresh {
		t.Fatal("rejected a jti after the retention")
	}
	full := replayMemory{seen: make(map[string]time.Time, replayCapacity)}
	for i := range replayCapacity {
		full.seen[big.NewInt(int64(i)).String()] = now
	}
	if _, err := full.RecordIfNew(t.Context(), "new", 0, now.Add(time.Second)); err == nil {
		t.Fatal("remembered beyond the capacity")
	}
	if fresh, err := full.RecordIfNew(t.Context(), "new", 0, now.Add(replayRetention)); !fresh || err != nil {
		t.Fatalf("expired entries were not dropped: fresh=%v err=%v", fresh, err)
	}
}

func TestAcceptableJWKSURI(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://id.example/realms/default/jwks":    true,
		"http://localhost:8080/realms/default/jwks": true,
		"http://127.0.0.1:8080/jwks":                true,
		"http://[::1]:8080/jwks":                    true,
		"http://id.example/jwks":                    false,
		"https://user@id.example/jwks":              false,
		"file:///etc/keys":                          false,
		"":                                          false,
	} {
		if got := acceptableJWKSURI(raw); got != want {
			t.Errorf("%q: got %v, want %v", raw, got, want)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-021: 上限の単位の値を導くクレームを、検証したトークンから渡すこと
func TestVerifyPassesThePrincipalClaims(t *testing.T) {
	r := newRealm(t)
	token := r.token(t, nil, map[string]any{"sub": "u1", "agent_chain": []string{"a1", "a2"}})
	verified, err := r.verifier(nil).Verify(t.Context(), "Bearer", token, "")
	if err != nil {
		t.Fatal(err)
	}
	if p := verified.Principal; p.Subject != "u1" || p.Type != "" || !slices.Equal(p.AgentChain, []string{"a1", "a2"}) {
		t.Fatalf("principal = %+v", p)
	}
	token = r.token(t, nil, map[string]any{"sub": "client", "principal_type": "agent", "agent_id": "a9"})
	verified, err = r.verifier(nil).Verify(t.Context(), "Bearer", token, "")
	if err != nil {
		t.Fatal(err)
	}
	if p := verified.Principal; p.Type != "agent" || p.AgentID != "a9" || p.LimitSubject().AgentID != "a9" {
		t.Fatalf("principal = %+v", p)
	}
}
