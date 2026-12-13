package tokens_jose

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"
)

//spec:covers REQ-WORKLOADIDENTITY-021
func TestWorkloadAuthorizationGrantVerifiesTheRegisteredSigningKey(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	issuer := "https://workloads.example.test/issuers/first"
	audience := "https://login.example.test/tenant"
	key := generateWAGTestKey(t)
	otherKey := generateWAGTestKey(t)
	registeredKey := wagTestJWK(key)

	for _, tc := range []struct {
		name     string
		key      *ecdsa.PrivateKey
		typ      string
		alter    func(map[string]any)
		accepted bool
	}{
		{name: "valid", key: key, typ: "oauth-wag+jwt", accepted: true},
		{name: "string audience", key: key, typ: "oauth-wag+jwt", accepted: true, alter: func(claims map[string]any) { claims["aud"] = audience }},
		{name: "other signing key", key: otherKey, typ: "oauth-wag+jwt"},
		{name: "other type", key: key, typ: "oauth-id-jag+jwt"},
		{name: "other issuer", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["iss"] = issuer + "-other" }},
		{name: "other audience", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["aud"] = audience + "-other" }},
		{name: "two audiences", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["aud"] = []string{audience, audience + "-other"} }},
		{name: "expired", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["exp"] = now.Unix() }},
		{name: "not yet valid", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["nbf"] = now.Add(time.Second).Unix() }},
		{name: "issued in future", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["iat"] = now.Add(6 * time.Second).Unix() }},
		{name: "excessive lifetime", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { claims["exp"] = now.Add(301 * time.Second).Unix() }},
		{name: "no jti", key: key, typ: "oauth-wag+jwt", alter: func(claims map[string]any) { delete(claims, "jti") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := map[string]any{
				"iss": issuer, "sub": "workload/one", "aud": []string{audience}, "jti": "jti-one",
				"iat": now.Add(-time.Second).Unix(), "exp": now.Add(44 * time.Second).Unix(),
				"workspace": "engineering",
			}
			if tc.alter != nil {
				tc.alter(claims)
			}
			token, err := SignJWT(tc.key, "ES256", map[string]any{"typ": tc.typ, "kid": "local-test"}, claims)
			if err != nil {
				t.Fatal(err)
			}
			assertion, err := ReadWAGAssertion(token)
			if err != nil {
				if tc.accepted {
					t.Fatalf("ReadWAGAssertion: %v", err)
				}
				return
			}
			result, err := assertion.Verify([]map[string]any{registeredKey}, issuer, audience, now)
			if !tc.accepted {
				if err == nil || result != nil {
					t.Fatalf("result = %+v, err = %v; rejected assertions must not return claims", result, err)
				}
				return
			}
			if err != nil || result == nil {
				t.Fatalf("Verify result = %+v, err = %v; want verified claims", result, err)
			}
			if result.Subject != "workload/one" || result.JTI != "jti-one" || result.StringClaims["workspace"] != "engineering" {
				t.Fatalf("unexpected verified result: %+v", result)
			}
		})
	}
}

func generateWAGTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func wagTestJWK(key *ecdsa.PrivateKey) map[string]any {
	return map[string]any{
		"kty": "EC", "crv": "P-256", "kid": "local-test", "alg": "ES256", "use": "sig",
		"x": base64.RawURLEncoding.EncodeToString(key.X.FillBytes(make([]byte, 32))),
		"y": base64.RawURLEncoding.EncodeToString(key.Y.FillBytes(make([]byte, 32))),
	}
}
