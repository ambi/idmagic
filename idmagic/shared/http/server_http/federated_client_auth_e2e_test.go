package server_http_test

// OIDC のワークロードのトークンによるクライアント認証 (federated_jwt) を、製品と同じ `Register` の
// 組み立てで確かめる。準備は公開の管理 API だけで行う。OAuth2 のクライアント認証へ
// WorkloadIdentity の oidc の検証が結ばれていなければ、正しいトークンも拒否される。

import (
	"crypto/rand"
	"crypto/rsa"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

const (
	jwtBearerAssertionType = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
	federatedIssuer        = "https://k8s.example"
	federatedSubject       = "system:serviceaccount:prod:doc-agent"
)

type federatedClientAuthFixture struct {
	*publicSetupPath
	clientID    string
	agentID     string
	otherClient string
	tokenKey    *rsa.PrivateKey
}

// newFederatedClientAuthFixture は、`federated_jwt` のクライアントを束縛した Agent と、その Agent へ
// ServiceAccount を対応付けた `oidc` の信頼設定を公開 API で作る。もう一つの `federated_jwt` の
// クライアントは別の Agent に束縛し、対応付けの先と異なるクライアントとして使う。
// SPIFFE の信頼設定も置き、`federated_jwt` が `spiffe` の信頼設定を使わないことを確かめる。
func newFederatedClientAuthFixture(t *testing.T) *federatedClientAuthFixture {
	t.Helper()
	f := &federatedClientAuthFixture{publicSetupPath: newPublicSetupPath(t)}
	owner := f.user(t, "federated-client-owner")
	f.clientID = f.clientWithMethod(t, "federated_jwt")
	f.agentID = f.agent(t, owner, f.clientID, "autonomous")
	f.otherClient = f.clientWithMethod(t, "federated_jwt")
	f.agent(t, owner, f.otherClient, "autonomous")

	key, jwk, _ := tpDPoPKey(t)
	jwk["kid"], jwk["use"] = "setup-key", "sig"
	f.tokenKey = key
	bundle := f.request(t, http.MethodPost, "/api/admin/v1/workload-identity/trust-bundles", map[string]any{
		"name": "Kubernetes", "profile": "oidc", "trust_domain": "k8s-prod", "issuer": federatedIssuer,
		"accepted_audiences": []string{"idmagic-workload"}, "max_subject_token_ttl_seconds": 600,
		"jwks": map[string]any{"keys": []any{jwk}},
	}, f.admin, http.StatusCreated)
	f.request(t, http.MethodPost, "/api/admin/v1/workload-identity/trust-bundles/"+setupString(t, bundle, "id")+"/bindings",
		map[string]any{"subject_pattern": "system:serviceaccount:prod:*", "agent_id": f.agentID}, f.admin, http.StatusCreated)

	spiffeJWK := maps.Clone(jwk)
	spiffeJWK["use"] = "jwt-svid"
	spiffe := f.request(t, http.MethodPost, "/api/admin/v1/workload-identity/trust-bundles", map[string]any{
		"name": "SPIFFE", "profile": "spiffe", "trust_domain": "example.org", "issuer": "https://spire.example",
		"accepted_audiences": []string{"idmagic-workload"},
		"jwks":               map[string]any{"spiffe_sequence": 1, "keys": []any{spiffeJWK}},
	}, f.admin, http.StatusCreated)
	f.request(t, http.MethodPost, "/api/admin/v1/workload-identity/trust-bundles/"+setupString(t, spiffe, "id")+"/bindings",
		map[string]any{"subject_pattern": "spiffe://example.org/ns/prod/sa/*", "agent_id": f.agentID}, f.admin, http.StatusCreated)
	return f
}

func (f *federatedClientAuthFixture) clientWithMethod(t *testing.T, method string) string {
	t.Helper()
	registered := f.request(t, http.MethodPost, "/api/admin/v1/clients", map[string]any{
		"client_type": "confidential", "grant_types": []string{"client_credentials"}, "scope": "read",
		"token_endpoint_auth_method": method,
	}, f.admin, http.StatusCreated)
	client, ok := registered["client"].(map[string]any)
	if !ok {
		t.Fatalf("registration has no client: %v", registered)
	}
	return setupString(t, client, "client_id")
}

// federatedClaims は Kubernetes の投影 ServiceAccount トークンの形のクレームを返す。
func federatedClaims() map[string]any {
	now := time.Now().UTC()
	return map[string]any{
		"iss": federatedIssuer, "sub": federatedSubject, "aud": []string{spiffeRealmIssuer},
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "jti": rand.Text(),
	}
}

func (f *federatedClientAuthFixture) token(t *testing.T, form url.Values, assertion string, want int) map[string]any {
	t.Helper()
	form.Set("grant_type", "client_credentials")
	form.Set("scope", "read")
	form.Set("client_assertion_type", jwtBearerAssertionType)
	form.Set("client_assertion", assertion)
	return (&spiffeClientAuthFixture{publicSetupPath: f.publicSetupPath}).post(t, "/token", form, want)
}

func (f *federatedClientAuthFixture) rejectionReasons() []string {
	var reasons []string
	for _, event := range f.s.Events.All() {
		if rejected, ok := event.(*workloaddomain.WorkloadAttestationRejected); ok &&
			rejected.Usage == workloaddomain.AttestationUsageClientAuthentication {
			reasons = append(reasons, rejected.Reason)
		}
	}
	return reasons
}

//spec:covers REQ-OAUTH2-108, REQ-WORKLOADIDENTITY-019, AIMS00-AGENT-CLIENT-AUTH: 公開 API で登録した `federated_jwt` の Agent のクライアントが、OIDC のワークロードのトークンと `client_id` だけで `client_credentials` のトークンを得て、認証方式と主体を載せた `WorkloadClientAuthenticated` が残る。同じトークンは二度目も受け付ける。
func TestFederatedJWTAuthenticatesAgentClientWithWorkloadToken(t *testing.T) {
	t.Parallel()
	f := newFederatedClientAuthFixture(t)
	assertion := setupJWT(t, f.tokenKey, federatedClaims())
	for range 2 {
		issued := f.token(t, url.Values{"client_id": {f.clientID}}, assertion, http.StatusOK)
		if claims := unverifiedClaims(t, setupString(t, issued, "access_token")); claims["sub"] != f.clientID {
			t.Fatalf("access token subject=%v, want %s", claims["sub"], f.clientID)
		}
	}
	var authenticated []*workloaddomain.WorkloadClientAuthenticated
	for _, event := range f.s.Events.All() {
		if e, ok := event.(*workloaddomain.WorkloadClientAuthenticated); ok {
			authenticated = append(authenticated, e)
		}
	}
	if len(authenticated) != 2 || authenticated[0].AuthMethod != "federated_jwt" ||
		authenticated[0].Subject != federatedSubject || authenticated[0].AgentID != f.agentID ||
		authenticated[0].ClientID != f.clientID {
		t.Fatalf("WorkloadClientAuthenticated = %+v, want two federated_jwt events for %s", authenticated, f.agentID)
	}
}

//spec:covers REQ-OAUTH2-108, REQ-WORKLOADIDENTITY-019: `aud` が発行者だけでないもの、未登録の発行者、`spiffe` の信頼設定の JWT-SVID、関連付けに一致しないもの、最大 TTL を超えるもの、期限切れは 401 invalid_client を受け、用途 client_authentication の拒否の理由が残る。
func TestFederatedJWTRejectsTokensOutsideTheOIDCTrustBundle(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		mutate func(map[string]any)
		reason string
	}{
		"aud が信頼設定の audience": {func(c map[string]any) { c["aud"] = []string{"idmagic-workload"} }, "audience_mismatch"},
		"aud が発行者とほかの値":       {func(c map[string]any) { c["aud"] = []string{spiffeRealmIssuer, "https://other.example"} }, "audience_mismatch"},
		"aud がトークンエンドポイント":    {func(c map[string]any) { c["aud"] = spiffeRealmIssuer + "/token" }, "audience_mismatch"},
		"未登録の発行者":             {func(c map[string]any) { c["iss"] = "https://other-k8s.example" }, "unregistered_issuer"},
		"spiffe の信頼設定の JWT-SVID": {func(c map[string]any) {
			c["iss"], c["sub"] = "https://spire.example", "spiffe://example.org/ns/prod/sa/worker"
		}, "unregistered_issuer"},
		"関連付けに一致しない":  {func(c map[string]any) { c["sub"] = "system:serviceaccount:dev:doc-agent" }, "no_binding_match"},
		"最大 TTL を超える": {func(c map[string]any) { c["exp"] = time.Now().Add(20 * time.Minute).Unix() }, "ttl_exceeded"},
		"exp が過去":     {func(c map[string]any) { c["exp"] = time.Now().Add(-10 * time.Minute).Unix() }, "expired"},
	} {
		t.Run(name+"は拒否する", func(t *testing.T) {
			f := newFederatedClientAuthFixture(t)
			claims := federatedClaims()
			tc.mutate(claims)
			assertInvalidClient(t, name, f.token(t, url.Values{"client_id": {f.clientID}}, setupJWT(t, f.tokenKey, claims), http.StatusUnauthorized))
			if got := f.rejectionReasons(); !slices.Equal(got, []string{tc.reason}) {
				t.Fatalf("rejection reasons = %v, want [%s]", got, tc.reason)
			}
			f.s.Events.AssertNotEmitted(t, "WorkloadClientAuthenticated")
		})
	}
}

