package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/signinpolicy"

	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

//spec:covers REQ-APPLICATION-006, REQ-APPLICATION-007: 所有者の資格情報を管理用の項目だけへ写し、保存上の識別子とハッシュを応答へ混ぜない。
func TestOIDCSecretResponsesExposeOnlyManagementMetadata(t *testing.T) {
	f := newSecretExampleFixture(t)
	applicationID, _, _ := f.createApplication(t)
	path := "/api/admin/v1/applications/" + applicationID

	detail := adminJSON(t, f.e, http.MethodGet, path, f.csrf, f.cookie, nil)
	var body struct {
		OIDC struct {
			Credentials []json.RawMessage `json:"secret_credentials"`
		} `json:"oidc"`
	}
	if detail.Code != http.StatusOK || json.Unmarshal(detail.Body.Bytes(), &body) != nil || len(body.OIDC.Credentials) != 1 {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}
	assertManagementCredential(t, body.OIDC.Credentials[0])

	issued := adminJSON(t, f.e, http.MethodPost, path+"/oidc/client-secrets", f.csrf, f.cookie, map[string]any{"expires_in_days": 30})
	var issue struct {
		Credential  json.RawMessage   `json:"credential"`
		Credentials []json.RawMessage `json:"credentials"`
	}
	if issued.Code != http.StatusCreated || json.Unmarshal(issued.Body.Bytes(), &issue) != nil || len(issue.Credentials) != 2 {
		t.Fatalf("issue status=%d body=%s", issued.Code, issued.Body.String())
	}
	credentialID := assertManagementCredential(t, issue.Credential)
	for _, credential := range issue.Credentials {
		assertManagementCredential(t, credential)
	}

	for _, operation := range []struct {
		method, path string
		body         any
	}{
		{http.MethodDelete, path + "/oidc/client-secrets/" + credentialID, nil},
		{http.MethodPost, path + "/oidc/rotate-secret", map[string]any{"grace_days": 1}},
	} {
		response := adminJSON(t, f.e, operation.method, operation.path, f.csrf, f.cookie, operation.body)
		var result struct {
			Credentials []json.RawMessage `json:"credentials"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || len(result.Credentials) == 0 {
			t.Fatalf("%s status=%d body=%s", operation.path, response.Code, response.Body.String())
		}
		for _, credential := range result.Credentials {
			assertManagementCredential(t, credential)
		}
	}
}

func assertManagementCredential(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for key := range fields {
		switch key {
		case "credential_id", "created_at", "expires_at", "revoked_at", "status":
		default:
			t.Fatalf("credential exposed storage field %q: %s", key, raw)
		}
	}
	var id, status string
	if json.Unmarshal(fields["credential_id"], &id) != nil || id == "" || json.Unmarshal(fields["status"], &status) != nil || status == "" {
		t.Fatalf("credential lacks management identity or status: %s", raw)
	}
	return id
}

//spec:covers REQ-APPLICATION-002: サービスのクライアントはリダイレクトを持たないが、詳細の応答は契約どおり null でなく空の配列を返す。
func TestServiceApplicationDetailReturnsEmptyArrays(t *testing.T) {
	f := newSecretExampleFixture(t)
	created := adminJSON(t, f.e, http.MethodPost, "/api/admin/v1/applications", f.csrf, f.cookie, map[string]any{"name": "Service detail", "type": "service"})
	var body struct {
		Application struct {
			ID string `json:"id"`
		} `json:"application"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &body) != nil {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	detail := adminJSON(t, f.e, http.MethodGet, "/api/admin/v1/applications/"+body.Application.ID, f.csrf, f.cookie, nil)
	var fields struct {
		OIDC map[string]json.RawMessage `json:"oidc"`
	}
	if detail.Code != http.StatusOK || json.Unmarshal(detail.Body.Bytes(), &fields) != nil {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}
	for _, name := range []string{"redirect_uris", "response_types"} {
		if string(fields.OIDC[name]) != "[]" {
			t.Fatalf("%s=%s, want []", name, fields.OIDC[name])
		}
	}
}

//spec:covers REQ-APPLICATION-002: 管理の HTTP が受け取った公開鍵と TLS の設定を、所有者の登録へ渡す。
func TestOIDCCatalogRegistrationKeepsPublicKeySettings(t *testing.T) {
	f := newSecretExampleFixture(t)
	uri, dn := "https://rp.example/jwks", "CN=client"
	response := adminJSON(t, f.e, http.MethodPost, "/api/admin/v1/applications", f.csrf, f.cookie, map[string]any{
		"name": "Key client", "type": "oidc", "client_type": "confidential",
		"redirect_uris":              []string{"https://rp.example/callback"},
		"token_endpoint_auth_method": "private_key_jwt", "jwks_uri": uri, "tls_client_auth_subject_dn": dn,
	})
	var body struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &body) != nil || body.ClientID == "" || body.ClientSecret != "" {
		t.Fatalf("registration status=%d body=%s", response.Code, response.Body.String())
	}
	client, err := f.clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, body.ClientID)
	if err != nil || client == nil || client.JwksURI == nil || *client.JwksURI != uri || client.TlsClientAuthSubjectDN == nil || *client.TlsClientAuthSubjectDN != dn {
		t.Fatalf("client=%+v err=%v", client, err)
	}
}

