package handlers_http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_server"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

type failNextEpochWrite struct {
	ssports.AgentRevocationEpochRepository
	fail bool
}

func (repo *failNextEpochWrite) Advance(ctx context.Context, epoch ssdomain.AgentRevocationEpoch) error {
	if repo.fail {
		repo.fail = false
		return errors.New("revocation repository unavailable")
	}
	return repo.AgentRevocationEpochRepository.Advance(ctx, epoch)
}

//spec:covers REQ-IDMANAGEMENT-076, EX-IDMANAGEMENT-076-01: Agent の無効化の確定後に失効が失敗したら、再実行で元の時刻まで失効させ、AgentDisabled を重ねないこと。
func TestAgentDisableRetriesRevocationAtTheOriginalTime(t *testing.T) {
	epochs := &failNextEpochWrite{AgentRevocationEpochRepository: sharedsignals.NewPostgresModule(pgstore.DB(t)).RevocationEpochRepo, fail: true}
	// 失効の反応器は SharedSignals の本物を、失敗を一度だけ注入した失効エポックの保存先で動かす。
	// 確定後に失効が失敗しても、再実行が元の時刻で失効させることを観測するのに、反応器が書く
	// エポックと AgentAccessRevoked の両方を読み戻す。
	f := newIdmRefusalServer(t, func(server *testing_server.Server) {
		signals := sharedsignals.NewPostgresModule(pgstore.DB(t))
		signals.RevocationEpochRepo = epochs
		server.Routes.Reactor = signals.AgentRevocationReactor(server.Module.AgentRepo, server.Emit)
	})
	tenantID := tenancydomain.DefaultTenantID
	session := f.seedSession(t, "agent-disable-retry", tenantID, idmRefusalAdmin)
	request := idmRefusalRequest{method: http.MethodPost, path: "/api/admin/v1/agents/" + idmRefusalAgent + "/disable", sessionID: session, csrf: idmRefusalCSRF}
	if rec := f.send(t, request); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s, want failure", rec.Code, rec.Body.String())
	}
	disabled := f.agent(t, idmRefusalAgent)
	if disabled == nil || disabled.Status != idmdomain.AgentStatusDisabled || disabled.DisabledAt == nil {
		t.Fatalf("agent=%+v, want the committed disable", disabled)
	}
	if epoch, err := epochs.FindByAgent(t.Context(), tenantID, idmRefusalAgent); err != nil || epoch != nil {
		t.Fatalf("epoch=%+v err=%v, want no epoch after the failed write", epoch, err)
	}
	for range 2 {
		idmContractEmpty(t, f.send(t, request))
	}
	afterRetry := f.agent(t, idmRefusalAgent)
	if !reflect.DeepEqual(afterRetry, disabled) {
		t.Fatalf("繰り返した無効化が Agent を変えた: before=%+v after=%+v", disabled, afterRetry)
	}
	if epoch, err := epochs.FindByAgent(t.Context(), tenantID, idmRefusalAgent); err != nil || epoch == nil || !epoch.Epoch.Equal(*disabled.DisabledAt) {
		t.Fatalf("epoch=%+v err=%v, want %v", epoch, err, *disabled.DisabledAt)
	}
	counts := map[string]int{}
	for _, event := range *f.events {
		counts[event.EventType()]++
	}
	if counts["AgentDisabled"] != 1 || counts["AgentAccessRevoked"] != 1 {
		t.Fatalf("events=%v, want one AgentDisabled and one AgentAccessRevoked", counts)
	}
}

func idmContractAgent(t *testing.T, body map[string]any, name string) string {
	t.Helper()
	id, ok := body["id"].(string)
	if !ok || id == "" || body["tenant_id"] != tenancydomain.DefaultTenantID || body["name"] != name || body["kind"] != string(idmdomain.AgentKindAutonomous) || body["owner_user_id"] != idmRefusalAdmin {
		t.Fatalf("agent=%v", body)
	}
	if _, present := body["roles"]; present {
		t.Fatalf("agent has roles: %v", body["roles"])
	}
	if _, ok := body["client_ids"].([]any); !ok {
		t.Fatalf("agent client_ids=%v", body["client_ids"])
	}
	idmContractTime(t, body, "created_at")
	idmContractTime(t, body, "updated_at")
	return id
}

