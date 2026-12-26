package server_http_test

import (
	"maps"
	"net/http"
	"net/url"
	"testing"
)

// Group が所有する Agent は、Active なメンバーが一人でもいる間は発行を続け、いなくなると止まる。メンバーの停止は
// Agent の状態を変えないので、メンバーが戻れば Agent を操作せずに再開する。
//
//spec:covers REQ-OAUTH2-046, EX-OAUTH2-046-08, REQ-IDMANAGEMENT-073, REQ-IDMANAGEMENT-081: Group の所有者を Active なメンバーの有無で判定し、発行を続けるか invalid_client で拒否する
func TestGroupOwnedAgentIssuesWhileAMemberIsActive(t *testing.T) {
	t.Parallel()
	f := newPublicSetupPath(t)
	first, second := f.user(t, "first-operator"), f.user(t, "second-operator")
	group := setupString(t, f.request(t, http.MethodPost, "/api/admin/v1/groups", map[string]any{"name": "Agent operators"}, f.admin, http.StatusCreated), "id")
	create := func(name string, owner map[string]any, want int) map[string]any {
		t.Helper()
		body := map[string]any{"name": name, "kind": "autonomous"}
		maps.Copy(body, owner)
		return f.request(t, http.MethodPost, "/api/admin/v1/agents", body, f.admin, want)
	}
	if refused := create("Empty group", map[string]any{"owner_group_id": group}, http.StatusUnprocessableEntity); refused["type"] != "urn:idmagic:error:agent_owner_not_found" {
		t.Fatalf("a group without active members=%v", refused)
	}
	for _, member := range []string{first, second} {
		f.request(t, http.MethodPost, "/api/admin/v1/groups/"+group+"/members/"+member, nil, f.admin, http.StatusNoContent)
	}
	if refused := create("Two owners", map[string]any{"owner_group_id": group, "owner_user_id": first}, http.StatusUnprocessableEntity); refused["type"] != "urn:idmagic:error:agent_owner_required" {
		t.Fatalf("two owners=%v", refused)
	}
	agent := create("Report agent", map[string]any{"owner_group_id": group}, http.StatusCreated)
	if _, hasUser := agent["owner_user_id"]; hasUser || agent["owner_group_id"] != group {
		t.Fatalf("agent=%v, want only the group as its owner", agent)
	}
	clientID, key := f.keyClient(t, "read", "client_credentials")
	agentPath := "/api/admin/v1/agents/" + setupString(t, agent, "id")
	f.request(t, http.MethodPost, agentPath+"/credentials", map[string]any{"client_id": clientID}, f.admin, http.StatusNoContent)
	issue := func(want int) map[string]any {
		t.Helper()
		return f.signedForm(t, key, clientID, "/token", url.Values{"grant_type": {"client_credentials"}}, want)
	}
	setupString(t, issue(http.StatusOK), "access_token")
	f.request(t, http.MethodPost, "/api/admin/v1/users/"+first+"/disable", nil, f.admin, http.StatusNoContent)
	setupString(t, issue(http.StatusOK), "access_token")
	f.request(t, http.MethodPost, "/api/admin/v1/users/"+second+"/disable", nil, f.admin, http.StatusNoContent)
	if refused := issue(http.StatusUnauthorized); refused["error"] != "invalid_client" || refused["access_token"] != nil {
		t.Fatalf("no active member=%v", refused)
	}
	if stored := f.request(t, http.MethodGet, agentPath, nil, f.admin, http.StatusOK); stored["status"] != "active" {
		t.Fatalf("agent=%v, want its status unchanged", stored)
	}
	f.request(t, http.MethodPost, "/api/admin/v1/users/"+first+"/enable", nil, f.admin, http.StatusNoContent)
	setupString(t, issue(http.StatusOK), "access_token")
	f.request(t, http.MethodDelete, "/api/admin/v1/groups/"+group, nil, f.admin, http.StatusNoContent)
	if refused := issue(http.StatusUnauthorized); refused["error"] != "invalid_client" {
		t.Fatalf("deleted group=%v", refused)
	}
}