//spec:covers REQ-APPLICATION-005, REQ-APPLICATION-007: CIMD の URL を許可し、スコープだけを更新できる。
//verify:operation CreateAdminApplication: CIMD の許可は URL を返し、重複と混在を拒否する。
//verify:operation UpdateApplicationOidcConfig: スコープと別の項目を同時に指定した要求は何も変えない。
func TestCIMDApplicationAdministration(t *testing.T) {
	f := newSecretExampleFixture(t)
	const collection = "/api/admin/v1/applications"
	const metadataURL = "https://client.example/oauth/client.json"
	request := func(method, path string, body any) *httptest.ResponseRecorder {
		return adminJSON(t, f.e, method, path, f.csrf, f.cookie, body)
	}
	badURL := request(http.MethodPost, collection, map[string]any{
		"type": "oidc", "name": "CIMD", "client_id_metadata_document": metadataURL + "#",
	})
	assertApplicationProblem(t, badURL, http.StatusBadRequest, "invalid_request")
	badCombination := request(http.MethodPost, collection, map[string]any{
		"type": "oidc", "name": "CIMD", "client_id_metadata_document": metadataURL, "redirect_uris": []string{},
	})
	assertApplicationProblem(t, badCombination, http.StatusBadRequest, "invalid_request")
	create := map[string]any{"type": "oidc", "name": "CIMD", "client_id_metadata_document": metadataURL}
	created := request(http.MethodPost, collection, create)
	var body struct {
		Application struct {
			ID string `json:"id"`
		} `json:"application"`
		ClientID string  `json:"client_id"`
		Secret   *string `json:"client_secret"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &body) != nil || body.ClientID != metadataURL || body.Secret != nil {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	assertApplicationProblem(t, request(http.MethodPost, collection, create), http.StatusConflict, "protocol_already_registered")
	path := collection + "/" + body.Application.ID
	assertScope := func(want string) {
		t.Helper()
		response := request(http.MethodGet, path, nil)
		var detail struct {
			OIDC struct {
				Document string `json:"client_id_metadata_document"`
				Scope    string `json:"scope"`
			} `json:"oidc"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &detail) != nil || detail.OIDC.Document != metadataURL || detail.OIDC.Scope != want {
			t.Fatalf("detail status=%d body=%s want scope=%s", response.Code, response.Body.String(), want)
		}
	}
	assertScope("openid profile email")
	beforeEvents := f.countEvents("ApplicationUpdated")
	assertApplicationProblem(t, request(http.MethodPatch, path+"/oidc", map[string]any{"scope": "mcp", "rules": []any{}}), http.StatusBadRequest, "invalid_request")
	assertScope("openid profile email")
	if count := f.countEvents("ApplicationUpdated"); count != beforeEvents {
		t.Fatalf("refused update emitted an event: %v", f.eventTypes())
	}
	assertApplicationNoContent(t, request(http.MethodPatch, path+"/oidc", map[string]any{"scope": "mcp"}))
	assertScope("mcp")
	assertApplicationNoContent(t, request(http.MethodDelete, path, nil))
	if client, err := f.clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, metadataURL); err != nil || client != nil {
		t.Fatalf("client after deletion=%+v err=%v", client, err)
	}
}

