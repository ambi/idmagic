// Package verification_http は、提示されたアクセストークンと DPoP の証明を、IdMagic か別の IdP の Discovery と JWKS で
// 手元で検証する (REQ-MCPGATEWAY-018、REQ-MCPGATEWAY-025)。公開鍵と使用済みの jti だけをプロセスのメモリーに持つ。
package verification_http

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	mcpgatewaydomain "github.com/ambi/idmagic/backend/mcpgateway/internal/domain"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
)

const (
	maxDocumentBytes = 1 << 20
	// refetchInterval は、未知の鍵 ID で JWKS を取り直す最小の間隔である。
	refetchInterval = 30 * time.Second
	// replayRetention は使用済みの jti を覚える期間で、replayCapacity は覚える件数の上限である。
	replayRetention = 120 * time.Second
	replayCapacity  = 100_000
	// accessTokenAlgorithm は IdMagic がアクセストークンに使う署名の方式である。
	accessTokenAlgorithm = "PS256"
)

var (
	// ErrInvalidToken は、トークンか DPoP の証明を検証できないことを表す。401 で拒否する。
	ErrInvalidToken = errors.New("the access token is invalid")
	// ErrUnavailable は、Discovery か JWKS を取得できないか、使用済みの jti を覚えられないことを表す。503 で拒否する。
	ErrUnavailable = errors.New("token verification is unavailable")
)

// Verified は検証を通ったトークンの、判定に使う値である。
type Verified struct {
	Scopes []string
	// Principal は上限の単位の値を導くクレームである (REQ-MCPGATEWAY-021)。
	Principal mcpgatewaydomain.Principal
}

// errDiscoveryRejected は、取得した Discovery の値を使えないことを表す。
var errDiscoveryRejected = errors.New("discovery has no acceptable issuer or https jwks_uri")

// Verifier は realm か別の IdP の Discovery と JWKS でトークンを検証する。
type Verifier struct {
	// RealmURL は IdMagic の realm の URL で、External があれば設定した発行者そのものである。
	RealmURL string
	Resource string
	Client   *http.Client
	Now      func() time.Time
	// External があれば、IdMagic の条件の代わりに使う (REQ-MCPGATEWAY-025)。
	External *TokenConditions

	mu      sync.Mutex
	issuer  string
	jwksURI string
	// authorizationEndpoint と tokenEndpoint は画面へのログインだけが使う。
	authorizationEndpoint, tokenEndpoint string
	keys                                 map[string]crypto.PublicKey
	fetchedAt                            time.Time
	replay                               replayMemory
}

// Verify は Authorization の方式とトークン、DPoP の証明を検証する。proof は DPoP ヘッダーの値で、なければ空である。
func (v *Verifier) Verify(ctx context.Context, scheme, token, proof string) (Verified, error) {
	now := v.now()
	issuer, err := v.discover(ctx)
	if err != nil {
		return Verified{}, err
	}
	audience, algorithms := v.Resource, []string{accessTokenAlgorithm}
	if v.External != nil {
		audience, algorithms = v.External.Audience, v.External.Algorithms
	}
	// 空の宛先は VerifyJWT が検査を省くので、設定の漏れを許可へ倒さない。
	if audience == "" {
		return Verified{}, ErrInvalidToken
	}
	var unavailable error
	var typ string
	keyFor := func(header map[string]any) (crypto.PublicKey, error) {
		typ = tokenType(header)
		if v.External != nil {
			if !v.External.acceptsType(typ) {
				return nil, errors.New("typ is not accepted")
			}
		} else if raw, _ := header["typ"].(string); !strings.EqualFold(raw, "at+jwt") {
			return nil, errors.New("typ must be at+jwt")
		}
		kid, _ := header["kid"].(string)
		key, keyErr := v.key(ctx, kid, now)
		if errors.Is(keyErr, ErrUnavailable) {
			unavailable = keyErr
		}
		return key, keyErr
	}
	var claims map[string]any
	err = ErrInvalidToken
	// VerifyJWT は alg の一致を鍵の選択より先に確かめるので、鍵を取得して署名を検証するのは多くて一回である。
	for _, algorithm := range algorithms {
		claims, err = tokens_jose.VerifyJWT(token, algorithm, keyFor, tokens_jose.JWTExpectation{Issuer: issuer, Audience: audience, RequireExpiration: true, Now: now})
		if err == nil {
			break
		}
	}
	if unavailable != nil {
		return Verified{}, unavailable
	}
	if err != nil {
		return Verified{}, ErrInvalidToken
	}
	var external Verified
	if v.External != nil {
		var ok bool
		if external, ok = v.External.accept(typ, claims); !ok {
			return Verified{}, ErrInvalidToken
		}
	}
	jkt := ""
	if cnf, ok := claims["cnf"].(map[string]any); ok {
		jkt, _ = cnf["jkt"].(string)
	}
	dpop := strings.EqualFold(scheme, "DPoP")
	if jkt == "" {
		if dpop || proof != "" {
			return Verified{}, ErrInvalidToken
		}
	} else {
		if !dpop {
			return Verified{}, ErrInvalidToken
		}
		result, err := tokens_jose.VerifyDPoPForResource(ctx, proof, http.MethodPost, v.Resource, token, &v.replay, now)
		if errors.Is(err, tokens_jose.ErrDPoPReplayStoreUnavailable) {
			return Verified{}, ErrUnavailable
		}
		if err != nil || result == nil || result.JKT != jkt {
			return Verified{}, ErrInvalidToken
		}
	}
	if v.External != nil {
		return external, nil
	}
	scope, _ := claims["scope"].(string)
	principal := mcpgatewaydomain.Principal{}
	principal.Subject, _ = claims["sub"].(string)
	principal.ConnectionSubject = principal.Subject
	principal.ClientID, _ = claims["client_id"].(string)
	principal.Type, _ = claims["principal_type"].(string)
	principal.AgentID, _ = claims["agent_id"].(string)
	if chain, ok := claims["agent_chain"].([]any); ok {
		for _, agent := range chain {
			if id, ok := agent.(string); ok {
				principal.AgentChain = append(principal.AgentChain, id)
			}
		}
	}
	return Verified{Scopes: strings.Fields(scope), Principal: principal}, nil
}

