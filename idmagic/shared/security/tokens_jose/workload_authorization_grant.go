package tokens_jose

import (
	"bytes"
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	WAGType      = "oauth-wag+jwt"
	maxWAGBytes  = 16 * 1024
	maxWAGTTL    = 300 * time.Second
	wagClockSkew = 5 * time.Second
)

var (
	ErrWAGMalformed = errors.New("wag: malformed assertion")
	ErrWAGKey       = errors.New("wag: signing key unavailable or invalid")
	ErrWAGSignature = errors.New("wag: invalid signature")
	ErrWAGIssuer    = errors.New("wag: issuer mismatch")
	ErrWAGAudience  = errors.New("wag: audience mismatch")
	ErrWAGTime      = errors.New("wag: invalid assertion time")
)

// UnverifiedWAG は登録を探すための値だけを署名の検証前に公開する。
type UnverifiedWAG struct {
	parts  []string
	header map[string]json.RawMessage
	claims map[string]json.RawMessage
}

type VerifiedWAG struct {
	Subject      string
	JTI          string
	ExpiresAt    time.Time
	StringClaims map[string]string
}

// IsWAGAssertion は保護ヘッダーを読んで専用の処理へ振り分ける。署名の検証は行わない。
func IsWAGAssertion(token string) bool {
	if len(token) > maxWAGBytes {
		return false
	}
	header, _, found := strings.Cut(token, ".")
	if !found {
		return false
	}
	object, err := readWAGObject(header)
	return err == nil && wagString(object["typ"]) == WAGType
}

func ReadWAGAssertion(token string) (UnverifiedWAG, error) {
	if len(token) > maxWAGBytes {
		return UnverifiedWAG{}, ErrWAGMalformed
	}
	parts := strings.SplitN(token, ".", 4)
	if len(parts) != 3 || parts[2] == "" {
		return UnverifiedWAG{}, ErrWAGMalformed
	}
	header, err := readWAGObject(parts[0])
	if err != nil || wagString(header["typ"]) != WAGType || header["crit"] != nil || header["b64"] != nil {
		return UnverifiedWAG{}, ErrWAGMalformed
	}
	claims, err := readWAGObject(parts[1])
	if err != nil || wagString(claims["iss"]) == "" {
		return UnverifiedWAG{}, ErrWAGMalformed
	}
	return UnverifiedWAG{parts: parts, header: header, claims: claims}, nil
}

func (a UnverifiedWAG) Issuer() string { return wagString(a.claims["iss"]) }

func (a UnverifiedWAG) KeyID() string { return wagString(a.header["kid"]) }

func (a UnverifiedWAG) MatchesRoutingClaim(name, expected string) bool {
	return expected != "" && wagString(a.claims[name]) == expected
}

func (a UnverifiedWAG) Verify(keys []map[string]any, issuer, audience string, now time.Time) (*VerifiedWAG, error) {
	return a.verify(keys, issuer, audience, now, maxWAGTTL, false)
}

func (a UnverifiedWAG) VerifyClaudeManagedAgents(keys []map[string]any, issuer, audience string, now time.Time) (*VerifiedWAG, error) {
	if wagString(a.header["alg"]) != "ES256" {
		return nil, ErrWAGKey
	}
	return a.verify(keys, issuer, audience, now, 45*time.Second, true)
}