//spec:covers REQ-APPLICATION-007: アプリケーションの上限で拒否した CIMD の許可は、クライアントと使用量を残さない。
func TestCIMDApplicationQuotaRefusalRemovesAllowance(t *testing.T) {
	quotas := tenancy.NewMemoryModule().QuotaRepo
	tenantID := tenancydomain.DefaultTenantID
	if err := quotas.SetQuota(t.Context(), tenantID, &tenancydomain.TenantQuota{Applications: new(0)}); err != nil {
		t.Fatal(err)
	}
	f := newSecretExampleFixtureWithQuota(t, quotas)
	const clientID = "https://client.example/oauth/client.json"
	response := adminJSON(t, f.e, http.MethodPost, "/api/admin/v1/applications", f.csrf, f.cookie, map[string]any{
		"name": "CIMD", "type": "oidc", "client_id_metadata_document": clientID,
	})
	assertApplicationProblem(t, response, http.StatusUnprocessableEntity, "quota_exceeded")
	if client, err := f.clients.FindByID(t.Context(), tenantID, clientID); err != nil || client != nil {
		t.Fatalf("client after quota refusal=%+v err=%v", client, err)
	}
	if usage, err := quotas.GetUsage(t.Context(), tenantID); err != nil || usage.OAuth2Clients != 0 || usage.Applications != 0 {
		t.Fatalf("usage after quota refusal=%+v err=%v", usage, err)
	}
}

//spec:covers REQ-APPLICATION-007: クォータの拒否で Application を作らず、クライアント作成と Application 作成の既存の確定順を保つ。
func TestOIDCCatalogQuotaRefusalPreservesTheExistingCommitOrder(t *testing.T) {
	for _, tc := range []struct {
		name        string
		quota       tenancydomain.TenantQuota
		wantClients int
	}{
		{"client quota", tenancydomain.TenantQuota{OAuth2Clients: new(0)}, 0},
		{"application quota", tenancydomain.TenantQuota{Applications: new(0)}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quotas := tenancy.NewMemoryModule().QuotaRepo
			if err := quotas.SetQuota(t.Context(), tenancydomain.DefaultTenantID, &tc.quota); err != nil {
				t.Fatal(err)
			}
			f := newSecretExampleFixtureWithQuota(t, quotas)
			response := adminJSON(t, f.e, http.MethodPost, "/api/admin/v1/applications", f.csrf, f.cookie, map[string]any{"name": "Quota client", "type": "service"})
			assertApplicationProblem(t, response, http.StatusUnprocessableEntity, "quota_exceeded")
			listed := adminJSON(t, f.e, http.MethodGet, "/api/admin/v1/applications", f.csrf, f.cookie, nil)
			var body struct {
				Applications []json.RawMessage `json:"applications"`
			}
			if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &body) != nil || len(body.Applications) != 0 {
				t.Fatalf("refusal created an application: status=%d body=%s", listed.Code, listed.Body.String())
			}
			clients, err := f.clients.FindAll(t.Context(), tenancydomain.DefaultTenantID)
			if err != nil || len(clients) != tc.wantClients {
				t.Fatalf("clients=%+v err=%v, want %d", clients, err, tc.wantClients)
			}
			usage, err := quotas.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
			if err != nil || usage.Applications != 0 || usage.OAuth2Clients != tc.wantClients {
				t.Fatalf("usage=%+v err=%v", usage, err)
			}
			if f.countEvents("QuotaExceeded") != 1 || f.countEvents("ApplicationCreated") != 0 || f.countEvents("AdminOAuth2ClientCreated") != tc.wantClients {
				t.Fatalf("events=%v", f.eventTypes())
			}
		})
	}
}

//spec:covers REQ-APPLICATION-007: 関連付けたクライアントを削除し、両方のクォータを一度だけ解放して再作成できる。
func TestOIDCCatalogDeleteReleasesQuotaAndRemovesTheOwnedClient(t *testing.T) {
	quotas := tenancy.NewMemoryModule().QuotaRepo
	if err := quotas.SetQuota(t.Context(), tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Applications: new(1), OAuth2Clients: new(1)}); err != nil {
		t.Fatal(err)
	}
	f := newSecretExampleFixtureWithQuota(t, quotas)
	applicationID, clientID, _ := f.createApplication(t)
	response := adminJSON(t, f.e, http.MethodDelete, "/api/admin/v1/applications/"+applicationID, f.csrf, f.cookie, nil)
	assertApplicationNoContent(t, response)
	client, err := f.clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, clientID)
	if err != nil || client != nil {
		t.Fatalf("deleted client=%+v err=%v", client, err)
	}
	usage, err := quotas.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil || usage.Applications != 0 || usage.OAuth2Clients != 0 {
		t.Fatalf("usage=%+v err=%v", usage, err)
	}
	f.createApplication(t)
}

