package handlers_http_test

// WAG の発行元の管理 API を、WorkloadIdentity の経路だけで確かめる。登録した発行元による
// アクセストークンの交換は OAuth2 と結線するので、組み立て地点のテストが確かめる。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/workloadidentity"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/db_postgres"
)

const (
	wagProvidersPath = "/api/admin/v1/workload-identity/wag-providers"
	wagLinksPath     = "/api/admin/v1/workload-identity/wag-agent-links"
)

// wagAdmin は、管理者のログインセッションで WAG の管理 API を呼び、想定した状態コードの本文を返す。
type wagAdmin func(t *testing.T, method, path string, value any, want int) map[string]any

func newWAGAdmin(t *testing.T, keys workloadidentity.WAGRemoteKeys, sinks ...func(spec.DomainEvent)) wagAdmin {
	t.Helper()
	e := newWorkloadIdentityModuleHandler(t, workloadidentity.Module{
		TrustBundleRepo: &db_postgres.WorkloadTrustBundleRepository{Pool: rows.Isolated(t)},
		BindingRepo:     &db_postgres.AgentWorkloadBindingRepository{Pool: rows.Isolated(t)},
		WAGRepo:         &db_postgres.WAGRepository{Pool: rows.Isolated(t)},
		WAGRemoteKeys:   keys,
	}, sinks...)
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
		request.Header.Set("X-Demo-Sub", rows.ID("admin"))
		request.AddCookie(cookie)
		recorder := httptest.NewRecorder()
		e.ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Fatalf("%s %s: status = %d, want %d; body = %s", method, path, recorder.Code, want, recorder.Body)
		}
		var body map[string]any
		if recorder.Code == http.StatusNoContent {
			return body
		}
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
		}
		maps.Copy(value, source)
		return value
	}
	provider := admin(t, http.MethodPost, wagProvidersPath, registration(map[string]any{"jwks_uri": uri}), http.StatusCreated)
	path := wagProvidersPath + "/" + provider["id"].(string)
	read := admin(t, http.MethodGet, path, nil, http.StatusOK)
	if read["jwks_uri"] != uri || read["profile"] != "claude_managed_agents" || read["identity_claim"] != "agent_id" {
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
		{"another identity claim for Claude", http.MethodPost, wagProvidersPath, registration(map[string]any{"jwks_uri": uri, "identity_claim": "sub"})},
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

//spec:covers REQ-WORKLOADIDENTITY-028: 対応付けを追加、一覧、更新、削除でき、不正な対象、重複、存在しない発行元と Agent と対応付けを拒否し、変更をイベントに残す
func TestWAGAgentLinkAdministration(t *testing.T) {
	t.Parallel()
	var events []spec.DomainEvent
	admin := newWAGAdmin(t, workloadidentity.WAGRemoteKeys{}, func(e spec.DomainEvent) { events = append(events, e) })
	provider := admin(t, http.MethodPost, wagProvidersPath, map[string]any{
		"name": "WAG links", "issuer": "https://links.example.test", "jwks_uri": "https://keys.example.test/jwks",
	}, http.StatusCreated)
	if provider["identity_claim"] != "sub" {
		t.Fatalf("default identity claim = %+v", provider)
	}
	providerID := provider["id"].(string)
	input := func(changes map[string]any) map[string]any {
		value := map[string]any{"provider_id": providerID, "agent_id": rows.ID("agent-1")}
		maps.Copy(value, changes)
		return value
	}
	individual := admin(t, http.MethodPost, wagLinksPath, input(map[string]any{"subject": "worker-1"}), http.StatusCreated)
	if _, found := individual["claims"]; found || individual["subject"] != "worker-1" || individual["agent_id"] != rows.ID("agent-1") || individual["enabled"] != true {
		t.Fatalf("individual link = %+v", individual)
	}
	everyone := admin(t, http.MethodPost, wagLinksPath, input(map[string]any{"claims": []any{}}), http.StatusCreated)
	if claims, ok := everyone["claims"].([]any); !ok || len(claims) != 0 || everyone["subject"] != nil {
		t.Fatalf("link for the whole provider = %+v", everyone)
	}
	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   map[string]any
		status int
		code   string
	}{
		{"no target", http.MethodPost, wagLinksPath, input(nil), 400, "invalid_request"},
		{"both targets", http.MethodPost, wagLinksPath, input(map[string]any{"subject": "w", "claims": []any{}}), 400, "invalid_request"},
		{"nickname condition", http.MethodPost, wagLinksPath, input(map[string]any{"claims": []any{map[string]any{"name": "nickname", "value": "w"}}}), 400, "invalid_request"},
		{"duplicate subject", http.MethodPost, wagLinksPath, input(map[string]any{"subject": "worker-1"}), 409, "wag_agent_link_conflict"},
		{"duplicate condition", http.MethodPost, wagLinksPath, input(map[string]any{"claims": []any{}}), 409, "wag_agent_link_conflict"},
		{"unknown provider", http.MethodPost, wagLinksPath, input(map[string]any{"provider_id": "unknown", "subject": "w"}), 404, "wag_provider_not_found"},
		{"unknown agent", http.MethodPost, wagLinksPath, input(map[string]any{"agent_id": "unknown", "subject": "w"}), 422, "wag_agent_link_agent_not_found"},
		{"empty update", http.MethodPatch, wagLinksPath + "/" + individual["id"].(string), map[string]any{}, 400, "invalid_request"},
		{"update to an unknown agent", http.MethodPatch, wagLinksPath + "/" + individual["id"].(string), map[string]any{"agent_id": "unknown"}, 422, "wag_agent_link_agent_not_found"},
		{"update a missing link", http.MethodPatch, wagLinksPath + "/unknown", map[string]any{"enabled": false}, 404, "wag_agent_link_not_found"},
		{"delete a missing link", http.MethodDelete, wagLinksPath + "/unknown", nil, 404, "wag_agent_link_not_found"},
	} {
		if refusal := admin(t, tc.method, tc.path, tc.body, tc.status); refusal["type"] != "urn:idmagic:error:"+tc.code {
			t.Fatalf("%s: %+v", tc.name, refusal)
		}
	}
	updated := admin(t, http.MethodPatch, wagLinksPath+"/"+individual["id"].(string), map[string]any{"enabled": false}, http.StatusOK)
	if updated["enabled"] != false || updated["agent_id"] != rows.ID("agent-1") || updated["subject"] != "worker-1" {
		t.Fatalf("disabled link = %+v", updated)
	}
	admin(t, http.MethodDelete, wagLinksPath+"/"+everyone["id"].(string), nil, http.StatusNoContent)
	for query, want := range map[string]int{"": 1, "?provider_id=" + providerID: 1, "?agent_id=" + rows.ID("agent-1"): 1, "?agent_id=other": 0} {
		if links := admin(t, http.MethodGet, wagLinksPath+query, nil, http.StatusOK)["agent_links"].([]any); len(links) != want {
			t.Fatalf("list %q = %+v", query, links)
		}
	}
	var types []string
	for _, event := range events {
		types = append(types, event.EventType())
	}
	if want := []string{"WAGAgentLinkCreated", "WAGAgentLinkCreated", "WAGAgentLinkUpdated", "WAGAgentLinkDeleted"}; !slices.Equal(types, want) {
		t.Fatalf("events = %v, want %v", types, want)
	}
}
