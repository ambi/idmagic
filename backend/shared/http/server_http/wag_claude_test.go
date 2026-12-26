package server_http_test

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/workloadidentity"
)

//spec:covers REQ-WORKLOADIDENTITY-020, REQ-WORKLOADIDENTITY-022, REQ-WORKLOADIDENTITY-023
func TestWAGClaudeManagedAgentsExchangesAcrossKeyRotation(t *testing.T) {
	t.Parallel()
	const (
		issuer = "https://identity.example.test/issuers/iss_sample"
		uri    = "https://keys.example.test/iss_sample/jwks"
	)
	first, next := newWAGKey(t), newWAGKey(t)
	keys := wagClaudePublicKeys(t, first, "initial")
	var discovery, requests []string
	f := newWAGFixture(t, stack.WithWAGRemoteKeys(workloadidentity.WAGRemoteKeys{
		Discover: func(_ context.Context, got string) (string, error) {
			discovery = append(discovery, got)
			if got != issuer {
				return "", errors.New("metadata issuer mismatch")
			}
			return uri, nil
		},
		Resolve: func(_ context.Context, got, kid string) ([]map[string]any, error) {
			requests = append(requests, got+" "+kid)
			return keys, nil
		},
	}))
	f.setEnabled(wagRealm, true)
	f.registerResource(wagRealm)
	provider := requireWAGStatus(t, f.admin(wagRealm, http.MethodPost, wagProvidersPath, map[string]any{
		"name": "Claude Managed Agents", "issuer": issuer, "profile": "claude_managed_agents",
		"discover_jwks": true, "audience_tenant": "example-prod",
		"policies": []map[string]any{{"resource": wagResource, "scopes": []string{wagScope}, "default_scopes": []string{wagScope}}},
	}), http.StatusCreated)
	f.addPolicies(wagRealm, provider)
	if provider["jwks_uri"] != uri || !slices.Equal(discovery, []string{issuer}) {
		t.Fatalf("discovered registration = %+v; issuer requests = %v", provider, discovery)
	}

	// Claude Managed Agents の公開手順を 2026-12-13 に確認し、発行元、鍵、時刻を試験用に置き換えた。
	// https://platform.claude.com/docs/en/managed-agents/accept-workload-authorization-grants#grant-claims
	assertion := func(key *ecdsa.PrivateKey, kid, id string, alter func(map[string]any)) string {
		now := time.Now()
		claims := map[string]any{
			"iss": issuer, "sub": "wimse://identity.example.test/issuers/iss_sample/agent/agent_sample",
			"aud": []string{f.issuer(wagRealm)}, "iat": now.Unix(), "nbf": now.Add(-15 * time.Second).Unix(),
			"exp": now.Add(45 * time.Second).Unix(), "jti": id, "tenant": "iss_sample", "workspace": "wrkspc_sample",
			"agent_id": "agent_sample", "platform": "managed_agents", "scope": wagScope, "aud_tenant": "example-prod",
		}
		if alter != nil {
			alter(claims)
		}
		token, err := tokens_jose.SignJWT(key, "ES256", map[string]any{
			"typ": tokens_jose.WAGType, "kid": kid, "jku": "https://ignored.example.test/untrusted",
		}, claims)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	requireWAGStatus(t, f.exchange(wagRealm, assertion(first, "initial", "first", nil), wagResource, ""), http.StatusOK)
	keys = wagClaudePublicKeys(t, next, "rotated")
	requireWAGStatus(t, f.exchange(wagRealm, assertion(next, "rotated", "second", nil), wagResource, ""), http.StatusOK)
	requireWAGStatus(t, f.exchange(wagRealm, assertion(next, "rotated", "unknown-issuer", func(c map[string]any) {
		c["iss"] = "https://unknown.example.test/issuer"
	}), wagResource, ""), http.StatusBadRequest)
	requireWAGStatus(t, f.exchange(wagRealm, assertion(next, "rotated", "string-audience", func(c map[string]any) {
		c["aud"] = f.issuer(wagRealm)
	}), wagResource, ""), http.StatusOK)
	if !slices.Equal(requests, []string{uri + " initial", uri + " rotated", uri + " rotated"}) || !slices.Equal(discovery, []string{issuer}) {
		t.Fatalf("exchanges used unregistered addresses or repeated discovery: discovery = %v, keys = %v", discovery, requests)
	}

	for _, tc := range []struct {
		name  string
		alter func(map[string]any)
	}{
		{"wrong tenant", func(c map[string]any) { c["tenant"] = "iss_other" }},
		{"missing audience tenant", func(c map[string]any) { delete(c, "aud_tenant") }},
		{"other audience tenant", func(c map[string]any) { c["aud_tenant"] = "example-test" }},
		{"wrong platform", func(c map[string]any) { c["platform"] = "other" }},
		{"missing nbf", func(c map[string]any) { delete(c, "nbf") }},
		{"future nbf", func(c map[string]any) { c["nbf"] = c["iat"].(int64) + 15 }},
		{"expired", func(c map[string]any) { c["exp"] = c["iat"].(int64) - 1 }},
		{"46 seconds", func(c map[string]any) { c["exp"] = c["iat"].(int64) + 46 }},
		{"additional audience", func(c map[string]any) { c["aud"] = []string{f.issuer(wagRealm), "https://other.example.test"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := requireWAGStatus(t, f.exchange(wagRealm, assertion(next, "rotated", tc.name, tc.alter), wagResource, ""), http.StatusBadRequest)
			if result["error"] != "invalid_grant" || result["access_token"] != nil {
				t.Fatalf("invalid grant returned %+v", result)
			}
		})
	}
}

func wagClaudePublicKeys(t *testing.T, key *ecdsa.PrivateKey, kid string) []map[string]any {
	t.Helper()
	encoded, err := json.Marshal(jose.JSONWebKey{Key: &key.PublicKey, KeyID: kid, Algorithm: "ES256", Use: "sig"})
	if err != nil {
		t.Fatal(err)
	}
	var public map[string]any
	if err := json.Unmarshal(encoded, &public); err != nil {
		t.Fatal(err)
	}
	return []map[string]any{public}
}