//spec:covers REQ-OAUTH2-108, REQ-WORKLOADIDENTITY-019: 関連付けの Agent に束縛していない `federated_jwt` のクライアント、`client_id` の省略（`sub` と等しい `client_id` の `federated_jwt` のクライアントがあっても）、`federated_jwt` でないクライアントは 401 invalid_client を受ける。
func TestFederatedJWTAuthenticatesOnlyNamedClientsOfTheMappedAgent(t *testing.T) {
	t.Parallel()
	f := newFederatedClientAuthFixture(t)
	original, err := f.s.Clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, f.otherClient)
	if err != nil || original == nil {
		t.Fatalf("FindByID: %v, %v", original, err)
	}
	named := *original
	named.ClientID = federatedSubject
	if err := testing_oauth2.PutClient(t.Context(), f.s.Clients, &named); err != nil {
		t.Fatal(err)
	}
	keyClient, _ := f.keyClient(t, "read", "client_credentials")
	spiffeClient := f.clientWithMethod(t, "spiffe_jwt")
	for name, form := range map[string]url.Values{
		"別の Agent のクライアント":        {"client_id": {f.otherClient}},
		"client_id の省略":           {},
		"private_key_jwt のクライアント": {"client_id": {keyClient}},
		"spiffe_jwt のクライアント":      {"client_id": {spiffeClient}},
		"未登録の client_id":          {"client_id": {"unknown-client"}},
	} {
		t.Run(name+"は拒否する", func(t *testing.T) {
			assertInvalidClient(t, name, f.token(t, form, setupJWT(t, f.tokenKey, federatedClaims()), http.StatusUnauthorized))
		})
	}
}

