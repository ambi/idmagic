package server_http_test

// 受信側が `/token` で得たアクセストークンだけで、設定メタデータの発見からストリームの作成までを
// 進められることを確かめる。トークンの発行とクライアントの許可は OAuth2、ストリームは SharedSignals が
// 持つので、二つを結んだ組み立て地点で確かめる。操作ごとの規則は SharedSignals のテストが確かめる。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-SHAREDSIGNALS-021, REQ-SHAREDSIGNALS-022, CAEPINTEROP-SCOPES, SSF10-METADATA: client_credentials で得たトークンで、メタデータが示すエンドポイントにストリームを作れ、管理者が許可を外すと、有効なままのトークンでも 403 になる。
func TestReceiverConnectsWithItsOwnAccessToken(t *testing.T) {
	t.Parallel()
	s := stack.New(t, stack.WithOAuth2Clients(), stack.WithTokenIssuance(), stack.WithAgentRevocation())
	secret := "receiver-secret"
	hash := oauthdomain.HashClientSecret(secret)
	now := time.Now().UTC()
	client := &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "receiver", ClientSecretHash: &hash,
		ClientType: spec.ClientConfidential, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, Scope: "ssf.read ssf.manage",
		IDTokenSignedResponseAlg: "RS256", FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_oauth2.PutClient(t.Context(), s.Clients, client); err != nil {
		t.Fatal(err)
	}
	do := func(request *http.Request, want int) map[string]any {
		t.Helper()
		recorder := httptest.NewRecorder()
		s.Echo.ServeHTTP(recorder, request)
		var body map[string]any
		if recorder.Code != want || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
			t.Fatalf("%s %s: status=%d body=%s, want %d", request.Method, request.URL, recorder.Code, recorder.Body.String(), want)
		}
		return body
	}

	metadata := do(httptest.NewRequest(http.MethodGet, stack.Issuer+"/.well-known/ssf-configuration/realms/default", http.NoBody), http.StatusOK)

	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"ssf.manage"}}
	tokenRequest := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default/token", strings.NewReader(form.Encode()))
	tokenRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenRequest.SetBasicAuth(client.ClientID, secret)
	token := do(tokenRequest, http.StatusOK)["access_token"].(string)

	manage := func(method, target, body string, want int) map[string]any {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		return do(request, want)
	}
	endpoint := metadata["configuration_endpoint"].(string)
	created := manage(http.MethodPost, endpoint, `{"events_requested":["https://schemas.openid.net/secevent/caep/event-type/session-revoked"],
		"delivery":{"method":"urn:ietf:rfc:8935","endpoint_url":"https://receiver.example/events"}}`, http.StatusCreated)
	if created["iss"] != metadata["issuer"] || created["aud"] != client.ClientID {
		t.Fatalf("created=%v metadata=%v", created, metadata)
	}

	client.Scope = "openid"
	if err := testing_oauth2.PutClient(t.Context(), s.Clients, client); err != nil {
		t.Fatal(err)
	}
	manage(http.MethodGet, endpoint+"?stream_id="+created["stream_id"].(string), "", http.StatusForbidden)
}