//verify:operation RegisterAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation GetAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation UpdateAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation DeleteAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation BindAgentCredential: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation UnbindAgentCredential: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation DisableAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation EnableAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//verify:operation KillAgent: Agent と資格情報の管理操作の HTTP 応答、保存状態および停止
//spec:covers REQ-IDMANAGEMENT-073, REQ-IDMANAGEMENT-075: 登録、更新、一覧の応答にロールを含まず、roles だけの更新は状態とイベントを変えない。
func TestAgentManagementHTTPContracts(t *testing.T) {
	f := newIdmRefusalServer(t)
	session := f.seedSession(t, "agent-contract", tenancydomain.DefaultTenantID, idmRefusalAdmin)
	send := func(method, path string, body any) *httptest.ResponseRecorder {
		return f.send(t, idmRefusalRequest{method: method, path: path, body: body, sessionID: session, csrf: idmRefusalCSRF})
	}
	created := idmContractJSON(t, send(http.MethodPost, "/api/admin/v1/agents", map[string]any{
		"name": "Contract Agent", "description": "Contract description", "kind": "autonomous", "roles": []string{"support"},
	}), http.StatusCreated)
	id := idmContractAgent(t, created, "Contract Agent")
	if created["status"] != string(idmdomain.AgentStatusActive) || created["description"] != "Contract description" || len(created["client_ids"].([]any)) != 0 {
		t.Fatalf("new agent=%v", created)
	}
	path := "/api/admin/v1/agents/" + id
	getAgent := func() map[string]any {
		return idmContractJSON(t, send(http.MethodGet, path, nil), http.StatusOK)
	}
	if read := getAgent(); !reflect.DeepEqual(read, created) {
		t.Fatalf("agent was not saved: created=%v read=%v", created, read)
	}
	beforeEvents := len(*f.events)
	ignored := idmContractJSON(t, send(http.MethodPatch, path, map[string]any{"roles": []string{"system_admin"}}), http.StatusOK)
	if read := getAgent(); !reflect.DeepEqual(ignored, created) || !reflect.DeepEqual(read, created) || len(*f.events) != beforeEvents {
		t.Fatalf("roles-only update changed the agent or emitted events: response=%v read=%v events=%v", ignored, read, *f.events)
	}
	updated := idmContractJSON(t, send(http.MethodPatch, path, map[string]any{"name": "Renamed Agent", "roles": []string{"support"}}), http.StatusOK)
	if got := idmContractAgent(t, updated, "Renamed Agent"); got != id || updated["created_at"] != created["created_at"] {
		t.Fatalf("updated agent=%v", updated)
	}
	if read := getAgent(); !reflect.DeepEqual(read, updated) {
		t.Fatalf("updated agent was not saved: updated=%v read=%v", updated, read)
	}
	if len(*f.events) != beforeEvents+1 {
		t.Fatalf("update events=%v, want one AgentUpdated", *f.events)
	}
	updateEvent, ok := (*f.events)[beforeEvents].(*idmdomain.AgentUpdated)
	if !ok || !reflect.DeepEqual(updateEvent.ChangedFields, []string{"name"}) {
		t.Fatalf("update event=%+v, want changed_fields [name]", (*f.events)[beforeEvents])
	}
	listed := idmContractJSON(t, send(http.MethodGet, "/api/admin/v1/agents", nil), http.StatusOK)
	var found bool
	for _, raw := range listed["agents"].([]any) {
		item := raw.(map[string]any)
		if _, present := item["roles"]; present {
			t.Fatalf("agent summary has roles: %v", item)
		}
		if item["id"] == id {
			found = true
		}
	}
	if !found {
		t.Fatal("created agent is absent from the list")
	}
	idmContractEmpty(t, send(http.MethodPost, path+"/credentials", map[string]any{"client_id": idmRefusalClient}))
	if clients := getAgent()["client_ids"]; !reflect.DeepEqual(clients, []any{idmRefusalClient}) {
		t.Fatalf("bound client_ids=%v", clients)
	}
	idmContractEmpty(t, send(http.MethodDelete, path+"/credentials/"+idmRefusalClient, nil))
	if clients := getAgent()["client_ids"]; !reflect.DeepEqual(clients, []any{}) {
		t.Fatalf("unbound client_ids=%v", clients)
	}
	idmContractEmpty(t, send(http.MethodPost, path+"/disable", nil))
	disabled := getAgent()
	if disabled["status"] != string(idmdomain.AgentStatusDisabled) {
		t.Fatalf("disabled agent=%v", disabled)
	}
	idmContractTime(t, disabled, "disabled_at")
	idmContractEmpty(t, send(http.MethodPost, path+"/enable", nil))
	if enabled := getAgent(); enabled["status"] != string(idmdomain.AgentStatusActive) || enabled["disabled_at"] != nil {
		t.Fatalf("enabled agent=%v", enabled)
	}
	idmContractEmpty(t, send(http.MethodDelete, path, nil))
	idmContractProblem(t, send(http.MethodGet, path, nil), http.StatusNotFound, "agent_not_found")
	second := idmContractJSON(t, send(http.MethodPost, "/api/admin/v1/agents", map[string]any{
		"name": "Stopped Agent", "kind": "autonomous",
	}), http.StatusCreated)
	path = "/api/admin/v1/agents/" + idmContractAgent(t, second, "Stopped Agent")
	idmContractEmpty(t, send(http.MethodPost, path+"/kill", nil))
	killed := getAgent()
	if killed["status"] != string(idmdomain.AgentStatusKilled) {
		t.Fatalf("killed agent=%v", killed)
	}
	idmContractTime(t, killed, "killed_at")
	idmContractProblem(t, send(http.MethodPost, path+"/enable", nil), http.StatusConflict, "agent_killed")
	idmContractProblem(t, send(http.MethodDelete, path, nil), http.StatusConflict, "agent_killed")
}