func (a UnverifiedWAG) verify(keys []map[string]any, issuer, audience string, now time.Time, maxTTL time.Duration, requireNotBefore bool) (*VerifiedWAG, error) {
	alg := wagString(a.header["alg"])
	key, err := selectWAGKey(keys, a.KeyID(), alg)
	if err != nil {
		return nil, err
	}
	if err := verifyJWTSignature(a.parts, alg, key); err != nil {
		return nil, ErrWAGSignature
	}
	if issuer == "" || a.Issuer() != issuer {
		return nil, ErrWAGIssuer
	}
	if audience == "" || !wagAudienceMatches(a.claims["aud"], audience) {
		return nil, ErrWAGAudience
	}
	sub := wagString(a.claims["sub"])
	jti := wagString(a.claims["jti"])
	if strings.TrimSpace(sub) == "" || len(sub) > 2048 || strings.TrimSpace(jti) == "" || len(jti) > 256 {
		return nil, ErrWAGMalformed
	}
	if a.claims["scope"] != nil && wagString(a.claims["scope"]) == "" {
		return nil, ErrWAGMalformed
	}
	exp, ok := wagNumericDate(a.claims["exp"])
	iat, validIssuedAt := wagNumericDate(a.claims["iat"])
	if !ok || !validIssuedAt || !now.Before(exp) || exp.Sub(iat) <= 0 || exp.Sub(iat) > maxTTL || iat.After(now.Add(wagClockSkew)) {
		return nil, ErrWAGTime
	}
	if claim := a.claims["nbf"]; claim != nil {
		nbf, ok := wagNumericDate(claim)
		if !ok || now.Before(nbf) {
			return nil, ErrWAGTime
		}
	} else if requireNotBefore {
		return nil, ErrWAGTime
	}
	claims := make(map[string]string)
	for name, value := range a.claims {
		if s := wagString(value); s != "" {
			claims[name] = s
		}
	}
	return &VerifiedWAG{Subject: sub, JTI: jti, ExpiresAt: exp, StringClaims: claims}, nil
}

// ValidateWAGKeys は署名に使える公開鍵だけを受け入れ、kid の重複を拒否する。
func ValidateWAGKeys(keys []map[string]any) error {
	if len(keys) == 0 || len(keys) > 32 {
		return ErrWAGKey
	}
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		kid, _ := key["kid"].(string)
		alg, _ := key["alg"].(string)
		if kid == "" || len(kid) > 255 || !wagKeyAllowsAlgorithm(key, alg) {
			return ErrWAGKey
		}
		if _, duplicate := seen[kid]; duplicate {
			return ErrWAGKey
		}
		if _, err := ValidatePublicSigningJWK(key); err != nil {
			return ErrWAGKey
		}
		seen[kid] = struct{}{}
	}
	return nil
}

func selectWAGKey(keys []map[string]any, kid, alg string) (crypto.PublicKey, error) {
	if kid == "" {
		return nil, ErrWAGKey
	}
	var selected map[string]any
	for _, key := range keys {
		if key["kid"] != kid {
			continue
		}
		if selected != nil || !wagKeyAllowsAlgorithm(key, alg) {
			return nil, ErrWAGKey
		}
		selected = key
	}
	if selected == nil {
		return nil, ErrWAGKey
	}
	if _, err := ValidatePublicSigningJWK(selected); err != nil {
		return nil, ErrWAGKey
	}
	return publicKeyFromJWK(selected)
}

func wagKeyAllowsAlgorithm(key map[string]any, alg string) bool {
	if key["alg"] != alg || (key["use"] != nil && key["use"] != "sig") {
		return false
	}
	if operations, ok := key["key_ops"]; ok {
		encoded, err := json.Marshal(operations)
		var names []string
		if err != nil || json.Unmarshal(encoded, &names) != nil || !slices.Equal(names, []string{"verify"}) {
			return false
		}
	}
	return (alg == "ES256" && key["kty"] == "EC") || ((alg == "RS256" || alg == "PS256") && key["kty"] == "RSA")
}

func wagAudienceMatches(raw json.RawMessage, expected string) bool {
	if wagString(raw) == expected {
		return true
	}
	var audience []string
	return json.Unmarshal(raw, &audience) == nil && len(audience) == 1 && audience[0] == expected
}

func wagNumericDate(raw json.RawMessage) (time.Time, bool) {
	var seconds int64
	if json.Unmarshal(raw, &seconds) != nil || seconds <= 0 {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0), true
}

func wagString(raw json.RawMessage) string {
	var result string
	if json.Unmarshal(raw, &result) != nil {
		return ""
	}
	return result
}

func readWAGObject(segment string) (map[string]json.RawMessage, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil || !utf8.Valid(decoded) {
		return nil, ErrWAGMalformed
	}
	decoder := json.NewDecoder(bytes.NewReader(decoded))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		return nil, ErrWAGMalformed
	}
	object := make(map[string]json.RawMessage)
	for decoder.More() {
		member, err := decoder.Token()
		name, ok := member.(string)
		if err != nil || !ok || object[name] != nil {
			return nil, ErrWAGMalformed
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, ErrWAGMalformed
		}
		object[name] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, ErrWAGMalformed
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrWAGMalformed
	}
	return object, nil
}
