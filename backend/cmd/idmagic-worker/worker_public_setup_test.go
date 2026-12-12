package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/provisioning"
	"github.com/ambi/idmagic/backend/provisioning/testing_scim"
)

// scimSend は、下流の SCIM サーバーが受けた変更の要求である。
type scimSend struct {
	method, path, authorization string
	body                        map[string]any
}

// newDownstreamSCIM は、決まった Bearer トークンだけを受け付け、変更の要求を sends へ渡す下流の SCIM サーバーを起動する。
func newDownstreamSCIM(t *testing.T) (*httptest.Server, chan scimSend, provisioning.TargetClientFactory) {
	t.Helper()
	sends := make(chan scimSend, 10)
	downstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/scim+json")
		if r.Header.Get("Authorization") != "Bearer public-downstream-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/ServiceProviderConfig" {
			_, _ = w.Write([]byte(`{"patch":{"supported":true}}`))
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sends <- scimSend{r.Method, r.URL.Path, r.Header.Get("Authorization"), body}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = w.Write([]byte(`{"id":"remote-public-user"}`))
	}))
	t.Cleanup(downstream.Close)
	return downstream, sends, testing_scim.BearerClientFactory(downstream.Client())
}

// setUpProvisioning は、公開 API でアプリケーション、下流への接続と属性対応を作り、接続のパスを返す。
func setUpProvisioning(t *testing.T, s *workerStack, downstreamURL string) (appID, connectionPath string) {
	t.Helper()
	app := s.adminRequest(t, http.MethodPost, "/applications", map[string]any{
		"name": "Worker public setup", "type": "oidc",
		"redirect_uris": []string{"https://worker.example/callback"}, "scope": "openid",
	}, http.StatusCreated)
	appID = app["application"].(map[string]any)["id"].(string)
	connectionPath = "/applications/" + appID + "/provisioning"
	s.adminRequest(t, http.MethodPost, connectionPath, map[string]any{
		"base_url": downstreamURL, "credential": map[string]any{"auth_method": "bearer_token", "bearer_token": "public-downstream-secret"},
	}, http.StatusCreated)
	s.adminRequest(t, http.MethodPatch, connectionPath, map[string]any{
		"attribute_mappings": []map[string]any{
			{"target_path": "userName", "source_kind": "attribute", "source_key": "preferred_username", "apply_on": "create_and_update", "required": true},
			{"target_path": "active", "source_kind": "attribute", "source_key": "active", "apply_on": "create_and_update"},
		},
	}, http.StatusOK)
	return appID, connectionPath
}

//spec:covers REQ-PROVISIONING-002, REQ-PROVISIONING-003, REQ-PROVISIONING-004: 公開の接続、属性対応、User と割り当てを PostgreSQL に保存し、本番の worker の起動と Jobs を通して下流の作成と無効化を観測する。
//verify:operation RegisterProvisioningConnection: 保存した接続の資格情報が下流への Authorization に使われる。
//verify:operation UpdateProvisioningConnection: 属性対応を更新し、下流の User の userName に反映する。
//verify:operation TestProvisioningConnection: 下流の対応機能を取得し、無効化の送信に PATCH を使う。
func TestPublicSetupReachesProvisioningWorker(t *testing.T) {
	downstream, sends, newClient := newDownstreamSCIM(t)
	s := newWorkerStack(t, newClient)
	appID, connectionPath := setUpProvisioning(t, s, downstream.URL)
	connectionTest := s.adminRequest(t, http.MethodPost, connectionPath+"/test", nil, http.StatusOK)
	if connectionTest["reachable"] != true {
		t.Fatalf("connection test=%v", connectionTest)
	}
	username := "public-worker-" + appID
	user := s.adminRequest(t, http.MethodPost, "/users", map[string]any{"preferred_username": username, "password": "public-worker-password-1234"}, http.StatusCreated)
	userID := user["id"].(string)
	s.adminRequest(t, http.MethodPost, "/applications/"+appID+"/assignments", map[string]any{"subject_type": "user", "subject_id": userID}, http.StatusCreated)
	s.startWorker(t, newClient, newTestClock())
	await := func(active bool) {
		t.Helper()
		select {
		case got := <-sends:
			method, path := http.MethodPost, "/Users"
			values := got.body
			if !active {
				method, path = http.MethodPatch, "/Users/remote-public-user"
				operations, ok := got.body["Operations"].([]any)
				if !ok || len(operations) != 1 {
					t.Fatalf("PATCH operations=%v", got.body)
				}
				operation := operations[0].(map[string]any)
				if operation["op"] != "replace" {
					t.Fatalf("PATCH operation=%v", operation)
				}
				values = operation["value"].(map[string]any)
			}
			if got.method != method || got.path != path || got.authorization != "Bearer public-downstream-secret" || values["userName"] != username || values["active"] != active {
				t.Fatalf("downstream=%+v, want %s %s user=%s active=%v", got, method, path, username, active)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("worker did not deliver the captured public mutation")
		}
	}
	await(true)
	// 外向きの送信の後にタスクとリンクの確定を待ち、次の変更を直列に起こす。
	var tasks map[string]any
	eventually(t, 5*time.Second, func() bool {
		tasks = s.adminRequest(t, http.MethodGet, connectionPath+"/tasks", nil, http.StatusOK)
		entries, _ := tasks["tasks"].([]any)
		return len(entries) == 1 && entries[0].(map[string]any)["status"] == "succeeded"
	}, func() string { return fmt.Sprintf("task did not complete: %v", tasks) })
	s.adminRequest(t, http.MethodPost, "/users/"+userID+"/disable", nil, http.StatusNoContent)
	await(false)
}