//spec:covers REQ-OAUTH2-108: メタデータは `federated_jwt` を三つの認証方式の一覧に載せ、イントロスペクションも同じトークンで認証できる。
func TestMetadataAdvertisesFederatedJWT(t *testing.T) {
	t.Parallel()
	f := newFederatedClientAuthFixture(t)
	metadata := f.request(t, http.MethodGet, "/.well-known/oauth-authorization-server", nil, nil, http.StatusOK)
	for _, field := range []string{
		"token_endpoint_auth_methods_supported", "introspection_endpoint_auth_methods_supported",
		"revocation_endpoint_auth_methods_supported",
	} {
		if methods := stringsOf(t, metadata, field); !slices.Contains(methods, "federated_jwt") {
			t.Fatalf("%s=%v, want federated_jwt", field, methods)
		}
	}
	assertion := setupJWT(t, f.tokenKey, federatedClaims())
	issued := f.token(t, url.Values{"client_id": {f.clientID}}, assertion, http.StatusOK)
	active := (&spiffeClientAuthFixture{publicSetupPath: f.publicSetupPath}).post(t, "/introspect", url.Values{
		"token": {setupString(t, issued, "access_token")}, "client_id": {f.clientID},
		"client_assertion_type": {jwtBearerAssertionType}, "client_assertion": {assertion},
	}, http.StatusOK)
	if active["active"] != true {
		t.Fatalf("introspection with a workload token=%v, want active", active)
	}
}
