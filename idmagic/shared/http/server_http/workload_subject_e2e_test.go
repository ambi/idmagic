package server_http_test

// 検証したワークロードの主体が、信頼設定の選択に従ってトークンとイントロスペクションに現れ、
// 監査には選択によらず残ることを、製品と同じ `Register` の組み立てで確かめる。信頼設定の選択と
// トークンの発行は別のモジュールにあるので、結線が欠けると単体テストが通ったまま主体が失われる。

import (
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"testing"
	"time"

	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

const trustBundlesPath = "/api/admin/v1/workload-identity/trust-bundles"

// lastEventPayload は、最後に発行された種類 eventType のイベントを、監査へ送る JSON の形で返す。
func (f *publicSetupPath) lastEventPayload(t *testing.T, eventType string) map[string]any {
	t.Helper()
	for _, event := range slices.Backward(f.s.Events.All()) {
		if event.EventType() != eventType {
			continue
		}
		raw, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		payload := map[string]any{}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	t.Fatalf("no %s event was emitted", eventType)
	return nil
}

func assertWorkload(t *testing.T, name string, body map[string]any, want any) {
	t.Helper()
	if got := body["workload"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: workload=%v, want %v", name, got, want)
	}
}

func assertEventSubject(t *testing.T, name string, payload map[string]any, subject, issuer any) {
	t.Helper()
	if payload["subject"] != subject || payload["issuer"] != issuer {
		t.Fatalf("%s: subject=%v issuer=%v, want %v and %v", name, payload["subject"], payload["issuer"], subject, issuer)
	}
}

//spec:covers REQ-OAUTH2-148, REQ-WORKLOADIDENTITY-001, REQ-WORKLOADIDENTITY-008: 信頼設定のデフォルトでは交換したトークンとイントロスペクションに workload がなく、管理 API で有効にすると iss と sub が現れ、再交換で引き継がれる。監査には設定によらず主体と発行者が残り、署名を検証できない拒否には残らない。
func TestWorkloadSubjectFollowsTheTrustBundleThroughTokenExchange(t *testing.T) {
	t.Parallel()
	const issuer, subject = "https://workloads.example", "system:serviceaccount:prod:doc-agent"
	f := newPublicSetupPath(t, stack.WithAccessControl())
	owner := f.user(t, "workload-subject-owner")
	clientID, key := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	agentID := f.agent(t, owner, clientID, "autonomous")
	otherClient, otherKey := f.keyClient(t, "read", "urn:ietf:params:oauth:grant-type:token-exchange")
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	f.resource(t, gatewayClient)
	f.relation(t, "writes", "agent", agentID)
	workloadKey, jwk, _ := tpDPoPKey(t)
	jwk["kid"] = "setup-key"
	bundle := f.request(t, http.MethodPost, trustBundlesPath, map[string]any{
		"name": "Workload subject trust", "trust_domain": "cluster", "issuer": issuer,
		"accepted_audiences": []string{"idmagic-workload"}, "jwks": map[string]any{"keys": []any{jwk}},
	}, f.admin, http.StatusCreated)
	if bundle["include_subject_in_tokens"] != false {
		t.Fatalf("include_subject_in_tokens=%v, want false by default", bundle["include_subject_in_tokens"])
	}
	bundlePath := trustBundlesPath + "/" + setupString(t, bundle, "id")
	f.request(t, http.MethodPost, bundlePath+"/bindings",
		map[string]any{"subject_pattern": "system:serviceaccount:prod:*", "agent_id": agentID}, f.admin, http.StatusCreated)

	attestation := func(signer *rsa.PrivateKey) string {
		now := time.Now().UTC()
		return setupJWT(t, signer, map[string]any{
			"iss": issuer, "sub": subject, "aud": "idmagic-workload",
			"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
		})
	}
	exchange := func(signer *rsa.PrivateKey, requester, tokenType, token string, want int) map[string]any {
		return f.signedForm(t, signer, requester, "/token", url.Values{
			"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
			"subject_token_type": {"urn:ietf:params:oauth:token-type:" + tokenType}, "subject_token": {token},
			"scope": {"read"}, "resource": {setupResource},
		}, want)
	}
	introspect := func(token string) map[string]any {
		active := f.signedForm(t, key, clientID, "/introspect", url.Values{"token": {token}}, http.StatusOK)
		if active["active"] != true {
			t.Fatalf("introspection=%v, want active", active)
		}
		return active
	}

	hidden := setupString(t, exchange(key, clientID, "jwt", attestation(workloadKey), http.StatusOK), "access_token")
	assertWorkload(t, "デフォルトのトークン", unverifiedClaims(t, hidden), nil)
	assertWorkload(t, "デフォルトのイントロスペクション", introspect(hidden), nil)
	assertEventSubject(t, "交換", f.lastEventPayload(t, "WorkloadTokenExchanged"), subject, issuer)

	updated := f.request(t, http.MethodPatch, bundlePath, map[string]any{"include_subject_in_tokens": true}, f.admin, http.StatusOK)
	if updated["include_subject_in_tokens"] != true {
		t.Fatalf("include_subject_in_tokens=%v after the update, want true", updated["include_subject_in_tokens"])
	}
	want := map[string]any{"iss": issuer, "sub": subject}
	shown := setupString(t, exchange(key, clientID, "jwt", attestation(workloadKey), http.StatusOK), "access_token")
	assertWorkload(t, "有効にしたトークン", unverifiedClaims(t, shown), want)
	assertWorkload(t, "有効にしたイントロスペクション", introspect(shown), want)

	again := setupString(t, exchange(key, clientID, "access_token", shown, http.StatusOK), "access_token")
	assertWorkload(t, "再交換したトークン", unverifiedClaims(t, again), want)

	exchange(otherKey, otherClient, "jwt", attestation(workloadKey), http.StatusBadRequest)
	rejected := f.lastEventPayload(t, "WorkloadAttestationRejected")
	if rejected["reason"] != "client_not_bound" {
		t.Fatalf("reason=%v, want client_not_bound", rejected["reason"])
	}
	assertEventSubject(t, "束縛のない拒否", rejected, subject, issuer)

	exchange(key, clientID, "jwt", attestation(otherKey), http.StatusBadRequest)
	rejected = f.lastEventPayload(t, "WorkloadAttestationRejected")
	if rejected["reason"] != "invalid_signature" {
		t.Fatalf("reason=%v, want invalid_signature", rejected["reason"])
	}
	assertEventSubject(t, "署名を検証できない拒否", rejected, nil, nil)
}

// includeSubjectInTokens は、登録済みのすべての信頼設定で主体の記載を有効にする。
func (f *publicSetupPath) includeSubjectInTokens(t *testing.T) {
	t.Helper()
	listed := f.request(t, http.MethodGet, trustBundlesPath, nil, f.admin, http.StatusOK)
	bundles, _ := listed["trust_bundles"].([]any)
	if len(bundles) == 0 {
		t.Fatalf("no trust bundle is registered: %v", listed)
	}
	for _, value := range bundles {
		bundle, _ := value.(map[string]any)
		f.request(t, http.MethodPatch, trustBundlesPath+"/"+setupString(t, bundle, "id"),
			map[string]any{"include_subject_in_tokens": true}, f.admin, http.StatusOK)
	}
}

//spec:covers REQ-OAUTH2-148, REQ-OAUTH2-089: spiffe_jwt のクライアントの client_credentials のトークンは、信頼設定で有効にしたときだけ workload に SPIFFE ID を持つ。発行者を登録していない信頼設定では、JWT-SVID に iss があっても iss を載せない。再生した JWT-SVID の拒否も主体を監査に残す。
func TestSpiffeClientCredentialsCarryTheWorkloadSubjectWhenAllowed(t *testing.T) {
	t.Parallel()
	f := newSpiffeClientAuthFixture(t)
	form := func() url.Values { return url.Values{"client_id": {f.clientID}} }
	hidden := setupString(t, f.token(t, form(), spiffeSVIDClaims(), http.StatusOK), "access_token")
	assertWorkload(t, "デフォルトのトークン", unverifiedClaims(t, hidden), nil)

	f.includeSubjectInTokens(t)
	claims := spiffeSVIDClaims()
	claims["iss"], claims["jti"] = "https://unchecked.example", "workload-subject-svid"
	shown := setupString(t, f.token(t, form(), claims, http.StatusOK), "access_token")
	assertWorkload(t, "有効にしたトークン", unverifiedClaims(t, shown), map[string]any{"sub": spiffeWorkloadID})
	assertEventSubject(t, "認証", f.lastEventPayload(t, "WorkloadClientAuthenticated"), spiffeWorkloadID, nil)

	assertInvalidClient(t, "再生", f.token(t, form(), claims, http.StatusUnauthorized))
	rejected := f.lastEventPayload(t, "WorkloadAttestationRejected")
	if rejected["reason"] != "replayed" {
		t.Fatalf("reason=%v, want replayed", rejected["reason"])
	}
	assertEventSubject(t, "再生の拒否", rejected, spiffeWorkloadID, nil)
}

//spec:covers REQ-OAUTH2-148, REQ-OAUTH2-108: federated_jwt のクライアントの client_credentials のトークンは、信頼設定で有効にすると workload に発行者と主体を持ち、認証の監査にも両方が残る。
func TestFederatedClientCredentialsCarryTheWorkloadSubjectWhenAllowed(t *testing.T) {
	t.Parallel()
	f := newFederatedClientAuthFixture(t)
	issue := func() map[string]any {
		issued := f.token(t, url.Values{"client_id": {f.clientID}}, setupJWT(t, f.tokenKey, federatedClaims()), http.StatusOK)
		return unverifiedClaims(t, setupString(t, issued, "access_token"))
	}
	assertWorkload(t, "デフォルトのトークン", issue(), nil)
	assertEventSubject(t, "認証", f.lastEventPayload(t, "WorkloadClientAuthenticated"), federatedSubject, federatedIssuer)
	f.includeSubjectInTokens(t)
	assertWorkload(t, "有効にしたトークン", issue(), map[string]any{"iss": federatedIssuer, "sub": federatedSubject})
}

// workload はトークンの主体を得たワークロードを示す。クライアントの認証に使っただけのワークロードを
// 載せると、主体ではなく行為者を示すことになる。
//
//spec:covers REQ-OAUTH2-148: spiffe_jwt のクライアントが client_credentials 以外のグラントで得るトークンは、認証に使った JWT-SVID の主体を workload に持たない。
func TestClientAuthenticationSubjectIsNotCarriedByOtherGrants(t *testing.T) {
	t.Parallel()
	f := newSpiffeClientAuthFixture(t, stack.WithAccessControl())
	registered := f.request(t, http.MethodPost, "/api/admin/v1/clients", map[string]any{
		"client_type": "confidential", "scope": "read", "token_endpoint_auth_method": "spiffe_jwt",
		"grant_types": []string{"client_credentials", "urn:ietf:params:oauth:grant-type:token-exchange"},
	}, f.admin, http.StatusCreated)
	client, _ := registered["client"].(map[string]any)
	clientID := setupString(t, client, "client_id")
	f.request(t, http.MethodPost, "/api/admin/v1/agents/"+f.agentID+"/credentials",
		map[string]any{"client_id": clientID}, f.admin, http.StatusNoContent)
	gatewayClient, _ := f.keyClient(t, "read", "client_credentials")
	f.resource(t, gatewayClient)
	f.relation(t, "writes", "agent", f.agentID)
	token := func(form url.Values) string {
		form.Set("client_id", clientID)
		form.Set("scope", "read")
		form.Set("resource", setupResource)
		form.Set("client_assertion_type", spiffeAssertionType)
		form.Set("client_assertion", setupJWT(t, f.svidKey, spiffeSVIDClaims()))
		return setupString(t, f.post(t, "/token", form, http.StatusOK), "access_token")
	}
	withoutWorkload := token(url.Values{"grant_type": {"client_credentials"}})
	f.includeSubjectInTokens(t)
	assertWorkload(t, "client_credentials", unverifiedClaims(t, token(url.Values{"grant_type": {"client_credentials"}})),
		map[string]any{"sub": spiffeWorkloadID})
	exchanged := token(url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "subject_token": {withoutWorkload},
	})
	assertWorkload(t, "workload のないトークンの交換", unverifiedClaims(t, exchanged), nil)
}
