package handlers_http_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	"github.com/ambi/idmagic/idmagic/provisioning"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func provisioningTokenRequest(t *testing.T, s provisioningServer, method, path string, scope apitokendomain.Scope, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, provisioningIssuer+defaultRealmPath(path), bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer "+s.Identities.IssueApiToken(provisioningAdminID, string(scope)))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder
}

//spec:covers EX-PROVISIONING-001-01: provisioning:read は接続一覧を参照でき、provisioning:write は接続を登録できる。
func TestProvisioningScopesAllowOnlyTheirNamedOperations(t *testing.T) {
	t.Parallel()
	s := newProvisioningServer(t, provisioning.NewMemoryModule())
	read := provisioningTokenRequest(t, s, http.MethodGet, "/api/admin/v1/provisioning/connections", apitokendomain.ScopeProvisioningRead, "")
	if read.Code != http.StatusOK {
		t.Fatalf("read status=%d body=%s, want 200", read.Code, read.Body.String())
	}

	created := provisioningTokenRequest(t, s, http.MethodPost, "/api/admin/v1/applications/app-1/provisioning", apitokendomain.ScopeProvisioningWrite,
		`{"base_url":"https://downstream.example/scim/v2","credential":{"auth_method":"bearer_token","bearer_token":"secret"}}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("write status=%d body=%s, want 201", created.Code, created.Body.String())
	}
	connection, err := s.Module.ConnectionRepo.Find(context.Background(), tenancydomain.DefaultTenantID, "app-1")
	if err != nil || connection == nil {
		t.Fatalf("stored connection = (%+v, %v), want registered connection", connection, err)
	}
}

//spec:covers EX-PROVISIONING-001-02: provisioning:read だけのトークンは接続登録を拒否し、接続を作らない。
func TestProvisioningReadScopeCannotRegisterAConnection(t *testing.T) {
	t.Parallel()
	s := newProvisioningServer(t, provisioning.NewMemoryModule())
	refused := provisioningTokenRequest(t, s, http.MethodPost, "/api/admin/v1/applications/app-1/provisioning", apitokendomain.ScopeProvisioningRead,
		`{"base_url":"https://downstream.example/scim/v2","credential":{"auth_method":"bearer_token","bearer_token":"secret"}}`)
	if refused.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", refused.Code, refused.Body.String())
	}
	connection, err := s.Module.ConnectionRepo.Find(context.Background(), tenancydomain.DefaultTenantID, "app-1")
	if err != nil || connection != nil {
		t.Fatalf("stored connection after refusal = (%+v, %v), want none", connection, err)
	}
}
