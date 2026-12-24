package handlers_http_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

//verify:operation SubmitBrowserConsent: CSRF 拒否の 403 Problem Details
func TestBrowserConsentRefusesCSRF(t *testing.T) {
	t.Parallel()
	request := httptest.NewRequest(http.MethodPost, "/realms/default/api/auth/consent", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", stackIssuer)
	refused := httptest.NewRecorder()
	newOAuthStack(t).Echo.ServeHTTP(refused, request)
	oauthContractProblem(t, refused, http.StatusForbidden, "csrf_failed")
}