// VerifyIDToken は接続画面への OIDC ログインで、本人の ID Token を検証する。
func (v *Verifier) VerifyIDToken(ctx context.Context, token, audience, nonce string) (string, error) {
	claims, err := v.IDTokenClaims(ctx, token, audience, nonce, "RS256")
	if err != nil {
		return "", err
	}
	if claims["token_use"] != "id_token" {
		return "", ErrInvalidToken
	}
	subject, _ := claims["sub"].(string)
	return subject, nil
}

// IDTokenClaims は ID トークンの署名、発行者、唯一の宛先、期限、nonce を検証し、クレームを返す (REQ-MCPGATEWAY-028)。
func (v *Verifier) IDTokenClaims(ctx context.Context, token, audience, nonce, algorithm string) (map[string]any, error) {
	issuer, err := v.discover(ctx)
	if err != nil {
		return nil, err
	}
	if issuer != v.RealmURL || audience == "" || nonce == "" {
		return nil, ErrInvalidToken
	}
	var unavailable error
	claims, err := tokens_jose.VerifyJWT(token, algorithm, func(header map[string]any) (crypto.PublicKey, error) {
		kid, _ := header["kid"].(string)
		key, err := v.key(ctx, kid, v.now())
		if errors.Is(err, ErrUnavailable) {
			unavailable = err
		}
		return key, err
	}, tokens_jose.JWTExpectation{Issuer: issuer, Audience: audience, RequireExpiration: true, Now: v.now()})
	if unavailable != nil {
		return nil, unavailable
	}
	if err != nil || claims["nonce"] != nonce || !onlyAudience(claims["aud"], audience) {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// onlyAudience は aud が audience だけを指すかを返す。ほかの宛先を持つ ID トークンは azp の解釈が要るので受けない。
func onlyAudience(raw any, audience string) bool {
	if list, ok := raw.([]any); ok {
		return len(list) == 1 && list[0] == audience
	}
	return raw == audience
}

// LoginEndpoints は別の IdP の Discovery から、認可とトークンのエンドポイントを返す (REQ-MCPGATEWAY-028)。
func (v *Verifier) LoginEndpoints(ctx context.Context) (authorize, token string, err error) {
	if _, err := v.discover(ctx); err != nil {
		return "", "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !strings.HasPrefix(v.authorizationEndpoint, "https://") || !strings.HasPrefix(v.tokenEndpoint, "https://") {
		return "", "", fmt.Errorf("%w: discovery has no https authorization and token endpoints", ErrUnavailable)
	}
	return v.authorizationEndpoint, v.tokenEndpoint, nil
}

// VerifySecurityEvent は IdMagic の署名した SET を、受信先を固定して検証する。
func (v *Verifier) VerifySecurityEvent(ctx context.Context, token, audience string) (map[string]any, error) {
	issuer, err := v.discover(ctx)
	if err != nil {
		return nil, err
	}
	if issuer != v.RealmURL || audience == "" {
		return nil, ErrInvalidToken
	}
	claims, err := tokens_jose.VerifyJWT(token, accessTokenAlgorithm, func(header map[string]any) (crypto.PublicKey, error) {
		if header["typ"] != "secevent+jwt" {
			return nil, ErrInvalidToken
		}
		kid, _ := header["kid"].(string)
		return v.key(ctx, kid, v.now())
	}, tokens_jose.JWTExpectation{Issuer: issuer, Audience: audience, Now: v.now()})
	if err != nil {
		return nil, err
	}
	if jti, _ := claims["jti"].(string); jti == "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (v *Verifier) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

// discover は Discovery の issuer と jwks_uri を一度だけ得る。失敗は覚えず、次の要求で取り直す。
func (v *Verifier) discover(ctx context.Context) (string, error) {
	v.mu.Lock()
	issuer := v.issuer
	v.mu.Unlock()
	if issuer != "" {
		return issuer, nil
	}
	var document struct {
		Issuer                string `json:"issuer"`
		JWKSURI               string `json:"jwks_uri"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
	}
	if err := v.getJSON(ctx, strings.TrimSuffix(v.RealmURL, "/")+"/.well-known/openid-configuration", &document); err != nil {
		return "", err
	}
	acceptable := document.Issuer != "" && acceptableJWKSURI(document.JWKSURI)
	if v.External != nil {
		// 別の IdP には、手元で開発する IdMagic のためのループバックの例外を認めない。
		acceptable = acceptable && document.Issuer == v.RealmURL && strings.HasPrefix(document.JWKSURI, "https://")
	}
	if !acceptable {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, errDiscoveryRejected)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.issuer, v.jwksURI = document.Issuer, document.JWKSURI
	v.authorizationEndpoint, v.tokenEndpoint = document.AuthorizationEndpoint, document.TokenEndpoint
	return v.issuer, nil
}

// key は鍵 ID の公開鍵を返す。覚えた鍵になければ、前の取得から 30 秒を過ぎていれば JWKS を取り直す。
func (v *Verifier) key(ctx context.Context, kid string, now time.Time) (crypto.PublicKey, error) {
	v.mu.Lock()
	key, known := v.keys[kid]
	stale := v.keys == nil || now.Sub(v.fetchedAt) >= refetchInterval
	uri := v.jwksURI
	v.mu.Unlock()
	if known {
		return key, nil
	}
	if !stale {
		return nil, errors.New("unknown key id")
	}
	var document map[string]any
	if err := v.getJSON(ctx, uri, &document); err != nil {
		return nil, err
	}
	raw, err := tokens_jose.InlineJWKs(document)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	keys := make(map[string]crypto.PublicKey, len(raw))
	for _, jwk := range raw {
		id, _ := jwk["kid"].(string)
		if use, _ := jwk["use"].(string); use != "" && use != "sig" {
			continue
		}
		if public, err := tokens_jose.PublicKeyFromJWK(jwk); err == nil {
			keys[id] = public
		}
	}
	v.mu.Lock()
	v.keys, v.fetchedAt = keys, now
	v.mu.Unlock()
	if key, ok := keys[kid]; ok {
		return key, nil
	}
	return nil, errors.New("unknown key id")
}

func (v *Verifier) getJSON(ctx context.Context, target string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := v.Client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s returned %d", ErrUnavailable, target, response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxDocumentBytes)).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}

// replayMemory は使用済みの DPoP の証明の jti を、記録から 120 秒、100000 件まで覚える。
type replayMemory struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (r *replayMemory) RecordIfNew(_ context.Context, jti string, _ int, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = map[string]time.Time{}
	}
	if at, ok := r.seen[jti]; ok && now.Sub(at) < replayRetention {
		return false, nil
	}
	if len(r.seen) >= replayCapacity {
		for id, at := range r.seen {
			if now.Sub(at) >= replayRetention {
				delete(r.seen, id)
			}
		}
		if len(r.seen) >= replayCapacity {
			return false, errors.New("too many DPoP proofs to remember")
		}
	}
	r.seen[jti] = now
	return true, nil
}

// acceptableJWKSURI は https の jwks_uri か、手元で開発する IdMagic のループバックの http の jwks_uri を受ける。
// realm_url は https に限るので、平文の鍵の取得をほかのホストへ向けさせない。
func acceptableJWKSURI(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	switch parsed.Scheme {
	case "https":
		return true
	case "http":
		host := parsed.Hostname()
		if host == "localhost" {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	}
	return false
}
