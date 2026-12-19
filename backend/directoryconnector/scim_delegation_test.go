package directoryconnector_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	"github.com/ambi/idmagic/backend/directoryconnector/internal/api_http"
	directoryconnectordomain "github.com/ambi/idmagic/backend/directoryconnector/internal/domain"
	"github.com/ambi/idmagic/backend/directoryconnector/internal/state_file"
	directoryconnectorusecases "github.com/ambi/idmagic/backend/directoryconnector/internal/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/http/testing_stack"
)

const (
	scimADAnchor   = "MDEyMzQ1Njc4OWFiY2RlZg=="
	scimADGUID     = "ESIzRFVmd4iZqrvM3e7/AA=="
	scimADPassword = "test-AD-password"
	scimADURN      = "urn:ietf:params:scim:schemas:extension:idmagic:2.0:User"
)

type scimADDirectory struct{}

func (scimADDirectory) VerifySourceAnchor(_ context.Context, _ directoryconnectordomain.Scope, guid, anchor, attribute string) string {
	if guid == scimADGUID && anchor == scimADAnchor && attribute == "mS-DS-ConsistencyGuid" {
		return "accepted"
	}
	return "invalid_credentials"
}

func (scimADDirectory) VerifyPassword(_ context.Context, _ directoryconnectordomain.Scope, guid, password string) string {
	if guid == scimADGUID && password == scimADPassword {
		return "accepted"
	}
	return "invalid_credentials"
}

func (scimADDirectory) VerifyIdentifierPassword(context.Context, directoryconnectordomain.Scope, string, string, string, string) string {
	return "invalid_credentials"
}

//spec:covers REQ-SOURCING-032 REQ-SOURCING-033 REQ-SOURCING-034: SCIM の取り込み元と Connector を管理 API で束縛し、認証済み Connector で不変 ID を検証して、関連付けと解除の前後のサインインを観測する。
//verify:operation LinkScimDirectoryUser: 関連付けの成功、異なる sourceAnchor、取り込み元、テナントを拒否する。
//verify:operation UnlinkScimDirectoryUser: 関連付けを解除し、SCIM の User を残す。
func TestSCIMUserDelegationThroughProductionRouter(t *testing.T) {
	testSCIMUserDelegation(t, scimADDirectory{}, directoryconnectordomain.Scope{}, scimADGUID, scimADAnchor, scimADPassword, "alice@ad.example")
}

