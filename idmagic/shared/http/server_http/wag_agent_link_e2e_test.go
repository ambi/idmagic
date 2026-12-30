package server_http_test

// 外部主体の対応先の決め方と、対応先の Agent の停止、所有者、区分、ガードレールが、
// WAG の交換と発行済みのトークンへ効くことを HTTP の入口から確かめる。

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

type wagLinkFixture struct {
	*wagFixture
	provider string
	server   string
}

const wagIndividualAgentID = "00000000-0000-4000-8000-000000000316"

func newWAGLinkFixture(t *testing.T) *wagLinkFixture {
	t.Helper()
	f := &wagLinkFixture{wagFixture: newWAGFixture(t)}
	f.setEnabled(wagRealm, true)
	f.provider = f.createProvider(wagRealm, f.key)
	f.server = f.registerResource(wagRealm)
	return f
}

// agent は接続先の割当を持つ Agent を置く。
func (f *wagLinkFixture) agent(id string, kind idmdomain.AgentKind) {
	f.t.Helper()
	f.seedAgent(wagRealm, id, kind)
	f.assign(wagRealm, f.server, id)
}

func (f *wagLinkFixture) present(id, subject string) (status int, body map[string]any) {
	f.t.Helper()
	assertion := f.assertion(wagRealm, f.key, id, func(_, claims map[string]any) { claims["sub"] = subject })
	response := f.exchange(wagRealm, assertion, wagResource, wagScope)
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		f.t.Fatal(err)
	}
	return response.Code, body
}

func (f *wagLinkFixture) issue(id, subject string) string {
	f.t.Helper()
	status, body := f.present(id, subject)
	if status != http.StatusOK {
		f.t.Fatalf("%s: %d %v", id, status, body)
	}
	return body["access_token"].(string)
}

func (f *wagLinkFixture) requireRefusal(id, subject, code string) {
	f.t.Helper()
	if status, body := f.present(id, subject); status != http.StatusBadRequest || body["error"] != code || body["access_token"] != nil {
		f.t.Fatalf("%s: %d %v, want %s", id, status, body, code)
	}
}

func (f *wagLinkFixture) requireActive(token string, want bool) {
	f.t.Helper()
	if got := f.stack.Introspect(f.t, wagRealm, token); got["active"] != want {
		f.t.Fatalf("introspection = %v, want active=%v", got, want)
	}
}

// auditReasons は、検証済みの外部主体ごとに、最も新しい交換の拒否理由を監査から返す。
func (f *wagLinkFixture) auditReasons() map[string]string {
	f.t.Helper()
	page := requireWAGStatus(f.t, f.admin(wagRealm, http.MethodGet, "/api/admin/v1/audit-events?type=WorkloadAuthorizationGrantExchanged", nil), http.StatusOK)
	reasons := map[string]string{}
	for _, item := range page["events"].([]any) {
		payload := item.(map[string]any)["payload"].(map[string]any)
		subject, _ := payload["externalSubject"].(string)
		if _, newer := reasons[subject]; !newer {
			reasons[subject], _ = payload["reason"].(string)
		}
	}
	return reasons
}

func wagTokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

//spec:covers REQ-WORKLOADIDENTITY-029, REQ-OAUTH2-110, REQ-OAUTH2-112: 個別を条件より優先し、個別が無効なら条件へ移らず、一致なしと条件の重なりは拒否して外部主体を監査に残す
func TestWAGResolvesTheExternalSubjectToOneAgent(t *testing.T) {
	t.Parallel()
	f := newWAGLinkFixture(t)
	f.agent(wagIndividualAgentID, idmdomain.AgentKindAutonomous)

	f.requireRefusal("unlinked", "workload/unlinked", "invalid_grant")
	group := f.link(wagRealm, f.provider, wagAgentID, wagEngineering())
	individual := f.link(wagRealm, f.provider, wagIndividualAgentID, map[string]any{"subject": "workload/one"})

	first, second := wagTokenClaims(t, f.issue("first", "workload/first")), wagTokenClaims(t, f.issue("second", "workload/second"))
	if first["agent_id"] != wagAgentID || second["agent_id"] != wagAgentID || first["sub"] == second["sub"] {
		t.Fatalf("conditional link: first=%v second=%v", first, second)
	}
	one := wagTokenClaims(t, f.issue("one", "workload/one"))
	basis, _ := one["wag"].(map[string]any)
	if one["agent_id"] != wagIndividualAgentID || one["principal_type"] != "agent" || basis["provider"] != f.provider || basis["agent_link"] != individual {
		t.Fatalf("individual link: %v", one)
	}

	requireWAGStatus(t, f.admin(wagRealm, http.MethodPatch, wagLinksPath+"/"+individual, map[string]any{"enabled": false}), http.StatusOK)
	f.requireRefusal("stopped", "workload/one", "invalid_grant")
	overlapping := f.link(wagRealm, f.provider, wagIndividualAgentID, map[string]any{"claims": []map[string]string{}})
	f.requireRefusal("overlap", "workload/overlap", "invalid_grant")

	// 片方の条件を外せば重なりはなくなり、残った条件の対応先に決まる。
	requireWAGStatus(t, f.admin(wagRealm, http.MethodPatch, wagLinksPath+"/"+group, map[string]any{"enabled": false}), http.StatusOK)
	if claims := wagTokenClaims(t, f.issue("remaining", "workload/remaining")); claims["agent_id"] != wagIndividualAgentID {
		t.Fatalf("remaining link %s: %v", overlapping, claims)
	}
	reasons := f.auditReasons()
	for subject, reason := range map[string]string{
		"workload/unlinked": "agent_not_linked", "workload/one": "agent_link_disabled", "workload/overlap": "ambiguous_agent_link", "workload/remaining": "",
	} {
		if got, found := reasons[subject]; !found || got != reason {
			t.Errorf("audit of %s = %q found=%v, want %q", subject, got, found, reason)
		}
	}
}

