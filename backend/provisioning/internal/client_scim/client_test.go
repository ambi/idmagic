package client_scim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	provisioningdomain "github.com/ambi/idmagic/backend/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/backend/provisioning/internal/ports"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &Client{HTTPClient: server.Client(), BaseURL: server.URL, tokenSource: staticToken("test-token")}
}

// simpleRule builds a single attribute-source AttributeMappingRule mapping
// sourceKey directly to targetPath, for tests that only care about wire
// behavior (method, status handling) rather than mapping semantics (covered by
// TestBuildResource_* in mapping_test.go).
func simpleRule(targetPath, sourceKey string) provisioningdomain.AttributeMappingRule {
	return provisioningdomain.AttributeMappingRule{TargetPath: targetPath, SourceKind: provisioningdomain.SourceKindAttribute, SourceKey: sourceKey, ApplyOn: provisioningdomain.ApplyCreateAndUpdate}
}

//spec:covers RFC7644-OUT-DISCOVERY: `/ServiceProviderConfig` から 5 つの対応可否を読む。
func TestClient_Discover_ParsesCapabilities(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ServiceProviderConfig" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization header = %q, want Bearer test-token", got)
		}
		w.Header().Set("Content-Type", "application/scim+json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"patch":  map[string]any{"supported": true},
			"bulk":   map[string]any{"supported": false},
			"filter": map[string]any{"supported": true},
			"etag":   map[string]any{"supported": false},
			"sort":   map[string]any{"supported": true},
		}); err != nil {
			t.Error(err)
		}
	})
	caps, err := client.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if !caps.SupportsPatch || caps.SupportsBulk || !caps.SupportsFilter || caps.SupportsEtag || !caps.SupportsSort {
		t.Errorf("Discover() capabilities = %+v, want patch/filter/sort=true bulk/etag=false", caps)
	}
}

//spec:covers RFC7644-OUT-RESOURCE-OPERATIONS: 作成は `POST /Users` で送り、応答の id を相関に使う。
func TestClient_CreateUser_ReturnsRemoteID(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/Users" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["userName"] != "alice" {
			t.Errorf("request body userName = %v, want alice", body["userName"])
		}
		w.Header().Set("ETag", `"v1"`)
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(map[string]any{"id": "remote-1", "userName": "alice"}); err != nil {
			t.Error(err)
		}
	})
	remoteID, etag, err := client.CreateUser(context.Background(), []provisioningdomain.AttributeMappingRule{simpleRule("userName", "username")}, map[string]any{"username": "alice"})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if remoteID != "remote-1" {
		t.Errorf("CreateUser() remoteID = %q, want remote-1", remoteID)
	}
	if etag == nil || *etag != `"v1"` {
		t.Errorf("CreateUser() etag = %v, want \"v1\"", etag)
	}
}

//spec:covers RFC7644-OUT-ERROR-RESPONSE: 409 は既存リソースへの関連付けの合図として扱う。
func TestClient_CreateUser_ReturnsConflictErrorOn409(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		if err := json.NewEncoder(w).Encode(map[string]any{"detail": "userName already exists"}); err != nil {
			t.Error(err)
		}
	})
	_, _, err := client.CreateUser(context.Background(), []provisioningdomain.AttributeMappingRule{simpleRule("userName", "username")}, map[string]any{"username": "alice"})
	var conflict *provisioningports.ConflictError
	if !provisioningports.AsConflictError(err, &conflict) {
		t.Fatalf("CreateUser() error = %v, want *ports.ConflictError", err)
	}
}

// 対象パスを持たない `replace` 操作 1 件だけで構成する。
//
//spec:covers RFC7644-OUT-PATCH, RFC7644-OUT-PATCH-SHAPE: 下流の `patch.supported` が真のときだけ PATCH で送り、その PATCH は対象パスのない `replace` 操作 1 件だけである。
func TestClient_UpdateUser_UsesPatchWhenSupported(t *testing.T) {
	var gotMethod string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		if r.URL.Path != "/Users/remote-1" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Method == http.MethodPatch {
			ops, ok := body["Operations"].([]any)
			if !ok || len(ops) != 1 {
				t.Errorf("PATCH body = %+v, want single replace Operation", body)
			}
		}
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(map[string]any{"id": "remote-1"}); err != nil {
			t.Error(err)
		}
	})
	if _, err := client.UpdateUser(context.Background(), "remote-1", []provisioningdomain.AttributeMappingRule{simpleRule("active", "active")}, map[string]any{"active": false}, true); err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if gotMethod != http.MethodPatch {
		t.Errorf("UpdateUser() with supportsPatch=true used method %q, want PATCH", gotMethod)
	}
}

//spec:covers RFC7644-OUT-PATCH: 条件が偽のときは PUT でリソース全体を置換する。
func TestClient_UpdateUser_FallsBackToPutWhenPatchUnsupported(t *testing.T) {
	var gotMethod string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(map[string]any{"id": "remote-1"}); err != nil {
			t.Error(err)
		}
	})
	if _, err := client.UpdateUser(context.Background(), "remote-1", []provisioningdomain.AttributeMappingRule{simpleRule("active", "active")}, map[string]any{"active": false}, false); err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("UpdateUser() with supportsPatch=false used method %q, want PUT", gotMethod)
	}
}

