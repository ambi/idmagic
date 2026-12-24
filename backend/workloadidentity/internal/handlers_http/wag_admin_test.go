package handlers_http_test

// WAG の発行元の管理 API を、WorkloadIdentity の経路だけで確かめる。登録した発行元による
// アクセストークンの交換は OAuth2 と結線するので、組み立て地点のテストが確かめる。

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/workloadidentity"
	workloadmemory "github.com/ambi/idmagic/backend/workloadidentity/internal/db_memory"
)

const (
	wagResource      = "https://mcp.example.test/mcp"
	wagScope         = "tools:read"
	wagProvidersPath = "/api/admin/v1/workload-identity/wag-providers"
)

// wagAdmin は、管理者のログインセッションで WAG の管理 API を呼び、想定した状態コードの本文を返す。
type wagAdmin func(t *testing.T, method, path string, value any, want int) map[string]any

func newWAGAdmin(t *testing.T, keys workloadidentity.WAGRemoteKeys) wagAdmin {
	t.Helper()
	e := newWorkloadIdentityModuleHandler(t, workloadidentity.Module{
		TrustBundleRepo: workloadmemory.NewWorkloadTrustBundleRepository(),
		BindingRepo:     workloadmemory.NewAgentWorkloadBindingRepository(),
		WAGRepo:         workloadmemory.NewWAGRepository(),
		WAGRemoteKeys:   keys,
	})
	csrf, cookie := browserCSRF()
	return func(t *testing.T, method, path string, value any, want int) map[string]any {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(method, "/realms/default"+path, bytes.NewReader(data))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://idp.test")
		request.Header.Set(support.CSRFHeader, csrf)
		request.Header.Set("X-Demo-Sub", "admin")
		request.AddCookie(cookie)
		recorder := httptest.NewRecorder()
		e.ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Fatalf("%s %s: status = %d, want %d; body = %s", method, path, recorder.Code, want, recorder.Body)
		}
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
}

//spec:covers REQ-WORKLOADIDENTITY-020: 外部の JWKS URI を登録と更新で保存し、取得元の重複、欠落、Discovery の失敗を拒否する。
func TestWAGAdminSavesRemoteKeySource(t *testing.T) {
	t.Parallel()
	admin := newWAGAdmin(t, workloadidentity.WAGRemoteKeys{
		Discover: func(context.Context, string) (string, error) { return "", errors.New("metadata issuer mismatch") },
	})
	const uri = "https://keys.example.test/tenant/jwks"
	registration := func(source map[string]any) map[string]any {
		value := map[string]any{
			"name": "Remote WAG keys", "issuer": "https://identity.example.test/issuers/iss_sample", "profile": "claude_managed_agents",
			"policies": []map[string]any{{"resource": wagResource, "scopes": []string{wagScope}}},
		}
		maps.Copy(value, source)
		return value
	}
	provider := admin(t, http.MethodPost, wagProvidersPath, registration(map[string]any{"jwks_uri": uri}), http.StatusCreated)
	path := wagProvidersPath + "/" + provider["id"].(string)
	read := admin(t, http.MethodGet, path, nil, http.StatusOK)
	if read["jwks_uri"] != uri || read["profile"] != "claude_managed_agents" {
		t.Fatalf("remote registration = %+v", read)
	}
	const rotatedURI = "https://keys.example.test/tenant/rotated"
	updated := admin(t, http.MethodPatch, path, map[string]any{"jwks_uri": rotatedURI}, http.StatusOK)
	if updated["jwks_uri"] != rotatedURI {
		t.Fatalf("updated registration = %+v", updated)
	}

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   map[string]any
	}{
		{"missing key source", http.MethodPost, wagProvidersPath, registration(nil)},
		{"inline and remote keys", http.MethodPost, wagProvidersPath, registration(map[string]any{"jwks_uri": uri, "jwks": map[string]any{"keys": []any{}}})},
		{"remote and discovered keys", http.MethodPost, wagProvidersPath, registration(map[string]any{"jwks_uri": uri, "discover_jwks": true})},
		{"discovery set to false", http.MethodPost, wagProvidersPath, registration(map[string]any{"discover_jwks": false})},
		{"failed discovery", http.MethodPost, wagProvidersPath, registration(map[string]any{"discover_jwks": true})},
		{"insecure key URI", http.MethodPost, wagProvidersPath, registration(map[string]any{"jwks_uri": "http://keys.example.test/jwks"})},
		{"failed discovery on update", http.MethodPatch, path, map[string]any{"discover_jwks": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refusal := admin(t, tc.method, tc.path, tc.body, http.StatusBadRequest)
			if typ, _ := refusal["type"].(string); !strings.HasSuffix(typ, ":invalid_request") {
				t.Fatalf("refusal = %+v", refusal)
			}
		})
	}
	if read := admin(t, http.MethodGet, path, nil, http.StatusOK); read["jwks_uri"] != rotatedURI {
		t.Fatalf("refused update changed the registration: %+v", read)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-020: 発行ポリシーの ID は更新で保たれ、登録時の指定、未知と重複の ID を 400 で拒否し、除いた ID を再び使わない
func TestWAGProviderKeepsPolicyIDsAcrossUpdates(t *testing.T) {
	t.Parallel()
	admin := newWAGAdmin(t, workloadidentity.WAGRemoteKeys{})
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "local-test", Algorithm: "ES256", Use: "sig"}}}
	provider := admin(t, http.MethodPost, wagProvidersPath, map[string]any{
		"name": "WAG test provider", "issuer": "https://workloads.example.test", "jwks": keys,
		"policies": []map[string]any{{"resource": wagResource, "scopes": []string{wagScope}}},
	}, http.StatusCreated)
	path := wagProvidersPath + "/" + provider["id"].(string)
	original := admin(t, http.MethodGet, path, nil, http.StatusOK)["policies"].([]any)[0].(map[string]any)
	kept := original["id"].(string)
	policy := func(id string) map[string]any {
		value := map[string]any{"resource": wagResource, "scopes": []string{wagScope}}
		if id != "" {
			value["id"] = id
		}
		return value
	}
	updated := admin(t, http.MethodPatch, path, map[string]any{"policies": []any{policy(kept), policy("")}}, http.StatusOK)
	policies := updated["policies"].([]any)
	added := policies[1].(map[string]any)["id"].(string)
	if policies[0].(map[string]any)["id"] != kept || added == "" || added == kept {
		t.Fatalf("policies after update: %+v", policies)
	}
	for name, body := range map[string]map[string]any{
		"unknown":   {"policies": []any{policy("not-a-policy-of-this-provider")}},
		"duplicate": {"policies": []any{policy(kept), policy(kept)}},
	} {
		if refusal := admin(t, http.MethodPatch, path, body, http.StatusBadRequest); refusal["type"] != "urn:idmagic:error:invalid_request" {
			t.Fatalf("%s: %+v", name, refusal)
		}
	}
	admin(t, http.MethodPatch, path, map[string]any{"policies": []any{policy(added)}}, http.StatusOK)
	admin(t, http.MethodPatch, path, map[string]any{"policies": []any{policy(kept)}}, http.StatusBadRequest)
	created := map[string]any{
		"name": "With an id", "issuer": "https://other-workloads.example.test", "jwks": keys, "policies": []any{policy(added)},
	}
	if refusal := admin(t, http.MethodPost, wagProvidersPath, created, http.StatusBadRequest); refusal["type"] != "urn:idmagic:error:invalid_request" {
		t.Fatalf("an id on creation: %+v", refusal)
	}
}