//spec:covers REQ-WORKLOADIDENTITY-028, REQ-OAUTH2-111, REQ-OAUTH2-114: 対応付けの追加、無効化と削除は発行済みのトークンを失効させる
func TestWAGLinkChangesRevokeIssuedTokens(t *testing.T) {
	t.Parallel()
	f := newWAGLinkFixture(t)
	f.agent(wagIndividualAgentID, idmdomain.AgentKindAutonomous)
	group := f.link(wagRealm, f.provider, wagAgentID, wagEngineering())

	token := f.issue("before-individual", "workload/one")
	f.requireActive(token, true)
	individual := f.link(wagRealm, f.provider, wagIndividualAgentID, map[string]any{"subject": "workload/one"})
	f.requireActive(token, false)

	token = f.issue("individual", "workload/one")
	requireWAGStatus(t, f.admin(wagRealm, http.MethodPatch, wagLinksPath+"/"+individual, map[string]any{"enabled": false}), http.StatusOK)
	f.requireActive(token, false)

	token = f.issue("group", "workload/two")
	if response := f.admin(wagRealm, http.MethodDelete, wagLinksPath+"/"+group, nil); response.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", response.Code, response.Body)
	}
	f.requireActive(token, false)
	f.requireRefusal("deleted", "workload/two", "invalid_grant")
}

//spec:covers REQ-OAUTH2-146, REQ-OAUTH2-114, REQ-WORKLOADIDENTITY-028: 対応先の Agent か所有者を止めると、新しい交換を拒否し、発行済みのトークンが無効になる
func TestWAGStopsWithTheLinkedAgentAndItsOwner(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string][2]string{
		"disabled": {http.MethodPost, "/api/admin/v1/agents/" + wagIndividualAgentID + "/disable"},
		"killed":   {http.MethodPost, "/api/admin/v1/agents/" + wagIndividualAgentID + "/kill"},
		"deleted":  {http.MethodDelete, "/api/admin/v1/agents/" + wagIndividualAgentID},
		"owner":    {http.MethodPost, "/api/admin/v1/users/" + stack.UserID + "/disable"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newWAGLinkFixture(t)
			f.agent(wagIndividualAgentID, idmdomain.AgentKindAutonomous)
			// 個別の対応先が止まっても、条件の対応先へ移らない。
			f.link(wagRealm, f.provider, wagAgentID, wagEngineering())
			f.link(wagRealm, f.provider, wagIndividualAgentID, map[string]any{"subject": "workload/one"})
			token := f.issue("before", "workload/one")
			f.requireActive(token, true)
			if response := f.admin(wagRealm, stop[0], stop[1], nil); response.Code/100 != 2 {
				t.Fatalf("stop: %d %s", response.Code, response.Body)
			}
			f.requireActive(token, false)
			f.requireRefusal("after", "workload/one", "invalid_grant")
		})
	}
}

//spec:covers REQ-OAUTH2-146: Agent が Active のままでも、所有者が有効でなければ発行しない
func TestWAGRequiresAnActiveOwner(t *testing.T) {
	t.Parallel()
	f := newWAGLinkFixture(t)
	f.agent(wagIndividualAgentID, idmdomain.AgentKindAutonomous)
	f.link(wagRealm, f.provider, wagIndividualAgentID, map[string]any{"subject": "workload/one"})
	// 管理 API での無効化は所有する Agent も止めるので、所有者だけが無効な状態は保存先に直接作る。
	owner, err := f.stack.Users.FindBySub(f.stack.RealmContext(t, wagRealm), stack.UserID)
	if err != nil || owner == nil {
		t.Fatalf("owner=%v err=%v", owner, err)
	}
	disabled := *owner
	disabled.Lifecycle.Status = idmdomain.UserStatusDisabled
	if err := testing_put.User(f.stack.RealmContext(t, wagRealm), f.stack.Users, &disabled); err != nil {
		t.Fatal(err)
	}
	f.requireRefusal("orphaned", "workload/one", "invalid_grant")
	if reason := f.auditReasons()["workload/one"]; reason != "agent_owner_inactive" {
		t.Fatalf("reason = %q", reason)
	}
}