//spec:covers RFC7644-OUT-DELETE-NOT-FOUND: 削除に対する 404 は、目的の状態に既に到達しているものとして成功に数える。
func TestClient_DeleteUser_TreatsNotFoundAsIdempotentSuccess(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	if err := client.DeleteUser(context.Background(), "remote-missing"); err != nil {
		t.Errorf("DeleteUser() on already-deleted resource = %v, want nil (idempotent)", err)
	}
}

//spec:covers RFC7644-OUT-RESOURCE-OPERATIONS: 削除は `DELETE /Users/{id}` で送る。
func TestClient_DeleteUser_Success(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/Users/remote-1" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := client.DeleteUser(context.Background(), "remote-1"); err != nil {
		t.Errorf("DeleteUser() error = %v", err)
	}
}

//spec:covers RFC7644-OUT-ERROR-RESPONSE: 429 は `Retry-After` に従う再試行として扱う。
func TestClient_RetryAfter_ParsedFrom429(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, _, err := client.CreateUser(context.Background(), []provisioningdomain.AttributeMappingRule{simpleRule("userName", "username")}, map[string]any{"username": "alice"})
	var retryable *provisioningports.RetryableError
	if !provisioningports.AsRetryableError(err, &retryable) {
		t.Fatalf("CreateUser() error = %v, want *ports.RetryableError", err)
	}
	if retryable.RetryAfter != 30*time.Second {
		t.Errorf("RetryableError.RetryAfter = %v, want 30s", retryable.RetryAfter)
	}
}

// 5xx を再試行しない失敗と読むと、下流の一時的な障害でプロビジョニングタスクが
// dead_letter に落ちる。429 と同じく Retry-After に従うことを、代表の 500 と 503 で読む。
//
//spec:covers RFC7644-OUT-ERROR-RESPONSE: 5xx は `Retry-After` に従う再試行として扱う。
func TestClient_RetryAfter_ParsedFrom5xx(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable} {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "45")
			w.WriteHeader(status)
		})
		_, _, err := client.CreateUser(context.Background(), []provisioningdomain.AttributeMappingRule{simpleRule("userName", "username")}, map[string]any{"username": "alice"})
		var retryable *provisioningports.RetryableError
		if !provisioningports.AsRetryableError(err, &retryable) {
			t.Fatalf("%d: CreateUser() error = %v, want *ports.RetryableError", status, err)
		}
		if retryable.RetryAfter != 45*time.Second {
			t.Errorf("%d: RetryableError.RetryAfter = %v, want 45s", status, retryable.RetryAfter)
		}
	}
}

//spec:covers RFC7644-OUT-FILTERING, RFC7644-OUT-FILTER-USE: 一致判定の属性で既存リソースを探すときだけ、`<属性> eq "<値>"` を組み立てる。
func TestClient_SearchUserByAttribute_FindsExisting(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Users" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("filter"); got != `userName eq "alice"` {
			t.Errorf("filter query = %q, want userName eq \"alice\"", got)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 1,
			"Resources":    []any{map[string]any{"id": "remote-1"}},
		}); err != nil {
			t.Error(err)
		}
	})
	remoteID, found, err := client.SearchUserByAttribute(context.Background(), "userName", "alice")
	if err != nil {
		t.Fatalf("SearchUserByAttribute() error = %v", err)
	}
	if !found || remoteID != "remote-1" {
		t.Errorf("SearchUserByAttribute() = (%q, %v), want (remote-1, true)", remoteID, found)
	}
}

func TestClient_SearchUserByAttribute_NotFound(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewEncoder(w).Encode(map[string]any{"totalResults": 0, "Resources": []any{}}); err != nil {
			t.Error(err)
		}
	})
	_, found, err := client.SearchUserByAttribute(context.Background(), "userName", "bob")
	if err != nil {
		t.Fatalf("SearchUserByAttribute() error = %v", err)
	}
	if found {
		t.Error("SearchUserByAttribute() found = true, want false")
	}
}

func TestClient_CreateGroup_ReturnsRemoteID(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/Groups" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(map[string]any{"id": "remote-group-1"}); err != nil {
			t.Error(err)
		}
	})
	remoteID, _, err := client.CreateGroup(context.Background(), []provisioningdomain.AttributeMappingRule{simpleRule("displayName", "display_name")}, map[string]any{"display_name": "Engineers"})
	if err != nil {
		t.Fatalf("CreateGroup() error = %v", err)
	}
	if remoteID != "remote-group-1" {
		t.Errorf("CreateGroup() remoteID = %q, want remote-group-1", remoteID)
	}
}

func TestClient_PatchGroupMembers_SendsAddOperation(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/Groups/remote-group-1" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		ops, _ := body["Operations"].([]any)
		if len(ops) != 1 {
			t.Fatalf("PATCH body = %+v, want 1 operation", body)
		}
		op, _ := ops[0].(map[string]any)
		if op["op"] != "add" || op["path"] != "members" {
			t.Errorf("operation = %+v, want op=add path=members", op)
		}
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(map[string]any{"id": "remote-group-1"}); err != nil {
			t.Error(err)
		}
	})
	if err := client.PatchGroupMembers(context.Background(), "remote-group-1", "add", []string{"remote-user-1"}); err != nil {
		t.Errorf("PatchGroupMembers() error = %v", err)
	}
}
