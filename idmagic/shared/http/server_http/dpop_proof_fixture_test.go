package server_http_test

// DPoP の proof を作る補助である。トークンの提示の標準準拠の具体例は OAuth2 の HTTP のテストへ移したが、
// 組み立て地点に残る接続先とゲートウェイの具体例が同じ proof を使う。

import (
	stdcrypto "crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
)

// tpDPoPProofInput は DPoP proof の 1 要素だけを崩すために、証明のすべての要素を
// 呼び出し側から与えられる形にする。
type tpDPoPProofInput struct {
	htm, htu, jti, ath string
	iat                time.Time
	typ, alg           string
}

// tpDPoPKey は DPoP の鍵と、その JWK およびサムプリント (jkt) を作る。
func tpDPoPKey(t *testing.T) (*rsa.PrivateKey, map[string]any, string) {
	t.Helper()
	key := testing_rsa.Key(t)
	jwk := map[string]any{
		"kty": "RSA",
		"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(new(big.Int).SetInt64(int64(key.PublicKey.E)).Bytes()),
	}
	canonical, err := json.Marshal(map[string]any{"e": jwk["e"], "kty": jwk["kty"], "n": jwk["n"]})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canonical)
	return key, jwk, base64.RawURLEncoding.EncodeToString(sum[:])
}

func tpDPoPProof(t *testing.T, key *rsa.PrivateKey, jwk map[string]any, in tpDPoPProofInput) string {
	t.Helper()
	typ, alg := in.typ, in.alg
	if typ == "" {
		typ = "dpop+jwt"
	}
	if alg == "" {
		alg = "PS256"
	}
	header, err := json.Marshal(map[string]any{"typ": typ, "alg": alg, "jwk": jwk})
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]any{"htm": in.htm, "htu": in.htu, "jti": in.jti, "iat": in.iat.Unix()}
	if in.ath != "" {
		claims["ath"] = in.ath
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPSS(
		rand.Reader, key, stdcrypto.SHA256, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}
