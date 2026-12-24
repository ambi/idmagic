package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/http/testing_http"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

//spec:covers REQ-DATAKEYS-008, REQ-DATAKEYS-009: API アクセストークンは、スコープによらず DEK の操作へ到達できず、insufficient_scope で拒否される。
func TestApiTokenCannotReachDataKeyLifecycleActions(t *testing.T) {
	t.Parallel()
	identities := testing_http.NewIdentities()
	identities.AddPrincipal("admin-1", tenancydomain.DefaultTenantID, "admin")
	identities.UseAudience("http://idp.test/realms/" + tenancydomain.DefaultRealm)
	token := identities.IssueApiToken("admin-1", string(apitokendomain.ScopeAccountRead))
	e := newDataKeyServer(dataKeyServer{TenantRepo: newSingleTenantRepo(), Identities: identities})
	tenantID := tenancydomain.DefaultTenantID

	for _, path := range []string{
		"/realms/default/api/admin/v1/tenants/" + tenantID + "/data-key/rotate",
		"/realms/default/api/admin/v1/tenants/" + tenantID + "/data-key/versions/1/disable",
	} {
		request := httptest.NewRequest(http.MethodPost, "http://idp.test"+path, http.NoBody)
		request.Header.Set("Authorization", "Bearer "+token)
		refused := httptest.NewRecorder()
		e.ServeHTTP(refused, request)
		if refused.Code != http.StatusForbidden {
			t.Errorf("%s: status=%d body=%s, want 403", path, refused.Code, refused.Body.String())
			continue
		}
		var problem support.Problem
		if err := json.Unmarshal(refused.Body.Bytes(), &problem); err != nil {
			t.Fatalf("decode problem: %v; body=%s", err, refused.Body.String())
		}
		if problem.Type != "urn:idmagic:error:insufficient_scope" {
			t.Errorf("%s: problem type=%q, want the insufficient_scope refusal", path, problem.Type)
		}
	}
}