//spec:covers REQ-APPLICATION-017: 組み込みクライアントの Application は、関連状態と使用量を変えずに削除を拒否する。
//verify:operation DeleteAdminApplication: 組み込みアプリケーションは 409 の Problem Details で削除を拒否する。
func TestFirstPartyApplicationDeletionIsRefused(t *testing.T) {
	quotas := tenancy.NewMemoryModule().QuotaRepo
	f := newSecretExampleFixtureWithPolicy(t, quotas, signinpolicy.NewMemoryModule())
	applicationID, clientID, _ := f.createApplication(t)
	client, err := f.clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, clientID)
	if err != nil || client == nil {
		t.Fatalf("client=%+v err=%v", client, err)
	}
	client.FirstParty = true
	if err := f.clients.Save(t.Context(), client); err != nil {
		t.Fatal(err)
	}
	path := "/api/admin/v1/applications/" + applicationID
	assignment := adminJSON(t, f.e, http.MethodPost, path+"/assignments", f.csrf, f.cookie, map[string]any{
		"subject_type": "user", "subject_id": "admin", "visibility": "visible",
	})
	if assignment.Code != http.StatusCreated && assignment.Code != http.StatusOK {
		t.Fatalf("assignment status=%d body=%s", assignment.Code, assignment.Body.String())
	}
	policy := adminJSON(t, f.e, http.MethodPut, path+"/sign-in-policy", f.csrf, f.cookie, map[string]any{
		"rules": []map[string]any{{"name": "MFA", "enabled": true, "required_authn": map[string]any{"strength": "mfa"}}},
	})
	if policy.Code != http.StatusOK {
		t.Fatalf("policy status=%d body=%s", policy.Code, policy.Body.String())
	}
	assignmentsBefore := adminJSON(t, f.e, http.MethodGet, path+"/assignments", f.csrf, f.cookie, nil)
	before := adminJSON(t, f.e, http.MethodGet, "/api/admin/v1/applications/"+applicationID, f.csrf, f.cookie, nil)
	usageBefore, err := quotas.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	eventCount := len(*f.events)
	for range 2 {
		response := adminJSON(t, f.e, http.MethodDelete, "/api/admin/v1/applications/"+applicationID, f.csrf, f.cookie, nil)
		if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "urn:idmagic:error:first_party_client_protected") {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	}
	after := adminJSON(t, f.e, http.MethodGet, "/api/admin/v1/applications/"+applicationID, f.csrf, f.cookie, nil)
	var beforeBody, afterBody map[string]any
	if err := json.Unmarshal(before.Body.Bytes(), &beforeBody); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after.Body.Bytes(), &afterBody); err != nil {
		t.Fatal(err)
	}
	if after.Code != http.StatusOK || !reflect.DeepEqual(beforeBody["application"], afterBody["application"]) || !reflect.DeepEqual(beforeBody["oidc"], afterBody["oidc"]) {
		t.Fatalf("before=%s after=%s", before.Body.String(), after.Body.String())
	}
	if !strings.Contains(after.Body.String(), `"deletion_protected":true`) {
		t.Fatalf("protection missing: %s", after.Body.String())
	}
	policyAfter := adminJSON(t, f.e, http.MethodGet, path+"/sign-in-policy", f.csrf, f.cookie, nil)
	assignmentsAfter := adminJSON(t, f.e, http.MethodGet, path+"/assignments", f.csrf, f.cookie, nil)
	var policyBeforeBody, policyAfterBody map[string]any
	if err := json.Unmarshal(policy.Body.Bytes(), &policyBeforeBody); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(policyAfter.Body.Bytes(), &policyAfterBody); err != nil {
		t.Fatal(err)
	}
	if assignmentsAfter.Code != http.StatusOK || assignmentsAfter.Body.String() != assignmentsBefore.Body.String() || policyAfter.Code != http.StatusOK || !reflect.DeepEqual(policyBeforeBody["policy"], policyAfterBody["policy"]) {
		t.Fatalf("assignments=%s policy=%s", assignmentsAfter.Body.String(), policyAfter.Body.String())
	}
	usageAfter, err := quotas.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil || !reflect.DeepEqual(usageBefore, usageAfter) || len(*f.events) != eventCount {
		t.Fatalf("usage before=%+v after=%+v err=%v events=%v", usageBefore, usageAfter, err, *f.events)
	}
	stored, err := f.clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, clientID)
	if err != nil || !reflect.DeepEqual(stored, client) {
		t.Fatalf("client=%+v err=%v", stored, err)
	}
}
