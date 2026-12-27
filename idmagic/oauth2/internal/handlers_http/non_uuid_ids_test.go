package handlers_http_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
)

// パスの ID が UUID でなければ、存在しない ID と同じ応答になる。uuid 列への照会が失敗して 500 になってはならない。
func TestNonUUIDPathIdentifiersBehaveAsUnknown(t *testing.T) {
	e := newOAuth2Echo(newAdminServerDeps(t))
	csrf, cookie := adminCSRF(t, e)
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/api/admin/v1/consents/not-a-uuid/client", "", http.StatusNotFound},
		{http.MethodDelete, "/api/admin/v1/consents/not-a-uuid/client", "", http.StatusNotFound},
		{http.MethodGet, "/api/admin/v1/mcp-resource-servers/not-a-uuid", "", http.StatusNotFound},
		{http.MethodPatch, "/api/admin/v1/mcp-resource-servers/not-a-uuid", `{"name":"Renamed"}`, http.StatusNotFound},
		{http.MethodDelete, "/api/admin/v1/mcp-resource-servers/not-a-uuid", "", http.StatusNoContent},
		{http.MethodGet, "/api/admin/v1/agents/not-a-uuid/guardrail-policy", "", http.StatusNotFound},
		{http.MethodGet, "/api/admin/v1/agents/not-a-uuid/sign-in-policy", "", http.StatusNotFound},
		{http.MethodDelete, "/api/admin/v1/cross-app-access/issue-policies/not-a-uuid", "", http.StatusNotFound},
		{http.MethodDelete, "/api/admin/v1/cross-app-access/redeem-policies/not-a-uuid", "", http.StatusNotFound},
		{http.MethodPost, "/api/account/v1/agent-delegations/not-a-uuid/revoke", "", http.StatusNotFound},
		{http.MethodPost, "/api/account/v1/approval-requests/not-a-uuid/decision", `{"decision":"approve"}`, http.StatusForbidden},
	} {
		for _, id := range []string{"not-a-uuid", pgstore.ID("missing")} {
			path := strings.Replace(tc.path, "not-a-uuid", id, 1)
			request := httptest.NewRequest(tc.method, defaultRealmPath(path), strings.NewReader(tc.body))
			request.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
			request.Header.Set("Origin", "http://idp.test")
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Csrf-Token", csrf)
			request.AddCookie(cookie)
			response := httptest.NewRecorder()
			e.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Errorf("%s %s: status=%d body=%s, want %d", tc.method, path, response.Code, response.Body, tc.want)
			}
		}
	}
}
