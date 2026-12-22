package server_http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

//spec:covers REQ-WSFEDERATION-001: ドメインの解除はアプリを消さないので、連携を変更する権限だけを求める。
func TestMicrosoft365ApplicationRemovalScopes(t *testing.T) {
	t.Parallel()
	s := stack.New(t, stack.WithApiTokens(), stack.WithWsFederation())
	path := "/realms/default/api/admin/v1/wsfed/entra-federations/app-id/domains/contoso.example"
	for _, test := range []struct {
		name   string
		scopes []apitokendomain.Scope
		want   int
	}{
		{"federation only", []apitokendomain.Scope{apitokendomain.ScopeWsFedWrite}, http.StatusNotFound},
		{"applications only", []apitokendomain.Scope{apitokendomain.ScopeApplicationsWrite}, http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			token, _ := s.IssueApiToken(t, "default", test.scopes...)
			req := httptest.NewRequest(http.MethodDelete, stack.Issuer+path, http.NoBody)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			s.Echo.ServeHTTP(rec, req)
			if rec.Code != test.want {
				t.Fatalf("status=%d, want %d, body: %s", rec.Code, test.want, rec.Body)
			}
		})
	}
}