func testSCIMUserDelegation(t *testing.T, directory directoryconnectorusecases.PasswordDirectory, scope directoryconnectordomain.Scope, guid, anchor, password, adUPN string) {
	t.Helper()
	s := testing_stack.New(t, testing_stack.WithBrowserFlow(), testing_stack.WithSCIM(), testing_stack.WithApplicationApi(), testing_stack.WithLoginThrottle(30, 60))
	tenantID := s.TenantID(t, "default")
	token, metadata := s.IssueApiToken(t, "default", apitokendomain.ScopeScimUsersWrite, apitokendomain.ScopeScimUsersRead)
	otherToken, otherMetadata := s.IssueApiToken(t, "default", apitokendomain.ScopeScimUsersWrite, apitokendomain.ScopeScimUsersRead)
	admin := func(method, realm, path, body string, expected int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, testing_stack.Issuer+"/realms/"+realm+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", testing_stack.Issuer)
		req.Header.Set(support.CSRFHeader, "csrf")
		req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "csrf"})
		req.AddCookie(s.AdminSessionCookie(t, realm))
		rec := httptest.NewRecorder()
		s.Echo.ServeHTTP(rec, req)
		if rec.Code != expected {
			t.Fatalf("%s %s=%d want %d: %s", method, path, rec.Code, expected, rec.Body.String())
		}
		var result map[string]any
		if rec.Body.Len() != 0 {
			_ = json.Unmarshal(rec.Body.Bytes(), &result)
		}
		return result
	}
	scim := func(method, path, credential, body string, expected int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, testing_stack.Issuer+"/realms/default/scim/v2"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/scim+json")
		req.Header.Set("Authorization", "Bearer "+credential)
		rec := httptest.NewRecorder()
		s.Echo.ServeHTTP(rec, req)
		if rec.Code != expected {
			t.Fatalf("%s %s=%d want %d: %s", method, path, rec.Code, expected, rec.Body.String())
		}
		var result map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &result)
		return result
	}
	admin(http.MethodPut, "default", "/api/admin/v1/tenant/user-attribute-schema", `{"attributes":[{"key":"ad_upn","type":"string","editable_by_user":false,"visibility":"admin_readable"}]}`, 200)
	grant := admin(http.MethodPost, "default", "/api/admin/v1/directory-connectors", `{"display_name":"AD","scim_source_token_id":"`+metadata.ID+`","scim_upn_attribute":"ad_upn"}`, 201)
	admin(http.MethodPost, "default", "/api/admin/v1/directory-connectors", `{"display_name":"Duplicate AD","scim_source_token_id":"`+metadata.ID+`"}`, 400)
	connectorID := grant["connector"].(map[string]any)["id"].(string)
	path := "/api/admin/v1/directory-connectors/" + connectorID
	api := httptest.NewTLSServer(s.Echo)
	t.Cleanup(api.Close)
	store := state_file.New(t.TempDir())
	base := api.URL + "/realms/default"
	enrollment, err := directoryconnectorusecases.Enroll(t.Context(), api_http.NewEnrollmentClient(base, api.Client()), store, grant["enrollment_token"].(string))
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := store.LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	apiClient := api_http.NewClient(base, api.Client(), key, enrollment, time.Now)
	if _, err := apiClient.StartRun(t.Context(), directoryconnectordomain.ModeFull); err == nil {
		t.Fatal("authentication-only Connector accepted an ingestion run")
	}
	encryption, err := store.LoadEncryptionKey(enrollment.KeyID)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		directoryconnectorusecases.PasswordReceiver{API: api_http.NewClient(base, api.Client(), key, enrollment, time.Now), Directory: directory, Scope: scope, Key: encryption, ConnectorID: connectorID, Mapping: directoryconnectordomain.Mapping{"on_premises_immutable_id": "mS-DS-ConsistencyGuid"}, Now: time.Now, Sleep: func(ctx context.Context, delay time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
				return nil
			}
		}}.Run(ctx)
	}()
	t.Cleanup(func() { cancel(); <-done })
	deadline := time.Now().Add(5 * time.Second)
	for admin(http.MethodGet, "default", path, "", 200)["encryption_key_id"] == nil {
		if time.Now().After(deadline) {
			t.Fatal("Connector did not register encryption")
		}
		time.Sleep(20 * time.Millisecond)
	}
	admin(http.MethodPut, "default", path+"/delegated-authentication", `{"enabled":true}`, 200)
	resource := func(username string) string {
		return `{"userName":"` + username + `","` + scimADURN + `":{"onPremisesImmutableId":"` + anchor + `","onPremisesUserPrincipalName":"` + adUPN + `"}}`
	}
	created := scim(http.MethodPost, "/Users", token, resource("yamada"), 201)
	scimID := created["id"].(string)
	user, err := s.Users.FindByUsername(t.Context(), tenantID, "yamada")
	if err != nil || user == nil {
		t.Fatalf("SCIM User: %v %v", user, err)
	}
	if upn := user.Attributes["ad_upn"].String; upn == nil || *upn != adUPN {
		t.Fatalf("AD UPN not projected: %v", user.Attributes)
	}
	scim(http.MethodPost, "/Users", token, resource("duplicate"), 409)
	scim(http.MethodPost, "/Users", otherToken, resource("untrusted"), 400)
	other := scim(http.MethodPost, "/Users", otherToken, `{"userName":"other"}`, 201)
	scim(http.MethodPatch, "/Users/"+other["id"].(string), token, `{"Operations":[{"op":"replace","path":"`+scimADURN+`:onPremisesImmutableId","value":"`+anchor+`"}]}`, 400)
	scim(http.MethodPatch, "/Users/"+scimID, token, `{"Operations":[{"op":"replace","path":"`+scimADURN+`:onPremisesUserPrincipalName","value":"alice2@ad.example"}]}`, 200)
	cleared := scim(http.MethodPut, "/Users/"+scimID, token, `{"userName":"yamada"}`, 200)
	if ext := cleared[scimADURN].(map[string]any); ext["onPremisesUserPrincipalName"] != nil || ext["onPremisesImmutableId"] != anchor {
		t.Fatalf("directory attributes after replacement: %v", ext)
	}
	updated := scim(http.MethodPut, "/Users/"+scimID, token, resource("yamada"), 200)
	if updated["id"] != scimID {
		t.Fatal("SCIM replacement changed identity")
	}
	scim(http.MethodPatch, "/Users/"+scimID, token, `{"Operations":[{"op":"remove","path":"`+scimADURN+`:onPremisesImmutableId"}]}`, 400)
	missing := scim(http.MethodPost, "/Users", token, `{"userName":"missing-anchor","`+scimADURN+`":{"onPremisesImmutableId":null}}`, 201)
	missingRef, err := s.SCIMReferences.FindUserRefByScimID(t.Context(), tenantID, missing["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	admin(http.MethodPut, "default", path+"/delegated-authentication/users/"+missingRef.UserID, `{"external_id":"`+guid+`"}`, 409)
	otherGrant := admin(http.MethodPost, "default", "/api/admin/v1/directory-connectors", `{"display_name":"Other AD","scim_source_token_id":"`+otherMetadata.ID+`"}`, 201)
	otherConnectorID := otherGrant["connector"].(map[string]any)["id"].(string)
	scim(http.MethodPatch, "/Users/"+other["id"].(string), otherToken, `{"Operations":[{"op":"replace","path":"`+scimADURN+`:onPremisesImmutableId","value":"`+anchor+`"}]}`, 200)
	otherRef, err := s.SCIMReferences.FindUserRefByScimID(t.Context(), tenantID, other["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	admin(http.MethodPut, "default", path+"/delegated-authentication/users/"+otherRef.UserID, `{"external_id":"`+guid+`"}`, 409)
	admin(http.MethodPut, "default", "/api/admin/v1/directory-connectors/"+otherConnectorID+"/delegated-authentication/users/"+user.ID, `{"external_id":"`+guid+`"}`, 409)
	app := admin(http.MethodPost, "default", "/api/admin/v1/applications", `{"name":"SCIM test","type":"oidc","redirect_uris":["https://app.example/callback"],"scope":"openid"}`, 201)
	appID := app["application"].(map[string]any)["id"].(string)
	admin(http.MethodPost, "default", "/api/admin/v1/applications/"+appID+"/assignments", `{"subject_type":"user","subject_id":"`+user.ID+`"}`, 201)
	linkPath := path + "/delegated-authentication/users/" + user.ID
	admin(http.MethodPut, "acme", linkPath, `{"external_id":"`+guid+`"}`, 404)
	admin(http.MethodPut, "default", linkPath, `{"external_id":"`+anchor+`"}`, 409)
	admin(http.MethodPut, "default", linkPath, `{"external_id":"`+guid+`"}`, 204)
	admin(http.MethodDelete, "default", "/api/admin/v1/directory-connectors/"+otherConnectorID+"/delegated-authentication/users/"+user.ID, "", 404)
	login := func(password string, want int) {
		t.Helper()
		browser := s.Browser(t, "default")
		_ = browser.Authorize(t, testing_stack.AuthorizationQuery("scim-delegation-test-verifier-01234567890123456789", nil)).Body.Close()
		if status, body := browser.SignInAttempt(t, "yamada", password, ""); status != want {
			t.Fatalf("login status=%d want %d: %v", status, want, body)
		}
	}
	login(password, 200)
	login("incorrect-password", 401)
	admin(http.MethodDelete, "default", linkPath, "", 204)
	login(password, 401)
	if got := scim(http.MethodGet, "/Users/"+scimID, token, "", 200); got["id"] != scimID {
		t.Fatalf("SCIM identity changed: %v", got)
	}
	retained, err := s.Users.FindByUsername(t.Context(), tenantID, "yamada")
	if err != nil || retained == nil || retained.ID != user.ID {
		t.Fatalf("User ID changed: %v %v", retained, err)
	}
	assignments, err := s.ApplicationAssignments.ListByApplication(t.Context(), tenantID, appID)
	if err != nil || len(assignments) != 1 || assignments[0].SubjectID != user.ID {
		t.Fatalf("SCIM assignment changed: %v %v", assignments, err)
	}
}