//spec:covers REQ-OAUTH2-146, REQ-OAUTH2-073, REQ-OAUTH2-050: 承認を要する Agent には発行せず、ガードレールの上限と拒否を適用して評価を監査に残し、拒否は WAG を消費しない
func TestWAGAppliesTheAgentKindAndGuardrails(t *testing.T) {
	t.Parallel()
	f := newWAGLinkFixture(t)
	const supervisedID = "00000000-0000-4000-8000-000000000317"
	f.agent(supervisedID, idmdomain.AgentKindSupervised)
	f.agent(wagIndividualAgentID, idmdomain.AgentKindAutonomous)
	f.link(wagRealm, f.provider, supervisedID, map[string]any{"subject": "workload/supervised"})
	f.link(wagRealm, f.provider, wagIndividualAgentID, map[string]any{"subject": "workload/one"})
	f.requireRefusal("supervised", "workload/supervised", "unauthorized_client")

	policy := "/api/admin/v1/agents/" + wagIndividualAgentID + "/guardrail-policy"
	saved := requireWAGStatus(t, f.admin(wagRealm, http.MethodPut, policy, map[string]any{"max_token_ttl_seconds": 30, "expected_version": ""}), http.StatusOK)
	status, body := f.present("short", "workload/one")
	if status != http.StatusOK || body["expires_in"].(float64) > 30 {
		t.Fatalf("limited lifetime: %d %v", status, body)
	}
	claims := wagTokenClaims(t, body["access_token"].(string))
	if lifetime := claims["exp"].(float64) - claims["iat"].(float64); lifetime > 30 {
		t.Fatalf("exp - iat = %v", lifetime)
	}

	saved = requireWAGStatus(t, f.admin(wagRealm, http.MethodPut, policy, map[string]any{
		"allowed_resources": []string{"https://other.example.test/mcp"}, "expected_version": saved["version"],
	}), http.StatusOK)
	f.requireRefusal("guarded", "workload/one", "access_denied")
	requireWAGStatus(t, f.admin(wagRealm, http.MethodPut, policy, map[string]any{
		"allowed_resources": []string{wagResource}, "expected_version": saved["version"],
	}), http.StatusOK)
	f.issue("guarded", "workload/one")

	log := f.admin(wagRealm, http.MethodGet, "/api/admin/v1/audit-events?type=AgentGuardrailEvaluated", nil)
	for _, outcome := range []string{`"allowed"`, `"denied"`} {
		if !strings.Contains(log.Body.String(), outcome) {
			t.Errorf("guardrail audit does not contain %s: %s", outcome, log.Body)
		}
	}
	issued := f.admin(wagRealm, http.MethodGet, "/api/admin/v1/audit-events?type=AccessTokenIssued", nil)
	if !strings.Contains(issued.Body.String(), `"agentId":"`+wagIndividualAgentID+`"`) {
		t.Errorf("issuance audit does not name the agent: %s", issued.Body)
	}
}

//spec:covers REQ-OAUTH2-115: WAG から発行したトークンは subject_token としても actor_token としても交換できない
func TestWAGTokenCannotBeExchanged(t *testing.T) {
	t.Parallel()
	f := newWAGGatewayFixture(t)
	f.assign(t)
	f.assignScopes(t, f.server.ID, "agent", fixtureAgentA1, "tools:read")
	token := f.token(t, "exchange")
	own := f.clientCredentials(t, agentClientID(fixtureAgentA1))
	const accessTokenType = "urn:ietf:params:oauth:token-type:access_token"
	// 理由の文で、委任の有無などの後段の判定ではなく、発行の根拠による拒否であることを確かめる。
	descriptions := map[string]string{"subject": "The subject_token is invalid or expired.", "actor": "actor_token is invalid or revoked"}
	for name, form := range map[string]url.Values{
		"subject": {"subject_token": {token}, "subject_token_type": {accessTokenType}},
		"actor":   {"subject_token": {own}, "subject_token_type": {accessTokenType}, "actor_token": {token}, "actor_token_type": {accessTokenType}},
	} {
		form.Set("grant_type", "urn:ietf:params:oauth:grant-type:token-exchange")
		form.Set("resource", agentRevocationResource)
		if status, body := f.agentRevocationFixture.post(t, "token", agentClientID(fixtureAgentA1), form); status != http.StatusBadRequest || body["error"] != "invalid_grant" || body["error_description"] != descriptions[name] {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}
}