//verify:operation RegisterAgent: 非管理者への 403 Problem Details
//verify:operation GetAgent: 非管理者への 403 Problem Details
//verify:operation UpdateAgent: 非管理者への 403 Problem Details
//verify:operation DeleteAgent: 非管理者への 403 Problem Details
//verify:operation BindAgentCredential: 非管理者への 403 Problem Details
//verify:operation UnbindAgentCredential: 非管理者への 403 Problem Details
//verify:operation DisableAgent: 非管理者への 403 Problem Details
//verify:operation EnableAgent: 非管理者への 403 Problem Details
//verify:operation KillAgent: 非管理者への 403 Problem Details
func TestAgentManagementHTTPContractsRefuseNonAdmin(t *testing.T) {
	f := newIdmRefusalServer(t)
	session := f.seedSession(t, "agent-contract-denied", tenancydomain.DefaultTenantID, idmRefusalBob)
	path := "/api/admin/v1/agents/" + idmRefusalAgent
	before := *f.agent(t, idmRefusalAgent)
	for _, test := range []struct{ method, path string }{
		{http.MethodPost, "/api/admin/v1/agents"},
		{http.MethodGet, path},
		{http.MethodPatch, path},
		{http.MethodDelete, path},
		{http.MethodPost, path + "/credentials"},
		{http.MethodDelete, path + "/credentials/" + idmRefusalClient},
		{http.MethodPost, path + "/disable"},
		{http.MethodPost, path + "/enable"},
		{http.MethodPost, path + "/kill"},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			response := f.send(t, idmRefusalRequest{method: test.method, path: test.path, sessionID: session, csrf: idmRefusalCSRF, body: map[string]any{}})
			idmContractProblem(t, response, http.StatusForbidden, "access_denied")
		})
	}
	after := *f.agent(t, idmRefusalAgent)
	if !reflect.DeepEqual(after, before) || len(*f.events) != 0 {
		t.Fatalf("refused requests changed the agent: before=%+v after=%+v", before, after)
	}
}
